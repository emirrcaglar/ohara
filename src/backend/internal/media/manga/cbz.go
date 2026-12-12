// Package manga reads manga archives and parses manga filename metadata.
package manga

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Archive owns an open CBZ file. Its caller must close it after all page readers.
type Archive struct {
	FilePath  string  `json:"file_path"`
	Title     string  `json:"title"`
	PageCount int     `json:"page_count"`
	Pages     []*Page `json:"pages"`

	closer *os.File
}

type Page struct {
	Index    int    `json:"index"`
	FileName string `json:"file_name"`
	Size     uint64 `json:"size"`

	source *zip.File
}

// Open opens an independent CBZ archive whose lifetime belongs to the caller.
func Open(path string) (*Archive, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return OpenFile(file)
}

// OpenFile takes ownership of an already opened file, including on failure.
func OpenFile(file *os.File) (*Archive, error) {
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("archive is not a regular file")
	}
	r, err := zip.NewReader(file, info.Size())
	if err != nil {
		file.Close()
		return nil, err
	}

	archive := &Archive{
		FilePath: file.Name(),
		Title:    strings.TrimSuffix(filepath.Base(file.Name()), filepath.Ext(file.Name())),
		closer:   file,
		Pages:    make([]*Page, 0),
	}
	var validFiles []*zip.File
	for _, f := range r.File {
		if isImageFile(f.Name) {
			validFiles = append(validFiles, f)
		}
	}
	sort.Slice(validFiles, func(i, j int) bool {
		return validFiles[i].Name < validFiles[j].Name
	})
	for i, f := range validFiles {
		archive.Pages = append(archive.Pages, &Page{
			Index:    i,
			FileName: f.Name,
			Size:     f.UncompressedSize64,
			source:   f,
		})
	}

	archive.PageCount = len(archive.Pages)
	return archive, nil
}

// Fingerprint identifies the ordered image bytes, independent of archive name,
// compression settings, and metadata. Length prefixes preserve page boundaries.
func (a *Archive) Fingerprint(ctx context.Context) (string, error) {
	digest := sha256.New()
	buffer := make([]byte, 64*1024)
	var size [8]byte
	for _, page := range a.Pages {
		binary.BigEndian.PutUint64(size[:], page.Size)
		digest.Write(size[:])
		reader, err := page.source.Open()
		if err != nil {
			return "", err
		}
		for {
			if err = ctx.Err(); err != nil {
				break
			}
			var n int
			n, err = reader.Read(buffer)
			digest.Write(buffer[:n])
			if err != nil {
				break
			}
		}
		reader.Close()
		if err != io.EOF {
			return "", err
		}
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// OpenPage returns a page reader that the caller must close before the archive.
func (a *Archive) OpenPage(pageIndex int) (io.ReadCloser, error) {
	if pageIndex < 0 || pageIndex >= len(a.Pages) {
		return nil, fmt.Errorf("page index out of bounds")
	}

	return a.Pages[pageIndex].source.Open()
}

func (a *Archive) Close() error {
	if a == nil || a.closer == nil {
		return nil
	}
	return a.closer.Close()
}

func isImageFile(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	return ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp"
}
