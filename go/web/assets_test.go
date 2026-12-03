package web

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

func pngBytes(t *testing.T, width, height int, noisy bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8((x*7 + y*13) % 256)
			if noisy {
				value = uint8((x*31 + y*17 + x*y) % 256)
			}
			img.Set(x, y, color.RGBA{R: value, G: uint8(x), B: uint8(y), A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func jpegBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, nil); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// multipartImage builds a body with one file part and optional text fields.
func multipartImage(t *testing.T, filename string, data []byte, fields map[string]string) (string, *bytes.Buffer) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if data != nil {
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return writer.FormDataContentType(), body
}

func upload(t *testing.T, s *Server, contentType string, body *bytes.Buffer) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api/v1/assets", body)
	r.Header.Set("Authorization", "Bearer "+s.Token())
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestAssetUploadDecodesDimensionsAndServesBytes(t *testing.T) {
	s := testService(t, 1)
	imageBytes := pngBytes(t, 3, 2, false)
	contentType, body := multipartImage(t, "ignored-client-name.png", imageBytes, nil)
	w := upload(t, s, contentType, body)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	asset := data(t, w)["asset"].(map[string]any)
	id, _ := asset["id"].(string)
	if !validID(id) {
		t.Fatalf("opaque asset id missing: %v", asset)
	}
	if asset["mime"] != "image/png" || asset["width"] != float64(3) || asset["height"] != float64(2) {
		t.Fatalf("decoded dimensions not reported: %v", asset)
	}
	if asset["bytes"] != float64(len(imageBytes)) || len(asset["sha256"].(string)) != 64 {
		t.Fatal(asset)
	}
	if _, leaked := asset["file"]; leaked {
		t.Fatal("internal file name leaked")
	}
	w = request(t, s, "GET", "/api/v1/assets/"+id, "")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), imageBytes) {
		t.Fatal(w.Code, len(w.Body.Bytes()))
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "image/png") {
		t.Fatal(w.Header())
	}
	// JPEG is also accepted and reports the real decoded size.
	contentType, body = multipartImage(t, "scan.jpg", jpegBytes(t, 5, 4), nil)
	if w = upload(t, s, contentType, body); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	asset = data(t, w)["asset"].(map[string]any)
	if asset["mime"] != "image/jpeg" || asset["width"] != float64(5) || asset["height"] != float64(4) {
		t.Fatal(asset)
	}
}

func TestAssetUploadRejectsPathsInvalidImagesAndOversize(t *testing.T) {
	s := testService(t, 1)
	// A form field that looks like a path is rejected outright.
	contentType, body := multipartImage(t, "x.png", pngBytes(t, 2, 2, false), map[string]string{"path": "/etc/passwd"})
	if w := upload(t, s, contentType, body); w.Code != 400 || !strings.Contains(w.Body.String(), "invalid_upload") {
		t.Fatal(w.Code, w.Body.String())
	}
	// JSON is not an upload.
	if w := request(t, s, "POST", "/api/v1/assets", `{"path":"/etc/passwd"}`); w.Code != 415 {
		t.Fatal(w.Code, w.Body.String())
	}
	// The bytes must fully decode, not just carry an image-looking name.
	contentType, body = multipartImage(t, "fake.png", []byte("not an image"), nil)
	if w := upload(t, s, contentType, body); w.Code != 400 || !strings.Contains(w.Body.String(), "invalid_image") {
		t.Fatal(w.Code, w.Body.String())
	}
	// Two file parts are ambiguous and rejected.
	body = &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for i := 0; i < 2; i++ {
		part, err := writer.CreateFormFile("file", "x.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(pngBytes(t, 2, 2, false)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if w := upload(t, s, writer.FormDataContentType(), body); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Unknown asset IDs are opaque misses.
	if w := request(t, s, "GET", "/api/v1/assets/"+strings.Repeat("a", 48), ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestAssetUploadLimitIsIndependentFromJSONBodyLimit(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{StateDir: dir + "/state", ConfigPath: dir + "/config/runner.yaml", Origin: "http://127.0.0.1:8090", MaxBodyBytes: 1024, MaxUploadBytes: MaxAssetBytes})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	large := pngBytes(t, 600, 600, true)
	if len(large) <= 1024 || int64(len(large)) >= MaxAssetBytes {
		t.Fatalf("test image size %d is not in the independent-limit range", len(large))
	}
	contentType, body := multipartImage(t, "large.png", large, nil)
	if w := upload(t, s, contentType, body); w.Code != 201 {
		t.Fatalf("upload larger than JSON limit rejected: %d %s", w.Code, w.Body.String())
	}
	// Shrink only the upload limit to verify its own boundary.
	small, err := New(Options{StateDir: dir + "/state2", ConfigPath: dir + "/config2/runner.yaml", Origin: "http://127.0.0.1:8090", MaxUploadBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	contentType, body = multipartImage(t, "large.png", large, nil)
	if w := upload(t, small, contentType, body); w.Code != 413 || !strings.Contains(w.Body.String(), "asset_too_large") {
		t.Fatal(w.Code, w.Body.String())
	}
	if MaxAssetBytes != 32<<20 {
		t.Fatalf("upload limit is %d, want 32 MiB", MaxAssetBytes)
	}
}

func TestAssetIndexSurvivesStoreReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := store.CreateAsset("image.png", "image/png", 2, 2, strings.Repeat("a", 64), pngBytes(t, 2, 2, false))
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	loaded, path, err := store.Asset(asset.ID)
	if err != nil || loaded.Width != 2 || loaded.Height != 2 || !fileExists(path) {
		t.Fatal(loaded, path, err)
	}
}

func TestAssetResponseNeverEchoesTokenOrPath(t *testing.T) {
	s := testService(t, 1)
	contentType, body := multipartImage(t, "x.png", pngBytes(t, 2, 2, false), nil)
	w := upload(t, s, contentType, body)
	encoded, _ := json.Marshal(data(t, w))
	for _, secret := range []string{s.Token(), s.store.Dir(), s.config.Path()} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("asset response leaked %q", secret)
		}
	}
}
