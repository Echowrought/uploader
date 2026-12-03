package saves

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScannerWaitsForQuietPeriod(t *testing.T) {
	folder := fixtureFolder(t)
	setFixtureTime(t, filepath.Join(folder, "HERO_01_123.pld"))
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()

	_, firstErr := scanner.Scan(context.Background(), now)
	_, earlyErr := scanner.Scan(context.Background(), now.Add(4*time.Second))
	snapshot, settledErr := scanner.Scan(context.Background(), now.Add(5*time.Second))

	if !errors.Is(firstErr, ErrSettling) || !errors.Is(earlyErr, ErrSettling) {
		t.Fatal("uploaded before quiet period")
	}
	if settledErr != nil {
		t.Fatal(settledErr)
	}
	if len(snapshot.Files) != 2 {
		t.Fatalf("got %d eligible files", len(snapshot.Files))
	}
	if snapshot.Files["HERO_01_123.pld"].Mtime != 1700000000123 {
		t.Fatal("mtime must use Unix milliseconds")
	}
}

func TestScannerDetectsContentChangesWithUnchangedMetadata(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()
	path := filepath.Join(folder, "HERO_01_123.pld")
	setFixtureTime(t, path)

	_, firstErr := scanner.Scan(context.Background(), now)
	writeFixture(t, path, "different!!")
	setFixtureTime(t, path)
	changed, changedErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	_, earlyErr := scanner.Scan(context.Background(), now.Add(9*time.Second))
	second, settledErr := scanner.Scan(context.Background(), now.Add(10*time.Second))

	if !errors.Is(firstErr, ErrSettling) || !errors.Is(changedErr, ErrSettling) || !errors.Is(earlyErr, ErrSettling) || settledErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", firstErr, changedErr, earlyErr, settledErr)
	}
	if changed.Files != nil || second.Files["HERO_01_123.pld"].Text != "different!!" {
		t.Fatal("same-metadata content change bypassed initial settling or was missed")
	}
}

func TestScannerResetsQuietPeriodOnChange(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()
	_, _ = scanner.Scan(context.Background(), now)

	writeFixture(t, filepath.Join(folder, "HERO_01_123.pld"), "longer replacement save")
	_, changedErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	_, settledErr := scanner.Scan(context.Background(), now.Add(10*time.Second))

	if !errors.Is(changedErr, ErrSettling) {
		t.Fatal("change did not restart quiet period")
	}
	if settledErr != nil {
		t.Fatal(settledErr)
	}
}

func TestScannerCoreReversionRestartsQuietPeriod(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	path := filepath.Join(folder, "HERO_01_123.pld")
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	writeFixture(t, path, "different!!")
	_, changedErr := scanner.Scan(context.Background(), now.Add(4*time.Second))
	writeFixture(t, path, "hero data!!")
	_, revertedErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	_, earlyErr := scanner.Scan(context.Background(), now.Add(9*time.Second))
	snapshot, settledErr := scanner.Scan(context.Background(), now.Add(10*time.Second))

	if !errors.Is(changedErr, ErrSettling) || !errors.Is(revertedErr, ErrSettling) || !errors.Is(earlyErr, ErrSettling) || settledErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", changedErr, revertedErr, earlyErr, settledErr)
	}
	if snapshot.Files["HERO_01_123.pld"].Text != "hero data!!" {
		t.Fatal("settling reused the first observation instead of the latest core read")
	}
}

