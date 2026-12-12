// Package plexwatch brings what a Plex account has watched into a Watcharr
// list, on a schedule, for users of any type.
//
// Upstream has a Plex sync, but it cannot serve a local account: it runs on
// the token a user gets by signing in through Plex, so it is reserved to Plex
// users - and a local user has no way to link one. It also reads library
// state rather than history, which forces its choices: a show is taken only
// once every episode in the library is seen, and then marked FINISHED - the
// status nothing ever moves a show out of when a new season airs.
//
// Here the server holds one token (the owner's, set by the admin) and each
// user picks which Plex account is theirs. What is read is the account's
// watch HISTORY, oldest first, from a watermark: every run only sees what was
// watched since the last one, one event per episode or movie, with its date.
//
// What a viewing changes in the list is decided by feature/watchsync, shared
// with the Silo sync. Nothing is ever written back to Plex.
//
// ⚠ History only records PLAYS. An item marked watched by hand in Plex leaves
// no event there, only its library state (viewCount, lastViewedAt) - and that
// state can only be read for the account the token belongs to: the owner,
// account 1 on every Plex server. For that account a second pass reads the
// library state, again from a watermark of its own, so an episode unticked in
// Watcharr is not ticked back every 15 minutes - only when Plex sees it again.
package plexwatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sbondCo/Watcharr/config"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/feature/watchsync"
	"gorm.io/gorm"
)

// How often every linked user is synced.
const interval = 15 * time.Minute

var (
	ErrNotConfigured = errors.New("plex sync is not configured on this server")
	ErrRunning       = errors.New("a sync is already running for this user")
	// Something Plex no longer knows (removed from the library) or that has no
	// tmdb id: skipped for good, the watermark moves past it.
	errGone = errors.New("not resolvable")
)

type WatchedProvider = watchsync.WatchedProvider
type EpisodeProvider = watchsync.EpisodeProvider

const createdBy = entity.ActivityCreatedByPlexSync

type Account struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Outcome of a user's last run.
type Status struct {
	LastRun time.Time `json:"lastRun,omitzero"`
	Error   string    `json:"error,omitempty"`
	watchsync.Counts
	// Views of things Plex no longer has, or without a tmdb id.
	Skipped int `json:"skipped"`
}

type Service struct {
	db  *gorm.DB
	cfg *config.ServerConfig
	wp  WatchedProvider
	ep  EpisodeProvider

	mu      sync.Mutex
	running map[uint]bool
	status  map[uint]Status
}

func NewService(db *gorm.DB, cfg *config.ServerConfig, wp WatchedProvider, ep EpisodeProvider) *Service {
	return &Service{
		db:      db,
		cfg:     cfg,
		wp:      wp,
		ep:      ep,
		running: map[uint]bool{},
		status:  map[uint]Status{},
	}
}

