package manga

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxEPUBXMLBytes   = 8 << 20
	maxEPUBCoverBytes = 32 << 20
)

type epubContainer struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type epubPackage struct {
	Metadata struct {
		Titles   []string `xml:"title"`
		Creators []string `xml:"creator"`
		Metas    []struct {
			Name     string `xml:"name,attr"`
			Content  string `xml:"content,attr"`
			Property string `xml:"property,attr"`
			Value    string `xml:",chardata"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []epubManifestItem `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		Itemrefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type epubManifestItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

// InspectEPUBFile validates an EPUB archive, reads OPF metadata and layout mode,
// and computes a raw-file SHA-256 fingerprint. Always closes file.
func InspectEPUBFile(ctx context.Context, file *os.File, filename string) (*InspectResult, error) {
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("epub is not a regular file")
	}

	zr, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, fmt.Errorf("invalid epub zip: %w", err)
	}

	pkg, _, err := parseEPUBPackage(zr)
	if err != nil {
		return nil, err
	}
	if len(pkg.Spine.Itemrefs) == 0 {
		return nil, fmt.Errorf("epub spine is empty")
	}

	title := ""
	for _, t := range pkg.Metadata.Titles {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			title = trimmed
			break
		}
	}
	if title == "" {
		if filename == "" {
			filename = filepath.Base(file.Name())
		}
		title = strings.TrimSuffix(filename, filepath.Ext(filename))
	}

	author := ""
	for _, c := range pkg.Metadata.Creators {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			author = trimmed
			break
		}
	}

	layout := "reflowable"
	for _, m := range pkg.Metadata.Metas {
		if strings.EqualFold(strings.TrimSpace(m.Property), "rendition:layout") &&
			strings.EqualFold(strings.TrimSpace(m.Value), "pre-paginated") {
			layout = "pre-paginated"
			break
		}
	}

	pageCount := 100
	if layout == "pre-paginated" {
		pageCount = len(pkg.Spine.Itemrefs)
	}

	fp, err := hashFileBytes(ctx, file)
	if err != nil {
		return nil, err
	}

	return &InspectResult{
		Format:      FormatEPUB,
		Title:       title,
		Author:      author,
		Layout:      layout,
		PageCount:   pageCount,
		Fingerprint: fp,
	}, nil
}

// ExtractEPUBCover extracts the cover image bytes and MIME type from an EPUB file on disk.
// Returns (nil, "", os.ErrNotExist) if the EPUB has no identifiable cover image.
func ExtractEPUBCover(filePath string) ([]byte, string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, "", err
	}
	return ExtractEPUBCoverFile(file)
}

// ExtractEPUBCoverFile extracts the cover image bytes and MIME type from an open EPUB file.
// Always closes file. Returns (nil, "", os.ErrNotExist) if no cover image is present.
func ExtractEPUBCoverFile(file *os.File) ([]byte, string, error) {
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("epub is not a regular file")
	}

	zr, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, "", fmt.Errorf("invalid epub zip: %w", err)
	}

	pkg, opfPath, err := parseEPUBPackage(zr)
	if err != nil {
		return nil, "", err
	}

	item := findEPUBCoverItem(pkg)
	if item == nil {
		return nil, "", os.ErrNotExist
	}

	href := item.Href
	if unescaped, err := url.PathUnescape(href); err == nil {
		href = unescaped
	}
	if idx := strings.IndexByte(href, '#'); idx >= 0 {
		href = href[:idx]
	}
	opfDir := path.Dir(opfPath)
	var target string
	if opfDir == "." || opfDir == "/" {
		target = path.Clean(strings.TrimPrefix(href, "/"))
	} else {
		target = path.Clean(path.Join(opfDir, href))
	}

	coverFile := findZipFile(zr, target)
	if coverFile == nil {
		// Retry without URL unescaping in case the zip stored raw percent escapes.
		fallbackTarget := path.Clean(path.Join(opfDir, item.Href))
		if opfDir == "." || opfDir == "/" {
			fallbackTarget = path.Clean(strings.TrimPrefix(item.Href, "/"))
		}
		coverFile = findZipFile(zr, fallbackTarget)
	}
	if coverFile == nil {
		return nil, "", os.ErrNotExist
	}

	rc, err := coverFile.Open()
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()

	raw, err := io.ReadAll(io.LimitReader(rc, maxEPUBCoverBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) == 0 || len(raw) > maxEPUBCoverBytes {
		return nil, "", fmt.Errorf("epub cover exceeds size limit")
	}

	contentType := http.DetectContentType(raw)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return raw, contentType, nil
	default:
		return nil, "", fmt.Errorf("unsupported epub cover image type: %s", contentType)
	}
}

