package saves

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var errMissingCWG3 = errors.New("waiting for CWG3 profile (_P.pld) and hero (_Hnn.pld) saves for the same player")

func selectFiles(entries []metadata, folder string, maxFiles int) (core, extra []metadata, err error) {
	if strings.EqualFold(folder, "CustomMapData") {
		return selectCustomMapData(entries, maxFiles)
	}
	// Keep selection and supplementary priority independent of enumeration order.
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	var player string
	var profile, hero bool
	type companion struct {
		metadata
		player string // empty for settings, entitlements and verification files
	}
	var companions []companion
	for _, m := range entries {
		stem, kind := cwg3File(m.Name)
		switch kind {
		case 'P', 'H':
			if player != "" && !strings.EqualFold(player, stem) {
				return nil, nil, errors.New("CWG3 folder contains primary saves from more than one player")
			}
			player = stem
			profile = profile || kind == 'P'
			hero = hero || kind == 'H'
			core = append(core, m)
		case 'S':
			companions = append(companions, companion{m, stem})
		default:
			if companionFile(strings.ToUpper(m.Name)) {
				companions = append(companions, companion{m, ""})
			}
		}
	}
	if player == "" && !strings.EqualFold(folder, "CWG3") {
		core, extra, err = selectLegacyFiles(entries)
		if err != nil {
			return nil, nil, err
		}
	} else {
		if !profile || !hero {
			return nil, nil, errMissingCWG3
		}
		for _, file := range companions {
			if file.player == "" || strings.EqualFold(file.player, player) {
				extra = append(extra, file.metadata)
			}
		}
	}
	return core, extra, checkEssentialLimit(core, maxFiles)
}

func checkEssentialLimit(core []metadata, maxFiles int) error {
	if len(core) > maxFiles {
		return fmt.Errorf("essential save set exceeds %d eligible files safety limit", maxFiles)
	}
	return nil
}

func selectLegacyFiles(entries []metadata) (core, extra []metadata, err error) {
	var hero, account bool
	for _, m := range entries {
		if !essential(m.Name) {
			extra = append(extra, m)
			continue
		}
		upper := strings.ToUpper(m.Name)
		hero = hero || strings.HasPrefix(upper, heroPrefix)
		account = account || (strings.HasPrefix(upper, accountPrefix) && !strings.HasPrefix(upper, accountVerificationPrefix))
		core = append(core, m)
	}
	if !hero || !account {
		return nil, nil, fmt.Errorf("waiting for %s and %s .pld files", heroPrefix, accountPrefix)
	}
	return core, extra, nil
}
