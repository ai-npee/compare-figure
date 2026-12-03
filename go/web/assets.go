package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"path"

	_ "golang.org/x/image/webp"
)

// uploadAsset accepts exactly one image file part. Client file names and form
// fields are rejected rather than interpreted: the opaque asset ID is the only
// handle, and the stored extension comes from the decoded format.
func (s *Server) uploadAsset(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" {
		s.fail(w, 415, "content_type", "multipart/form-data image upload required")
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		s.fail(w, 400, "invalid_upload", "invalid multipart upload")
		return
	}
	var data []byte
	sawFile := false
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				s.fail(w, 413, "asset_too_large", "image exceeds the upload limit")
			} else {
				s.fail(w, 400, "invalid_upload", "invalid multipart upload")
			}
			return
		}
		if part.FileName() == "" {
			part.Close()
			s.fail(w, 400, "invalid_upload", "image upload accepts one image file and no path or form fields")
			return
		}
		if sawFile {
			part.Close()
			s.fail(w, 400, "invalid_upload", "exactly one image file is allowed")
			return
		}
		sawFile = true
		data, err = io.ReadAll(io.LimitReader(part, s.uploadLimit+1))
		part.Close()
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				s.fail(w, 413, "asset_too_large", "image exceeds the upload limit")
			} else {
				s.fail(w, 400, "invalid_upload", "cannot read uploaded image")
			}
			return
		}
		if int64(len(data)) > s.uploadLimit {
			s.fail(w, 413, "asset_too_large", "image exceeds the upload limit")
			return
		}
	}
	if !sawFile || len(data) == 0 {
		s.fail(w, 400, "invalid_upload", "one image file is required")
		return
	}
	mimeType, ext, width, height, err := decodeAsset(data)
	if err != nil {
		s.fail(w, 400, "invalid_image", "image must be a decodable PNG, JPEG, GIF, or WebP with valid dimensions")
		return
	}
	sum := sha256.Sum256(data)
	asset, err := s.store.CreateAsset("image"+ext, mimeType, width, height, hex.EncodeToString(sum[:]), data)
	if err != nil {
		s.fail(w, 500, "asset_store_failed", "cannot store uploaded image")
		return
	}
	w.Header().Set("Location", "/api/v1/assets/"+asset.ID)
	s.reply(w, 201, map[string]any{"asset": asset})
}

// decodeAsset fully decodes the stream (not only the header) and reports the
// real pixel dimensions of the decoded image.
func decodeAsset(data []byte) (mimeType, ext string, width, height int, err error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", "", 0, 0, err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxAssetDimension || config.Height > maxAssetDimension || int64(config.Width)*int64(config.Height) > maxAssetPixels {
		return "", "", 0, 0, errors.New("invalid image dimensions")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", "", 0, 0, err
	}
	bounds := decoded.Bounds()
	if bounds.Dx() != config.Width || bounds.Dy() != config.Height {
		return "", "", 0, 0, errors.New("image dimensions do not match decoded bounds")
	}
	switch format {
	case "png":
		mimeType, ext = "image/png", ".png"
	case "jpeg":
		mimeType, ext = "image/jpeg", ".jpg"
	case "gif":
		mimeType, ext = "image/gif", ".gif"
	case "webp":
		mimeType, ext = "image/webp", ".webp"
	default:
		return "", "", 0, 0, errors.New("unsupported image format")
	}
	return mimeType, ext, config.Width, config.Height, nil
}

func (s *Server) getAsset(w http.ResponseWriter, r *http.Request) {
	f, asset, err := s.store.OpenAsset(r.PathValue("id"))
	if err != nil {
		s.fail(w, 404, "not_found", "asset not found")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		s.fail(w, 404, "not_found", "asset not found")
		return
	}
	w.Header().Set("Content-Type", asset.MIME)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": path.Base(asset.File)}))
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	http.ServeContent(w, r, asset.File, st.ModTime(), f)
}
