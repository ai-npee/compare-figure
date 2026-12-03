package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

const redacted = "[redacted]"
const maxConfigBytes = 1 << 20

// ConfigStore binds one startup-selected local file. HTTP cannot select paths.
// Updates are compare-and-swap replacements; redacted secret fields preserve
// their existing value, empty strings explicitly clear them.
type ConfigStore struct {
	mu   sync.Mutex
	root *os.Root
	name string
	path string
	yaml bool
}

type ConfigView struct {
	Config   map[string]any `json:"config"`
	Revision string         `json:"revision"`
	Exists   bool           `json:"exists"`
}

func OpenConfig(filename string) (*ConfigStore, error) {
	if filename == "" {
		return nil, errors.New("local config path required")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != ".json" && ext != ".yaml" && ext != ".yml" {
		return nil, errors.New("config must be JSON or YAML")
	}
	abs, err := filepath.Abs(filename)
	if err != nil {
		return nil, err
	}
	root, err := privateRoot(filepath.Dir(abs))
	if err != nil {
		return nil, err
	}
	c := &ConfigStore{root: root, name: filepath.Base(abs), path: abs, yaml: ext != ".json"}
	if _, _, _, err = c.load(); err != nil {
		root.Close()
		return nil, err
	}
	return c, nil
}
func (c *ConfigStore) Close() error { return c.root.Close() }

// Path is the one fixed local configuration file selected at startup. HTTP
// clients can read/update its content but cannot choose another path.
func (c *ConfigStore) Path() string { return c.path }

func (c *ConfigStore) load() (map[string]any, string, bool, error) {
	st, err := c.root.Lstat(c.name)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return nil, "", false, errors.New("config must be a regular local file")
	}
	b, err := readLimited(c.root, c.name, maxConfigBytes)
	if err != nil {
		return nil, "", false, err
	}
	var cfg map[string]any
	if c.yaml {
		decoder := yaml.NewDecoder(bytes.NewReader(b))
		err = decoder.Decode(&cfg)
		var extra any
		if err == nil && decoder.Decode(&extra) != io.EOF {
			err = errors.New("multiple config documents")
		}
	} else {
		err = json.Unmarshal(b, &cfg)
	}
	if err != nil || cfg == nil {
		return nil, "", false, errors.New("invalid configuration object")
	}
	// Normalize YAML types to the same JSON-compatible object used over HTTP.
	normalized, err := json.Marshal(cfg)
	if err != nil {
		return nil, "", false, errors.New("config must contain JSON-compatible values")
	}
	if err = json.Unmarshal(normalized, &cfg); err != nil {
		return nil, "", false, errors.New("invalid configuration object")
	}
	sum := sha256.Sum256(b)
	return cfg, hex.EncodeToString(sum[:]), true, nil
}

func secretField(key string) bool {
	k := strings.ToLower(strings.ReplaceAll(key, "-", "_"))
	if strings.HasSuffix(k, "_env") {
		return false
	}
	for _, part := range []string{"key", "token", "secret", "password", "credential", "authorization", "header", "cookie"} {
		if strings.Contains(k, part) {
			return true
		}
	}
	return false
}

func sanitize(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, item := range v {
			if strings.HasPrefix(k, "_") {
				continue
			}
			if secretField(k) {
				if item != nil && item != "" {
					out[k] = redacted
				} else {
					out[k] = item
				}
			} else {
				out[k] = sanitize(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = sanitize(item)
		}
		return out
	case string:
		// URL credentials and query/fragment fields may carry credentials too.
		if u, err := url.Parse(v); err == nil && u.IsAbs() && u.Host != "" && (u.User != nil || u.RawQuery != "" || u.Fragment != "") {
			return redacted
		}
		return v
	default:
		return v
	}
}

func (c *ConfigStore) Read() (ConfigView, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg, revision, exists, err := c.load()
	if err != nil {
		return ConfigView{}, err
	}
	return ConfigView{Config: sanitize(cfg).(map[string]any), Revision: revision, Exists: exists}, nil
}

var ErrRevision = errors.New("configuration revision conflict")

func restoreSecrets(next, old any, key string) any {
	if text, ok := next.(string); ok && text == redacted && (secretField(key) || sanitize(old) == redacted) {
		return old
	}
	switch v := next.(type) {
	case map[string]any:
		before, _ := old.(map[string]any)
		out := map[string]any{}
		for k, item := range v {
			out[k] = restoreSecrets(item, before[k], k)
		}
		return out
	case []any:
		before, _ := old.([]any)
		out := make([]any, len(v))
		for i, item := range v {
			var original any
			if i < len(before) {
				original = before[i]
			}
			out[i] = restoreSecrets(item, original, key)
		}
		return out
	default:
		return next
	}
}

func (c *ConfigStore) Write(cfg map[string]any, revision string) (ConfigView, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cfg == nil {
		return ConfigView{}, errors.New("configuration must be an object")
	}
	old, current, _, err := c.load()
	if err != nil {
		return ConfigView{}, err
	}
	if current != revision {
		return ConfigView{}, ErrRevision
	}
	next := restoreSecrets(cfg, old, "").(map[string]any)
	var b []byte
	if c.yaml {
		b, err = yaml.Marshal(next)
	} else {
		b, err = json.MarshalIndent(next, "", "  ")
	}
	if err != nil {
		return ConfigView{}, errors.New("invalid configuration object")
	}
	if len(b) > maxConfigBytes {
		return ConfigView{}, errors.New("configuration exceeds limit")
	}
	if err = atomicWrite(c.root, c.name, b); err != nil {
		return ConfigView{}, err
	}
	sum := sha256.Sum256(b)
	return ConfigView{Config: sanitize(next).(map[string]any), Revision: hex.EncodeToString(sum[:]), Exists: true}, nil
}
