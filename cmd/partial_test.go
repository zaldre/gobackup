package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCopyFileAtomicSuccess(t *testing.T) {
	sourceDir := t.TempDir()
	destDir := t.TempDir()
	sourcePath := filepath.Join(sourceDir, "archive.tar.zst")
	destPath := filepath.Join(destDir, "kube_2026.12.12_05.00.03.tar.zst")
	content := []byte("archive contents")
	if err := os.WriteFile(sourcePath, content, 0o644); err != nil {
		t.Fatalf("failed to write source: %v", err)
	}

	if err := copyFileAtomic(sourcePath, destPath); err != nil {
		t.Fatalf("copyFileAtomic returned error: %v", err)
	}

	got, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatalf("destination not readable: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("destination content = %q, want %q", got, content)
	}
	if _, err := os.Stat(destPath + partialSuffix); !os.IsNotExist(err) {
		t.Errorf("partial file still present after successful copy (stat err: %v)", err)
	}
}

func TestCopyFileAtomicFailureLeavesNothing(t *testing.T) {
	destDir := t.TempDir()
	destPath := filepath.Join(destDir, "kube_2026.12.12_05.00.03.tar.zst")

	if err := copyFileAtomic(filepath.Join(t.TempDir(), "missing.tar.zst"), destPath); err == nil {
		t.Fatal("copyFileAtomic succeeded with a missing source")
	}

	entries, err := os.ReadDir(destDir)
	if err != nil {
		t.Fatalf("failed to read destination dir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("destination should be empty after a failed copy, found %d entries", len(entries))
	}
}

// A complete archive must only ever appear under its final name: the
// retention glob counts anything matching <name>_*.<ext>.
func TestPartialNameIsOutsideRetentionGlob(t *testing.T) {
	retentionPattern := "kube_*.tar.zst"
	partialName := "kube_2026.12.12_05.00.03.tar.zst" + partialSuffix
	matched, err := filepath.Match(retentionPattern, partialName)
	if err != nil {
		t.Fatalf("bad pattern: %v", err)
	}
	if matched {
		t.Errorf("retention pattern %q matches partial file %q", retentionPattern, partialName)
	}
}

func TestRemoveStalePartials(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	fresh := time.Now().Add(-time.Minute)

	tests := []struct {
		name        string
		file        string
		modTime     time.Time
		wantRemoved bool
	}{
		{"stale partial for this entry", "kube_2026.12.11_05.00.04.tar.zst.partial", old, true},
		{"fresh partial is a live copy", "kube_2026.12.12_05.00.03.tar.zst.partial", fresh, false},
		{"complete archive is never touched", "kube_2026.12.09_05.00.05.tar.zst", old, false},
		{"other entry sharing a prefix", "kube_extra_2026.12.11_05.00.04.tar.zst.partial", old, false},
		{"other compression type", "kube_2026.12.11_05.00.04.tar.gz.partial", old, false},
	}

	destDir := t.TempDir()
	for _, test := range tests {
		path := filepath.Join(destDir, test.file)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatalf("failed to create %s: %v", test.file, err)
		}
		if err := os.Chtimes(path, test.modTime, test.modTime); err != nil {
			t.Fatalf("failed to set mtime on %s: %v", test.file, err)
		}
	}

	removeStalePartials(destDir, "kube", "tar.zst", stalePartialAge)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := os.Stat(filepath.Join(destDir, test.file))
			removed := os.IsNotExist(err)
			if removed != test.wantRemoved {
				t.Errorf("%s: removed = %v, want %v", test.file, removed, test.wantRemoved)
			}
		})
	}
}

func TestRemoveStalePartialsMissingDirIsHarmless(t *testing.T) {
	removeStalePartials(filepath.Join(t.TempDir(), "does-not-exist"), "kube", "tar.zst", stalePartialAge)
}
