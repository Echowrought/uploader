package saves

import (
	"regexp"
	"strings"
)

const (
	heroPrefix                = "HERO_"
	accountPrefix             = "ACCOUNT_"
	accountVerificationPrefix = "ACCOUNT_VERIFY"
)

var essentialPrefixes = [...]string{
	heroPrefix,
	accountPrefix,
	"ENTITLEMENTS_",
	"SETTINGS_",
	"LEGACY_",
}

// Match the Leaderboard's flat CWG3 save names, excluding migration snapshots.
var cwg3Name = regexp.MustCompile(`(?i)^(.+)_(P|H[0-9]{2}|A[0-9]{2}|ID)(_b)?\.pld$`)

func essential(name string) bool {
	upper := strings.ToUpper(name)
	for _, prefix := range essentialPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

// cwg3File returns the player stem and kind. Recovery copies share the
// supplementary kind with sidecars and identity records.
func cwg3File(name string) (player string, kind byte) {
	parts := cwg3Name.FindStringSubmatch(name)
	if parts == nil {
		return "", 0
	}
	kind = strings.ToUpper(parts[2])[0]
	if parts[3] != "" || kind == 'A' || kind == 'I' {
		kind = 'S'
	}
	return parts[1], kind
}

func companionFile(upper string) bool {
	return strings.HasPrefix(upper, "ENTITLEMENTS_") || strings.HasPrefix(upper, "ACCOUNT_VERIFY_") ||
		strings.HasPrefix(upper, "SETTINGS_") || strings.HasPrefix(upper, "SETTINGS2_")
}
