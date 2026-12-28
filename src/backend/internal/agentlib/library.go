package agentlib

import (
	"context"
	"encoding/json"
	"io/fs"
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

type cachedEntry struct {
	Size        int64  `json:"size"`
	ModTimeNS   int64  `json:"modTimeNs"`
	Fingerprint string `json:"fingerprint"`
	PageCount   int    `json:"pageCount"`
	Title       string `json:"title"`
}

type localFile struct {
	root        *os.Root
	relName     string
	absPath     string
	size        int64
	modTimeNS   int64
	fingerprint string
	pageCount   int
	title       string
}

// Library indexes multiple local CBZ folders using a lightweight JSON metadata cache
// (no SQLite required) and satisfies devicesync.ChapterLibrary.
type Library struct {
	cachePath      string
	log            *logger.Logger
	mu             sync.RWMutex
	folders        []string
	roots          []*os.Root
	byFingerprint  map[string]localFile
	diskCache      map[string]cachedEntry
	onChange       func()
	onScanProgress func(ScanProgress)
}

func New(cachePath string, log *logger.Logger) *Library {
	lib := &Library{
		cachePath:     cachePath,
		log:           log,
		byFingerprint: make(map[string]localFile),
		diskCache:     make(map[string]cachedEntry),
	}
	lib.loadCache()
	return lib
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

func (l *Library) Close() {
	l.mu.Lock()
	for _, r := range l.roots {
		_ = r.Close()
	}
	l.roots = nil
	l.mu.Unlock()
}

// SetFolders updates the active list of shared folders cleanly.
func (l *Library) SetFolders(folders []string) {
	cleaned := make([]string, 0, len(folders))
	seen := make(map[string]struct{}, len(folders))
	for _, raw := range folders {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			continue
		}
		key := strings.ToLower(abs)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, abs)
	}
	l.mu.Lock()
	l.folders = cleaned
	l.mu.Unlock()
}

func (l *Library) Folders() []string {
	l.mu.RLock()
	out := append([]string(nil), l.folders...)
	l.mu.RUnlock()
	return out
}

func (l *Library) Catalog() []db.DeviceCatalogEntry {
	l.mu.RLock()
	defer l.mu.RUnlock()
	entries := make([]db.DeviceCatalogEntry, 0, len(l.byFingerprint))
	for fp, f := range l.byFingerprint {
		entries = append(entries, db.DeviceCatalogEntry{
			Fingerprint: fp,
			Filename:    filepath.Base(f.relName),
			Title:       f.title,
			PageCount:   f.pageCount,
		})
	}
	return entries
}

func (l *Library) OpenByFingerprint(fingerprint string) (*manga.Archive, error) {
	file, _, _, err := l.OpenFileByFingerprint(fingerprint)
	if err != nil {
		return nil, err
	}
	return manga.OpenFile(file)
}

