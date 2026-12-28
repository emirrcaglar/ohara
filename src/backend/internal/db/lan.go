package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"ohara/src/internal/media/manga"
)

type ReadingProgress struct {
	Page     int       `json:"page"`
	Location string    `json:"location,omitempty"`
	ReadAt   time.Time `json:"readAt"`
}

type LANChapter struct {
	Fingerprint string           `json:"fingerprint"`
	Filename    string           `json:"filename"`
	PageCount   int              `json:"pageCount"`
	Progress    *ReadingProgress `json:"progress,omitempty"`
	DisplayPage *int             `json:"displayPage,omitempty"`
}

func (db *DB) SetLANAvailability(available map[int64]struct{}) error {
	return db.UpdateLANCatalog(available, nil)
}

// UpdateLANCatalog publishes archive availability and renames in the same transaction.
func (db *DB) UpdateLANCatalog(available map[int64]struct{}, filenames map[int64]string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE manga SET available = 0 WHERE available = 1`); err != nil {
		return err
	}
	for id := range available {
		if _, err := tx.Exec(`UPDATE manga SET available = 1 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	for id, filename := range filenames {
		var path string
		if err := tx.QueryRow(`SELECT path FROM manga WHERE id = ?`, id).Scan(&path); err != nil {
			return err
		}
		if filepath.Base(path) == filename {
			continue
		}
		series, metadata := manga.ParseSeriesMetadata(filename)
		metadataJSON, err := json.Marshal(metadata)
		if err != nil {
			return err
		}
		var folderID *int64
		if series != "" {
			id, err := mangaSeriesFolder(tx, nil, series)
			if err != nil {
				return err
			}
			folderID = &id
		}
		title := strings.TrimSuffix(filename, filepath.Ext(filename))
		if _, err := tx.Exec(`UPDATE manga SET path = ?, title = ?, folder_id = ?, series_title = ?,
			metadata_json = ?, parser_version = ? WHERE id = ?`, filepath.Join(filepath.Dir(path), filename),
			title, folderID, series, string(metadataJSON), manga.ParserVersion, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) LANSyncRows(userID int64) ([]MangaRow, error) {
	rows, err := db.Query(`SELECT m.id, m.path, m.page_count, COALESCE(p.page, 0), COALESCE(p.location, ''), p.updated_at
		FROM manga m LEFT JOIN manga_progress p ON p.manga_id = m.id AND p.user_id = ?
		WHERE m.available = 1 OR p.manga_id IS NOT NULL ORDER BY p.updated_at DESC, m.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []MangaRow
	for rows.Next() {
		var row MangaRow
		if err := rows.Scan(&row.ID, &row.Path, &row.PageCount, &row.Progress, &row.Location, &row.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (db *DB) LANChapterByFingerprint(userID int64, fingerprint string) (MangaRow, error) {
	var row MangaRow
	pathPrefix := filepath.Join("lan-library", fingerprint) + string(filepath.Separator)
	err := db.QueryRow(`SELECT m.id, m.path, m.page_count, COALESCE(p.page, 0), COALESCE(p.location, ''), p.updated_at
		FROM manga m LEFT JOIN manga_progress p ON p.manga_id = m.id AND p.user_id = ?
		WHERE m.available = 1 AND m.path LIKE ? ORDER BY m.id LIMIT 1`, userID, pathPrefix+"%").
		Scan(&row.ID, &row.Path, &row.PageCount, &row.Progress, &row.Location, &row.UpdatedAt)
	return row, err
}

func (db *DB) BindLANAccount(server string, userID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO lan_binding VALUES (1, ?, ?) ON CONFLICT DO NOTHING`, server, userID); err != nil {
		return err
	}
	var boundServer string
	var boundUser int64
	if err := tx.QueryRow(`SELECT server, user_id FROM lan_binding WHERE id = 1`).Scan(&boundServer, &boundUser); err != nil {
		return err
	}
	if boundServer != server || boundUser != userID {
		return errors.New("LAN reading state belongs to a different Ohara account or server")
	}
	return tx.Commit()
}

func (db *DB) LANHistory(userID int64) ([]LANChapter, error) {
	rows, err := db.Query(`SELECT fingerprint, filename, page_count, page, COALESCE(location, ''), read_at, display_page FROM lan_history
		WHERE user_id = ? AND hidden = 0 ORDER BY read_at DESC LIMIT 24`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []LANChapter{}
	for rows.Next() {
		var entry LANChapter
		entry.Progress = &ReadingProgress{}
		if err := rows.Scan(&entry.Fingerprint, &entry.Filename, &entry.PageCount, &entry.Progress.Page, &entry.Progress.Location, &entry.Progress.ReadAt, &entry.DisplayPage); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}

func (db *DB) HideLANHistory(userID int64, fingerprint string) error {
	_, err := db.Exec(`UPDATE lan_history SET hidden = 1 WHERE user_id = ? AND fingerprint = ?`, userID, fingerprint)
	return err
}

func (db *DB) HasLANHistory(pageCount int) (bool, error) {
	var exists bool
	err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM lan_history WHERE page_count = ?)`, pageCount).Scan(&exists)
	return exists, err
}

func (db *DB) LANCandidates(userID int64, series string, pageCount int) ([]MangaRow, error) {
	rows, err := db.Query(`SELECT m.id, m.path, m.series_title, m.metadata_json, p.updated_at FROM manga m
		LEFT JOIN manga_progress p ON p.manga_id = m.id AND p.user_id = ?
		WHERE m.page_count = ?
		ORDER BY p.updated_at DESC, (m.series_title = ? COLLATE NOCASE) DESC, m.id`,
		userID, pageCount, series)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []MangaRow
	for rows.Next() {
		var row MangaRow
		var metadata string
		if err := rows.Scan(&row.ID, &row.Path, &row.SeriesTitle, &metadata, &row.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metadata), &row.Metadata); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (db *DB) CachedFingerprint(id, size, modifiedNS int64) (string, error) {
	var fingerprint string
	err := db.QueryRow(`SELECT fingerprint FROM manga_fingerprints
		WHERE manga_id = ? AND file_size = ? AND modified_ns = ?`, id, size, modifiedNS).Scan(&fingerprint)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return fingerprint, err
}

func (db *DB) CacheFingerprint(id, size, modifiedNS int64, fingerprint string) error {
	_, err := db.Exec(`INSERT INTO manga_fingerprints VALUES (?, ?, ?, ?)
		ON CONFLICT(manga_id) DO UPDATE SET file_size = excluded.file_size, modified_ns = excluded.modified_ns,
		fingerprint = excluded.fingerprint`, id, size, modifiedNS, fingerprint)
	return err
}

func newerProgress(current, incoming *ReadingProgress) *ReadingProgress {
	if incoming != nil && (current == nil || incoming.ReadAt.After(current.ReadAt)) {
		return incoming
	}
	return current
}

func mergeMangaProgress(tx *sql.Tx, userID, id int64, incoming *ReadingProgress) (*ReadingProgress, error) {
	current := &ReadingProgress{}
	err := tx.QueryRow(`SELECT page, COALESCE(location, ''), updated_at FROM manga_progress WHERE user_id = ? AND manga_id = ?`,
		userID, id).Scan(&current.Page, &current.Location, &current.ReadAt)
	if err == sql.ErrNoRows {
		current = nil
	} else if err != nil {
		return nil, err
	}
	latest := newerProgress(current, incoming)
	if latest == current {
		return current, nil
	}
	_, err = tx.Exec(`INSERT INTO manga_progress (user_id, manga_id, page, location, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id, manga_id) DO UPDATE SET
			page = excluded.page,
			location = CASE WHEN excluded.location != '' THEN excluded.location ELSE manga_progress.location END,
			updated_at = excluded.updated_at,
			hidden_from_home = 0`,
		userID, id, latest.Page, latest.Location, latest.ReadAt.UTC())
	return latest, err
}

func (db *DB) MergeMangaProgress(userID, id int64, incoming *ReadingProgress) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := mergeMangaProgress(tx, userID, id, incoming); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) ExchangeLANProgress(userID, hostedID int64, chapter LANChapter) (*ReadingProgress, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current := &ReadingProgress{}
	err = tx.QueryRow(`SELECT page, COALESCE(location, ''), read_at FROM lan_history WHERE user_id = ? AND fingerprint = ?`,
		userID, chapter.Fingerprint).Scan(&current.Page, &current.Location, &current.ReadAt)
	if err == sql.ErrNoRows {
		current = nil
		err = nil
	} else if err != nil {
		return nil, err
	}
	latest := newerProgress(current, chapter.Progress)
	if hostedID != 0 {
		latest, err = mergeMangaProgress(tx, userID, hostedID, latest)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(`DELETE FROM lan_history WHERE user_id = ? AND fingerprint = ?`, userID, chapter.Fingerprint)
	} else if latest != current {
		_, err = tx.Exec(`INSERT INTO lan_history (user_id, fingerprint, filename, page_count, page, location, read_at, display_page)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(user_id, fingerprint) DO UPDATE SET filename = excluded.filename, page_count = excluded.page_count,
			page = excluded.page,
			location = CASE WHEN excluded.location != '' THEN excluded.location ELSE lan_history.location END,
			read_at = excluded.read_at, display_page = excluded.display_page, hidden = 0`, userID,
			chapter.Fingerprint, chapter.Filename, chapter.PageCount, latest.Page, latest.Location, latest.ReadAt.UTC(), chapter.DisplayPage)
	} else if current != nil && chapter.DisplayPage != nil && chapter.Progress != nil &&
		current.Page == chapter.Progress.Page && current.ReadAt.Equal(chapter.Progress.ReadAt) {
		_, err = tx.Exec(`UPDATE lan_history SET display_page = ? WHERE user_id = ? AND fingerprint = ? AND display_page IS NULL`,
			chapter.DisplayPage, userID, chapter.Fingerprint)
	}
	if err != nil {
		return nil, err
	}
	return latest, tx.Commit()
}

func (db *DB) ReconcileLANHistory(hostedID int64, fingerprint string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT user_id, page, COALESCE(location, ''), read_at FROM lan_history WHERE fingerprint = ?`, fingerprint)
	if err != nil {
		return err
	}
	progress := make(map[int64]ReadingProgress)
	for rows.Next() {
		var userID int64
		var reading ReadingProgress
		if err := rows.Scan(&userID, &reading.Page, &reading.Location, &reading.ReadAt); err != nil {
			rows.Close()
			return err
		}
		progress[userID] = reading
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for userID, reading := range progress {
		if _, err := mergeMangaProgress(tx, userID, hostedID, &reading); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM lan_history WHERE fingerprint = ?`, fingerprint); err != nil {
		return err
	}
	return tx.Commit()
}
