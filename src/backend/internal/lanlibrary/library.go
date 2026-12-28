package lanlibrary

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"ohara/src/internal/db"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
)

type ScanProgress struct {
	Phase   string `json:"phase"`
	Total   int    `json:"total"`
	Scanned int    `json:"scanned"`
	Skipped int    `json:"skipped,omitempty"`
	Current string `json:"current,omitempty"`
}

type Library struct {
	database       *db.DB
	log            *logger.Logger
	roots          []*os.Root
	mu             sync.RWMutex
	files          map[int64]localFile
	byFingerprint  map[string]localFile
	cache          map[fileLocation]localFile // Only the scan worker accesses the cache.
	onChange       func()
	onScanProgress func(ScanProgress)
}

type fileLocation struct {
	root *os.Root
	name string
}

type localFile struct {
	fileLocation
	info        fs.FileInfo
	id          int64
	fingerprint string
	pageCount   int
	title       string
}

func New(database *db.DB, log *logger.Logger, folders []string) (*Library, error) {
	library := &Library{database: database, log: log}
	for _, folder := range folders {
		root, err := os.OpenRoot(folder)
		if err != nil {
			library.Close()
			return nil, fmt.Errorf("open shared folder: %w", err)
		}
		library.roots = append(library.roots, root)
	}
	return library, nil
}

func (l *Library) Close() {
	for _, root := range l.roots {
		root.Close()
	}
}

func unchanged(before, after fs.FileInfo) bool {
	return after.Mode().IsRegular() && os.SameFile(before, after) &&
		before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

func (l *Library) SetOnChange(fn func()) {
	l.mu.Lock()
	l.onChange = fn
	l.mu.Unlock()
}

func (l *Library) SetOnScanProgress(fn func(ScanProgress)) {
	l.mu.Lock()
	l.onScanProgress = fn
	l.mu.Unlock()
}

func (l *Library) Open(id int64) (*manga.Archive, error) {
	l.mu.RLock()
	archive, ok := l.files[id]
	l.mu.RUnlock()
	if !ok {
		return nil, fs.ErrNotExist
	}
	return openLocalArchive(archive)
}

func (l *Library) OpenByFingerprint(fingerprint string) (*manga.Archive, error) {
	l.mu.RLock()
	archive, ok := l.byFingerprint[fingerprint]
	l.mu.RUnlock()
	if !ok {
		return nil, fs.ErrNotExist
	}
	return openLocalArchive(archive)
}

// OpenFile opens the underlying media file for HTTP Range streaming or cover extraction.
func (l *Library) OpenFile(id int64) (*os.File, fs.FileInfo, string, error) {
	l.mu.RLock()
	entry, ok := l.files[id]
	l.mu.RUnlock()
	if !ok {
		return nil, nil, "", fs.ErrNotExist
	}
	file, err := entry.root.Open(entry.name)
	if err != nil {
		return nil, nil, "", err
	}
	info, err := file.Stat()
	if err != nil || !unchanged(entry.info, info) {
		file.Close()
		return nil, nil, "", fs.ErrNotExist
	}
	return file, info, filepath.Base(entry.name), nil
}

// OpenFileByFingerprint opens the underlying media file for streaming to the server or bridge.
func (l *Library) OpenFileByFingerprint(fingerprint string) (*os.File, fs.FileInfo, string, error) {
	l.mu.RLock()
	archive, ok := l.byFingerprint[fingerprint]
	l.mu.RUnlock()
	if !ok {
		return nil, nil, "", fs.ErrNotExist
	}
	file, err := archive.root.Open(archive.name)
	if err != nil {
		return nil, nil, "", err
	}
	info, err := file.Stat()
	if err != nil || !unchanged(archive.info, info) {
		file.Close()
		return nil, nil, "", fs.ErrNotExist
	}
	return file, info, filepath.Base(archive.name), nil
}

func (l *Library) Catalog() []db.DeviceCatalogEntry {
	l.mu.RLock()
	defer l.mu.RUnlock()
	entries := make([]db.DeviceCatalogEntry, 0, len(l.byFingerprint))
	for fp, f := range l.byFingerprint {
		entries = append(entries, db.DeviceCatalogEntry{
			Fingerprint: fp,
			Filename:    filepath.Base(f.name),
			Title:       f.title,
			PageCount:   f.pageCount,
		})
	}
	return entries
}

func openLocalArchive(archive localFile) (*manga.Archive, error) {
	file, err := archive.root.Open(archive.name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !unchanged(archive.info, info) {
		file.Close()
		return nil, fs.ErrNotExist
	}
	return manga.OpenFile(file)
}

func (l *Library) Scan(ctx context.Context) error {
	l.mu.RLock()
	onProgress := l.onScanProgress
	l.mu.RUnlock()
	report := func(p ScanProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}
	report(ScanProgress{Phase: "discovering"})

	paths, err := l.database.IndexedMangaPaths()
	if err != nil {
		return err
	}
	known := make(map[string]string, len(paths))
	for path := range paths {
		hash := filepath.Base(filepath.Dir(path))
		known[hash] = path
	}

	type scanCandidate struct {
		location fileLocation
		info     fs.FileInfo
		walkName string
		filename string
	}
	var candidates []scanCandidate
	for _, root := range l.roots {
		err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				l.warn(name, walkErr)
				return nil
			}
			if !entry.Type().IsRegular() || !manga.IsSupportedFile(name) {
				return nil
			}
			if strings.ContainsAny(entry.Name(), "\\/\x00") || len(entry.Name()) > 1024 {
				return nil
			}
			localName, err := filepath.Localize(name)
			if err != nil {
				l.warn(name, err)
				return nil
			}
			location := fileLocation{root, localName}
			info, err := root.Lstat(localName)
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			candidates = append(candidates, scanCandidate{
				location: location,
				info:     info,
				walkName: name,
				filename: entry.Name(),
			})
			report(ScanProgress{
				Phase:   "discovering",
				Total:   len(candidates),
				Current: entry.Name(),
			})
			return nil
		})
		if err != nil {
			return err
		}
	}

	files := make(map[int64]localFile, len(candidates))
	cache := make(map[fileLocation]localFile, len(candidates))
	total := len(candidates)
	skipped := 0
	for i, c := range candidates {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		report(ScanProgress{
			Phase:   "indexing",
			Total:   total,
			Scanned: i,
			Skipped: skipped,
			Current: c.filename,
		})
		file, ok := l.cache[c.location]
		if !ok || !unchanged(file.info, c.info) {
			indexed, err := l.index(ctx, c.location, c.info, c.filename, known)
			if err != nil {
				l.warn(c.walkName, err)
				skipped++
				continue
			}
			if indexed.id == 0 {
				skipped++
				continue
			}
			file = indexed
		}
		cache[c.location] = file
		if _, exists := files[file.id]; !exists {
			files[file.id] = file
		}
	}
	report(ScanProgress{
		Phase:   "saving",
		Total:   total,
		Scanned: total,
		Skipped: skipped,
	})

	byFingerprint := make(map[string]localFile, len(files))
	for _, f := range files {
		if f.fingerprint != "" {
			byFingerprint[f.fingerprint] = f
		}
	}

	var onChange func()
	changed := false
	l.mu.Lock()
	if l.files == nil || !maps.Equal(files, l.files) {
		available := make(map[int64]struct{}, len(files))
		filenames := make(map[int64]string, len(files))
		for id, file := range files {
			available[id] = struct{}{}
			if previous, ok := l.files[id]; !ok || previous.name != file.name {
				filenames[id] = filepath.Base(file.name)
			}
		}
		if err := l.database.UpdateLANCatalog(available, filenames); err != nil {
			l.mu.Unlock()
			return err
		}
		changed = true
		onChange = l.onChange
	}
	l.files, l.byFingerprint, l.cache = files, byFingerprint, cache
	l.mu.Unlock()
	if changed && onChange != nil {
		onChange()
	}
	return nil
}