func (s *Service) Configured() bool {
	return s.cfg.PLEX_HOST != "" && s.cfg.PLEX_SYNC_TOKEN != ""
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// GET on the Plex server. A 404 is errGone: the item has left the library.
func (s *Service) get(path string, out any) error {
	req, err := http.NewRequest("GET", strings.TrimRight(s.cfg.PLEX_HOST, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Token", s.cfg.PLEX_SYNC_TOKEN)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errGone
	}
	if resp.StatusCode != http.StatusOK {
		// The path only, never the url: it would not carry the token (it is a
		// header), but the host is of no use to whoever reads this.
		return fmt.Errorf("plex answered %d on %s", resp.StatusCode, strings.SplitN(path, "?", 2)[0])
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// The server's accounts: its owner and the managed or home users. Plex lists
// every id it has ever handed out, most of them nameless - those are dropped.
func (s *Service) Accounts() ([]Account, error) {
	if !s.Configured() {
		return nil, ErrNotConfigured
	}
	var r struct {
		MediaContainer struct {
			Account []Account `json:"Account"`
		} `json:"MediaContainer"`
	}
	if err := s.get("/accounts", &r); err != nil {
		return nil, err
	}
	out := []Account{}
	for _, a := range r.MediaContainer.Account {
		if strings.TrimSpace(a.Name) != "" {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *Service) Status(userId uint) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status[userId]
}

func (s *Service) IsRunning(userId uint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[userId]
}

// Link a user to a Plex account (0 unlinks). Changing account restarts the
// history from the beginning.
func (s *Service) SetAccount(userId uint, accountId int) error {
	var u entity.User
	if res := s.db.Select("id", "plex_sync_account").Take(&u, userId); res.Error != nil {
		return res.Error
	}
	if u.PlexSyncAccount == accountId {
		return nil
	}
	if res := s.db.Model(&entity.User{}).Where("id = ?", userId).Updates(map[string]any{
		"plex_sync_account":         accountId,
		"plex_sync_watermark":       0,
		"plex_sync_state_watermark": 0,
	}); res.Error != nil {
		return res.Error
	}
	s.mu.Lock()
	delete(s.status, userId)
	s.mu.Unlock()
	return nil
}

type historyEntry struct {
	Type           string `json:"type"`
	Key            string `json:"key"`
	GrandparentKey string `json:"grandparentKey"`
	Title          string `json:"title"`
	ShowTitle      string `json:"grandparentTitle"`
	ParentIndex    int    `json:"parentIndex"`
	Index          int    `json:"index"`
	ViewedAt       int64  `json:"viewedAt"`
}

// Sync one user now. Only one run per user at a time.
func (s *Service) SyncUser(userId uint) (Status, error) {
	if !s.Configured() {
		return Status{}, ErrNotConfigured
	}
	s.mu.Lock()
	if s.running[userId] {
		s.mu.Unlock()
		return Status{}, ErrRunning
	}
	s.running[userId] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.running, userId)
		s.mu.Unlock()
	}()

	st, err := s.syncUser(userId)
	st.LastRun = time.Now()
	if err != nil {
		st.Error = err.Error()
		slog.Error("plexwatch: sync failed", "user_id", userId, "error", err)
	} else {
		slog.Info("plexwatch: sync done", "user_id", userId,
			"movies", st.Movies, "shows", st.Shows, "episodes", st.Episodes, "skipped", st.Skipped)
	}
	s.mu.Lock()
	s.status[userId] = st
	s.mu.Unlock()
	return st, err
}

func (s *Service) syncUser(userId uint) (st Status, err error) {
	var u entity.User
	if res := s.db.Select("id", "plex_sync_account", "plex_sync_watermark", "plex_sync_state_watermark").Take(&u, userId); res.Error != nil {
		return st, res.Error
	}
	if u.PlexSyncAccount == 0 {
		return st, nil
	}

	// Plex reads `viewedAt>=N` as "at or after": asking from the second after
	// the watermark keeps the last event read from coming back on every run.
	// Two views of one account in the same second is the only thing this can
	// miss.
	q := url.Values{}
	q.Set("accountID", strconv.Itoa(u.PlexSyncAccount))
	q.Set("sort", "viewedAt:asc")
	q.Set("viewedAt>", strconv.FormatInt(u.PlexSyncWatermark+1, 10))
	var h struct {
		MediaContainer struct {
			Metadata []historyEntry `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := s.get("/status/sessions/history/all?"+q.Encode(), &h); err != nil {
		return st, err
	}

	run := &run{s: s, userId: userId, st: &st, guids: map[string]int{}, w: watchsync.NewWriter(s.db, s.wp, s.ep, userId, createdBy)}
	// Whatever happens below, the counts say what was written.
	defer func() { st.Counts = run.w.Counts }()
	wm := u.PlexSyncWatermark
	var failed error
	for _, e := range h.MediaContainer.Metadata {
		// Belt and braces: the filter is a query parameter Plex could ignore.
		if e.ViewedAt <= u.PlexSyncWatermark {
			continue
		}
		if err := run.apply(e); err != nil {
			if errors.Is(err, errGone) {
				st.Skipped++
			} else {
				// A passing failure (plex or tmdb unreachable...): stop here and
				// keep the watermark before this event, so the next run retries it.
				failed = fmt.Errorf("%s: %w", e.label(), err)
				break
			}
		}
		wm = e.ViewedAt
	}
	if wm != u.PlexSyncWatermark {
		if res := s.db.Model(&entity.User{}).Where("id = ?", userId).
			Update("plex_sync_watermark", wm); res.Error != nil {
			return st, res.Error
		}
	}
	if failed != nil {
		return st, failed
	}
	if u.PlexSyncAccount == ownerAccount {
		return st, run.library(u.PlexSyncStateWatermark)
	}
	return st, nil
}

// The server owner's account id, on every Plex server - the one whose library
// state the token reads.
const ownerAccount = 1

type libraryItem struct {
	Type           string `json:"type"`
	Key            string `json:"key"`
	GrandparentKey string `json:"grandparentKey"`
	Title          string `json:"title"`
	ShowTitle      string `json:"grandparentTitle"`
	ParentIndex    int    `json:"parentIndex"`
	Index          int    `json:"index"`
	ViewCount      int    `json:"viewCount"`
	LastViewedAt   int64  `json:"lastViewedAt"`
}

// Second pass, owner only: what the library says is watched, since the state
// watermark. An item seen without a date (marked long ago, before Plex kept
// one) is taken on the first pass only.
func (r *run) library(since int64) error {
	var libs struct {
		MediaContainer struct {
			Directory []struct {
				Key  string `json:"key"`
				Type string `json:"type"`
			} `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := r.s.get("/library/sections", &libs); err != nil {
		return err
	}
	wm := since
	for _, l := range libs.MediaContainer.Directory {
		// type=1: movies, type=4: every episode of a show library at once.
		kind := map[string]string{"movie": "1", "show": "4"}[l.Type]
		if kind == "" {
			continue
		}
		var items struct {
			MediaContainer struct {
				Metadata []libraryItem `json:"Metadata"`
			} `json:"MediaContainer"`
		}
		if err := r.s.get("/library/sections/"+l.Key+"/all?type="+kind, &items); err != nil {
			return err
		}
		for _, it := range items.MediaContainer.Metadata {
			if it.ViewCount <= 0 {
				continue
			}
			if it.LastViewedAt <= since && !(since == 0 && it.LastViewedAt == 0) {
				continue
			}
			e := historyEntry{
				Type:           it.Type,
				Key:            it.Key,
				GrandparentKey: it.GrandparentKey,
				Title:          it.Title,
				ShowTitle:      it.ShowTitle,
				ParentIndex:    it.ParentIndex,
				Index:          it.Index,
				ViewedAt:       it.LastViewedAt,
			}
			if err := r.apply(e); err != nil {
				if errors.Is(err, errGone) {
					r.st.Skipped++
					continue
				}
				// Items do not come in date order here: keep the old watermark
				// and let the next run go over all of it again - every step is
				// idempotent, only its cost is repeated.
				return fmt.Errorf("%s: %w", e.label(), err)
			}
			if it.LastViewedAt > wm {
				wm = it.LastViewedAt
			}
		}
	}
	if wm != since {
		if res := r.s.db.Model(&entity.User{}).Where("id = ?", r.userId).
			Update("plex_sync_state_watermark", wm); res.Error != nil {
			return res.Error
		}
	}
	return nil
}

func (e historyEntry) label() string {
	if e.Type == "episode" {
		return fmt.Sprintf("%s S%dE%d", e.ShowTitle, e.ParentIndex, e.Index)
	}
	return e.Title
}

// State of one run: Plex lookups are cached, the writer caches shows.
type run struct {
	s      *Service
	userId uint
	st     *Status
	guids  map[string]int
	w      *watchsync.Writer
}

// The tmdb id of a Plex item, 0 cached for "none".
func (r *run) tmdbId(key string) (int, error) {
	if id, ok := r.guids[key]; ok {
		if id == 0 {
			return 0, errGone
		}
		return id, nil
	}
	var m struct {
		MediaContainer struct {
			Metadata []struct {
				// ⚠ Plex sends both "guid" (its own id, a string) and "Guid"
				// (the external ids, a list). encoding/json matches keys without
				// regard to case when no field is an exact match, so without this
				// field "guid" lands in Guid and the whole decode fails.
				PlexGUID string `json:"guid"`
				Guid     []struct {
					ID string `json:"id"`
				} `json:"Guid"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	err := r.s.get(key+"?includeGuids=1", &m)
	if errors.Is(err, errGone) {
		r.guids[key] = 0
		return 0, errGone
	}
	if err != nil {
		return 0, err
	}
	id := 0
	if len(m.MediaContainer.Metadata) > 0 {
		for _, g := range m.MediaContainer.Metadata[0].Guid {
			if n, ok := strings.CutPrefix(g.ID, "tmdb://"); ok {
				id, _ = strconv.Atoi(n)
				break
			}
		}
	}
	r.guids[key] = id
	if id == 0 {
		return 0, errGone
	}
	return id, nil
}

func (r *run) apply(e historyEntry) error {
	// No date (an item marked watched before Plex kept one): the zero time,
	// which AddWatched reads as "now" - never 1970.
	var seen time.Time
	if e.ViewedAt > 0 {
		seen = time.Unix(e.ViewedAt, 0)
	}
	switch e.Type {
	case "movie":
		id, err := r.tmdbId(e.Key)
		if err != nil {
			return err
		}
		return r.w.Movie(id, seen)
	case "episode":
		if e.GrandparentKey == "" {
			return errGone
		}
		id, err := r.tmdbId(e.GrandparentKey)
		if err != nil {
			return err
		}
		return r.w.Episode(id, e.ParentIndex, e.Index, seen)
	}
	// Music, photos, clips: not ours.
	return errGone
}

// Sync every linked user.
func (s *Service) SyncAll() error {
	var users []entity.User
	if res := s.db.Select("id").Where("plex_sync_account > 0").Find(&users); res.Error != nil {
		return res.Error
	}
	var failed []string
	for _, u := range users {
		if _, err := s.SyncUser(u.ID); err != nil && !errors.Is(err, ErrRunning) {
			failed = append(failed, fmt.Sprintf("user %d: %s", u.ID, err))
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
// otherwise. The url may carry a secret token - it is never logged.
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
	if s.cfg.PLEX_SYNC_PUSH_URL == "" {
		return
	}
	u, err := url.Parse(s.cfg.PLEX_SYNC_PUSH_URL)
	if err != nil {
		slog.Error("plexwatch: push url does not parse")
		return
	}
	q := u.Query()
	if runErr != nil {
		q.Set("status", "down")
		q.Set("msg", runErr.Error())
	} else {
		q.Set("status", "up")
		q.Set("msg", "OK")
	}
	u.RawQuery = q.Encode()
	resp, err := httpClient.Get(u.String())
	if err != nil {
		slog.Error("plexwatch: push failed")
		return
	}
	resp.Body.Close()
}
