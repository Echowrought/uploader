package saves

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScannerCombinesLastSettledVersionsAndKeepsTheirModificationTimes(t *testing.T) {
	folder := fixtureFolder(t)
	hero, profile := filepath.Join(folder, fixtureHeroName), filepath.Join(folder, fixtureProfileName)
	writeFixture(t, hero, "Preload(123)")
	writeFixture(t, profile, "Preload(ABC)")
	setFixtureTime(t, profile)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()
	updatedTime := time.UnixMilli(1800000000456)

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeFixture(t, hero, "Preload(456)")
	pending, pendingErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	writeFixture(t, profile, "Preload(DEF)")
	touchErr := os.Chtimes(profile, updatedTime, updatedTime)
	_, _ = scanner.Scan(context.Background(), now.Add(10*time.Second))
	second, secondErr := scanner.Scan(context.Background(), now.Add(11*time.Second))
	third, thirdErr := scanner.Scan(context.Background(), now.Add(15*time.Second))

	if firstErr != nil || pendingErr != nil || touchErr != nil || secondErr != nil || thirdErr != nil {
		t.Fatalf("errors: %v, %v, %v, %v, %v", firstErr, pendingErr, touchErr, secondErr, thirdErr)
	}
	if first.Files[fixtureHeroName].Text != "Preload(123)" || first.Files[fixtureProfileName].Text != "Preload(ABC)" || pending.Fingerprint != first.Fingerprint {
		t.Fatal("unsettled content leaked into a snapshot or an older snapshot was mutated")
	}
	if second.Files[fixtureHeroName].Text != "Preload(456)" || second.Files[fixtureProfileName].Text != "Preload(ABC)" || second.Files[fixtureProfileName].Mtime != 1700000000123 {
		t.Fatal("snapshot did not combine f1's new settled version with f2's previous settled version")
	}
	if third.Files[fixtureProfileName].Text != "Preload(DEF)" || third.Files[fixtureProfileName].Mtime != updatedTime.UnixMilli() || third.Fingerprint == second.Fingerprint {
		t.Fatal("f2's newly settled contents and timestamp did not replace its cache")
	}
}

func TestScannerEssentialFilesSettleWithoutOverlappingQuietPeriods(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	hero, profile := filepath.Join(folder, fixtureHeroName), filepath.Join(folder, fixtureProfileName)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	writeFixture(t, profile, "Preload(new profile)")
	_, profileErr := scanner.Scan(context.Background(), now.Add(4*time.Second))
	_, heroErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeFixture(t, hero, "Preload(latest hero)")
	blocked, blockedErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	snapshot, readyErr := scanner.Scan(context.Background(), now.Add(9*time.Second))

	if !errors.Is(profileErr, ErrSettling) || !errors.Is(heroErr, ErrSettling) || !errors.Is(blockedErr, ErrSettling) || readyErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", profileErr, heroErr, blockedErr, readyErr)
	}
	if blocked.Files != nil || len(snapshot.Files) != 2 || snapshot.Files[fixtureHeroName].Text != fixtureHeroText || snapshot.Files[fixtureProfileName].Text != "Preload(new profile)" {
		t.Fatal("initial gate omitted an essential file or required overlapping quiet periods")
	}
}

func TestScannerNewEssentialFileReopensGateWithoutLosingSettledVersions(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()
	_, _ = scanner.Scan(context.Background(), now)
	_, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))

	writeFixture(t, filepath.Join(folder, "player#123_H02.pld"), "Preload(new hero)")
	blocked, addedErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	writeFixture(t, filepath.Join(folder, fixtureHeroName), "Preload(updated existing hero)")
	_, earlyErr := scanner.Scan(context.Background(), now.Add(10*time.Second))
	snapshot, readyErr := scanner.Scan(context.Background(), now.Add(11*time.Second))

	if firstErr != nil || !errors.Is(addedErr, ErrSettling) || !errors.Is(earlyErr, ErrSettling) || readyErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", firstErr, addedErr, earlyErr, readyErr)
	}
	if blocked.Files != nil || len(snapshot.Files) != 3 || snapshot.Files[fixtureHeroName].Text != fixtureHeroText || snapshot.Files["player#123_H02.pld"].Text != "Preload(new hero)" {
		t.Fatal("new essential file bypassed the gate or unsettled bytes replaced a cached version")
	}
}