func (l *Library) index(ctx context.Context, location fileLocation, info fs.FileInfo, filename string, known map[string]string) (localFile, error) {
	file, err := location.root.Open(location.name)
	if err != nil {
		return localFile{}, err
	}
	fresh, err := file.Stat()
	if err != nil || !unchanged(info, fresh) {
		file.Close()
		return localFile{}, fs.ErrNotExist
	}
	inspected, err := manga.InspectFile(ctx, file, filename)
	if err != nil {
		return localFile{}, err
	}
	if inspected.PageCount == 0 {
		return localFile{}, nil
	}
	hash := inspected.Fingerprint
	fresh, err = location.root.Lstat(location.name)
	if err != nil || !unchanged(info, fresh) {
		return localFile{}, fs.ErrNotExist
	}
	key, ok := known[hash]
	if !ok {
		key = filepath.Join("lan-library", hash, filename)
		known[hash] = key
	}
	series, metadata := manga.ParseSeriesMetadata(filename)
	id, err := l.database.InsertLANManga(key, inspected.Title, inspected.PageCount, series, metadata)
	if err != nil {
		return localFile{}, err
	}
	return localFile{
		fileLocation: location,
		info:         info,
		id:           id,
		fingerprint:  hash,
		pageCount:    inspected.PageCount,
		title:        inspected.Title,
	}, nil
}

func (l *Library) warn(name string, err error) {
	if l.log != nil {
		l.log.Warn("[lan] skipping %q: %v", name, err)
	}
}
