package lansync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"ohara/src/internal/db"
	"ohara/src/internal/media/manga"
)

type Client struct {
	HTTP           *http.Client
	Server         string
	Token          string
	OpenLANArchive func(int64) (*manga.Archive, error)
}

func (c *Client) Sync(ctx context.Context, database *db.DB, localUserID int64) error {
	var account struct {
		UserID      int64 `json:"userId"`
		DisplayPage bool  `json:"displayPage"`
	}
	if err := c.request(ctx, http.MethodGet, "/api/lan/account", nil, &account); err != nil {
		return err
	}
	if account.UserID < 1 {
		return fmt.Errorf("invalid remote Ohara account")
	}
	if err := database.BindLANAccount(c.Server, account.UserID); err != nil {
		return err
	}
	rows, err := database.LANSyncRows(localUserID)
	if err != nil {
		return err
	}
	for len(rows) > 0 {
		count := min(len(rows), BatchSize)
		batch := make([]db.LANChapter, count)
		for i, row := range rows[:count] {
			batch[i] = db.LANChapter{
				Fingerprint: filepath.Base(filepath.Dir(row.Path)),
				Filename:    filepath.Base(row.Path),
				PageCount:   row.PageCount,
			}
			if row.UpdatedAt != nil && row.Progress >= 0 && row.Progress < row.PageCount {
				batch[i].Progress = &db.ReadingProgress{Page: row.Progress, Location: row.Location, ReadAt: *row.UpdatedAt}
				if account.DisplayPage && c.OpenLANArchive != nil {
					if manga.FormatForPath(row.Path) == manga.FormatCBZ {
						if archive, err := c.OpenLANArchive(row.ID); err == nil {
							page := archive.DisplayPage(row.Progress)
							batch[i].DisplayPage = &page
							archive.Close()
						}
					} else {
						page := row.Progress
						batch[i].DisplayPage = &page
					}
				}
			}
		}
		var progress []*db.ReadingProgress
		if err := c.request(ctx, http.MethodPost, "/api/lan/sync", batch, &progress); err != nil {
			return err
		}
		if len(progress) != count {
			return fmt.Errorf("invalid remote LAN progress count")
		}
		for i, latest := range progress {
			if latest != nil && latest.Page >= 0 && latest.Page < rows[i].PageCount && !latest.ReadAt.IsZero() {
				if err := database.MergeMangaProgress(localUserID, rows[i].ID, latest); err != nil {
					return err
				}
			}
		}
		rows = rows[count:]
	}
	return nil
}

func (c *Client) request(ctx context.Context, method, path string, data, result any) error {
	var body io.Reader
	if data != nil {
		payload, err := json.Marshal(data)
		if err != nil {
			return err
		}
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Ohara %s returned %s", path, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(result)
}
