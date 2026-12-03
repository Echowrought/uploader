package saves

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestEligibleClassifiesCWG3AndUnsafeFilenames(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"player#123_P.pld", true},
		{"PLAYER#123_h01.PLD", true},
		{"player#123_ID.pld", true},
		{"player#123_A01.pld", true},
		{"player#123_H01_b.pld", true},
		{"Creator_of_Dimensions_player#123_H07.pld", true},
		{"ENTITLEMENTS_player_123.pld", true},
		{"SETTINGS_player.pld", true},
		{"ACCOUNT_VERIFY_123.pld", true},
		{"player#123_ACCOUNT_VERIFY.PLD", true},
		{"HERO_01_123.pld", false},
		{"ACCOUNT_player_123.pld", false},
		{"LEGACY_player.pld", false},
		{"LASTGOOD_player.pld", false},
		{"SETTINGS2_player.pld", false},
		{"MISC_player.pld", false},
		{"PRIVATE_DATA.pld", false},
		{"PRIVATE_player#123_P.pld", false},
		{"._player#123_P.pld", false},
		{"CON.pld", false},
		{"nul.pld", false},
		{"COM1.pld", false},
		{"LPT9.pld", false},
		{"player#123_P.txt", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := eligible(tc.name)

			if got != tc.want {
				t.Fatalf("eligible(%q) = %v; want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestSelectionOrdersScrambledInventoryWithinEachCategory(t *testing.T) {
	entries := []metadata{
		{Name: "SETTINGS_z.pld"},
		{Name: "player#123_H02.pld"},
		{Name: "ENTITLEMENTS_a.pld"},
		{Name: "player#123_P.pld"},
		{Name: "player#123_A01.pld"},
		{Name: "player#123_H01.pld"},
		{Name: "player#123_ID.pld"},
		{Name: "player#123_H01_b.pld"},
	}

	core, extra, err := selectFiles(entries, false, 16)

	if err != nil {
		t.Fatal(err)
	}
	wantCore := []metadata{
		{Name: "player#123_H01.pld"},
		{Name: "player#123_H02.pld"},
		{Name: "player#123_ID.pld"},
		{Name: "player#123_P.pld"},
	}
	wantExtra := []metadata{
		{Name: "ENTITLEMENTS_a.pld"},
		{Name: "SETTINGS_z.pld"},
		{Name: "player#123_A01.pld"},
		{Name: "player#123_H01_b.pld"},
	}
	if !reflect.DeepEqual(core, wantCore) || !reflect.DeepEqual(extra, wantExtra) {
		t.Fatalf("core=%v extra=%v; selection depends on enumeration order", core, extra)
	}
}

func TestScannerEssentialIDWithoutSettledVersionBlocksSnapshot(t *testing.T) {
	const name = "player#123_ID.PLD"
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	_, initialErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeFixture(t, filepath.Join(folder, name), "Preload(new essential id)")
	blocked, pendingErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	snapshot, settledErr := scanner.Scan(context.Background(), now.Add(11*time.Second))

	if initialErr != nil || !errors.Is(pendingErr, ErrSettling) || settledErr != nil {
		t.Fatalf("scan errors: %v, %v, %v", initialErr, pendingErr, settledErr)
	}
	if blocked.Files != nil || blocked.Fingerprint != "" {
		t.Fatal("unsettled essential category was omitted from a partial snapshot")
	}
	if len(snapshot.Files) != 3 || snapshot.Files[name].Text != "Preload(new essential id)" || len(snapshot.Warnings) != 0 {
		t.Fatalf("settled essential category was not included: %+v", snapshot)
	}
}

func TestScannerInvalidEssentialCategoryWithoutCacheBlocksSnapshot(t *testing.T) {
	for _, name := range []string{
		"player#123_H02.pld",
		"player#123_ID.pld",
		"Creator_of_Dimensions_player#123_P.pld",
	} {
		t.Run(name, func(t *testing.T) {
			folder := fixtureFolder(t)
			writeFixture(t, filepath.Join(folder, name), "\xff")
			scanner := NewScanner(folder, 0, DefaultLimits())

			snapshot, err := scanner.Scan(context.Background(), time.Now())

			if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "UTF-8") {
				t.Fatalf("invalid essential category did not produce a named read error: %v", err)
			}
			if snapshot.Files != nil || snapshot.Fingerprint != "" {
				t.Fatal("invalid essential category was omitted from a partial snapshot")
			}
		})
	}
}

func TestScannerInvalidEssentialCategoryRetainsSettledVersion(t *testing.T) {
	for _, name := range []string{
		"player#123_H02.pld",
		"player#123_ID.pld",
		"Creator_of_Dimensions_player#123_P.pld",
	} {
		t.Run(name, func(t *testing.T) {
			folder := fixtureFolder(t)
			path := filepath.Join(folder, name)
			writeFixture(t, path, "Preload(settled essential)")
			scanner := NewScanner(folder, 0, DefaultLimits())
			now := time.Now()

			_, _ = scanner.Scan(context.Background(), now)
			first, initialErr := scanner.Scan(context.Background(), now)
			writeFixture(t, path, "\xff")
			fallback, fallbackErr := scanner.Scan(context.Background(), now)

			if initialErr != nil || fallbackErr != nil {
				t.Fatalf("scan errors: %v, %v", initialErr, fallbackErr)
			}
			if len(fallback.Files) != 3 || fallback.Files[name].Text != "Preload(settled essential)" || fallback.Fingerprint != first.Fingerprint {
				t.Fatal("invalid candidate displaced or omitted the settled essential version")
			}
			if len(fallback.Warnings) != 1 || !strings.Contains(fallback.Warnings[0], name) || !strings.Contains(fallback.Warnings[0], "use settled save") {
				t.Fatalf("missing essential fallback diagnostic: %v", fallback.Warnings)
			}
		})
	}
}
