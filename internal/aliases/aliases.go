package aliases

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ala2524/agyred/internal/paths"
)

func path() string {
	return filepath.Join(paths.PrimaryManagerDir(), "aliases.json")
}

// Load returns all aliases.
func Load() map[string]string {
	raw, err := os.ReadFile(path())
	if err != nil {
		return map[string]string{}
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var m map[string]string
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		nk := strings.TrimSpace(k)
		nv := strings.TrimSpace(v)
		if nk == "" || nv == "" {
			continue
		}
		out[nk] = nv
	}
	return out
}

// Save writes aliases to disk atomically with private permissions (0600).
func Save(m map[string]string) error {
	p := path()
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if m == nil {
		m = map[string]string{}
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(dir, ".aliases-*.json.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, p); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Set sets name -> email.
func Set(name, email string) error {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name == "" {
		return fmt.Errorf("alias name cannot be empty")
	}
	if strings.ContainsAny(name, " \t\r\n") {
		return fmt.Errorf("alias name %q cannot contain whitespace", name)
	}
	if email == "" {
		return fmt.Errorf("alias target email cannot be empty")
	}
	if strings.EqualFold(name, email) {
		return fmt.Errorf("alias %q cannot refer to itself", name)
	}
	m := Load()
	m[name] = email
	return Save(m)
}

// Remove deletes an alias.
func Remove(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	m := Load()
	if _, ok := m[trimmed]; !ok {
		return false
	}
	delete(m, trimmed)
	if err := Save(m); err != nil {
		return false
	}
	return true
}

// Resolve maps alias to email, or returns pattern unchanged.
func Resolve(pattern string) string {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" {
		return pattern
	}
	m := Load()
	if len(m) == 0 {
		return pattern
	}

	cur := trimmed
	visited := map[string]struct{}{}
	matched := false

	for i := 0; i <= len(m); i++ {
		lowerCur := strings.ToLower(cur)
		if _, seen := visited[lowerCur]; seen {
			break
		}
		visited[lowerCur] = struct{}{}

		next, ok := lookupAlias(m, cur)
		if !ok {
			break
		}
		matched = true
		cur = next
	}
	if !matched {
		return pattern
	}
	return cur
}

func lookupAlias(m map[string]string, key string) (string, bool) {
	if val, ok := m[key]; ok {
		return val, true
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.EqualFold(k, key) {
			return m[k], true
		}
	}
	return "", false
}
