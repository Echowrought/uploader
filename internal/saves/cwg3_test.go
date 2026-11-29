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
	wanted := []string{"player#123_P.pld", "PLAYER#123_h01.PLD", "player#123_A01.pld", "player#123_H01_b.pld", "player#123_ID.pld", "SETTINGS2_123.pld"}
	for _, name := range append(wanted, "crash_trail.pld", "player#123_H01_pretitle.pld", "DonationCode_admin.pld", "Other#123_A01.pld", "player#123_LIVE_01.pld") {
		writeFixture(t, filepath.Join(folder, name), "fixture data")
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

func TestScannerCWG3RequiresSamePlayerPrimaries(t *testing.T) {
	for _, tc := range []struct {
		name, profile, wantError string
	}{
		{"backup only", "player#123_P_b.pld", "waiting for CWG3 profile"},
		{"different player", "other#123_P.pld", "more than one player"},
		{"legacy account", "ACCOUNT_player_123.pld", "waiting for CWG3 profile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			writeFixture(t, filepath.Join(folder, tc.profile), "profile")
			writeFixture(t, filepath.Join(folder, "player#123_H01.pld"), "hero")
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
	writeFixture(t, filepath.Join(folder, "player#123_P.pld"), "profile")
	writeFixture(t, filepath.Join(folder, "player#123_H01.pld"), "hero")
	writeFixture(t, filepath.Join(folder, "player#123_A01.pld"), "\xff")
	scanner := NewScanner(folder, 0, DefaultLimits())
	ctx, now := context.Background(), time.Now()

	_, _ = scanner.Scan(ctx, now)
	snapshot, err := scanner.Scan(ctx, now)

	if err != nil || len(snapshot.Files) != 2 || len(snapshot.Warnings) != 1 {
		t.Fatalf("CWG3 scan: files=%v, warnings=%v, error=%v", snapshot.Files, snapshot.Warnings, err)
	}
}
