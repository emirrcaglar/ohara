package manga

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const maxPDFScanBytes = 32 << 20 // Scan up to 32 MiB for static page count estimation.

var (
	pdfPagesCountRe = regexp.MustCompile(`/Type\s*/Pages\b[^>]{0,1000}?/Count\s+(\d+)|/Count\s+(\d+)[^>]{0,1000}?/Type\s*/Pages\b`)
	pdfPageObjRe    = regexp.MustCompile(`/Type\s*/Page\b`)
)

// InspectPDFFile validates the PDF header, estimates the page count in pure Go,
// and computes a raw-file SHA-256 fingerprint. Always closes file.
func InspectPDFFile(ctx context.Context, file *os.File, filename string) (*InspectResult, error) {
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("pdf is not a regular file")
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	headerBuf := make([]byte, min(int64(1024), info.Size()))
	if _, err := io.ReadFull(file, headerBuf); err != nil {
		return nil, fmt.Errorf("failed to read pdf header: %w", err)
	}
	if !bytes.Contains(headerBuf, []byte("%PDF-")) {
		return nil, fmt.Errorf("invalid pdf header")
	}

	pageCount := estimatePDFPageCount(file, info.Size())
	if pageCount < 1 {
		// Compressed object streams may hide the page tree; pdf.js updates exact count on first open.
		pageCount = 1
	}

	fp, err := hashFileBytes(ctx, file)
	if err != nil {
		return nil, err
	}

	if filename == "" {
		filename = filepath.Base(file.Name())
	}
	title := strings.TrimSuffix(filename, filepath.Ext(filename))

	return &InspectResult{
		Format:      FormatPDF,
		Title:       title,
		Layout:      "fixed",
		PageCount:   pageCount,
		Fingerprint: fp,
	}, nil
}

func estimatePDFPageCount(file *os.File, size int64) int {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0
	}

	best := 0
	leafCount := 0
	const chunkSize = 2 << 20
	const overlap = 4096

	limit := min(size, int64(maxPDFScanBytes))
	var tail []byte
	buf := make([]byte, chunkSize)
	var readTotal int64

	for readTotal < limit {
		toRead := min(int64(len(buf)), limit-readTotal)
		n, err := io.ReadFull(file, buf[:toRead])
		if n > 0 {
			readTotal += int64(n)
			window := append(tail, buf[:n]...)
			for _, m := range pdfPagesCountRe.FindAllSubmatch(window, -1) {
				numBytes := m[1]
				if len(numBytes) == 0 {
					numBytes = m[2]
				}
				if v, convErr := strconv.Atoi(string(numBytes)); convErr == nil && v > best {
					best = v
				}
			}
			// Only count leaves in the non-overlapping suffix (offset from previous tail)
			// when no /Pages /Count node is found.
			if best == 0 {
				scan := buf[:n]
				for _, loc := range pdfPageObjRe.FindAllIndex(scan, -1) {
					// Ensure this match is /Page and not /Pages (already ensured by \b, guard against PDF name chars).
					end := loc[1]
					if end < len(scan) && isPDFNameChar(scan[end]) {
						continue
					}
					leafCount++
				}
			}
			if len(window) > overlap {
				tail = append(tail[:0], window[len(window)-overlap:]...)
			} else {
				tail = append(tail[:0], window...)
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			break
		}
	}

	if best > 0 {
		return best
	}
	return leafCount
}

func isPDFNameChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}
