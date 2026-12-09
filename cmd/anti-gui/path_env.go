package main

import (
	"path/filepath"
	"strings"
)

func normalizePathEntry(dir string) string {
	dir = strings.TrimSpace(dir)
	dir = strings.Trim(dir, `"`)
	if dir == "" {
		return ""
	}
	return filepath.Clean(dir)
}

func pathContainsDir(pathEnv, targetDir string, caseInsensitive bool) bool {
	want := normalizePathEntry(targetDir)
	if want == "" || strings.TrimSpace(pathEnv) == "" {
		return false
	}
	for _, part := range filepath.SplitList(pathEnv) {
		entry := normalizePathEntry(part)
		if entry == "" {
			continue
		}
		if caseInsensitive {
			if strings.EqualFold(entry, want) {
				return true
			}
		} else if entry == want {
			return true
		}
	}
	return false
}

func prependDirToPath(pathEnv, targetDir string, caseInsensitive bool) (string, bool) {
	cleanTarget := normalizePathEntry(targetDir)
	if cleanTarget == "" {
		return pathEnv, false
	}
	if pathContainsDir(pathEnv, cleanTarget, caseInsensitive) {
		return pathEnv, false
	}
	trimmed := strings.TrimSpace(pathEnv)
	trimmed = strings.TrimLeft(trimmed, string(filepath.ListSeparator))
	if trimmed == "" {
		return cleanTarget, true
	}
	return cleanTarget + string(filepath.ListSeparator) + trimmed, true
}

func removeDirFromPath(pathEnv, targetDir string, caseInsensitive bool) (string, bool) {
	want := normalizePathEntry(targetDir)
	if want == "" || strings.TrimSpace(pathEnv) == "" {
		return pathEnv, false
	}
	parts := filepath.SplitList(pathEnv)
	kept := make([]string, 0, len(parts))
	removed := false
	for _, part := range parts {
		entry := normalizePathEntry(part)
		if entry == "" {
			continue
		}
		match := entry == want
		if caseInsensitive {
			match = strings.EqualFold(entry, want)
		}
		if match {
			removed = true
			continue
		}
		kept = append(kept, strings.TrimSpace(part))
	}
	if !removed {
		return pathEnv, false
	}
	return strings.Join(kept, string(filepath.ListSeparator)), true
}
