package saves

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScannerCWG3CollectsOnlySupportedFiles(t *testing.T) {
	folder := t.TempDir()
	wanted := []string{
		"player#123_P.pld",
		"PLAYER#123_h01.PLD",
		"player#123_A01.pld",
		"player#123_H01_b.pld",
		"player#123_ID.pld",
		"SETTINGS_player_123.pld",
		"ENTITLEMENTS_player_123_1.pld",
		"player#123_ACCOUNT_VERIFY.pld",
	}
	excluded := []string{
		"crash_trail.pld",
		"player#123_H01_pretitle.pld",
		"DonationCode_admin.pld",
		"Other#123_A01.pld",
		"Other#123_ID.pld",
		"player#123_LIVE_01.pld",
		"SETTINGS2_123.pld",
		"HERO_01_123.pld",
		"ACCOUNT_player_123.pld",
		"LEGACY_player_123.pld",
		"LASTGOOD_player_123.pld",
		"._player#123_P.pld",
		"PRIVATE_player#123_P.pld",
	}
	for _, name := range append(append([]string(nil), wanted...), excluded...) {
		writeFixture(t, filepath.Join(folder, name), "Preload(fixture data)")
	}
	scanner := NewScanner(folder, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != len(wanted) {
		t.Fatalf("CWG3 scan: files=%v, error=%v", snapshot.Files, err)
	}
	for _, name := range wanted {
		if _, ok := snapshot.Files[name]; !ok {
			t.Errorf("missing %s", name)
		}
	}
}

func TestScannerCWG3AcceptsTitledSavesForSamePlayer(t *testing.T) {
	folder := t.TempDir()
	wanted := []string{
		"RetroFool#11382_P.pld",
		"Creator_of_Dimensions_RetroFool#11382_H07.pld",
		"Creator_of_Dimensions_RetroFool#11382_A07.pld",
		"Creator_of_Dimensions_RetroFool#11382_P_b.pld",
		"RetroFool#11382_ID.pld",
	}
	for _, name := range wanted {
		writeFixture(t, filepath.Join(folder, name), "call BlzSetAbilityTooltip(1093883440,\"CWT1\",0)")
	}
	scanner := NewScanner(folder, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != len(wanted) {
		t.Fatalf("titled CWG3 scan: files=%v, error=%v", snapshot.Files, err)
	}
	for _, name := range wanted {
		if _, ok := snapshot.Files[name]; !ok {
			t.Errorf("missing titled save %s", name)
		}
	}
}

func TestScannerCWG3AcceptsNonASCIISavesWithIDFile(t *testing.T) {
	folder := t.TempDir()
	wanted := []string{
		"______#1234_P.pld",
		"______#1234_H01.pld",
		"Creator_of_Dimensions_______#1234_H02.pld",
		"______#1234_ID.pld",
	}
	for _, name := range wanted {
		writeFixture(t, filepath.Join(folder, name), "function PreloadFiles takes nothing returns nothing")
	}
	scanner := NewScanner(folder, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != len(wanted) {
		t.Fatalf("non-ASCII CWG3 scan: files=%v, error=%v", snapshot.Files, err)
	}
}

func TestScannerCWG3AcceptsBackupOnlyProfileAndHero(t *testing.T) {
	folder := t.TempDir()
	writeFixture(t, filepath.Join(folder, "player#123_P_b.pld"), "Preload(profile backup)")
	writeFixture(t, filepath.Join(folder, "player#123_H01_b.pld"), "Preload(hero backup)")
	scanner := NewScanner(folder, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != 2 {
		t.Fatalf("backup-only CWG3 scan: files=%v, error=%v", snapshot.Files, err)
	}
}

func TestScannerCWG3RejectsMultiplePlayersAndMissingRequiredFiles(t *testing.T) {
	for _, tc := range []struct {
		name      string
		files     []string
		wantError string
	}{
		{"missing profile", []string{"player#123_H01.pld"}, "waiting for CWG3 profile"},
		{"missing hero", []string{"player#123_P.pld"}, "waiting for CWG3 profile"},
		{"different player", []string{"other#123_P.pld", "player#123_H01.pld"}, "more than one player"},
		{"different non-ASCII discriminator", []string{"______#1234_P.pld", "______#5678_H01.pld"}, "more than one player"},
		{"legacy CWG2 only", []string{"HERO_01_123.pld", "ACCOUNT_player_123.pld", "SETTINGS_123.pld"}, "legacy CWG2 saves"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			for _, name := range tc.files {
				writeFixture(t, filepath.Join(folder, name), "Preload(save)")
			}
			scanner := NewScanner(folder, 0, DefaultLimits())

			snapshot, err := scanner.Scan(context.Background(), time.Now())

			if err == nil || !strings.Contains(err.Error(), tc.wantError) || snapshot.Files != nil {
				t.Fatalf("CWG3 scan: files=%v, error=%v; want %q", snapshot.Files, err, tc.wantError)
			}
		})
	}
}

func TestScannerCWG3DoesNotWaitForUnusableSidecar(t *testing.T) {
	folder := t.TempDir()
	writeFixture(t, filepath.Join(folder, "player#123_P.pld"), "Preload(profile)")
	writeFixture(t, filepath.Join(folder, "player#123_H01.pld"), "Preload(hero)")
	writeFixture(t, filepath.Join(folder, "player#123_A01.pld"), "\xff")
	scanner := NewScanner(folder, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != 2 || len(snapshot.Warnings) != 1 {
		t.Fatalf("CWG3 scan: files=%v, warnings=%v, error=%v", snapshot.Files, snapshot.Warnings, err)
	}
}

func TestScannerCWG3AcceptsAllPreloadSignatures(t *testing.T) {
	signatures := []string{
		"function PreloadFiles takes nothing returns nothing\nendfunction",
		"call PreloadStart()",
		"call Preload(\"hello\")",
		"call SetPlayerTechMaxAllowed(Player(27), 1, 2)",
		"call BlzSetAbilityTooltip(1093883440, \"CWT1\", 0)",
	}
	for i, text := range signatures {
		t.Run(text[:16], func(t *testing.T) {
			folder := t.TempDir()
			writeFixture(t, filepath.Join(folder, "player#123_P.pld"), text)
			writeFixture(t, filepath.Join(folder, "player#123_H01.pld"), text)
			scanner := NewScanner(folder, 0, DefaultLimits())
			now := time.Now()

			_, _ = scanner.Scan(context.Background(), now)
			snapshot, err := scanner.Scan(context.Background(), now)

			if err != nil || len(snapshot.Files) != 2 {
				t.Fatalf("signature %d rejected: files=%v err=%v", i, snapshot.Files, err)
			}
		})
	}
}

func TestScannerCWG3RejectsInvalidPLDContent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		wantErr string
	}{
		{"empty", "", "empty"},
		{"BOM only", "\ufeff", "empty"},
		{"NUL byte", "Preload(\x00)", "control characters"},
		{"escape byte", "Preload(\x1b)", "control characters"},
		{"DEL byte", "Preload(\x7f)", "control characters"},
		{"non-preload text", "just some random text", "Warcraft III .pld"},
		{"invalid UTF-8", "\xffPreload()", "UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := fixtureFolder(t)
			writeFixture(t, filepath.Join(folder, fixtureHeroName), tc.content)
			scanner := NewScanner(folder, 0, DefaultLimits())

			snapshot, err := scanner.Scan(context.Background(), time.Now())

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || snapshot.Files != nil {
				t.Fatalf("invalid content %q: snapshot=%+v err=%v; want %q", tc.name, snapshot, err, tc.wantErr)
			}
		})
	}
}
