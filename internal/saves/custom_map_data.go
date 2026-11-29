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

func scanInventory(ctx context.Context, folder string, combined bool, maxEntries int) ([]metadata, error) {
	remaining := maxEntries
	read := func(path string) ([]metadata, error) {
		entries, err := inventory(ctx, path, &remaining)
		if errors.Is(err, errDirectoryLimit) {
			return nil, fmt.Errorf("save folder exceeds %d directory entries safety limit", maxEntries)
		}
		return entries, err
	}
	if !combined {
		return read(folder)
	}
	if _, err := os.Stat(folder); err != nil {
		return nil, fmt.Errorf("read save folder: %w", err)
	}
	var files []metadata
	// Only these two direct children are in scope. Read CWG3 first so its
	// entitlement or verification copy wins a case-insensitive basename tie.
	for _, child := range []string{"CWG3", "CWG2"} {
		path := filepath.Join(folder, child)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s save folder: %w", child, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%s must be a directory, not a link or file", path)
		}
		entries, err := read(path)
		if err != nil {
			return nil, err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		files = append(files, withFolder(entries, child)...)
	}
	return files, nil
}

func selectCustomMapData(entries []metadata, maxFiles int) (core, extra []metadata, err error) {
	var current, legacy []metadata
	shared := make(map[string]bool)
	for _, m := range entries {
		child := filepath.Dir(m.Name)
		m.Name = filepath.Base(m.Name)
		upper := strings.ToUpper(m.Name)
		if strings.HasPrefix(upper, "ENTITLEMENTS_") || strings.HasPrefix(upper, "ACCOUNT_VERIFY_") {
			if !shared[upper] {
				shared[upper] = true
				m.Name = filepath.Join(child, m.Name)
				extra = append(extra, m)
			}
			continue
		}
		if strings.HasPrefix(upper, "SETTINGS_") || strings.HasPrefix(upper, "SETTINGS2_") {
			continue
		}
		if child == "CWG3" {
			current = append(current, m)
		} else if essential(m.Name) {
			legacy = append(legacy, m)
		}
	}
	currentCore, currentExtra, err := selectFiles(current, "CWG3", maxFiles)
	if err != nil && !errors.Is(err, errMissingCWG3) {
		return nil, nil, err
	}
	if err == nil {
		core = append(core, withFolder(currentCore, "CWG3")...)
		extra = append(extra, withFolder(currentExtra, "CWG3")...)
	}
	legacyCore, _, err := selectLegacyFiles(legacy)
	if err == nil {
		core = append(core, withFolder(legacyCore, "CWG2")...)
	}
	if len(core) == 0 {
		return nil, nil, errors.New("waiting for a complete profile and hero save pair in CWG3 or CWG2")
	}
	if err := checkEssentialLimit(core, maxFiles); err != nil {
		return nil, nil, err
	}
	return core, extra, nil
}

func withFolder(entries []metadata, folder string) []metadata {
	for i := range entries {
		entries[i].Name = filepath.Join(folder, entries[i].Name)
	}
	return entries
}
