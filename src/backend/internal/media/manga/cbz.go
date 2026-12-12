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
	"slices"
	"sort"
	"strings"
)

// Archive owns an open CBZ file. Its caller must close it after all page readers.
type Archive struct {
	FilePath  string  `json:"file_path"`
	Title     string  `json:"title"`
	PageCount int     `json:"page_count"`
	Pages     []*Page `json:"pages"`

	closer      *os.File
	storedOrder []*Page
}

type Page struct {
	Index    int    `json:"index"`
	FileName string `json:"file_name"`
	Size     uint64 `json:"size"`

	source      *zip.File
	storedIndex int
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
		archive.storedOrder = append(archive.storedOrder, &Page{
			FileName:    f.Name,
			Size:        f.UncompressedSize64,
			source:      f,
			storedIndex: i,
		})
	}
	archive.Pages = slices.Clone(archive.storedOrder)
	slices.SortStableFunc(archive.Pages, func(a, b *Page) int {
		return comparePageNames(a.FileName, b.FileName)
	})
	for i, page := range archive.Pages {
		page.Index = i
	}

	archive.PageCount = len(archive.Pages)
	return archive, nil
}

// StoredPage and DisplayPage translate between the original ZIP name order
// used by saved positions and sync, and the natural order shown by the reader.
func (a *Archive) StoredPage(displayIndex int) int {
	if displayIndex < 0 || displayIndex >= a.PageCount {
		return displayIndex
	}
	return a.Pages[displayIndex].storedIndex
}

func (a *Archive) DisplayPage(storedIndex int) int {
	if storedIndex < 0 || storedIndex >= a.PageCount {
		return storedIndex
	}
	return a.storedOrder[storedIndex].Index
}

// Fingerprint uses the original page order so existing sync identities and
// resume links survive changes to the display order.
func (a *Archive) Fingerprint(ctx context.Context) (string, error) {
	digest := sha256.New()
	buffer := make([]byte, 64*1024)
	var size [8]byte
	for _, page := range a.storedOrder {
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

func comparePageNames(a, b string) int {
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if isDigit(a[i]) && isDigit(b[j]) {
			left, right := i, j
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			x := strings.TrimLeft(a[left:i], "0")
			y := strings.TrimLeft(b[right:j], "0")
			if len(x) != len(y) {
				return len(x) - len(y)
			}
			if result := strings.Compare(x, y); result != 0 {
				return result
			}
		} else {
			if a[i] != b[j] {
				return int(a[i]) - int(b[j])
			}
			i++
			j++
		}
		if (i == len(a)) != (j == len(b)) {
			return (len(a) - i) - (len(b) - j)
		}
	}
	return strings.Compare(a, b)
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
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
