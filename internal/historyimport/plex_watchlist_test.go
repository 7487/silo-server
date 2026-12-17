package historyimport

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type recordedWatchlistTitle struct {
	userID    int
	profileID string
	title     WatchlistTitle
	addedAt   time.Time
}

type recordingWatchlistTitles struct {
	added    []recordedWatchlistTitle
	inserted bool
	err      error
}

func (r *recordingWatchlistTitles) AddWatchlistTitle(_ context.Context, userID int, profileID string, title WatchlistTitle, addedAt time.Time) (bool, error) {
	r.added = append(r.added, recordedWatchlistTitle{userID: userID, profileID: profileID, title: title, addedAt: addedAt})
	return r.inserted, r.err
}

func TestImportStoresPlexWatchlistTitleOutsideTheLibrary(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 12, 17, 12, 22, 0, time.UTC)
	titles := &recordingWatchlistTitles{inserted: true}
	summary := ExecutionSummary{}
	applier := runApplier{
		service: &Service{watchlistTitles: titles},
		run:     &Run{UserID: 42, ProfileID: "profile-1"},
		summary: &summary,
	}
	episodes := []importedEpisode{}
	applier.applyRecord(t.Context(), Record{
		Kind: KindMovie, Title: "Focker In-Law", Year: 2026,
		TMDBID: "1400336", IMDbID: "tt34966140", TVDBID: "367669",
		Watchlisted: true, UpdatedAt: at,
	}, nil, `no tmdb_id match for "1400336"`, &episodes)

	if summary.Fetched != 1 || summary.Matched != 1 || summary.Unmatched != 0 || summary.WatchlistAdded != 1 {
		t.Fatalf("summary = %+v, want fetched=1 matched=1 unmatched=0 watchlist_added=1", summary)
	}
	if len(titles.added) != 1 {
		t.Fatalf("added titles = %d, want 1", len(titles.added))
	}
	want := recordedWatchlistTitle{
		userID: 42, profileID: "profile-1", addedAt: at,
		title: WatchlistTitle{
			Kind: KindMovie, TMDBID: 1400336, IMDbID: "tt34966140", TVDBID: 367669,
			Title: "Focker In-Law", Year: 2026,
		},
	}
	if got := titles.added[0]; got != want {
		t.Fatalf("added title = %+v, want %+v", got, want)
	}
}

func TestImportDoesNotCountAnExistingWatchlistTitleAgain(t *testing.T) {
	t.Parallel()

	titles := &recordingWatchlistTitles{inserted: false}
	summary := ExecutionSummary{}
	applier := runApplier{
		service: &Service{watchlistTitles: titles},
		run:     &Run{UserID: 42, ProfileID: "profile-1"},
		summary: &summary,
	}
	episodes := []importedEpisode{}
	applier.applyRecord(t.Context(), Record{
		Kind: KindSeries, Title: "Einstein", TMDBID: "289566", Watchlisted: true,
	}, nil, `no tmdb_id match for "289566"`, &episodes)

	if summary.Fetched != 1 || summary.Matched != 1 || summary.Unmatched != 0 || summary.WatchlistAdded != 0 {
		t.Fatalf("summary = %+v, want one handled existing title", summary)
	}
}

func TestImportLeavesUnresolvedWatchlistTitlesUnmatched(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ name, tmdbID, reason string }{
		{"missing", "", `no tvdb_id match for "123"`},
		{"non-positive", "-1", `no tmdb_id match for "-1"`},
		{"malformed", "x", `no tmdb_id match for "x"`},
		{"outside database range", "2147483648", `no tmdb_id match for "2147483648"`},
		{"ambiguous", "123", `ambiguous tmdb_id match for "123" (2 rows)`},
		{"lookup failed", "123", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			titles := &recordingWatchlistTitles{inserted: true}
			summary := ExecutionSummary{}
			applier := runApplier{service: &Service{watchlistTitles: titles}, run: &Run{}, summary: &summary}
			episodes := []importedEpisode{}
			applier.applyRecord(t.Context(), Record{Kind: KindMovie, TMDBID: tt.tmdbID, Watchlisted: true}, nil, tt.reason, &episodes)

			if len(titles.added) != 0 {
				t.Fatalf("title writer calls = %d, want 0", len(titles.added))
			}
			if summary.Matched != 0 || summary.Unmatched != 1 || summary.WatchlistAdded != 0 {
				t.Fatalf("summary = %+v, want one unmatched title", summary)
			}
		})
	}
}

func TestImportReportsNonLibraryWatchlistWriteFailure(t *testing.T) {
	t.Parallel()

	titles := &recordingWatchlistTitles{err: errors.New("database unavailable")}
	summary := ExecutionSummary{}
	applier := runApplier{service: &Service{watchlistTitles: titles}, run: &Run{}, summary: &summary}
	episodes := []importedEpisode{}
	applier.applyRecord(t.Context(), Record{Kind: KindMovie, Title: "Example", TMDBID: "123", Watchlisted: true}, nil, `no tmdb_id match for "123"`, &episodes)

	if summary.Matched != 1 || summary.Unmatched != 0 || summary.WatchlistAdded != 0 {
		t.Fatalf("summary = %+v, want handled title with no watchlist addition", summary)
	}
	if len(summary.Warnings) != 1 || !strings.Contains(summary.Warnings[0], "database unavailable") {
		t.Fatalf("warnings = %v, want title writer failure", summary.Warnings)
	}
}

