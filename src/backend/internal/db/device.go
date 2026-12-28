package db

import (
	"database/sql"
	"encoding/json"
	"hash/fnv"
	"path/filepath"
	"strings"
	"time"

	"ohara/src/internal/media/manga"
)

type DeviceRow struct {
	ID           int64
	UserID       int64
	Name         string
	LastSeenAt   *time.Time
	CreatedAt    time.Time
	ChapterCount int
}

type DeviceMangaRow struct {
	ID             int64
	DeviceID       int64
	DeviceName     string
	Fingerprint    string
	Filename       string
	Title          string
	SeriesTitle    string
	Metadata       *manga.Metadata
	ParserVersion  string
	PageCount      int
	Progress       int
	Location       string
	DisplayPage    *int
	UpdatedAt      *time.Time
	HiddenFromHome bool
}

type DeviceCatalogEntry struct {
	Fingerprint string `json:"fingerprint"`
	Filename    string `json:"filename"`
	Title       string `json:"title,omitempty"`
	PageCount   int    `json:"pageCount"`
}

// VirtualFolderID returns a deterministic negative ID for a device-only series folder.
func VirtualFolderID(seriesTitle string) int64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(seriesTitle))))
	v := int64(h.Sum32())
	if v == 0 {
		v = 1
	}
	return -v
}

func (db *DB) CreateDevice(userID int64, name string) (DeviceRow, string, error) {
	token := newToken()
	name = strings.TrimSpace(name)
	var row DeviceRow
	err := db.QueryRow(`
		INSERT INTO devices (user_id, name, token_hash)
		VALUES (?, ?, ?)
		RETURNING id, user_id, name, last_seen_at, created_at
	`, userID, name, tokenHash(token)).Scan(&row.ID, &row.UserID, &row.Name, &row.LastSeenAt, &row.CreatedAt)
	return row, token, err
}

