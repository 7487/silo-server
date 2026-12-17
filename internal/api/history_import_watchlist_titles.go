package api

import (
	"context"
	"time"

	"github.com/Silo-Server/silo-server/internal/historyimport"
	"github.com/Silo-Server/silo-server/internal/watchsync"
)

// historyImportWatchlistTitleAdder is the narrow watch-provider title-store
// surface that history imports use.
type historyImportWatchlistTitleAdder interface {
	AddWatchlistTitle(ctx context.Context, userID int, profileID string, title watchsync.WatchlistTitle, addedAt time.Time, request bool) (bool, error)
}

type historyImportWatchlistTitles struct {
	titles historyImportWatchlistTitleAdder
}

var _ historyimport.WatchlistTitles = historyImportWatchlistTitles{}

func (w historyImportWatchlistTitles) AddWatchlistTitle(ctx context.Context, userID int, profileID string, title historyimport.WatchlistTitle, addedAt time.Time) (bool, error) {
	return w.titles.AddWatchlistTitle(ctx, userID, profileID, watchsync.WatchlistTitle{
		Kind: title.Kind, TMDBID: title.TMDBID, IMDbID: title.IMDbID, TVDBID: title.TVDBID,
		Title: title.Title, Year: title.Year,
	}, addedAt, false)
}
