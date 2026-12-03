package saves

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScanRejectsCWG2Folder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "cwg2")
	scanner := NewScanner(folder, 0, DefaultLimits())

	snapshot, err := scanner.Scan(context.Background(), time.Now())

	if err == nil || !strings.Contains(err.Error(), "select your CWG3 save folder") || snapshot.Files != nil {
		t.Fatalf("expected CWG3 folder guidance, got files=%v, error=%v", snapshot.Files, err)
	}
}
