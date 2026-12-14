package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// partialSuffix marks an archive that is still being copied into its
// destination. The retention glob (<name>_*.<ext>) does not match it, so an
// interrupted copy can never take a retention slot from a complete backup.
const partialSuffix = ".partial"

// stalePartialAge is how old a .partial file's mtime must be before
// removeStalePartials deletes it. A copy in progress rewrites its mtime with
// every write, so anything this old belongs to a run that was killed — while a
// second run of the same entry that is still copying is left alone.
const stalePartialAge = time.Hour

// timestampGlob matches the timestamp tar() puts in archive names
// (2006.01.02_15.04.05), so the stale sweep cannot match another entry whose
// name merely shares a prefix with this one.
const timestampGlob = "[0-9][0-9][0-9][0-9].[0-9][0-9].[0-9][0-9]_[0-9][0-9].[0-9][0-9].[0-9][0-9]"

// copyFileAtomic copies src to dst so that dst only ever appears complete:
// the bytes go to dst+".partial", are flushed to stable storage, and the file
// is then renamed into place. If the process is killed mid-copy, what is left
// behind is the .partial file, which removeStalePartials cleans up on a later run.
func copyFileAtomic(src, dst string) error {
	partialPath := dst + partialSuffix
	if err := copyFile(src, partialPath); err != nil {
		removeIfExists(partialPath)
		return err
	}
	if err := os.Rename(partialPath, dst); err != nil {
		removeIfExists(partialPath)
		return fmt.Errorf("failed to rename %s into place: %w", partialPath, err)
	}
	return nil
}

// removeStalePartials deletes .partial archives for this backup entry in dir
// whose mtime is older than maxAge. Failures to remove are reported, not
// returned: a leftover partial wastes space but cannot corrupt retention, so
// it is no reason to skip tonight's backup.
func removeStalePartials(dir, name, fileExtension string, maxAge time.Duration) {
	pattern := filepath.Join(dir, fmt.Sprintf("%s_%s.%s%s", name, timestampGlob, fileExtension, partialSuffix))
	partials, err := filepath.Glob(pattern)
	if err != nil {
		fmt.Printf("Warning: failed to look for stale partial backups: %v\n", err)
		return
	}
	for _, partialPath := range partials {
		info, err := os.Stat(partialPath)
		if err != nil {
			fmt.Printf("Warning: failed to stat %s: %v\n", partialPath, err)
			continue
		}
		if time.Since(info.ModTime()) < maxAge {
			fmt.Printf("Leaving %s: modified %s ago, another run may still be copying it\n",
				partialPath, time.Since(info.ModTime()).Round(time.Second))
			continue
		}
		if err := os.Remove(partialPath); err != nil {
			fmt.Printf("Warning: failed to remove stale partial backup %s: %v\n", partialPath, err)
			continue
		}
		fmt.Printf("Removed stale partial backup from an interrupted run: %s\n", partialPath)
	}
}

// removeIfExists removes path, ignoring only "does not exist". It is used on
// error paths, where the original error is the one worth returning.
func removeIfExists(path string) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		fmt.Printf("Warning: failed to remove %s: %v\n", path, err)
	}
}
