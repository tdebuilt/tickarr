// Package silowatch brings what Silo says was watched into Watcharr lists, on
// a schedule. It replaces the Plex sync (feature/plexwatch) for a household
// that moved from Plex to Silo; the rules of what a viewing changes are those
// of feature/watchsync, shared with it.
//
// The server holds one API key, of a Silo admin account, and the config ties
// each Watcharr user to its Silo source (SILO_SYNC_USERS):
//   - a profile of the key's own account: its progress is read, so an item
//     marked watched by hand counts as much as a play;
//   - another account: Silo answers 404 to another account's profile, so only
//     its completed plays are read, from the admin playback history. An item
//     that account marks watched by hand is not seen.
//
// Both are read from a watermark (the date of the last viewing written), minus
// an overlap: a play still running when a pass reads the history shows up
// later with an older date. Every write is idempotent, so reading a viewing
// twice costs a lookup, nothing more. Nothing is ever written back to Silo.
package silowatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sbondCo/Watcharr/config"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/feature/watchsync"
	"gorm.io/gorm"
)

// How often every configured user is synced.
const interval = 15 * time.Minute

// How far behind the watermark each pass reads again.
const overlap = 12 * time.Hour

var (
	ErrNotConfigured = errors.New("silo sync is not configured on this server")
	ErrRunning       = errors.New("a sync is already running for this user")
	// Something Silo no longer knows, never identified, or without a tmdb id:
	// skipped for good, the watermark moves past it.
	errGone = errors.New("not resolvable")
)

const createdBy = entity.ActivityCreatedBySiloSync

// Outcome of a user's last run.
type Status struct {
	LastRun time.Time `json:"lastRun,omitzero"`
	Error   string    `json:"error,omitempty"`
	watchsync.Counts
	// Viewings of things that cannot be matched to a tmdb id.
	Skipped int `json:"skipped"`
}

type Service struct {
	db *gorm.DB
	// The config as loaded at start: the sync settings are not edited from
	// the web ui.
	cfg *config.ServerConfig
	wp  watchsync.WatchedProvider
	ep  watchsync.EpisodeProvider

	mu      sync.Mutex
	running map[string]bool
	status  map[string]Status
	// Silo ids already resolved, across runs: an id always names the same
	// title. Guarded by mu.
	refs map[string]ref
}

func NewService(db *gorm.DB, cfg *config.ServerConfig, wp watchsync.WatchedProvider, ep watchsync.EpisodeProvider) *Service {
	return &Service{
		db:      db,
		cfg:     cfg,
		wp:      wp,
		ep:      ep,
		running: map[string]bool{},
		status:  map[string]Status{},
		refs:    map[string]ref{},
	}
}

