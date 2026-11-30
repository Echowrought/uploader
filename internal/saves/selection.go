package saves

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

var errMissingCWG3 = errors.New("waiting for CWG3 profile (_P.pld) and hero (_Hnn.pld) saves for the same player")

func selectFiles(entries []metadata, combined bool, maxFiles int) (core, extra []metadata, err error) {
	// Sort by source path for deterministic admission after duplicate selection.
	if combined {
		entries = dedupeByBasename(entries)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	core, extra, err = selectCurrentFiles(entries)
	if errors.Is(err, errMissingCWG3) && !combined && len(core) == 0 {
		core, extra, err = selectLegacyFiles(entries)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(core) > maxFiles {
		return nil, nil, fmt.Errorf("essential save set exceeds %d eligible files safety limit", maxFiles)
	}
	return core, extra, nil
}

// dedupeByBasename keeps the first match. The inventory lists CWG3 first.
func dedupeByBasename(entries []metadata) []metadata {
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

func selectCurrentFiles(entries []metadata) (core, extra []metadata, err error) {
	var player string
	var profile, hero bool
	for _, m := range entries {
		base := filepath.Base(m.Name)
		if signedAccountFile(base) {
			continue
		}
		stem, kind := cwg3File(base)
		if kind != 'P' && kind != 'H' {
			continue
		}
		if player != "" && !strings.EqualFold(player, stem) {
			return nil, nil, errors.New("CWG3 folder contains primary saves from more than one player")
		}
		player = stem
		profile = profile || kind == 'P'
		hero = hero || kind == 'H'
		core = append(core, m)
	}
	if !profile || !hero {
		return core, nil, errMissingCWG3
	}
	for _, m := range entries {
		base := filepath.Base(m.Name)
		if signedAccountFile(base) {
			core = append(core, m)
			continue
		}
		stem, kind := cwg3File(base)
		if stem != "" && !strings.EqualFold(stem, player) {
			continue // Do not attach another player's recognized save files.
		}
		switch kind {
		case 'P', 'H':
			continue // Already included above.
		case 'A', 'I':
			core = append(core, m)
			continue
		}
		extra = append(extra, m)
	}
	return core, extra, nil
}

func combinedPayload(files map[string]File) map[string]File {
	var hero, account bool
	for name := range files {
		isHero, isAccount := legacyProgression(filepath.Base(name))
		hero = hero || isHero
		account = account || isAccount
	}
	payload := make(map[string]File, len(files))
	for name, file := range files {
		base := filepath.Base(name)
		if !(hero && account) {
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

func selectLegacyFiles(entries []metadata) (core, extra []metadata, err error) {
	var hero, account bool
	for _, m := range entries {
		if !essential(m.Name) {
			extra = append(extra, m)
			continue
		}
		isHero, isAccount := legacyProgression(m.Name)
		hero = hero || isHero
		account = account || isAccount
		core = append(core, m)
	}
	if !hero || !account {
		return nil, nil, fmt.Errorf("waiting for %s and %s .pld files", heroPrefix, accountPrefix)
	}
	return core, extra, nil
}
