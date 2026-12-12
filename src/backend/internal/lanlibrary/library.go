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

type Library struct {
	database *db.DB
	log      *logger.Logger
	roots    []*os.Root
	mu       sync.RWMutex
	files    map[int64]localFile
	cache    map[fileLocation]localFile // Only the scan worker accesses the cache.
}

type fileLocation struct {
	root *os.Root
	name string
}

type localFile struct {
	fileLocation
	info fs.FileInfo
	id   int64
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

func (l *Library) Open(id int64) (*manga.Archive, error) {
	l.mu.RLock()
	archive, ok := l.files[id]
	l.mu.RUnlock()
	if !ok {
		return nil, fs.ErrNotExist
	}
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
	paths, err := l.database.IndexedMangaPaths()
	if err != nil {
		return err
	}
	known := make(map[string]string, len(paths))
	for path := range paths {
		hash := filepath.Base(filepath.Dir(path))
		known[hash] = path
	}
	files := make(map[int64]localFile)
	cache := make(map[fileLocation]localFile)
	for _, root := range l.roots {
		err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				l.warn(name, walkErr)
				return nil
			}
			if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".cbz") {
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
			file, ok := l.cache[location]
			if !ok || !unchanged(file.info, info) {
				id, err := l.index(ctx, location, info, entry.Name(), known)
				if err != nil {
					l.warn(name, err)
					return nil
				}
				if id == 0 {
					return nil
				}
				file = localFile{location, info, id}
			}
			cache[location] = file
			if _, exists := files[file.id]; !exists {
				files[file.id] = file
			}
			return nil
		})
		if err != nil {
			return err
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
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
			return err
		}
	}
	l.files, l.cache = files, cache
	return nil
}

func (l *Library) index(ctx context.Context, location fileLocation, info fs.FileInfo, filename string, known map[string]string) (int64, error) {
	file, err := location.root.Open(location.name)
	if err != nil {
		return 0, err
	}
	fresh, err := file.Stat()
	if err != nil || !unchanged(info, fresh) {
		file.Close()
		return 0, fs.ErrNotExist
	}
	archive, err := manga.OpenFile(file)
	if err != nil {
		return 0, err
	}
	defer archive.Close()
	if archive.PageCount == 0 {
		return 0, nil
	}
	hash, err := archive.Fingerprint(ctx)
	if err != nil {
		return 0, err
	}
	fresh, err = file.Stat()
	if err != nil || !unchanged(info, fresh) {
		return 0, fs.ErrNotExist
	}
	key, ok := known[hash]
	if !ok {
		key = filepath.Join("lan-library", hash, filename)
		known[hash] = key
	}
	series, metadata := manga.ParseFilename(filename)
	return l.database.InsertLANManga(key, archive.Title, archive.PageCount, series, metadata)
}

func (l *Library) warn(name string, err error) {
	if l.log != nil {
		l.log.Warn("[lan] skipping %q: %v", name, err)
	}
}