func (db *DB) AuthenticateDeviceToken(token string) (*DeviceRow, error) {
	var row DeviceRow
	err := db.QueryRow(`
		SELECT d.id, d.user_id, d.name, d.last_seen_at, d.created_at
		FROM devices d
		JOIN user u ON u.id = d.user_id
		WHERE d.token_hash = ? AND u.is_approved = 1
	`, tokenHash(token)).Scan(&row.ID, &row.UserID, &row.Name, &row.LastSeenAt, &row.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (db *DB) ListUserDevices(userID int64) ([]DeviceRow, error) {
	rows, err := db.Query(`
		SELECT d.id, d.user_id, d.name, d.last_seen_at, d.created_at,
		       (SELECT COUNT(*) FROM device_manga dm WHERE dm.device_id = d.id)
		FROM devices d
		WHERE d.user_id = ?
		ORDER BY d.created_at ASC, d.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []DeviceRow{}
	for rows.Next() {
		var row DeviceRow
		if err := rows.Scan(&row.ID, &row.UserID, &row.Name, &row.LastSeenAt, &row.CreatedAt, &row.ChapterCount); err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func (db *DB) RenameDevice(userID, deviceID int64, name string) (bool, error) {
	res, err := db.Exec(`UPDATE devices SET name = ? WHERE id = ? AND user_id = ?`, strings.TrimSpace(name), deviceID, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (db *DB) DeleteDevice(userID, deviceID int64) (bool, error) {
	res, err := db.Exec(`DELETE FROM devices WHERE id = ? AND user_id = ?`, deviceID, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (db *DB) TouchDeviceLastSeen(deviceID int64) error {
	_, err := db.Exec(`UPDATE devices SET last_seen_at = ? WHERE id = ?`, time.Now().UTC(), deviceID)
	return err
}

func (db *DB) SyncDeviceCatalog(deviceID int64, entries []DeviceCatalogEntry) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.Fingerprint == "" || entry.Filename == "" || entry.PageCount < 1 {
			continue
		}
		if _, dup := seen[entry.Fingerprint]; dup {
			continue
		}
		seen[entry.Fingerprint] = struct{}{}

		series, metadata := manga.ParseSeriesMetadata(entry.Filename)
		metadataJSON, err := json.Marshal(metadata)
		if err != nil {
			return err
		}
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = strings.TrimSuffix(entry.Filename, filepath.Ext(entry.Filename))
		}
		if _, err := tx.Exec(`
			INSERT INTO device_manga (device_id, fingerprint, filename, title, series_title, metadata_json, parser_version, page_count, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(device_id, fingerprint) DO UPDATE SET
				filename = excluded.filename,
				title = excluded.title,
				series_title = excluded.series_title,
				metadata_json = excluded.metadata_json,
				parser_version = excluded.parser_version,
				page_count = excluded.page_count,
				updated_at = excluded.updated_at
		`, deviceID, entry.Fingerprint, entry.Filename, title, series, string(metadataJSON), manga.ParserVersion, entry.PageCount, now); err != nil {
			return err
		}
	}

	// Remove chapters no longer present on this device.
	rows, err := tx.Query(`SELECT fingerprint FROM device_manga WHERE device_id = ?`, deviceID)
	if err != nil {
		return err
	}
	var toDelete []string
	for rows.Next() {
		var fp string
		if err := rows.Scan(&fp); err != nil {
			rows.Close()
			return err
		}
		if _, ok := seen[fp]; !ok {
			toDelete = append(toDelete, fp)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, fp := range toDelete {
		if _, err := tx.Exec(`DELETE FROM device_manga WHERE device_id = ? AND fingerprint = ?`, deviceID, fp); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`UPDATE devices SET last_seen_at = ? WHERE id = ?`, now, deviceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) ListUserDeviceManga(userID int64) ([]DeviceMangaRow, error) {
	rows, err := db.Query(`
		SELECT dm.id, dm.device_id, d.name, dm.fingerprint, dm.filename, dm.title,
		       dm.series_title, dm.metadata_json, dm.parser_version, dm.page_count,
		       COALESCE(lh.page, 0), COALESCE(lh.location, ''), lh.display_page, lh.read_at, COALESCE(lh.hidden, 0)
		FROM device_manga dm
		JOIN devices d ON d.id = dm.device_id
		LEFT JOIN lan_history lh ON lh.user_id = d.user_id AND lh.fingerprint = dm.fingerprint
		WHERE d.user_id = ?
		ORDER BY dm.title ASC, dm.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []DeviceMangaRow{}
	for rows.Next() {
		var row DeviceMangaRow
		var metadataJSON string
		var displayPage sql.NullInt64
		if err := rows.Scan(
			&row.ID, &row.DeviceID, &row.DeviceName, &row.Fingerprint, &row.Filename, &row.Title,
			&row.SeriesTitle, &metadataJSON, &row.ParserVersion, &row.PageCount,
			&row.Progress, &row.Location, &displayPage, &row.UpdatedAt, &row.HiddenFromHome,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metadataJSON), &row.Metadata); err != nil {
			return nil, err
		}
		if displayPage.Valid {
			v := int(displayPage.Int64)
			row.DisplayPage = &v
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func (db *DB) GetUserDeviceMangaByID(userID, dmID int64) (*DeviceMangaRow, error) {
	var row DeviceMangaRow
	var metadataJSON string
	var displayPage sql.NullInt64
	err := db.QueryRow(`
		SELECT dm.id, dm.device_id, d.name, dm.fingerprint, dm.filename, dm.title,
		       dm.series_title, dm.metadata_json, dm.parser_version, dm.page_count,
		       COALESCE(lh.page, 0), COALESCE(lh.location, ''), lh.display_page, lh.read_at, COALESCE(lh.hidden, 0)
		FROM device_manga dm
		JOIN devices d ON d.id = dm.device_id
		LEFT JOIN lan_history lh ON lh.user_id = d.user_id AND lh.fingerprint = dm.fingerprint
		WHERE dm.id = ? AND d.user_id = ?
	`, dmID, userID).Scan(
		&row.ID, &row.DeviceID, &row.DeviceName, &row.Fingerprint, &row.Filename, &row.Title,
		&row.SeriesTitle, &metadataJSON, &row.ParserVersion, &row.PageCount,
		&row.Progress, &row.Location, &displayPage, &row.UpdatedAt, &row.HiddenFromHome,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(metadataJSON), &row.Metadata); err != nil {
		return nil, err
	}
	if displayPage.Valid {
		v := int(displayPage.Int64)
		row.DisplayPage = &v
	}
	return &row, nil
}

func (db *DB) DeviceIDsForFingerprint(userID int64, fingerprint string) ([]int64, error) {
	rows, err := db.Query(`
		SELECT dm.device_id
		FROM device_manga dm
		JOIN devices d ON d.id = dm.device_id
		WHERE d.user_id = ? AND dm.fingerprint = ?
		ORDER BY d.last_seen_at DESC, dm.device_id ASC
	`, userID, fingerprint)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (db *DB) HostedFingerprints() (map[int64]string, error) {
	rows, err := db.Query(`SELECT manga_id, fingerprint FROM manga_fingerprints`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]string)
	for rows.Next() {
		var id int64
		var fp string
		if err := rows.Scan(&id, &fp); err != nil {
			return nil, err
		}
		result[id] = fp
	}
	return result, rows.Err()
}

func (db *DB) UpsertDeviceMangaProgress(userID int64, dm *DeviceMangaRow, page int) error {
	return db.UpsertDeviceMangaProgressWithLocation(userID, dm, page, "")
}

func (db *DB) UpsertDeviceMangaProgressWithLocation(userID int64, dm *DeviceMangaRow, page int, location string) error {
	now := time.Now().UTC()
	_, err := db.Exec(`
		INSERT INTO lan_history (user_id, fingerprint, filename, page_count, page, location, read_at, display_page, hidden)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT(user_id, fingerprint) DO UPDATE SET
			filename = excluded.filename,
			page_count = excluded.page_count,
			page = excluded.page,
			location = CASE WHEN excluded.location != '' THEN excluded.location ELSE lan_history.location END,
			read_at = excluded.read_at,
			display_page = excluded.display_page,
			hidden = 0
	`, userID, dm.Fingerprint, dm.Filename, dm.PageCount, page, location, now, page)
	return err
}

func (db *DB) UpdateDeviceMangaPageCount(fingerprint string, pageCount int) error {
	if fingerprint == "" || pageCount <= 0 {
		return nil
	}
	_, err := db.Exec(`UPDATE device_manga SET page_count = ? WHERE fingerprint = ?`, pageCount, fingerprint)
	return err
}
