package saves

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	heroPrefix                = "HERO_"
	accountPrefix             = "ACCOUNT_"
	accountVerificationPrefix = "ACCOUNT_VERIFY"
)

// Essential files must have settled versions when present. This list does not
// require every category to exist; validateEssential checks minimum presence.
var essentialPrefixes = [...]string{
	heroPrefix,
	accountPrefix,
	"ENTITLEMENTS_",
	"SETTINGS_",
	"LEGACY_",
}

// Match the Leaderboard's flat CWG3 save names, excluding migration snapshots.
var cwg3Name = regexp.MustCompile(`(?i)^(.+)_(P|H[0-9]{2}|A[0-9]{2}|ID)(_b)?\.pld$`)

func selectFiles(entries []metadata, folder string, maxFiles int) (core, extra []metadata, err error) {
	if !strings.EqualFold(folder, "CWG3") {
		hasCWG3 := false
		for _, m := range entries {
			if parts := cwg3Name.FindStringSubmatch(m.Name); cwg3Primary(parts) {
				hasCWG3 = true
				break
			}
		}
		if !hasCWG3 {
			core, extra = splitFiles(entries)
			return core, extra, validateEssential(core, maxFiles)
		}
	}

	// Keep deterministic priority under the existing count and byte limits.
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	var player string
	var profile, hero bool
	for _, m := range entries {
		parts := cwg3Name.FindStringSubmatch(m.Name)
		if !cwg3Primary(parts) {
			continue
		}
		if player == "" {
			player = parts[1]
		} else if !strings.EqualFold(player, parts[1]) {
			return nil, nil, fmt.Errorf("CWG3 folder contains primary saves from more than one player")
		}
		isProfile := strings.EqualFold(parts[2], "P")
		profile = profile || isProfile
		hero = hero || !isProfile
		core = append(core, m)
	}
	if !profile || !hero {
		return nil, nil, fmt.Errorf("waiting for CWG3 profile (_P.pld) and hero (_Hnn.pld) saves for the same player")
	}
	if len(core) > maxFiles {
		return nil, nil, fmt.Errorf("essential save set exceeds %d eligible files safety limit", maxFiles)
	}
	for _, m := range entries {
		parts := cwg3Name.FindStringSubmatch(m.Name)
		if len(parts) != 0 {
			if !cwg3Primary(parts) && strings.EqualFold(player, parts[1]) {
				extra = append(extra, m)
			}
			continue
		}
		name := strings.ToUpper(m.Name)
		if strings.HasPrefix(name, "ENTITLEMENTS_") || strings.HasPrefix(name, "ACCOUNT_VERIFY_") ||
			strings.HasPrefix(name, "SETTINGS_") || strings.HasPrefix(name, "SETTINGS2_") {
			extra = append(extra, m)
		}
	}
	return core, extra, nil
}

func cwg3Primary(parts []string) bool {
	return len(parts) != 0 && parts[3] == "" && (strings.EqualFold(parts[2], "P") || strings.EqualFold(parts[2][:1], "H"))
}

func essential(name string) bool {
	upper := strings.ToUpper(name)
	for _, prefix := range essentialPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}