func (l *Library) OpenFileByFingerprint(fingerprint string) (*os.File, fs.FileInfo, string, error) {
	l.mu.RLock()
	entry, ok := l.byFingerprint[fingerprint]
	l.mu.RUnlock()
	if !ok || entry.root == nil {
		return nil, nil, "", fs.ErrNotExist
	}
	file, err := entry.root.Open(entry.relName)
	if err != nil {
		return nil, nil, "", err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != entry.size || info.ModTime().UnixNano() != entry.modTimeNS {
		file.Close()
		return nil, nil, "", fs.ErrNotExist
	}
	return file, info, filepath.Base(entry.relName), nil
}

func (l *Library) Scan(ctx context.Context) error {
	l.mu.RLock()
	folders := append([]string(nil), l.folders...)
	onProgress := l.onScanProgress
	prevCache := make(map[string]cachedEntry, len(l.diskCache))
	for k, v := range l.diskCache {
		prevCache[k] = v
	}
	l.mu.RUnlock()

	report := func(p ScanProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}
	report(ScanProgress{Phase: "discovering"})

	type candidate struct {
		root     *os.Root
		relName  string
		absPath  string
		filename string
		info     fs.FileInfo
	}

	var roots []*os.Root
	var candidates []candidate
	for _, folder := range folders {
		root, err := os.OpenRoot(folder)
		if err != nil {
			if l.log != nil {
				l.log.Warn("[agent] cannot open folder %q: %v", folder, err)
			}
			continue
		}
		roots = append(roots, root)
		_ = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil || !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".cbz") {
				return nil
			}
			if strings.ContainsAny(entry.Name(), "\\/\x00") || len(entry.Name()) > 1024 {
				return nil
			}
			localName, err := filepath.Localize(name)
			if err != nil {
				return nil
			}
			info, err := root.Lstat(localName)
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			candidates = append(candidates, candidate{
				root:     root,
				relName:  localName,
				absPath:  filepath.Join(folder, localName),
				filename: entry.Name(),
				info:     info,
			})
			report(ScanProgress{Phase: "discovering", Total: len(candidates), Current: entry.Name()})
			return nil
		})
	}
	if ctx.Err() != nil {
		for _, r := range roots {
			_ = r.Close()
		}
		return ctx.Err()
	}

	nextByFP := make(map[string]localFile, len(candidates))
	nextCache := make(map[string]cachedEntry, len(candidates))
	skipped := 0
	for i, c := range candidates {
		if ctx.Err() != nil {
			for _, r := range roots {
				_ = r.Close()
			}
			return ctx.Err()
		}
		report(ScanProgress{
			Phase:   "indexing",
			Total:   len(candidates),
			Scanned: i,
			Skipped: skipped,
			Current: c.filename,
		})

		modNS := c.info.ModTime().UnixNano()
		if cached, ok := prevCache[c.absPath]; ok && cached.Size == c.info.Size() && cached.ModTimeNS == modNS && cached.Fingerprint != "" {
			nextCache[c.absPath] = cached
			if _, dup := nextByFP[cached.Fingerprint]; !dup {
				nextByFP[cached.Fingerprint] = localFile{
					root:        c.root,
					relName:     c.relName,
					absPath:     c.absPath,
					size:        cached.Size,
					modTimeNS:   cached.ModTimeNS,
					fingerprint: cached.Fingerprint,
					pageCount:   cached.PageCount,
					title:       cached.Title,
				}
			}
			continue
		}

		f, err := c.root.Open(c.relName)
		if err != nil {
			skipped++
			continue
		}
		archive, err := manga.OpenFile(f)
		if err != nil {
			skipped++
			continue
		}
		if archive.PageCount == 0 {
			archive.Close()
			skipped++
			continue
		}
		fp, err := archive.Fingerprint(ctx)
		title := archive.Title
		pageCount := archive.PageCount
		archive.Close()
		if err != nil || fp == "" {
			skipped++
			continue
		}

		entry := cachedEntry{
			Size:        c.info.Size(),
			ModTimeNS:   modNS,
			Fingerprint: fp,
			PageCount:   pageCount,
			Title:       title,
		}
		nextCache[c.absPath] = entry
		if _, dup := nextByFP[fp]; !dup {
			nextByFP[fp] = localFile{
				root:        c.root,
				relName:     c.relName,
				absPath:     c.absPath,
				size:        entry.Size,
				modTimeNS:   entry.ModTimeNS,
				fingerprint: fp,
				pageCount:   pageCount,
				title:       title,
			}
		}
	}

	report(ScanProgress{Phase: "done", Total: len(candidates), Scanned: len(candidates), Skipped: skipped})

	l.mu.Lock()
	changed := catalogChanged(l.byFingerprint, nextByFP)
	oldRoots := l.roots
	l.roots = roots
	l.byFingerprint = nextByFP
	l.diskCache = nextCache
	onChange := l.onChange
	l.mu.Unlock()

	for _, r := range oldRoots {
		_ = r.Close()
	}
	l.saveCache(nextCache)
	if changed && onChange != nil {
		onChange()
	}
	return nil
}

func catalogChanged(a, b map[string]localFile) bool {
	if len(a) != len(b) {
		return true
	}
	for fp, va := range a {
		vb, ok := b[fp]
		if !ok || va.pageCount != vb.pageCount || va.title != vb.title || filepath.Base(va.relName) != filepath.Base(vb.relName) {
			return true
		}
	}
	return false
}

func (l *Library) loadCache() {
	if l.cachePath == "" {
		return
	}
	data, err := os.ReadFile(l.cachePath)
	if err != nil {
		return
	}
	var parsed map[string]cachedEntry
	if json.Unmarshal(data, &parsed) == nil && parsed != nil {
		l.diskCache = parsed
	}
}

func (l *Library) saveCache(entries map[string]cachedEntry) {
	if l.cachePath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(l.cachePath), 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.cachePath), ".cache-*.json")
	if err != nil {
		return
	}
	encErr := json.NewEncoder(tmp).Encode(entries)
	closeErr := tmp.Close()
	if encErr != nil || closeErr != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	_ = os.Rename(tmp.Name(), l.cachePath)
}
