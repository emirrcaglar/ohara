package manga

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	FormatCBZ  = "cbz"
	FormatEPUB = "epub"
	FormatPDF  = "pdf"
)

// InspectResult describes a validated CBZ, EPUB, or PDF file.
type InspectResult struct {
	Format      string
	Title       string
	Author      string
	Layout      string // "fixed", "pre-paginated", or "reflowable"
	PageCount   int
	Fingerprint string
}

// FormatForPath returns the normalized media format ("cbz", "epub", "pdf") for path,
// or "" if the file extension is unsupported.
func FormatForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cbz":
		return FormatCBZ
	case ".epub":
		return FormatEPUB
	case ".pdf":
		return FormatPDF
	default:
		return ""
	}
}

// IsSupportedFile reports whether path has a supported media extension.
func IsSupportedFile(path string) bool {
	return FormatForPath(path) != ""
}

// ContentTypeForFormat returns the HTTP MIME type for a media format.
func ContentTypeForFormat(format string) string {
	switch format {
	case FormatEPUB:
		return "application/epub+zip"
	case FormatPDF:
		return "application/pdf"
	case FormatCBZ:
		return "application/vnd.comicbook+zip"
	default:
		return "application/octet-stream"
	}
}

// Inspect validates and fingerprints a supported media file on disk.
func Inspect(ctx context.Context, path string) (*InspectResult, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return InspectFile(ctx, file, filepath.Base(path))
}

// InspectFile validates and fingerprints an already-opened file.
// It always takes ownership of file and closes it before returning.
func InspectFile(ctx context.Context, file *os.File, filename string) (*InspectResult, error) {
	if filename == "" {
		filename = filepath.Base(file.Name())
	}
	format := FormatForPath(filename)
	switch format {
	case FormatCBZ:
		archive, err := OpenFile(file)
		if err != nil {
			return nil, err
		}
		defer archive.Close()
		if archive.PageCount == 0 {
			return nil, fmt.Errorf("archive contains no supported images")
		}
		fp, err := archive.Fingerprint(ctx)
		if err != nil {
			return nil, err
		}
		title := strings.TrimSuffix(filename, filepath.Ext(filename))
		return &InspectResult{
			Format:      FormatCBZ,
			Title:       title,
			Layout:      "fixed",
			PageCount:   archive.PageCount,
			Fingerprint: fp,
		}, nil
	case FormatEPUB:
		return InspectEPUBFile(ctx, file, filename)
	case FormatPDF:
		return InspectPDFFile(ctx, file, filename)
	default:
		_ = file.Close()
		return nil, fmt.Errorf("unsupported file type: %s", filepath.Ext(filename))
	}
}

// FingerprintPath computes the canonical content fingerprint for a media file.
// CBZ keeps its existing ordered-image SHA-256 fingerprint for backwards compatibility;
// EPUB and PDF use a streaming SHA-256 of raw file bytes.
func FingerprintPath(ctx context.Context, path string) (string, error) {
	switch FormatForPath(path) {
	case FormatCBZ:
		archive, err := Open(path)
		if err != nil {
			return "", err
		}
		defer archive.Close()
		return archive.Fingerprint(ctx)
	case FormatEPUB, FormatPDF:
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer file.Close()
		return hashFileBytes(ctx, file)
	default:
		return "", fmt.Errorf("unsupported file type: %s", filepath.Ext(path))
	}
}

func hashFileBytes(ctx context.Context, file *os.File) (string, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	digest := sha256.New()
	buf := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := file.Read(buf)
		if n > 0 {
			_, _ = digest.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