func TestScannerReadFailureKeepsLastSettledVersionUntilRecoverySettles(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	path := filepath.Join(folder, "HERO_01_123.pld")
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	_, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	writeFixture(t, path, "\xffero data!!")
	failed, failedErr := scanner.Scan(context.Background(), now.Add(6*time.Second))
	writeFixture(t, path, "recovered current save")
	pending, pendingErr := scanner.Scan(context.Background(), now.Add(7*time.Second))
	snapshot, recoveredErr := scanner.Scan(context.Background(), now.Add(12*time.Second))

	if firstErr != nil || failedErr != nil || pendingErr != nil || recoveredErr != nil {
		t.Fatalf("scan errors: %v, %v, %v, %v", firstErr, failedErr, pendingErr, recoveredErr)
	}
	if failed.Files["HERO_01_123.pld"].Text != "hero data!!" || len(failed.Warnings) != 1 || !strings.Contains(failed.Warnings[0], "UTF-8") || pending.Files["HERO_01_123.pld"].Text != "hero data!!" {
		t.Fatal("failed or unsettled replacement displaced the last settled essential version")
	}
	if snapshot.Files["HERO_01_123.pld"].Text != "recovered current save" {
		t.Fatal("recovered contents did not replace the cache after settling")
	}
}

func TestScannerRejectsCWG2Folder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "cwg2")
	scanner := NewScanner(folder, 0, DefaultLimits())

	snapshot, err := scanner.Scan(context.Background(), time.Now())

	if err == nil || !strings.Contains(err.Error(), "select your CWG3 save folder") || snapshot.Files != nil {
		t.Fatalf("expected CWG3 folder guidance, got files=%v, error=%v", snapshot.Files, err)
	}
}

func TestScannerRequiresAccount(t *testing.T) {
	folder := fixtureFolder(t)
	if err := os.Remove(filepath.Join(folder, "ACCOUNT_player_123.pld")); err != nil {
		t.Fatal(err)
	}
	scanner := NewScanner(folder, 0, DefaultLimits())

	_, _ = scanner.Scan(context.Background(), time.Now())
	_, err := scanner.Scan(context.Background(), time.Now())

	if err == nil || errors.Is(err, ErrSettling) {
		t.Fatal("missing account was not rejected")
	}
}

func TestScannerIncludesMultipleAccounts(t *testing.T) {
	folder := fixtureFolder(t)
	writeFixture(t, filepath.Join(folder, "ACCOUNT_other_456.pld"), "account")
	scanner := NewScanner(folder, 0, DefaultLimits())
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Files) != 3 || snapshot.Files["ACCOUNT_player_123.pld"].Text != "account data" || snapshot.Files["ACCOUNT_other_456.pld"].Text != "account" {
		t.Fatal("snapshot did not include both accounts and the hero")
	}
}

func TestScannerFingerprintIsDeterministic(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 0, DefaultLimits())
	_, _ = scanner.Scan(context.Background(), time.Now())

	first, firstErr := scanner.Scan(context.Background(), time.Now())
	second, secondErr := scanner.Scan(context.Background(), time.Now())

	if firstErr != nil || secondErr != nil {
		t.Fatalf("scan errors: %v, %v", firstErr, secondErr)
	}
	if first.Fingerprint != second.Fingerprint || first.Fingerprint == "" {
		t.Fatal("unstable fingerprint")
	}
}

func TestScannerFingerprintIgnoresModificationTime(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 5*time.Second, DefaultLimits())
	now := time.Now()
	path := filepath.Join(folder, "HERO_01_123.pld")
	setFixtureTime(t, path)
	timestamp := time.UnixMilli(1800000000456)

	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now.Add(5*time.Second))
	touchErr := os.Chtimes(path, timestamp, timestamp)
	second, secondErr := scanner.Scan(context.Background(), now.Add(6*time.Second))

	if firstErr != nil || touchErr != nil || secondErr != nil {
		t.Fatalf("timestamp-only change restarted content settling: %v, %v, %v", firstErr, touchErr, secondErr)
	}
	if first.Fingerprint != second.Fingerprint {
		t.Fatal("timestamp-only change altered the fingerprint")
	}
	if first.Files["HERO_01_123.pld"].Mtime != 1700000000123 {
		t.Fatal("metadata refresh mutated the previous snapshot")
	}
	if second.Files["HERO_01_123.pld"].Mtime != timestamp.UnixMilli() {
		t.Fatal("upload payload must retain the updated modification time")
	}
}

