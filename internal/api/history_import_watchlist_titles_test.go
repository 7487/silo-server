package api

import (
	"context"
	"testing"
	"time"

	"github.com/Silo-Server/silo-server/internal/historyimport"
	"github.com/Silo-Server/silo-server/internal/watchsync"
)

type recordedHistoryImportTitle struct {
	userID    int
	profileID string
	title     watchsync.WatchlistTitle
	addedAt   time.Time
	request   bool
}

type recordingHistoryImportTitleAdder struct {
	added []recordedHistoryImportTitle
}

func (r *recordingHistoryImportTitleAdder) AddWatchlistTitle(_ context.Context, userID int, profileID string, title watchsync.WatchlistTitle, addedAt time.Time, request bool) (bool, error) {
	r.added = append(r.added, recordedHistoryImportTitle{
		userID: userID, profileID: profileID, title: title, addedAt: addedAt, request: request,
	})
	return true, nil
}

func TestHistoryImportWatchlistTitlesUsesTheExistingTitleStore(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 12, 17, 12, 22, 0, time.UTC)
	recorder := &recordingHistoryImportTitleAdder{}
	adapter := historyImportWatchlistTitles{titles: recorder}
	inserted, err := adapter.AddWatchlistTitle(t.Context(), 42, "profile-1", historyimport.WatchlistTitle{
		Kind: historyimport.KindMovie, TMDBID: 1400336, IMDbID: "tt34966140", TVDBID: 367669,
		Title: "Focker In-Law", Year: 2026,
	}, at)
	if err != nil || !inserted {
		t.Fatalf("AddWatchlistTitle() = %v, %v, want inserted", inserted, err)
	}
	want := recordedHistoryImportTitle{
		userID: 42, profileID: "profile-1", addedAt: at,
		title: watchsync.WatchlistTitle{
			Kind: historyimport.KindMovie, TMDBID: 1400336, IMDbID: "tt34966140", TVDBID: 367669,
			Title: "Focker In-Law", Year: 2026,
		},
		request: false,
	}
	if len(recorder.added) != 1 || recorder.added[0] != want {
		t.Fatalf("added = %+v, want %+v", recorder.added, want)
	}
}
