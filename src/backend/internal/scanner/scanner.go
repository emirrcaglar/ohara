package scanner

import (
	"fmt"
	"path/filepath"
	"strings"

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
	fileType := strings.ToLower(filepath.Ext(targetPath))

	if fileType != ".cbz" {
		return fmt.Errorf("unsupported file type: %s", fileType)
	}
	_, err := s.indexManga(targetPath, folderID, false)
	return err
}

// IndexWithFingerprint indexes a CBZ archive and always caches its content fingerprint
// so any matching locally streamed device chapters deduplicate immediately.
func (s *Scanner) IndexWithFingerprint(targetPath string, folderID *int64) (int64, error) {
	fileType := strings.ToLower(filepath.Ext(targetPath))

	if fileType != ".cbz" {
		return 0, fmt.Errorf("unsupported file type: %s", fileType)
	}
	return s.indexManga(targetPath, folderID, true)
}

func (s *Scanner) Run() (int, error) {
	matches, err := filepath.Glob(filepath.Join(s.scanDir, "*.cbz"))
	if err != nil {
		return 0, err
	}

	indexed, err := s.db.IndexedMangaPaths()
	if err != nil {
		return 0, err
	}

	added := 0
	for _, path := range matches {
		absPath, err := filepath.Abs(path)
		if err != nil {
			if s.log != nil {
				s.log.Warn("[scanner] skipping manga path=%s err=%v", path, err)
			}
			continue
		}
		if _, exists := indexed[absPath]; exists {
			continue
		}
		if _, err := s.indexManga(absPath, nil, false); err == nil {
			added++
		} else if s.log != nil {
			s.log.Error("[scanner] manga index failed path=%s err=%v", absPath, err)
		}
	}
	return added, nil
}

func (s *Scanner) indexManga(absPath string, folderID *int64, forceFingerprint bool) (int64, error) {
	archive, err := manga.Open(absPath)
	if err != nil {
		return 0, fmt.Errorf("indexer: skipping %s: %v", absPath, err)
	}
	defer archive.Close()

	seriesTitle, metadata := manga.ParseFilename(absPath)
	id, err := s.db.InsertMangaWithMetadata(absPath, archive.Title, archive.PageCount, folderID, seriesTitle, &metadata, manga.ParserVersion)
	if err != nil {
		return 0, fmt.Errorf("indexer: failed to insert %s: %v", absPath, err)
	}
	if forceFingerprint {
		if err := lansync.RecordAndReconcile(s.db, id, absPath); err != nil && s.log != nil {
			s.log.Warn("[scanner] fingerprint reconciliation failed manga=%d err=%v", id, err)
		}
	} else if err := lansync.ReconcileUpload(s.db, id, absPath, archive.PageCount); err != nil && s.log != nil {
		s.log.Warn("[scanner] LAN history reconciliation failed manga=%d err=%v", id, err)
	}
	return id, nil
}
