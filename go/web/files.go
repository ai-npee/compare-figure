// Package web provides the local-only HTTP boundary for the web console.
// It runs the real drawing runner in the background, but never rewrites or
// repairs production session transcripts: helper events carry status/summary
// only, and viewing a canonical transcript remains the read-only viewer's job.
package web

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const Version = "compare-figure-web/1"

const (
	// MaxAssetBytes is the independent upload limit for one reference image.
	// It is intentionally larger than the JSON body limit.
	MaxAssetBytes int64 = 32 << 20
	// maxRunContextBytes bounds the caller-supplied context text.
	maxRunContextBytes = 64 << 10
	// maxAssetDimension/maxAssetPixels reject decompression bombs while still
	// accepting ordinary scanned figures.
	maxAssetDimension = 20000
	maxAssetPixels    = 32_000_000
)

func fileExists(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

func randomID() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func validID(s string) bool {
	if len(s) != 48 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && strings.ToLower(s) == s
}

// localName is deliberately stricter than filepath.Clean, including on Unix:
// persisted paths must remain portable and never contain traversal components.
func localName(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func readLimited(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("file exceeds limit")
	}
	return b, nil
}

func atomicWrite(root *os.Root, name string, data []byte) error {
	id, err := randomID()
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(name), ".web-"+id+".tmp")
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	// tmp is a generated, root-relative sibling of the already validated name.
	defer root.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(tmp, name)
}

func writeJSONFile(root *os.Root, name string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(root, name, append(b, '\n'))
}

func privateRoot(path string) (*os.Root, error) {
	if path == "" {
		return nil, fmt.Errorf("local state directory is required")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("local state root must be a real directory")
	}
	return os.OpenRoot(path)
}
