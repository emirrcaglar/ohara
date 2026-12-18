package lanlibrary

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"ohara/src/internal/db"
)

func writeTestCBZ(t *testing.T, path string, pages map[string][]byte) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, data := range pages {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestScanReportsProgressPhasesAndSkipped(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "manga")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	writeTestCBZ(t, filepath.Join(folder, "Chapter 01.cbz"), map[string][]byte{
		"001.jpg": []byte("fake-jpeg-1"),
	})
	writeTestCBZ(t, filepath.Join(folder, "Chapter 02.cbz"), map[string][]byte{
		"001.jpg": []byte("fake-jpeg-2"),
	})
	// Invalid/empty CBZ should be counted as skipped.
	writeTestCBZ(t, filepath.Join(folder, "Empty.cbz"), map[string][]byte{})

	database, err := db.InitLAN(filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	library, err := New(database, nil, []string{folder})
	if err != nil {
		t.Fatal(err)
	}
	defer library.Close()

	var events []ScanProgress
	library.SetOnScanProgress(func(p ScanProgress) {
		events = append(events, p)
	})

	if err := library.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(events) == 0 {
		t.Fatal("expected scan progress events")
	}
	if events[0].Phase != "discovering" {
		t.Fatalf("expected first phase discovering, got %q", events[0].Phase)
	}
	last := events[len(events)-1]
	if last.Phase != "saving" || last.Total != 3 || last.Scanned != 3 || last.Skipped != 1 {
		t.Fatalf("unexpected final progress: %+v", last)
	}

	sawIndexing := false
	for _, ev := range events {
		if ev.Phase == "indexing" && ev.Total == 3 && ev.Current != "" {
			sawIndexing = true
			break
		}
	}
	if !sawIndexing {
		t.Fatalf("expected indexing progress event with total=3 and current filename; events=%+v", events)
	}
	if got := len(library.Catalog()); got != 2 {
		t.Fatalf("expected 2 valid chapters in catalog, got %d", got)
	}
}
