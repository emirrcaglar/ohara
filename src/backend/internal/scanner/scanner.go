package scanner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"ohara/src/internal/db"
	"ohara/src/internal/lansync"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
)

type Scanner struct {
	db      *db.DB
	scanDir string
	log     *logger.Logger
}

type ScannerOption func(*Scanner)

func WithScanDir(scanDir string) ScannerOption {
	return func(s *Scanner) {
		s.scanDir = scanDir
	}
}

func NewScanner(database *db.DB, log *logger.Logger, opts ...ScannerOption) *Scanner {
	scanner := &Scanner{
		db:      database,
		scanDir: ".",
		log:     log,
	}

	for _, opt := range opts {
		opt(scanner)
	}

	return scanner
}

func (s *Scanner) Index(targetPath string) error {
	return s.IndexWithFolder(targetPath, nil)
}

func (s *Scanner) IndexWithFolder(targetPath string, folderID *int64) error {
	if !manga.IsSupportedFile(targetPath) {
		return fmt.Errorf("unsupported file type: %s", filepath.Ext(targetPath))
	}
	_, err := s.indexManga(targetPath, folderID, false)
	return err
}

// IndexWithFingerprint indexes a supported media file and always caches its content fingerprint
// so any matching locally streamed device items deduplicate immediately.
func (s *Scanner) IndexWithFingerprint(targetPath string, folderID *int64) (int64, error) {
	if !manga.IsSupportedFile(targetPath) {
		return 0, fmt.Errorf("unsupported file type: %s", filepath.Ext(targetPath))
	}
	return s.indexManga(targetPath, folderID, true)
}

func (s *Scanner) Run() (int, error) {
	entries, err := os.ReadDir(s.scanDir)
	if err != nil {
		return 0, err
	}

	indexed, err := s.db.IndexedMangaPaths()
	if err != nil {
		return 0, err
	}

	added := 0
	for _, entry := range entries {
		if entry.IsDir() || !manga.IsSupportedFile(entry.Name()) {
			continue
		}
		path := filepath.Join(s.scanDir, entry.Name())
		absPath, err := filepath.Abs(path)
		if err != nil {
			if s.log != nil {
				s.log.Warn("[scanner] skipping media path=%s err=%v", path, err)
			}
			continue
		}
		if _, exists := indexed[absPath]; exists {
			continue
		}
		if _, err := s.indexManga(absPath, nil, false); err == nil {
			added++
		} else if s.log != nil {
			s.log.Error("[scanner] media index failed path=%s err=%v", absPath, err)
		}
	}
	return added, nil
}

func (s *Scanner) IndexInspected(targetPath string, folderID *int64, info *manga.InspectResult, forceFingerprint bool) (int64, error) {
	if !manga.IsSupportedFile(targetPath) {
		return 0, fmt.Errorf("unsupported file type: %s", filepath.Ext(targetPath))
	}
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		absPath = targetPath
	}
	seriesTitle, metadata := manga.ParseSeriesMetadata(absPath)
	id, err := s.db.InsertMangaWithMetadata(absPath, info.Title, info.PageCount, folderID, seriesTitle, &metadata, manga.ParserVersion)
	if err != nil {
		return 0, fmt.Errorf("indexer: failed to insert %s: %v", absPath, err)
	}
	if forceFingerprint {
		if err := lansync.RecordAndReconcile(s.db, id, absPath); err != nil && s.log != nil {
			s.log.Warn("[scanner] fingerprint reconciliation failed manga=%d err=%v", id, err)
		}
	} else if err := lansync.ReconcileUpload(s.db, id, absPath, info.PageCount); err != nil && s.log != nil {
		s.log.Warn("[scanner] LAN history reconciliation failed manga=%d err=%v", id, err)
	}
	return id, nil
}

func (s *Scanner) indexManga(absPath string, folderID *int64, forceFingerprint bool) (int64, error) {
	info, err := manga.Inspect(context.Background(), absPath)
	if err != nil {
		return 0, fmt.Errorf("indexer: skipping %s: %v", absPath, err)
	}
	return s.IndexInspected(absPath, folderID, info, forceFingerprint)
}
