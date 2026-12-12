package plexwatch

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sbondCo/Watcharr/config"
)

// Plex answers with both "guid" and "Guid": the lookup must read the tmdb id
// out of the second without tripping on the first.
func TestTmdbIdReadsGuidListBesideGuidString(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/library/metadata/1":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"guid":"plex://show/abc","Guid":[{"id":"imdb://tt1"},{"id":"tmdb://2734"}]}]}}`))
		case "/library/metadata/2":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"guid":"local://2"}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	s := NewService(nil, &config.ServerConfig{PLEX_HOST: srv.URL, PLEX_SYNC_TOKEN: "tok"}, nil, nil)
	r := &run{s: s, guids: map[string]int{}}

	if id, err := r.tmdbId("/library/metadata/1"); err != nil || id != 2734 {
		t.Fatalf("got %d, %v; want 2734", id, err)
	}
	if _, err := r.tmdbId("/library/metadata/2"); err != errGone {
		t.Fatalf("no tmdb id: got %v, want errGone", err)
	}
	if _, err := r.tmdbId("/library/metadata/3"); err != errGone {
		t.Fatalf("404: got %v, want errGone", err)
	}
}