func parseEPUBPackage(zr *zip.Reader) (*epubPackage, string, error) {
	containerFile := findZipFile(zr, "META-INF/container.xml")
	if containerFile == nil {
		return nil, "", fmt.Errorf("epub missing META-INF/container.xml")
	}
	containerBytes, err := readZipFileLimited(containerFile, maxEPUBXMLBytes)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read container.xml: %w", err)
	}

	var container epubContainer
	if err := xml.Unmarshal(containerBytes, &container); err != nil {
		return nil, "", fmt.Errorf("failed to parse container.xml: %w", err)
	}

	opfPath := ""
	for _, rf := range container.Rootfiles {
		if trimmed := strings.TrimSpace(rf.FullPath); trimmed != "" {
			opfPath = strings.TrimPrefix(path.Clean(trimmed), "/")
			break
		}
	}
	if opfPath == "" {
		return nil, "", fmt.Errorf("epub container.xml missing OPF rootfile")
	}

	opfFile := findZipFile(zr, opfPath)
	if opfFile == nil {
		return nil, "", fmt.Errorf("epub missing OPF package: %s", opfPath)
	}
	opfBytes, err := readZipFileLimited(opfFile, maxEPUBXMLBytes)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read OPF package: %w", err)
	}

	var pkg epubPackage
	if err := xml.Unmarshal(opfBytes, &pkg); err != nil {
		return nil, "", fmt.Errorf("failed to parse OPF package: %w", err)
	}
	return &pkg, opfPath, nil
}

func findEPUBCoverItem(pkg *epubPackage) *epubManifestItem {
	// 1. EPUB 3: properties="cover-image"
	for i := range pkg.Manifest.Items {
		item := &pkg.Manifest.Items[i]
		if !isEPUBImageType(item.MediaType, item.Href) {
			continue
		}
		for _, prop := range strings.Fields(item.Properties) {
			if prop == "cover-image" {
				return item
			}
		}
	}

	// 2. EPUB 2: <meta name="cover" content="<id>">
	coverID := ""
	for _, m := range pkg.Metadata.Metas {
		if strings.EqualFold(strings.TrimSpace(m.Name), "cover") && strings.TrimSpace(m.Content) != "" {
			coverID = strings.TrimSpace(m.Content)
			break
		}
	}
	if coverID != "" {
		for i := range pkg.Manifest.Items {
			item := &pkg.Manifest.Items[i]
			if item.ID == coverID && isEPUBImageType(item.MediaType, item.Href) {
				return item
			}
		}
	}

	// 3. Fallback: manifest image whose id or href mentions "cover".
	for i := range pkg.Manifest.Items {
		item := &pkg.Manifest.Items[i]
		if !isEPUBImageType(item.MediaType, item.Href) {
			continue
		}
		if strings.Contains(strings.ToLower(item.ID), "cover") ||
			strings.Contains(strings.ToLower(item.Href), "cover") {
			return item
		}
	}
	return nil
}

func isEPUBImageType(mediaType, href string) bool {
	mt := strings.ToLower(strings.TrimSpace(mediaType))
	if strings.HasPrefix(mt, "image/") && mt != "image/svg+xml" {
		return true
	}
	switch strings.ToLower(path.Ext(href)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func findZipFile(zr *zip.Reader, target string) *zip.File {
	cleanTarget := strings.TrimPrefix(path.Clean(strings.ReplaceAll(target, "\\", "/")), "/")
	for _, f := range zr.File {
		name := strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, "\\", "/")), "/")
		if name == cleanTarget {
			return f
		}
	}
	// Case-insensitive fallback for archives with mismatched casing.
	for _, f := range zr.File {
		name := strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, "\\", "/")), "/")
		if strings.EqualFold(name, cleanTarget) {
			return f
		}
	}
	return nil
}

func readZipFileLimited(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("zip entry exceeds %d bytes", limit)
	}
	return data, nil
}
