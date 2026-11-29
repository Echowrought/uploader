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

// cwg3File returns the player stem and kind. Recovery copies use kind 'B'.
func cwg3File(name string) (player string, kind byte) {
	parts := cwg3Name.FindStringSubmatch(name)
	if parts == nil {
		return "", 0
	}
	kind = strings.ToUpper(parts[2])[0]
	if parts[3] != "" {
		kind = 'B'
	}
	return parts[1], kind
}

func signedAccountFile(name string) bool {
	upper := strings.ToUpper(name)
	return strings.HasPrefix(upper, "ENTITLEMENTS_") || strings.HasPrefix(upper, "ACCOUNT_VERIFY_")
}

func legacyProgression(name string) (hero, account bool) {
	upper := strings.ToUpper(name)
	return strings.HasPrefix(upper, heroPrefix), strings.HasPrefix(upper, accountPrefix) && !strings.HasPrefix(upper, accountVerificationPrefix)
}