func TestScannerReadsMultipleDirectoryBatches(t *testing.T) {
	folder := fixtureFolder(t)
	const count = directoryBatchSize - fixtureEntryCount + 1
	for i := count; i > 0; i-- {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("HERO_%04d.pld", i)), "save")
	}
	scanner := NewScanner(folder, 0, DefaultLimits())
	now := time.Now()

	_, firstErr := scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if !errors.Is(firstErr, ErrSettling) || err != nil {
		t.Fatalf("scan errors: %v, %v", firstErr, err)
	}
	if len(snapshot.Files) != count+2 {
		t.Fatalf("got %d files; want %d", len(snapshot.Files), count+2)
	}
}

func TestScannerSelectsDeterministicSupplementarySubsetAcrossDirectoryBatches(t *testing.T) {
	folder := fixtureFolder(t)
	const count = directoryBatchSize - fixtureEntryCount + 1
	for i := count - 1; i >= 0; i-- {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("MISC_%04d.pld", i)), "save")
	}
	limits := DefaultLimits()
	limits.SaveFiles = 4
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if err != nil || len(snapshot.Files) != 4 || snapshot.Files["MISC_0000.pld"].Text != "save" || snapshot.Files["MISC_0001.pld"].Text != "save" {
		t.Fatalf("expected the first two supplementary names across batches: snapshot=%+v error=%v", snapshot, err)
	}
}

func TestScannerAcceptsExactDirectoryEntryLimit(t *testing.T) {
	folder := fixtureFolder(t)
	limits := smallLimits()
	for i := 0; i < limits.DirectoryEntries-fixtureEntryCount; i++ {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("notes_%04d.txt", i)), "")
	}
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if err != nil || len(snapshot.Files) != 2 {
		t.Fatalf("exact directory limit: snapshot=%+v error=%v", snapshot, err)
	}
}

func TestScannerRejectsTooManyDirectoryEntriesWithoutPartialSnapshot(t *testing.T) {
	folder := fixtureFolder(t)
	limits := smallLimits()
	for i := 0; i < limits.DirectoryEntries-fixtureEntryCount+1; i++ {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("notes_%04d.txt", i)), "")
	}
	scanner := NewScanner(folder, 0, limits)

	snapshot, err := scanner.Scan(context.Background(), time.Now())

	if err == nil || !strings.Contains(err.Error(), "directory entries safety limit") {
		t.Fatalf("scan error = %v", err)
	}
	if snapshot.Files != nil || snapshot.Fingerprint != "" {
		t.Fatal("directory limit returned a partial snapshot")
	}
}

func TestScannerAcceptsExactEligibleFileLimit(t *testing.T) {
	folder := fixtureFolder(t)
	limits := smallLimits()
	for i := 0; i < limits.SaveFiles-2; i++ {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("HERO_%04d.pld", i)), "")
	}
	scanner := NewScanner(folder, 0, limits)
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if err != nil || len(snapshot.Files) != limits.SaveFiles {
		t.Fatalf("exact eligible limit: count=%d error=%v", len(snapshot.Files), err)
	}
}

func TestScannerRejectsTooManyEligibleFilesWithoutPartialSnapshot(t *testing.T) {
	folder := fixtureFolder(t)
	limits := smallLimits()
	for i := 0; i < limits.SaveFiles-1; i++ {
		writeFixture(t, filepath.Join(folder, fmt.Sprintf("HERO_%04d.pld", i)), "")
	}
	scanner := NewScanner(folder, 0, limits)

	snapshot, err := scanner.Scan(context.Background(), time.Now())

	if err == nil || !strings.Contains(err.Error(), "eligible files safety limit") {
		t.Fatalf("scan error = %v", err)
	}
	if snapshot.Files != nil || snapshot.Fingerprint != "" {
		t.Fatal("eligible file limit returned a partial snapshot")
	}
}

