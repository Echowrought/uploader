package saves

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScannerEssentialReplacementReusesSnapshotCapacity(t *testing.T) {
	folder := fixtureFolder(t)
	limits := smallLimits()
	limits.SnapshotBytes = 24
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now)
	writeFixture(t, filepath.Join(folder, fixtureHeroName), "Preload(h12)")
	_, _ = scanner.Scan(context.Background(), now)
	second, secondErr := scanner.Scan(context.Background(), now)

	if firstErr != nil || secondErr != nil {
		t.Fatalf("errors: %v %v", firstErr, secondErr)
	}
	if second.Files[fixtureHeroName].Text != "Preload(h12)" || len(second.Warnings) != 0 || first.Files[fixtureHeroName].Text != fixtureHeroText {
		t.Fatal("essential replacement could not reuse capacity or mutated the previous snapshot")
	}
}

func TestScannerEssentialOverflowRecoversWithoutRestartingObservedCandidate(t *testing.T) {
	folder := fixtureFolder(t)
	extra := filepath.Join(folder, "player#123_H02.pld")
	writeFixture(t, extra, "Preload(a)")
	limits := smallLimits()
	limits.SnapshotBytes = 36
	scanner := NewScanner(folder, 5*time.Second, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	grown := sizedPreloadText(15)
	writeFixture(t, filepath.Join(folder, fixtureHeroName), grown)
	_, _ = scanner.Scan(context.Background(), now.Add(6*time.Second))
	blocked, overflowErr := scanner.Scan(context.Background(), now.Add(11*time.Second))
	removeErr := os.Remove(extra)
	recovered, recoveredErr := scanner.Scan(context.Background(), now.Add(12*time.Second))

	if firstErr != nil || overflowErr == nil || !strings.Contains(overflowErr.Error(), "36 bytes") || removeErr != nil || recoveredErr != nil {
		t.Fatalf("errors: %v %v %v %v", firstErr, overflowErr, removeErr, recoveredErr)
	}
	if blocked.Files != nil || recovered.Files[fixtureHeroName].Text != grown || first.Files[fixtureHeroName].Text != fixtureHeroText {
		t.Fatal("overflow published partial data, lost candidate observations, or mutated an older snapshot")
	}
}

func TestScannerSupplementaryGrowthFallsBackToFittingSettledVersion(t *testing.T) {
	folder := fixtureFolder(t)
	path := filepath.Join(folder, "SETTINGS_player.pld")
	writeFixture(t, path, "Preload()")
	limits := smallLimits()
	limits.SnapshotBytes = 36
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now)
	writeFixture(t, path, "Preload(too large)")
	_, _ = scanner.Scan(context.Background(), now)
	fallback, fallbackErr := scanner.Scan(context.Background(), now)

	if firstErr != nil || fallbackErr != nil {
		t.Fatalf("errors: %v %v", firstErr, fallbackErr)
	}
	if fallback.Files["SETTINGS_player.pld"].Text != "Preload()" || fallback.Fingerprint != first.Fingerprint || len(fallback.Warnings) != 1 || !strings.Contains(fallback.Warnings[0], `use settled save "SETTINGS_player.pld"`) {
		t.Fatalf("supplementary growth displaced its fitting fallback: %+v", fallback)
	}
}

func TestScannerEssentialGrowthOmitsSupplementaryVersionsThatNoLongerFit(t *testing.T) {
	folder := fixtureFolder(t)
	path := filepath.Join(folder, "SETTINGS_player.pld")
	writeFixture(t, path, "Preload()")
	limits := smallLimits()
	limits.SnapshotBytes = 36
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now)
	grown := sizedPreloadText(18)
	writeFixture(t, filepath.Join(folder, fixtureHeroName), grown)
	writeFixture(t, path, "Preload(larger)")
	_, _ = scanner.Scan(context.Background(), now)
	second, secondErr := scanner.Scan(context.Background(), now)
	_, included := second.Files["SETTINGS_player.pld"]

	if firstErr != nil || secondErr != nil {
		t.Fatalf("errors: %v %v", firstErr, secondErr)
	}
	if included || second.Files[fixtureHeroName].Text != grown || len(second.Warnings) != 1 || !strings.Contains(second.Warnings[0], `skip supplementary save "SETTINGS_player.pld"`) || first.Files["SETTINGS_player.pld"].Text != "Preload()" {
		t.Fatal("unfitting supplementary versions blocked essential growth or mutated previous data")
	}
}
