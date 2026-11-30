package handler

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"ohara/src/internal/db"
	"ohara/src/internal/media/manga"
)

func TestMangaInfoChapterScope(t *testing.T) {
	database, err := db.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	insert := func(path, series string, count int) int64 {
		t.Helper()
		id, err := database.InsertMangaWithMetadata(path, path, count, nil, series, &manga.Metadata{}, "")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := insert("Series 1.cbz", "Series", 3)
	second := insert("Series 2.cbz", "Series", 5)
	insert("Series empty.cbz", "Series", 0)
	moved := insert("Series 3.cbz", "Series", 8)
	if err := database.UpdateMangaFolder(moved, nil); err != nil {
		t.Fatal(err)
	}
	other := insert("Other 1.cbz", "Other", 7)
	record, err := database.GetMangaByID(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.UpdateMangaFolder(other, record.FolderID); err != nil {
		t.Fatal(err)
	}

	handler := MangaHandler{DB: database}
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/manga/%d/info", second), nil)
	req.SetPathValue("id", fmt.Sprint(second))
	response := httptest.NewRecorder()
	handler.HandleMangaInfo(response, req)
	var info MangaDetailResponse
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.Chapters) != 2 || info.Chapters[0].ID != first || info.Chapters[1].ID != second ||
		info.Chapters[0].PageCount != 3 {
		t.Fatalf("unexpected chapters: %+v", info.Chapters)
	}
}
