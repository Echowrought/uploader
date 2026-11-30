package saves

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveFormatsAreClassifiedIndependentlyOfFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Selected parent")
	want := map[string]string{
		"HERO_01_123.pld": "old hero", "ACCOUNT_player_123.pld": "old profile",
		"player#123_H01.pld": "hero", "player#123_P.pld": "profile", "player#123_A01.pld": "sidecar",
		"ENTITLEMENTS_player_123_1.pld": "entitlement", "ACCOUNT_VERIFY_player_123.pld": "new verification",
		"SETTINGS2_123.pld": "settings", "misc.pld": "supplementary",
	}
	for path, text := range map[string]string{
		"CWG2/HERO_01_123.pld": "old hero", "CWG3/ACCOUNT_player_123.pld": "old profile",
		"CWG2/ENTITLEMENTS_player_123_1.pld": "entitlement", "CWG2/account_verify_player_123.PLD": "older verification",
		"CWG3/player#123_H01.pld": "hero", "CWG2/player#123_P.pld": "profile", "CWG2/player#123_A01.pld": "sidecar",
		"CWG3/ACCOUNT_VERIFY_player_123.pld": "new verification", "CWG3/SETTINGS2_123.pld": "settings",
		"CWG2/misc.pld": "supplementary", "CWG2/private_example.pld": "ignore private", "CWG3/notes.txt": "ignore non-save",
		"CWG3/nested/player#123_H02.pld": "ignore nested data", "Other/player#123_H03.pld": "ignore other map",
	} {
		path := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, path, text)
	}
	scanner := NewScanner(root, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != len(want) {
		t.Fatalf("combined scan: got %d files, error=%v; want %d files", len(snapshot.Files), err, len(want))
	}
	for name, text := range want {
		if file := snapshot.Files[name]; file.Text != text {
			t.Errorf("%s: got %q, want %q", name, file.Text, text)
		}
	}
}

func TestCustomMapDataUsesLegacyEntitlementsWithoutLegacyProgression(t *testing.T) {
	root := filepath.Join(t.TempDir(), "CustomMapData")
	for _, child := range []string{"CWG2", "CWG3"} {
		if err := os.MkdirAll(filepath.Join(root, child), 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(t, filepath.Join(root, "CWG2", "ENTITLEMENTS_player_123_1.pld"), "entitlement")
	writeFixture(t, filepath.Join(root, "CWG2", "HERO_01_123.pld"), "orphan hero")
	writeFixture(t, filepath.Join(root, "CWG3", "player#123_H01.pld"), "hero")
	writeFixture(t, filepath.Join(root, "CWG3", "player#123_P.pld"), "profile")
	scanner := NewScanner(root, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != 3 || snapshot.Files["ENTITLEMENTS_player_123_1.pld"].Text != "entitlement" {
		t.Fatalf("combined scan: files=%v, error=%v", snapshot.Files, err)
	}
}

func TestCombinedScanDoesNotOmitAnUnsettledEssential(t *testing.T) {
	for _, name := range []string{
		"CWG2/player#123_A01.pld", "CWG2/player#123_ID.pld",
		"CWG2/ENTITLEMENTS_player_123_1.pld", "CWG2/ACCOUNT_VERIFY_player_123.pld",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for _, child := range []string{"CWG2", "CWG3"} {
				if err := os.Mkdir(filepath.Join(root, child), 0700); err != nil {
					t.Fatal(err)
				}
			}
			writeFixture(t, filepath.Join(root, "CWG3", "player#123_H01.pld"), "hero")
			writeFixture(t, filepath.Join(root, "CWG3", "player#123_P.pld"), "profile")
			writeFixture(t, filepath.Join(root, filepath.FromSlash(name)), "\xff")
			scanner := NewScanner(root, 0, DefaultLimits())
			ctx, now := context.Background(), time.Now()

			_, _ = scanner.Scan(ctx, now)
			snapshot, err := scanner.Scan(ctx, now)

			if err == nil || !strings.Contains(err.Error(), filepath.Base(name)) || snapshot.Files != nil {
				t.Fatalf("expected a named essential-file error, got files=%v, error=%v", snapshot.Files, err)
			}
		})
	}
}

func TestCustomMapDataSharesDirectoryEntryBudget(t *testing.T) {
	root := filepath.Join(t.TempDir(), "CustomMapData")
	for _, child := range []string{"CWG2", "CWG3"} {
		folder := filepath.Join(root, child)
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, filepath.Join(folder, "ignored.txt"), "not a save")
	}
	limits := DefaultLimits()
	limits.DirectoryEntries = 1
	scanner := NewScanner(root, 0, limits)

	_, err := scanner.Scan(context.Background(), time.Now())

	if err == nil || !strings.Contains(err.Error(), "1 directory entries safety limit") {
		t.Fatalf("expected a shared directory limit, got %v", err)
	}
}