func (s *Service) Configured() bool {
	return s.cfg.SILO_HOST != "" && s.cfg.SILO_SYNC_API_KEY != "" && len(s.cfg.SILO_SYNC_USERS) > 0
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

// Replaced in tests.
var sleep = time.Sleep

// GET on Silo, as the key's account and, when given, one of its profiles.
// Silo answers 429 to bursts: wait as it asks, a few times. A 404 is errGone.
func (s *Service) get(path string, profile string, out any) error {
	route := strings.SplitN(path, "?", 2)[0]
	for range 6 {
		req, err := http.NewRequest("GET", strings.TrimRight(s.cfg.SILO_HOST, "/")+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+s.cfg.SILO_SYNC_API_KEY)
		if profile != "" {
			req.Header.Set("X-Profile-Id", profile)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		switch resp.StatusCode {
		case http.StatusOK:
			return json.Unmarshal(body, out)
		case http.StatusNotFound:
			return errGone
		case http.StatusTooManyRequests:
			wait, err := strconv.Atoi(resp.Header.Get("Retry-After"))
			if err != nil || wait < 1 || wait > 60 {
				wait = 5
			}
			sleep(time.Duration(wait) * time.Second)
		default:
			// The route only: the host is of no use to whoever reads this.
			return fmt.Errorf("silo answered %d on %s", resp.StatusCode, route)
		}
	}
	return fmt.Errorf("silo kept answering 429 on %s", route)
}

type page struct {
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

// One thing seen, with Silo's id for it.
type viewing struct {
	id string
	at time.Time
}

// Completed items of a profile of the key's account, updated since `since`.
// Silo lists them newest first.
func (s *Service) progress(profile string, since time.Time) ([]viewing, error) {
	var out []viewing
	cursor := ""
	for {
		q := url.Values{"status": {"completed"}, "limit": {"200"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var r struct {
			Items []struct {
				MediaItemID string    `json:"media_item_id"`
				Completed   bool      `json:"completed"`
				UpdatedAt   time.Time `json:"updated_at"`
			} `json:"items"`
			Page page `json:"page"`
		}
		if err := s.get("/api/v2/progress?"+q.Encode(), profile, &r); err != nil {
			return nil, err
		}
		for _, it := range r.Items {
			if it.UpdatedAt.Before(since) {
				return out, nil
			}
			if it.Completed {
				out = append(out, viewing{it.MediaItemID, it.UpdatedAt})
			}
		}
		if !r.Page.HasMore || r.Page.NextCursor == "" {
			return out, nil
		}
		cursor = r.Page.NextCursor
	}
}

// Completed plays of another account, ended since `since`.
func (s *Service) history(user string, since time.Time) ([]viewing, error) {
	var out []viewing
	cursor := ""
	for {
		q := url.Values{
			"user_id":     {user},
			"completed":   {"true"},
			"ended_after": {since.UTC().Format(time.RFC3339)},
			"limit":       {"200"},
		}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var r struct {
			Items []struct {
				MediaItemID string     `json:"media_item_id"`
				Completed   bool       `json:"completed"`
				StartedAt   time.Time  `json:"started_at"`
				EndedAt     *time.Time `json:"ended_at"`
			} `json:"items"`
			Page page `json:"page"`
		}
		if err := s.get("/api/v2/admin/playback-history?"+q.Encode(), "", &r); err != nil {
			return nil, err
		}
		for _, it := range r.Items {
			at := it.StartedAt
			if it.EndedAt != nil {
				at = *it.EndedAt
			}
			// Belt and braces: the filter is a query parameter.
			if it.Completed && !at.Before(since) {
				out = append(out, viewing{it.MediaItemID, at})
			}
		}
		if !r.Page.HasMore || r.Page.NextCursor == "" {
			return out, nil
		}
		cursor = r.Page.NextCursor
	}
}

// What a Silo id names, in tmdb terms. Zero tmdb: nothing to write.
type ref struct {
	movie   bool
	tmdb    int
	season  int
	episode int
}

var (
	reMovie   = regexp.MustCompile(`^movie-tmdb-(\d+)$`)
	reEpisode = regexp.MustCompile(`^episode-tvdb-(\d+)-(\d+)-(\d+)$`)
)

// Silo sends some ids as strings, others as numbers.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	str := strings.Trim(string(b), `"`)
	if str == "" || str == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.Atoi(str)
	if err != nil {
		// Not a number (an imdb-like id...): no usable id.
		*f = 0
		return nil
	}
	*f = flexInt(n)
	return nil
}

type catalogItem struct {
	Type          string   `json:"type"`
	TmdbID        flexInt  `json:"tmdb_id"`
	SeriesID      string   `json:"series_id"`
	SeasonNumber  *flexInt `json:"season_number"`
	EpisodeNumber *flexInt `json:"episode_number"`
}

func (s *Service) cached(id string) (ref, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.refs[id]
	return r, ok
}

func (s *Service) remember(id string, r ref) {
	s.mu.Lock()
	s.refs[id] = r
	s.mu.Unlock()
}

// Resolve a media item id. Identified items carry their ids in the name
// (movie-tmdb-N, episode-tvdb-SERIES-S-E); items first seen unidentified keep a
// numeric id and are asked to the catalog; local-... were never identified.
func (s *Service) resolve(id string) (ref, error) {
	if r, ok := s.cached(id); ok {
		if r.tmdb == 0 {
			return r, errGone
		}
		return r, nil
	}
	r, err := s.lookup(id)
	if err != nil && !errors.Is(err, errGone) {
		// A passing failure: not cached, retried next time.
		return r, err
	}
	s.remember(id, r)
	if r.tmdb == 0 {
		return r, errGone
	}
	return r, nil
}

// Silo answers 422 to a catalog lookup made without a profile: they are made
// as the first configured profile of the key's account (the catalog is the
// same for every profile).
func (s *Service) catalogProfile() (string, error) {
	names := make([]string, 0, len(s.cfg.SILO_SYNC_USERS))
	for n := range s.cfg.SILO_SYNC_USERS {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if p := s.cfg.SILO_SYNC_USERS[n].ProfileID; p != "" {
			return p, nil
		}
	}
	return "", errors.New("catalog lookups need a profile: set ProfileID for one user in SILO_SYNC_USERS")
}

func (s *Service) catalog(id string, out *catalogItem) error {
	profile, err := s.catalogProfile()
	if err != nil {
		return err
	}
	return s.get("/api/v2/catalog/items/"+url.PathEscape(id), profile, out)
}

func (s *Service) lookup(id string) (ref, error) {
	if m := reMovie.FindStringSubmatch(id); m != nil {
		n, _ := strconv.Atoi(m[1])
		return ref{movie: true, tmdb: n}, nil
	}
	if m := reEpisode.FindStringSubmatch(id); m != nil {
		show, err := s.series("series-tvdb-" + m[1])
		if err != nil {
			return ref{}, err
		}
		se, _ := strconv.Atoi(m[2])
		ep, _ := strconv.Atoi(m[3])
		return ref{tmdb: show, season: se, episode: ep}, nil
	}
	if strings.HasPrefix(id, "local-") {
		return ref{}, errGone
	}
	var it catalogItem
	if err := s.catalog(id, &it); err != nil {
		return ref{}, err
	}
	switch it.Type {
	case "movie":
		return ref{movie: true, tmdb: int(it.TmdbID)}, nil
	case "episode":
		if it.SeriesID == "" || it.SeasonNumber == nil || it.EpisodeNumber == nil {
			return ref{}, errGone
		}
		show, err := s.series(it.SeriesID)
		if err != nil {
			return ref{}, err
		}
		return ref{tmdb: show, season: int(*it.SeasonNumber), episode: int(*it.EpisodeNumber)}, nil
	}
	// Music, clips...: not ours.
	return ref{}, errGone
}

// The tmdb id of a series, from its Silo id. Silo keys series on tvdb.
func (s *Service) series(id string) (int, error) {
	if n, ok := strings.CutPrefix(id, "series-tmdb-"); ok {
		v, err := strconv.Atoi(n)
		if err != nil {
			return 0, errGone
		}
		return v, nil
	}
	if r, ok := s.cached(id); ok {
		if r.tmdb == 0 {
			return 0, errGone
		}
		return r.tmdb, nil
	}
	var it catalogItem
	err := s.catalog(id, &it)
	if err != nil && !errors.Is(err, errGone) {
		return 0, err
	}
	s.remember(id, ref{tmdb: int(it.TmdbID)})
	if it.TmdbID == 0 {
		return 0, errGone
	}
	return int(it.TmdbID), nil
}

func (s *Service) Status(username string) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status[username]
}

// Sync one configured user now. Only one run per user at a time.
func (s *Service) SyncUser(username string) (Status, error) {
	if !s.Configured() {
		return Status{}, ErrNotConfigured
	}
	s.mu.Lock()
	if s.running[username] {
		s.mu.Unlock()
		return Status{}, ErrRunning
	}
	s.running[username] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.running, username)
		s.mu.Unlock()
	}()

	st, err := s.syncUser(username)
	st.LastRun = time.Now()
	if err != nil {
		st.Error = err.Error()
		slog.Error("silowatch: sync failed", "user", username, "error", err)
	} else {
		slog.Info("silowatch: sync done", "user", username,
			"movies", st.Movies, "shows", st.Shows, "episodes", st.Episodes, "skipped", st.Skipped)
	}
	s.mu.Lock()
	s.status[username] = st
	s.mu.Unlock()
	return st, err
}

func (s *Service) syncUser(username string) (st Status, err error) {
	src, ok := s.cfg.SILO_SYNC_USERS[username]
	if !ok || (src.ProfileID == "") == (src.UserID == "") {
		return st, fmt.Errorf("SILO_SYNC_USERS[%s] needs exactly one of ProfileID and UserID", username)
	}
	var u entity.User
	if res := s.db.Select("id", "silo_sync_watermark").Where("username = ?", username).Take(&u); res.Error != nil {
		return st, fmt.Errorf("watcharr user %s: %w", username, res.Error)
	}

	since := time.UnixMilli(u.SiloSyncWatermark).Add(-overlap)
	if u.SiloSyncWatermark == 0 || src.Since.After(since) {
		since = src.Since
	}
	var seen []viewing
	if src.ProfileID != "" {
		seen, err = s.progress(src.ProfileID, since)
	} else {
		seen, err = s.history(src.UserID, since)
	}
	if err != nil {
		return st, err
	}
	// Oldest first, so the watermark only ever stands behind what is written.
	sort.SliceStable(seen, func(i, j int) bool { return seen[i].at.Before(seen[j].at) })

	w := watchsync.NewWriter(s.db, s.wp, s.ep, u.ID, createdBy)
	defer func() { st.Counts = w.Counts }()
	wm := u.SiloSyncWatermark
	var failed error
	for _, v := range seen {
		err := s.apply(w, v)
		if errors.Is(err, errGone) {
			st.Skipped++
		} else if err != nil {
			// A passing failure (silo or tmdb unreachable...): stop here, the
			// watermark stays before this viewing and the next run retries it.
			failed = fmt.Errorf("%s: %w", v.id, err)
			break
		}
		if ms := v.at.UnixMilli(); ms > wm {
			wm = ms
		}
	}
	if wm != u.SiloSyncWatermark {
		if res := s.db.Model(&entity.User{}).Where("id = ?", u.ID).
			Update("silo_sync_watermark", wm); res.Error != nil {
			return st, res.Error
		}
	}
	return st, failed
}

func (s *Service) apply(w *watchsync.Writer, v viewing) error {
	r, err := s.resolve(v.id)
	if err != nil {
		return err
	}
	if r.movie {
		return w.Movie(r.tmdb, v.at)
	}
	return w.Episode(r.tmdb, r.season, r.episode, v.at)
}

// Sync every configured user, in a stable order.
func (s *Service) SyncAll() error {
	names := make([]string, 0, len(s.cfg.SILO_SYNC_USERS))
	for n := range s.cfg.SILO_SYNC_USERS {
		names = append(names, n)
	}
	sort.Strings(names)
	var failed []string
	for _, n := range names {
		if _, err := s.SyncUser(n); err != nil && !errors.Is(err, ErrRunning) {
			failed = append(failed, fmt.Sprintf("%s: %s", n, err))
		}
	}
	if len(failed) > 0 {
		return errors.New(strings.Join(failed, "; "))
	}
	return nil
}

// Run SyncAll on a schedule. A silent sync is indistinguishable from one
// with nothing new, so each pass reports to an optional push url (an
// Uptime Kuma push monitor): up when it went through, down with the reason
// otherwise. The url carries a secret token - it is never logged.
func (s *Service) Start() {
	go func() {
		// Leave the server a minute to settle after a start.
		time.Sleep(time.Minute)
		for {
			if s.Configured() {
				s.push(s.SyncAll())
			}
			time.Sleep(interval)
		}
	}()
}

func (s *Service) push(runErr error) {
	if s.cfg.SILO_SYNC_PUSH_URL == "" {
		return
	}
	u, err := url.Parse(s.cfg.SILO_SYNC_PUSH_URL)
	if err != nil {
		slog.Error("silowatch: push url does not parse")
		return
	}
	q := u.Query()
	if runErr != nil {
		q.Set("status", "down")
		msg := runErr.Error()
		if len(msg) > 180 {
			msg = msg[:180]
		}
		q.Set("msg", msg)
	} else {
		q.Set("status", "up")
		q.Set("msg", "OK")
	}
	u.RawQuery = q.Encode()
	resp, err := httpClient.Get(u.String())
	if err != nil {
		slog.Error("silowatch: push failed")
		return
	}
	resp.Body.Close()
}
