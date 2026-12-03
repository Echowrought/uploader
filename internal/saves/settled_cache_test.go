package saves

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScannerSupplementaryUpdatesUseLastSettledVersion(t *testing.T) {
	folder := fixtureFolder(t)
	path := filepath.Join(folder, "SETTINGS_player.pld")
	writeFixture(t, path, "Preload(old)")
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeFixture(t, path, "Preload(new)")
	pending, pendingErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	latest, latestErr := scanner.Scan(context.Background(), now.Add(11*time.Second))

	if firstErr != nil || pendingErr != nil || latestErr != nil {
		t.Fatalf("scan errors: %v, %v, %v", firstErr, pendingErr, latestErr)
	}
	if first.Files["SETTINGS_player.pld"].Text != "Preload(old)" || pending.Files["SETTINGS_player.pld"].Text != "Preload(old)" || first.Fingerprint != pending.Fingerprint || len(pending.Warnings) != 0 {
		t.Fatal("unsettled supplementary data displaced or mutated its settled version")
	}
	if latest.Files["SETTINGS_player.pld"].Text != "Preload(new)" || latest.Fingerprint == first.Fingerprint {
		t.Fatal("supplementary version did not advance after settling")
	}
}

func TestScannerInvalidSupplementaryCandidateKeepsSettledVersion(t *testing.T) {
	folder := fixtureFolder(t)
	path := filepath.Join(folder, "SETTINGS_player.pld")
	writeFixture(t, path, "Preload(valid)")
	scanner := NewScanner(folder, 0, DefaultLimits())
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now)
	writeFixture(t, path, "\xff")
	fallback, fallbackErr := scanner.Scan(context.Background(), now)

	if firstErr != nil || fallbackErr != nil {
		t.Fatalf("scan errors: %v, %v", firstErr, fallbackErr)
	}
	if fallback.Files["SETTINGS_player.pld"].Text != "Preload(valid)" || fallback.Fingerprint != first.Fingerprint || len(fallback.Warnings) != 1 || !strings.Contains(fallback.Warnings[0], "UTF-8") {
		t.Fatal("invalid candidate displaced cached supplementary data or lacked a diagnostic")
	}
}

func TestScannerOversizedEssentialCandidateKeepsSettledVersion(t *testing.T) {
	folder := fixtureFolder(t)
	limits := smallLimits()
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now)
	writeSizedFixture(t, filepath.Join(folder, fixtureHeroName), limits.FileBytes+1)
	fallback, fallbackErr := scanner.Scan(context.Background(), now)

	if firstErr != nil || fallbackErr != nil {
		t.Fatalf("scan errors: %v, %v", firstErr, fallbackErr)
	}
	if fallback.Files[fixtureHeroName].Text != fixtureHeroText || fallback.Fingerprint != first.Fingerprint || len(fallback.Warnings) != 1 || !strings.Contains(fallback.Warnings[0], "64 bytes") {
		t.Fatal("on-disk candidate limits prevented use of a valid settled essential version")
	}
	assertSettledCacheWithinLimits(t, scanner, limits)
}

func TestScannerBudgetsSettledEssentialVersionsRatherThanCandidates(t *testing.T) {
	folder := fixtureFolder(t)
	for i := 2; i <= 4; i++ {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("player#123_H%02d.pld", i)), "Preload(old)")
	}
	limits := smallLimits()
	limits.SnapshotBytes = 4*limits.FileBytes + int64(len("Preload()"))
	scanner := NewScanner(folder, 5*time.Second, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeSizedFixture(t, filepath.Join(folder, fixtureProfileName), limits.FileBytes)
	for i := 1; i <= 4; i++ {
		writeSizedFixture(t, filepath.Join(folder, fmt.Sprintf("player#123_H%02d.pld", i)), limits.FileBytes)
	}
	pending, pendingErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	overflow, overflowErr := scanner.Scan(context.Background(), now.Add(11*time.Second))
	writeFixture(t, filepath.Join(folder, "player#123_H04.pld"), "Preload()")
	_, _ = scanner.Scan(context.Background(), now.Add(12*time.Second))
	recovered, recoveredErr := scanner.Scan(context.Background(), now.Add(17*time.Second))

	if firstErr != nil || pendingErr != nil || overflowErr == nil || !strings.Contains(overflowErr.Error(), "265 bytes") || recoveredErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", firstErr, pendingErr, overflowErr, recoveredErr)
	}
	if pending.Fingerprint != first.Fingerprint || overflow.Files != nil {
		t.Fatal("candidate sizes blocked valid cached data or an over-limit settled set produced a snapshot")
	}
	if len(recovered.Files) != 5 || int64(len(recovered.Files["player#123_H03.pld"].Text)) != limits.FileBytes || recovered.Files["player#123_H04.pld"].Text != "Preload()" {
		t.Fatal("settled shrink did not free capacity for essential growth in the same scan")
	}
	assertSettledCacheWithinLimits(t, scanner, limits)
}

// Narrow resource-invariant exception: output size cannot prove that retained
// payload memory is bounded. Count actual retained text, independently of the
// production accounting helper; do not assert cache layout or pointer identity.
func assertSettledCacheWithinLimits(t *testing.T, scanner *Scanner, limits Limits) {
	t.Helper()
	var bytes int64
	count := 0
	for _, state := range scanner.settlements {
		if state.settled != nil {
			bytes += int64(len(state.settled.Text))
			count++
		}
	}
	if bytes > limits.SnapshotBytes || count > limits.SaveFiles {
		t.Fatalf("cache exceeds payload limits: %d bytes, %d versions", bytes, count)
	}
}
