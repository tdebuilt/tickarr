package silowatch

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sbondCo/Watcharr/config"
)

func newTestService(t *testing.T, h http.HandlerFunc) *Service {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	sleep = func(time.Duration) {}
	return NewService(nil, &config.ServerConfig{
		SILO_HOST:         srv.URL,
		SILO_SYNC_API_KEY: "key",
		SILO_SYNC_USERS: map[string]config.SiloSyncUser{
			"b": {UserID: "2"},
			"a": {ProfileID: "p1"},
		},
	}, nil, nil)
}

// Ids carrying their tmdb or tvdb ids resolve without the catalog, except for
// the series; numeric ids go through the catalog; local- ids are skipped.
func TestResolve(t *testing.T) {
	calls := map[string]int{}
	s := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// Silo refuses a catalog lookup without a profile.
		if r.Header.Get("X-Profile-Id") != "p1" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		calls[r.URL.Path]++
		switch r.URL.Path {
		case "/api/v2/catalog/items/series-tvdb-426606":
			w.Write([]byte(`{"type":"series","tmdb_id":"213375","tvdb_id":"426606"}`))
		case "/api/v2/catalog/items/series-tvdb-375921":
			w.Write([]byte(`{"type":"series","tmdb_id":95396}`))
		case "/api/v2/catalog/items/151139471528568849":
			w.Write([]byte(`{"type":"episode","tmdb_id":"7369343","series_id":"series-tvdb-375921","season_number":3,"episode_number":5}`))
		case "/api/v2/catalog/items/42":
			w.Write([]byte(`{"type":"movie","tmdb_id":"550"}`))
		case "/api/v2/catalog/items/43":
			w.Write([]byte(`{"type":"movie","tmdb_id":null}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	cases := []struct {
		id   string
		want ref
		gone bool
	}{
		{"movie-tmdb-1061474", ref{movie: true, tmdb: 1061474}, false},
		{"episode-tvdb-426606-1-2", ref{tmdb: 213375, season: 1, episode: 2}, false},
		{"episode-tvdb-426606-1-3", ref{tmdb: 213375, season: 1, episode: 3}, false},
		{"151139471528568849", ref{tmdb: 95396, season: 3, episode: 5}, false},
		{"42", ref{movie: true, tmdb: 550}, false},
		{"43", ref{}, true},
		{"404", ref{}, true},
		{"local-a99b0bb6ef8824912a4742817d24", ref{}, true},
	}
	for _, c := range cases {
		got, err := s.resolve(c.id)
		if c.gone {
			if !errors.Is(err, errGone) {
				t.Errorf("%s: got %v, %v; want errGone", c.id, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.id, got, err, c.want)
		}
	}
	// The series is asked once, and a second resolve of anything is cached.
	if n := calls["/api/v2/catalog/items/series-tvdb-426606"]; n != 1 {
		t.Errorf("series asked %d times, want 1", n)
	}
	s.resolve("42")
	if n := calls["/api/v2/catalog/items/42"]; n != 1 {
		t.Errorf("movie asked %d times, want 1", n)
	}
}

// A 429 is waited out and retried; a passing failure is not cached.
func TestRetryAndNoCacheOnFailure(t *testing.T) {
	n := 0
	s := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		switch {
		case n == 1:
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
		case n == 2:
			w.Write([]byte(`{"type":"movie","tmdb_id":"550"}`))
		case n == 3:
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.Write([]byte(`{"type":"movie","tmdb_id":"551"}`))
		}
	})
	if got, err := s.resolve("1"); err != nil || got.tmdb != 550 {
		t.Fatalf("after 429: got %+v, %v", got, err)
	}
	if _, err := s.resolve("2"); err == nil || errors.Is(err, errGone) {
		t.Fatalf("502: got %v, want a passing error", err)
	}
	if got, err := s.resolve("2"); err != nil || got.tmdb != 551 {
		t.Fatalf("retry after 502: got %+v, %v", got, err)
	}
}

// Progress is listed newest first: reading stops at the first item older than
// `since`, across pages, and the profile is sent.
func TestProgressStopsAtSince(t *testing.T) {
	s := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Profile-Id") != "p1" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("cursor") == "" {
			w.Write([]byte(`{"items":[
				{"media_item_id":"movie-tmdb-3","completed":true,"updated_at":"2026-11-18T20:00:00.000Z"},
				{"media_item_id":"movie-tmdb-2","completed":true,"updated_at":"2026-11-17T20:00:00.000Z"}],
				"page":{"next_cursor":"c2","has_more":true}}`))
			return
		}
		w.Write([]byte(`{"items":[
			{"media_item_id":"movie-tmdb-1","completed":true,"updated_at":"2026-11-10T20:00:00.000Z"},
			{"media_item_id":"movie-tmdb-0","completed":true,"updated_at":"2026-11-01T20:00:00.000Z"}],
			"page":{"next_cursor":"c3","has_more":true}}`))
	})
	got, err := s.progress("p1", time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].id != "movie-tmdb-1" {
		t.Fatalf("got %+v", got)
	}
}