func TestScannerUnsettledReadFailureDoesNotBlockOtherFilesFromSettling(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	hero, profile := filepath.Join(folder, fixtureHeroName), filepath.Join(folder, fixtureProfileName)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	writeFixture(t, profile, "\xff")
	_, failedErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeFixture(t, profile, "Preload(recovered profile)")
	_, recoveredErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	writeFixture(t, hero, "Preload(recent hero change)")
	_, earlyErr := scanner.Scan(context.Background(), now.Add(10*time.Second))
	snapshot, readyErr := scanner.Scan(context.Background(), now.Add(11*time.Second))

	if failedErr == nil || errors.Is(failedErr, ErrSettling) || !errors.Is(recoveredErr, ErrSettling) || !errors.Is(earlyErr, ErrSettling) || readyErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", failedErr, recoveredErr, earlyErr, readyErr)
	}
	if snapshot.Files[fixtureHeroName].Text != fixtureHeroText || snapshot.Files[fixtureProfileName].Text != "Preload(recovered profile)" {
		t.Fatal("a failed candidate prevented another file's settled version from being cached")
	}
}

func TestScannerReappearingEssentialFilenameMustSettleAgain(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	path := filepath.Join(folder, fixtureHeroName)
	now := time.Now()
	_, _ = scanner.Scan(context.Background(), now)
	_, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))

	removeErr := os.Remove(path)
	_, missingErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	writeFixture(t, path, fixtureHeroText)
	blocked, returnedErr := scanner.Scan(context.Background(), now.Add(7*time.Second))
	snapshot, readyErr := scanner.Scan(context.Background(), now.Add(12*time.Second))

	if firstErr != nil || removeErr != nil || missingErr == nil || !errors.Is(returnedErr, ErrSettling) || readyErr != nil {
		t.Fatalf("errors: %v, %v, %v, %v, %v", firstErr, removeErr, missingErr, returnedErr, readyErr)
	}
	if blocked.Files != nil || snapshot.Files[fixtureHeroName].Text != fixtureHeroText {
		t.Fatal("a reappearing essential filename inherited a removed cache")
	}
}

func TestScannerRemovedUnsettledFileNoLongerBlocksGate(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	path := filepath.Join(folder, "player#123_H02.pld")
	now := time.Now()
	_, _ = scanner.Scan(context.Background(), now)
	_, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))

	writeFixture(t, path, "Preload(new hero)")
	_, addedErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	removeErr := os.Remove(path)
	snapshot, readyErr := scanner.Scan(context.Background(), now.Add(7*time.Second))

	if firstErr != nil || !errors.Is(addedErr, ErrSettling) || removeErr != nil || readyErr != nil {
		t.Fatalf("errors: %v, %v, %v, %v", firstErr, addedErr, removeErr, readyErr)
	}
	if len(snapshot.Files) != 2 {
		t.Fatal("a removed file still blocked the current essential set")
	}
}

func TestNewScannerDoesNotInheritSettledVersions(t *testing.T) {
	folder := fixtureFolder(t)
	first := NewScanner(folder, 5*time.Second, DefaultLimits())
	second := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()

	_, _ = first.Scan(context.Background(), now)
	_, firstErr := first.Scan(context.Background(), now.Add(5*time.Second))
	blocked, restartedErr := second.Scan(context.Background(), now.Add(6*time.Second))
	snapshot, readyErr := second.Scan(context.Background(), now.Add(11*time.Second))

	if firstErr != nil || !errors.Is(restartedErr, ErrSettling) || readyErr != nil {
		t.Fatalf("scan errors: %v, %v, %v", firstErr, restartedErr, readyErr)
	}
	if blocked.Files != nil || len(snapshot.Files) != 2 {
		t.Fatal("a fresh scanner bypassed initial settlement")
	}
}
