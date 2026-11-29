package saves

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var errDirectoryLimit = errors.New("directory entry limit exceeded")

func scanInventory(ctx context.Context, folder string, maxEntries int) (files []metadata, combined bool, err error) {
	remaining := maxEntries
	read := func(path string) ([]metadata, error) {
		entries, err := inventory(ctx, path, &remaining)
		if errors.Is(err, errDirectoryLimit) {
			return nil, fmt.Errorf("save folder exceeds %d directory entries safety limit", maxEntries)
		}
		return entries, err
	}
	// Only these two direct children are in scope. CWG3 wins basename ties.
	for _, child := range []string{"CWG3", "CWG2"} {
		path := filepath.Join(folder, child)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, fmt.Errorf("read %s save folder: %w", child, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, false, fmt.Errorf("%s must be a directory, not a link or file", path)
		}
		combined = true
		entries, err := read(path)
		if err != nil {
			return nil, false, err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		for _, m := range entries {
			m.Name = filepath.Join(child, m.Name)
			files = append(files, m)
		}
	}
	if !combined {
		files, err = read(folder) // Existing single-folder selections still work.
	}
	return files, combined, err
}

func preferCurrentFiles(entries []metadata) []metadata {
	seen := make(map[string]bool)
	selected := make([]metadata, 0, len(entries))
	for _, m := range entries {
		base := strings.ToUpper(filepath.Base(m.Name))
		if !seen[base] {
			seen[base] = true
			selected = append(selected, m)
		}
	}
	return selected
}

func combinedPayload(files map[string]File) map[string]File {
	var hero, account bool
	for name := range files {
		if filepath.Dir(name) == "CWG2" {
			isHero, isAccount := legacyProgression(filepath.Base(name))
			hero = hero || isHero
			account = account || isAccount
		}
	}
	payload := make(map[string]File, len(files))
	for name, file := range files {
		base := filepath.Base(name)
		if filepath.Dir(name) == "CWG2" && !(hero && account) {
			// The Leaderboard needs both halves of old progression. Keep
			// settled copies cached while waiting for an optional pair.
			if isHero, isAccount := legacyProgression(base); isHero || isAccount {
				continue
			}
		}
		payload[base] = file
	}
	return payload
}
