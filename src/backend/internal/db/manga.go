package db

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"ohara/src/internal/media/manga"
)

type MangaRow struct {
	ID             int64
	Path           string
	FolderID       *int64
	Title          string
	PageCount      int
	Progress       int
	Location       string
	UpdatedAt      *time.Time
	HiddenFromHome bool
	SeriesTitle    string
	Metadata       *manga.Metadata
	ParserVersion  string
}

func (db *DB) IndexedMangaPaths() (map[string]struct{}, error) {
	rows, err := db.Query(`SELECT path FROM manga`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := make(map[string]struct{})
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths[p] = struct{}{}
	}
	return paths, rows.Err()
}

func (db *DB) ListManga(userID int64) ([]MangaRow, error) {
	rows, err := db.Query(`
		SELECT m.id, m.path, m.folder_id, m.title, m.page_count, COALESCE(p.page, 0), COALESCE(p.location, ''), p.updated_at,
		       m.series_title, m.metadata_json, m.parser_version, COALESCE(p.hidden_from_home, 0)
		FROM manga m
		LEFT JOIN manga_progress p ON p.manga_id = m.id AND p.user_id = ?
		WHERE m.available = 1
		ORDER BY m.title
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []MangaRow
	for rows.Next() {
		var m MangaRow
		var folderID sql.NullInt64
		var metadataJSON string
		if err := rows.Scan(&m.ID, &m.Path, &folderID, &m.Title, &m.PageCount, &m.Progress, &m.Location, &m.UpdatedAt,
			&m.SeriesTitle, &metadataJSON, &m.ParserVersion, &m.HiddenFromHome); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metadataJSON), &m.Metadata); err != nil {
			return nil, err
		}
		if folderID.Valid {
			m.FolderID = &folderID.Int64
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (db *DB) GetMangaByID(id int64) (*MangaRow, error) {
	row := db.QueryRow(`SELECT id, path, folder_id, title, page_count, series_title, metadata_json, parser_version FROM manga WHERE id = ? AND available = 1`, id)
	var m MangaRow
	var folderID sql.NullInt64
	var metadataJSON string
	if err := row.Scan(&m.ID, &m.Path, &folderID, &m.Title, &m.PageCount, &m.SeriesTitle, &metadataJSON, &m.ParserVersion); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if err := json.Unmarshal([]byte(metadataJSON), &m.Metadata); err != nil {
		return nil, err
	}
	if folderID.Valid {
		m.FolderID = &folderID.Int64
	}
	return &m, nil
}

// ChapterSummary contains the fields the library uses to order releases.
type ChapterSummary struct {
	ID            int64           `json:"id"`
	Title         string          `json:"title"`
	FileName      string          `json:"fileName"`
	FileExtension string          `json:"fileExtension,omitempty"`
	Metadata      *manga.Metadata `json:"metadata"`
	PageCount     int             `json:"pageCount"`
}

func (db *DB) MangaChapters(current *MangaRow) ([]ChapterSummary, error) {
	chapters := []ChapterSummary{}
	// Older imports have no series metadata. Only group them inside an explicit folder.
	if current.SeriesTitle == "" && current.FolderID == nil {
		return chapters, nil
	}
	rows, err := db.Query(`SELECT id, title, path, metadata_json, page_count FROM manga
		WHERE folder_id IS ? AND series_title = ? COLLATE NOCASE AND page_count > 0 AND available = 1 ORDER BY id`,
		current.FolderID, current.SeriesTitle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var chapter ChapterSummary
		var path, metadata string
		if err := rows.Scan(&chapter.ID, &chapter.Title, &path, &metadata, &chapter.PageCount); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metadata), &chapter.Metadata); err != nil {
			return nil, err
		}
		chapter.FileName = filepath.Base(path)
		chapter.FileExtension = filepath.Ext(path)
		chapters = append(chapters, chapter)
	}
	return chapters, rows.Err()
}

func (db *DB) GetMangaProgress(userID, mangaID int64) (int, error) {
	progress, err := db.GetMangaReadingProgress(userID, mangaID)
	if progress == nil {
		return 0, err
	}
	return progress.Page, nil
}

func (db *DB) GetMangaReadingProgress(userID, mangaID int64) (*ReadingProgress, error) {
	var progress ReadingProgress
	err := db.QueryRow(
		`SELECT page, COALESCE(location, ''), updated_at FROM manga_progress WHERE user_id = ? AND manga_id = ?`,
		userID, mangaID,
	).Scan(&progress.Page, &progress.Location, &progress.ReadAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &progress, nil
}

func (db *DB) UpsertMangaProgress(userID, mangaID int64, page int) error {
	return db.UpsertMangaProgressWithLocation(userID, mangaID, page, "")
}

func (db *DB) UpsertMangaProgressWithLocation(userID, mangaID int64, page int, location string) error {
	_, err := db.Exec(`
		INSERT INTO manga_progress (user_id, manga_id, page, location, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, manga_id) DO UPDATE SET
			page = excluded.page,
			location = CASE WHEN excluded.location != '' THEN excluded.location ELSE manga_progress.location END,
			updated_at = excluded.updated_at,
			hidden_from_home = 0
	`, userID, mangaID, page, location, time.Now().UTC())
	return err
}

func (db *DB) UpdateMangaPageCount(id int64, pageCount int) error {
	if pageCount <= 0 {
		return nil
	}
	_, err := db.Exec(`UPDATE manga SET page_count = ? WHERE id = ? AND ? > 0`, pageCount, id, pageCount)
	return err
}

func (db *DB) HideMangaFromHome(userID, mangaID int64) error {
	_, err := db.Exec(`UPDATE manga_progress SET hidden_from_home = 1 WHERE user_id = ? AND manga_id = ?`, userID, mangaID)
	return err
}

func (db *DB) InsertManga(path, title string, pageCount int) (int64, error) {
	return db.InsertMangaWithFolder(path, title, pageCount, nil)
}

func (db *DB) InsertMangaWithFolder(path, title string, pageCount int, folderID *int64) (int64, error) {
	return db.InsertMangaWithMetadata(path, title, pageCount, folderID, "", nil, "")
}

func (db *DB) InsertMangaWithMetadata(path, title string, pageCount int, folderID *int64, seriesTitle string, metadata *manga.Metadata, parserVersion string) (int64, error) {
	return db.insertManga(path, title, pageCount, folderID, seriesTitle, metadata, parserVersion, true)
}

func (db *DB) InsertLANManga(path, title string, pageCount int, seriesTitle string, metadata manga.Metadata) (int64, error) {
	return db.insertManga(path, title, pageCount, nil, seriesTitle, &metadata, manga.ParserVersion, false)
}

func (db *DB) insertManga(path, title string, pageCount int, folderID *int64, seriesTitle string, metadata *manga.Metadata, parserVersion string, available bool) (int64, error) {
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return 0, err
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// Re-imports preserve manual placement and must not create unused folders.
	var id int64
	err = tx.QueryRow(`SELECT id FROM manga WHERE path = ?`, path).Scan(&id)
	if err == nil {
		return id, tx.Commit()
	}
	if err != sql.ErrNoRows {
		return 0, err
	}

	if name := strings.TrimSpace(seriesTitle); name != "" {
		seriesFolderID, err := mangaSeriesFolder(tx, folderID, name)
		if err != nil {
			return 0, err
		}
		folderID = &seriesFolderID
	}

	err = tx.QueryRow(`
		INSERT INTO manga (path, title, page_count, folder_id, series_title, metadata_json, parser_version, available)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, path, title, pageCount, folderID, seriesTitle, string(metadataJSON), parserVersion, available).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// mangaSeriesFolder groups releases within their import destination. Importing
// directly into a matching series folder must not create another nested copy.
func mangaSeriesFolder(tx *sql.Tx, parentID *int64, name string) (int64, error) {
	if parentID != nil {
		var parentName string
		if err := tx.QueryRow(`SELECT name FROM folder WHERE id = ?`, *parentID).Scan(&parentName); err != nil {
			return 0, err
		}
		if parentName == name {
			return *parentID, nil
		}
	}

	if _, err := tx.Exec(`INSERT INTO folder (parent_id, name) VALUES (?, ?) ON CONFLICT DO NOTHING`, parentID, name); err != nil {
		return 0, err
	}
	var id int64
	err := tx.QueryRow(`SELECT id FROM folder WHERE parent_id IS ? AND name = ?`, parentID, name).Scan(&id)
	return id, err
}

func (db *DB) UpdateMangaFolder(id int64, folderID *int64) error {
	if folderID == nil {
		_, err := db.Exec(`UPDATE manga SET folder_id = NULL WHERE id = ?`, id)
		return err
	}

	_, err := db.Exec(`UPDATE manga SET folder_id = ? WHERE id = ?`, *folderID, id)
	return err
}

func (db *DB) DeleteManga(id int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM manga_progress WHERE manga_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM manga WHERE id = ?`, id); err != nil {
		return err
	}

	return tx.Commit()
}
