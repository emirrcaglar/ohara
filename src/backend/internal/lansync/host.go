package lansync

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"

	"ohara/src/internal/db"
	"ohara/src/internal/media/manga"
)

const BatchSize = 24

func fileFingerprint(ctx context.Context, database *db.DB, id int64, path string) (string, error) {
	before, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	size, modified := before.Size(), before.ModTime().UnixNano()
	cached, err := database.CachedFingerprint(id, size, modified)
	if err != nil || cached != "" {
		return cached, err
	}
	archive, err := manga.Open(path)
	if err != nil {
		return "", err
	}
	defer archive.Close()
	hash, err := archive.Fingerprint(ctx)
	if err != nil {
		return "", err
	}
	after, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !os.SameFile(before, after) || size != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return "", fmt.Errorf("archive changed while fingerprinting")
	}
	return hash, database.CacheFingerprint(id, size, modified, hash)
}

func Exchange(ctx context.Context, database *db.DB, userID int64, chapters []db.LANChapter) ([]*db.ReadingProgress, error) {
	hashes := make(map[int64]string)
	result := make([]*db.ReadingProgress, 0, len(chapters))
	for _, chapter := range chapters {
		id, err := findHostedChapter(ctx, database, userID, chapter, hashes)
		if err != nil {
			return nil, err
		}
		progress, err := database.ExchangeLANProgress(userID, id, chapter)
		if err != nil {
			return nil, err
		}
		result = append(result, progress)
	}
	return result, nil
}

func findHostedChapter(ctx context.Context, database *db.DB, userID int64, chapter db.LANChapter, hashes map[int64]string) (int64, error) {
	series, metadata := manga.ParseFilename(chapter.Filename)
	candidates, err := database.LANCandidates(userID, series, chapter.PageCount)
	if err != nil {
		return 0, err
	}
	// Keep copies with existing account progress first. Among unread copies,
	// prefer the parsed release before checking the verified page sequence.
	parsedMatch := func(row db.MangaRow) bool {
		return strings.EqualFold(row.SeriesTitle, series) && row.Metadata != nil &&
			reflect.DeepEqual(row.Metadata.Volume, metadata.Volume) &&
			reflect.DeepEqual(row.Metadata.Chapter, metadata.Chapter) &&
			strings.EqualFold(row.Metadata.Language, metadata.Language) &&
			strings.EqualFold(row.Metadata.Edition, metadata.Edition)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		return left.UpdatedAt == nil && right.UpdatedAt == nil && parsedMatch(left) && !parsedMatch(right)
	})
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		hash, cached := hashes[candidate.ID]
		if !cached {
			// An unreadable archive cannot be used as a match.
			hash, _ = fileFingerprint(ctx, database, candidate.ID, candidate.Path)
			hashes[candidate.ID] = hash
		}
		if hash == chapter.Fingerprint {
			return candidate.ID, nil
		}
	}
	return 0, ctx.Err()
}

// ReconcileUpload also handles chapters uploaded while the PC is turned off.
func ReconcileUpload(database *db.DB, id int64, path string, pageCount int) error {
	hasHistory, err := database.HasLANHistory(pageCount)
	if err != nil || !hasHistory {
		return err
	}
	hash, err := fileFingerprint(context.Background(), database, id, path)
	if err != nil {
		return err
	}
	return database.ReconcileLANHistory(id, hash)
}

// RecordAndReconcile always caches the hosted chapter's fingerprint so device catalogs
// deduplicate immediately, and migrates any matching LAN/device reading history.
func RecordAndReconcile(database *db.DB, id int64, path string) error {
	hash, err := fileFingerprint(context.Background(), database, id, path)
	if err != nil {
		return err
	}
	return database.ReconcileLANHistory(id, hash)
}
