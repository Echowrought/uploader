package saves

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Match CWG3 flat save names (<name>_P / _ID / _Hnn / _Ann, with optional _b backup).
var (
	cwg3Name          = regexp.MustCompile(`(?i)^(.+)_(P|ID|H[0-9]{2}|A[0-9]{2})(_b)?\.pld$`)
	cwg3BattleTag     = regexp.MustCompile(`([^_]+#[0-9]+)$`)
	cwg3Discriminator = regexp.MustCompile(`(#[0-9]+)$`)
	reservedWinName   = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(\.|$)`)
)

type cwg3Info struct {
	save      string
	playerKey string
	kind      string
	backup    bool
}

func parseCWG3Name(name string) (cwg3Info, bool) {
	if isAccountVerify(name) {
		return cwg3Info{}, false
	}
	parts := cwg3Name.FindStringSubmatch(name)
	if len(parts) == 0 {
		return cwg3Info{}, false
	}
	return cwg3Info{
		save:      parts[1],
		playerKey: cwg3PlayerKey(parts[1]),
		kind:      strings.ToUpper(parts[2]),
		backup:    parts[3] != "",
	}, true
}

// cwg3PlayerKey groups untitled and titled saves belonging to the same player
// (matching cwg3.js nameInfo's BattleTag suffix extraction, with a discriminator
// fallback for non-ASCII BattleTags encoded as underscores before #digits).
func cwg3PlayerKey(save string) string {
	if m := cwg3BattleTag.FindStringSubmatch(save); len(m) > 1 {
		return strings.ToLower(m[1])
	}
	if m := cwg3Discriminator.FindStringSubmatch(save); len(m) > 1 {
		return strings.ToLower(m[1])
	}
	return strings.ToLower(save)
}

func (info cwg3Info) isProfile() bool     { return info.kind == "P" }
func (info cwg3Info) isHero() bool        { return len(info.kind) == 3 && info.kind[0] == 'H' }
func (info cwg3Info) isID() bool          { return info.kind == "ID" }
func (info cwg3Info) isPrimaryKind() bool { return info.isProfile() || info.isHero() || info.isID() }

func isCWG2Save(name string) bool {
	upper := strings.ToUpper(name)
	if !strings.HasSuffix(upper, ".PLD") {
		return false
	}
	if strings.HasPrefix(upper, "HERO_") || strings.HasPrefix(upper, "LEGACY_") || strings.HasPrefix(upper, "LASTGOOD_") {
		return true
	}
	return strings.HasPrefix(upper, "ACCOUNT_") && !strings.HasPrefix(upper, "ACCOUNT_VERIFY")
}

func isAccountVerify(name string) bool {
	return strings.Contains(strings.ToUpper(name), "ACCOUNT_VERIFY")
}

func isGlobalSidecar(name string) bool {
	upper := strings.ToUpper(name)
	return strings.HasPrefix(upper, "ENTITLEMENTS_") || strings.HasPrefix(upper, "SETTINGS_") || isAccountVerify(name)
}

func hasUnsafeFilename(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "._") || reservedWinName.MatchString(name) {
		return true
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f || strings.ContainsRune(`<>:"|?*`, rune(c)) {
			return true
		}
	}
	return false
}

func eligible(name string) bool {
	if hasUnsafeFilename(name) {
		return false
	}
	upper := strings.ToUpper(name)
	if !strings.HasSuffix(upper, ".PLD") || strings.HasPrefix(upper, "PRIVATE_") || isCWG2Save(name) {
		return false
	}
	if isGlobalSidecar(name) {
		return true
	}
	_, ok := parseCWG3Name(name)
	return ok
}

// selectFiles enforces CWG3-only selection in deterministic filename order.
// Primary profile (_P), hero (_Hnn), and identity (_ID) files for the player
// are essential (falling back to _b backups when no main copy of that kind is
// present). Sidecars (_Ann), redundant _b backups, entitlements, settings, and
// verification files are supplementary.
func selectFiles(entries []metadata, hasCWG2 bool, maxFiles int) (core, extra []metadata, err error) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	var player string
	var hasAnyCWG3, hasProfile, hasHero bool
	for _, m := range entries {
		info, ok := parseCWG3Name(m.Name)
		if !ok {
			continue
		}
		hasAnyCWG3 = true
		if !info.isProfile() && !info.isHero() {
			continue
		}
		if player == "" {
			player = info.playerKey
		} else if player != info.playerKey {
			return nil, nil, fmt.Errorf("CWG3 folder contains saves from more than one player")
		}
		hasProfile = hasProfile || info.isProfile()
		hasHero = hasHero || info.isHero()
	}
	if !hasAnyCWG3 && hasCWG2 {
		return nil, nil, fmt.Errorf(`found only legacy CWG2 saves; select your CWG3 save folder (Documents\Warcraft III\CustomMapData\CWG3)`)
	}
	if !hasProfile || !hasHero {
		return nil, nil, fmt.Errorf("waiting for CWG3 profile (_P.pld) and hero (_Hnn.pld) saves for the same player")
	}

	hasMainKind := make(map[string]bool)
	for _, m := range entries {
		info, ok := parseCWG3Name(m.Name)
		if ok && info.playerKey == player && info.isPrimaryKind() && !info.backup {
			hasMainKind[info.kind] = true
		}
	}

	for _, m := range entries {
		if isGlobalSidecar(m.Name) {
			extra = append(extra, m)
			continue
		}
		info, ok := parseCWG3Name(m.Name)
		if !ok || info.playerKey != player {
			continue
		}
		if info.isPrimaryKind() && (!info.backup || !hasMainKind[info.kind]) {
			core = append(core, m)
		} else {
			extra = append(extra, m)
		}
	}
	if len(core) > maxFiles {
		return nil, nil, fmt.Errorf("essential save set exceeds %d eligible files safety limit", maxFiles)
	}
	return core, extra, nil
}