func TestScannerCancellationDoesNotReadMissingFolder(t *testing.T) {
	scanner := NewScanner(filepath.Join(t.TempDir(), "missing"), 0, DefaultLimits())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	snapshot, err := scanner.Scan(ctx, time.Now())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("scan error = %v; want cancellation", err)
	}
	if snapshot.Files != nil || snapshot.Fingerprint != "" {
		t.Fatal("cancelled scan returned a snapshot")
	}
}

func TestScannerPreservesDeadlineExceeded(t *testing.T) {
	scanner := NewScanner(fixtureFolder(t), 0, DefaultLimits())
	ctx, cancel := context.WithDeadline(context.Background(), time.Time{})
	defer cancel()

	_, err := scanner.Scan(ctx, time.Now())

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("scan error = %v; want deadline exceeded", err)
	}
}

func TestScannerRecoversAfterCancellation(t *testing.T) {
	scanner := NewScanner(fixtureFolder(t), 0, DefaultLimits())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	now := time.Now()

	_, cancelledErr := scanner.Scan(ctx, now)
	_, settlingErr := scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if !errors.Is(cancelledErr, context.Canceled) || !errors.Is(settlingErr, ErrSettling) || err != nil {
		t.Fatalf("scan errors: %v, %v, %v", cancelledErr, settlingErr, err)
	}
	if len(snapshot.Files) != 2 || snapshot.Fingerprint == "" {
		t.Fatal("scan did not recover after cancellation")
	}
}

func TestScannerPreservesBOMAndFingerprintsOriginalText(t *testing.T) {
	folder := fixtureFolder(t)
	scanner := NewScanner(folder, 0, DefaultLimits())
	now := time.Now()
	_, _ = scanner.Scan(context.Background(), now)
	first, firstErr := scanner.Scan(context.Background(), now)
	text := "\ufeffhero data!!"

	writeFixture(t, filepath.Join(folder, "HERO_01_123.pld"), text)
	_, _ = scanner.Scan(context.Background(), now)
	second, secondErr := scanner.Scan(context.Background(), now)

	if firstErr != nil || secondErr != nil {
		t.Fatalf("scan errors: %v, %v", firstErr, secondErr)
	}
	if second.Files["HERO_01_123.pld"].Text != text || first.Fingerprint == second.Fingerprint {
		t.Fatal("scanner normalized save contents or fingerprinted normalized text")
	}
}

func TestScannerFiltersEligibleFiles(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"HERO_01_123.pld", true}, {"account_other_456.PLD", true},
		{"ENTITLEMENTS_player_123_1.pld", true}, {"SETTINGS_123.pld", true}, {"LEGACY_player_123.pld", true},
		{"ACCOUNT_VERIFY_123.pld", true}, {"HERO_01_123.txt", false}, {"private_something.pld", false},
	}
	folder := fixtureFolder(t)
	for _, tc := range cases {
		writeFixture(t, filepath.Join(folder, tc.name), "candidate")
	}
	scanner := NewScanner(folder, 0, DefaultLimits())
	now := time.Now()

	_, _ = scanner.Scan(context.Background(), now)
	snapshot, err := scanner.Scan(context.Background(), now)

	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if _, included := snapshot.Files[tc.name]; included != tc.want {
			t.Errorf("%s: included=%v, want=%v", tc.name, included, tc.want)
		}
	}
}

const fixtureEntryCount = 2

func fixtureFolder(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	writeFixture(t, filepath.Join(folder, "HERO_01_123.pld"), "hero data!!")
	writeFixture(t, filepath.Join(folder, "ACCOUNT_player_123.pld"), "account data")
	return folder
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func setFixtureTime(t *testing.T, path string) {
	t.Helper()
	timestamp := time.UnixMilli(1700000000123)
	if err := os.Chtimes(path, timestamp, timestamp); err != nil {
		t.Fatal(err)
	}
}
