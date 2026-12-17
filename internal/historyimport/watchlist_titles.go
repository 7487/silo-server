package historyimport

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WatchlistTitles stores watchlist entries for movies and series outside the
// local library.
type WatchlistTitles interface {
	AddWatchlistTitle(ctx context.Context, userID int, profileID string, title WatchlistTitle, addedAt time.Time) (bool, error)
}

// SetWatchlistTitles installs the store for imported watchlist titles outside
// the local library.
func (s *Service) SetWatchlistTitles(titles WatchlistTitles) {
	if s != nil {
		s.watchlistTitles = titles
	}
}

// addWatchlistTitle stores a watchlist movie or series the local catalog does
// not have. handled is false when the record has no usable TMDB identity or
// the title store is unavailable, so the caller can keep reporting it as
// unmatched.
func (s *Service) addWatchlistTitle(ctx context.Context, userID int, profileID string, record Record, reason string) (inserted, handled bool, err error) {
	if s.watchlistTitles == nil || !record.Watchlisted || (record.Kind != KindMovie && record.Kind != KindSeries) {
		return false, false, nil
	}
	// An ambiguous match or a failed lookup also leaves match nil.
	if !strings.HasPrefix(reason, noMatchReasonPrefix) {
		return false, false, nil
	}
	tmdbID := positiveProviderID(record.TMDBID)
	if tmdbID == 0 {
		return false, false, nil
	}
	title := WatchlistTitle{
		Kind: record.Kind, TMDBID: tmdbID, IMDbID: strings.TrimSpace(record.IMDbID), TVDBID: positiveProviderID(record.TVDBID),
		Title: record.Title, Year: record.Year,
	}
	inserted, err = s.watchlistTitles.AddWatchlistTitle(ctx, userID, profileID, title, record.UpdatedAt)
	if err != nil {
		return false, true, fmt.Errorf("watchlist import: add title %s %d: %w", title.Kind, title.TMDBID, err)
	}
	return inserted, true, nil
}

// watchlist_titles stores both numeric provider IDs as PostgreSQL integers.
func positiveProviderID(raw string) int {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
	if err != nil || id <= 0 {
		return 0
	}
	return int(id)
}

func recordImportIntents(record Record) []string {
	if record.Watchlisted {
		return []string{ImportIntentWatchlist}
	}
	intents := make([]string, 0, 3)
	if !record.NoWatchState {
		intents = append(intents, ImportIntentHistory)
	}
	if record.Favorite {
		intents = append(intents, ImportIntentFavorites)
	}
	if record.Rating > 0 {
		intents = append(intents, ImportIntentRatings)
	}
	if len(intents) == 0 {
		intents = append(intents, ImportIntentHistory)
	}
	return intents
}