func TestUnmatchedSamplesDescribeImportIntents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		record Record
		want   []string
	}{
		{name: "watchlist without TMDB", record: Record{Kind: KindSeries, Title: "Department Q", TVDBID: "327217", Watchlisted: true}, want: []string{ImportIntentWatchlist}},
		{name: "history favorite and rating", record: Record{Kind: KindMovie, Title: "Example", Played: true, Favorite: true, Rating: 8}, want: []string{ImportIntentHistory, ImportIntentFavorites, ImportIntentRatings}},
		{name: "rating only", record: Record{Kind: KindMovie, Title: "Example", Rating: 7, NoWatchState: true}, want: []string{ImportIntentRatings}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := ExecutionSummary{}
			applier := runApplier{service: &Service{}, run: &Run{}, summary: &summary}
			episodes := []importedEpisode{}
			applier.applyRecord(t.Context(), tt.record, nil, "no catalog match", &episodes)

			if len(summary.UnmatchedSamples) != 1 {
				t.Fatalf("unmatched samples = %d, want 1", len(summary.UnmatchedSamples))
			}
			if got := summary.UnmatchedSamples[0].Intents; !slices.Equal(got, tt.want) {
				t.Fatalf("intents = %v, want %v", got, tt.want)
			}
			public := PublicRun(Run{UnmatchedSamples: summary.UnmatchedSamples})
			if got := public.UnmatchedSamples[0].Reason; !strings.Contains(got, ": No matching catalog item was imported.") {
				t.Fatalf("public reason = %q, want an intent label and sanitized reason", got)
			}
			if got := public.UnmatchedSamples[0].Intents; got != nil {
				t.Fatalf("public intents = %v, want nil", got)
			}
			if got := summary.UnmatchedSamples[0].Intents; !slices.Equal(got, tt.want) {
				t.Fatalf("stored intents changed to %v, want %v", got, tt.want)
			}
		})
	}
}

type staticWatchlistProvider struct {
	records []Record
}

func (p staticWatchlistProvider) Stream(_ context.Context, _ *StreamPosition, sink RecordSink) error {
	return sink(RecordBatch{Records: p.records})
}

func newPlexWatchlistImportTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("SILO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SILO_TEST_DATABASE_URL is not set")
	}
	ctx := trustLoopback(context.Background())
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse db config: %v", err)
	}
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`CREATE TEMP TABLE media_items (
			content_id text PRIMARY KEY,
			type text NOT NULL,
			title text NOT NULL,
			year integer,
			imdb_id text,
			tmdb_id text,
			tvdb_id text,
			status text NOT NULL DEFAULT 'matched'
		) ON COMMIT PRESERVE ROWS`,
		`CREATE TEMP TABLE user_watchlist (
			user_id integer NOT NULL,
			profile_id text NOT NULL,
			media_item_id text NOT NULL,
			added_at timestamptz NOT NULL DEFAULT now(),
			sort_index integer,
			promotion_source text,
			PRIMARY KEY (user_id, profile_id, media_item_id)
		) ON COMMIT PRESERVE ROWS`,
		`CREATE TEMP TABLE history_import_runs (
			id text PRIMARY KEY,
			user_id integer NOT NULL,
			profile_id text NOT NULL,
			source_type text NOT NULL,
			connection_mode text NOT NULL,
			status text NOT NULL,
			mapping_id integer,
			fetched integer NOT NULL DEFAULT 0,
			matched integer NOT NULL DEFAULT 0,
			unmatched integer NOT NULL DEFAULT 0,
			progress_updated integer NOT NULL DEFAULT 0,
			history_created integer NOT NULL DEFAULT 0,
			watchlist_added integer NOT NULL DEFAULT 0,
			favorites_imported integer NOT NULL DEFAULT 0,
			ratings_imported integer NOT NULL DEFAULT 0,
			skipped integer NOT NULL DEFAULT 0,
			warnings jsonb NOT NULL DEFAULT '[]'::jsonb,
			unmatched_samples jsonb NOT NULL DEFAULT '[]'::jsonb,
			error_message text,
			created_at timestamptz NOT NULL DEFAULT now(),
			started_at timestamptz,
			completed_at timestamptz,
			last_heartbeat_at timestamptz, checkpoint jsonb,
 claim_generation bigint NOT NULL DEFAULT 0, dispatch_version integer, dispatch_kind text NOT NULL DEFAULT 'admin', cancel_requested_at timestamptz,
 dispatch_source_id integer,dispatch_source_revision bigint,dispatch_mapping_id integer,dispatch_mapping_revision bigint,dispatch_external_user_id text
		) ON COMMIT PRESERVE ROWS`,
		`CREATE TEMP TABLE user_favorites (
			user_id integer NOT NULL,
			profile_id text NOT NULL,
			media_item_id text NOT NULL,
			added_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (user_id, profile_id, media_item_id)
		) ON COMMIT PRESERVE ROWS`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("create temp test table: %v", err)
		}
	}
	return pool
}
