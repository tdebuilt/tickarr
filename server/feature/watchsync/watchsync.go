// Package watchsync writes what a media server says was watched into a
// Watcharr list. The readers (feature/plexwatch, feature/silowatch) turn
// their server's data into tmdb ids and dates; the rules live here, so every
// source applies them the same way. All of them are one-way:
//   - a movie seen and absent is added as FINISHED, dated from the source;
//   - a movie seen that sits in PLANNED or WATCHING becomes FINISHED, but only
//     if the viewing is newer than the entry's last change - a film watched in
//     2025 and planned again since for a rewatch stays planned;
//   - an episode seen adds its show as WATCHING when absent, and the episode as
//     FINISHED. Season and show statuses then follow the same hook as a manual
//     tick. A show is never set FINISHED from here;
//   - anything the user removed from the list is never brought back.
//
// Every step is idempotent: a reader may hand the same viewing twice.
package watchsync

import (
	"errors"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/util"
	"gorm.io/gorm"
)

type WatchedProvider interface {
	AddWatched(userId uint, ar domain.WatchedAddRequest, extraProps domain.WatchedAddExtraProps) (entity.Watched, error)
	UpdateWatched(userId uint, id uint, ar domain.WatchedUpdateRequest) (domain.WatchedUpdateResponse, error)
}

type EpisodeProvider = domain.SetWatchedEpisodeProvider

// What one run changed.
type Counts struct {
	Movies   int `json:"movies"`
	Shows    int `json:"shows"`
	Episodes int `json:"episodes"`
}

type showState struct {
	watchedId uint
	// The user removed the show: its episodes are not brought back either.
	removed  bool
	done     map[[2]int]bool
	finished map[int]bool
}

// Writer applies viewings to one user's list. One per run: shows are cached,
// a history holds hundreds of episodes for a few dozen shows.
type Writer struct {
	db     *gorm.DB
	wp     WatchedProvider
	ep     EpisodeProvider
	userId uint
	// Stamped on every activity written, so the history says where it came
	// from.
	by     entity.ActivityCreatedBy
	shows  map[int]*showState
	Counts Counts
}

func NewWriter(db *gorm.DB, wp WatchedProvider, ep EpisodeProvider, userId uint, by entity.ActivityCreatedBy) *Writer {
	return &Writer{db: db, wp: wp, ep: ep, userId: userId, by: by, shows: map[int]*showState{}}
}

// The user's entry for a title, soft-deleted ones included so a removal can
// be told from an absence. Zero ID when there is none.
func (w *Writer) find(tmdbId int, t entity.ContentType, withEpisodes bool) (entity.Watched, error) {
	var wa entity.Watched
	q := w.db.Unscoped().Model(&entity.Watched{}).Joins("Content").
		Where("watcheds.user_id = ? AND Content.tmdb_id = ? AND Content.type = ?", w.userId, tmdbId, t)
	if withEpisodes {
		q = q.Preload("WatchedEpisodes").Preload("WatchedSeasons")
	}
	res := q.Limit(1).Find(&wa)
	return wa, res.Error
}

// A movie seen at `seen` (the zero time when the source has no date: AddWatched
// reads it as "now", never 1970).
func (w *Writer) Movie(tmdbId int, seen time.Time) error {
	wa, err := w.find(tmdbId, entity.MOVIE, false)
	if err != nil {
		return err
	}
	if wa.ID != 0 {
		if wa.DeletedAt.Valid {
			return nil
		}
		if (wa.Status == entity.PLANNED || wa.Status == entity.WATCHING) && seen.After(wa.UpdatedAt) {
			if _, err := w.wp.UpdateWatched(w.userId, wa.ID, domain.WatchedUpdateRequest{
				Status:            entity.FINISHED,
				ActivityCreatedBy: w.by,
			}); err != nil {
				return err
			}
			w.Counts.Movies++
		}
		return nil
	}
	_, err = w.wp.AddWatched(w.userId,
		domain.WatchedAddRequest{
			ContentType: util.SupportedMediaMovie,
			TMDBID:      tmdbId,
			Status:      entity.FINISHED,
			WatchedDate: seen,
		},
		domain.WatchedAddExtraProps{
			ActivityCreatedBy: w.by,
			DontRestore:       true,
		})
	if errors.Is(err, domain.ErrWatchedExists) || errors.Is(err, domain.ErrWatchedExistsSoftDeleted) {
		return nil
	}
	if err != nil {
		return err
	}
	w.Counts.Movies++
	return nil
}

func (w *Writer) show(tmdbId int, seen time.Time) (*showState, error) {
	if sh, ok := w.shows[tmdbId]; ok {
		return sh, nil
	}
	wa, err := w.find(tmdbId, entity.SHOW, true)
	if err != nil {
		return nil, err
	}
	if wa.ID == 0 {
		wa, err = w.wp.AddWatched(w.userId,
			domain.WatchedAddRequest{
				ContentType: util.SupportedMediaShow,
				TMDBID:      tmdbId,
				// Never FINISHED: seeing every episode the server has says
				// nothing of whether the show goes on.
				Status:      entity.WATCHING,
				WatchedDate: seen,
			},
			domain.WatchedAddExtraProps{
				ActivityCreatedBy: w.by,
				DontRestore:       true,
			})
		if err != nil {
			return nil, err
		}
		w.Counts.Shows++
	}
	sh := &showState{
		watchedId: wa.ID,
		removed:   wa.DeletedAt.Valid,
		done:      map[[2]int]bool{},
		finished:  map[int]bool{},
	}
	for _, ep := range wa.WatchedEpisodes {
		if ep.Status == entity.FINISHED {
			sh.done[[2]int{ep.SeasonNumber, ep.EpisodeNumber}] = true
		}
	}
	for _, se := range wa.WatchedSeasons {
		if se.Status == entity.FINISHED {
			sh.finished[se.SeasonNumber] = true
		}
	}
	w.shows[tmdbId] = sh
	return sh, nil
}

// An episode of the show `tmdbId` seen at `seen`.
func (w *Writer) Episode(tmdbId int, season int, number int, seen time.Time) error {
	sh, err := w.show(tmdbId, seen)
	if err != nil {
		return err
	}
	k := [2]int{season, number}
	// Already ticked, or its season marked finished as a whole: nothing to add,
	// and re-adding would run the status hook - a tmdb request - for nothing.
	if sh.removed || sh.watchedId == 0 || sh.done[k] || sh.finished[season] {
		return nil
	}
	if _, err := w.ep.SetWatchedEpisode(w.userId, domain.WatchedEpisodeSetRequest{
		WatchedID:         sh.watchedId,
		SeasonNumber:      season,
		EpisodeNumber:     number,
		Status:            entity.FINISHED,
		AddActivityDate:   seen,
		ActivityCreatedBy: w.by,
	}); err != nil {
		return err
	}
	sh.done[k] = true
	w.Counts.Episodes++
	return nil
}
