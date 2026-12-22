package content

// Batch progress digest for the mobile list.
//
// The list has to place every show in "to watch" or "up to date", which needs
// the aired/announced split and the episodes the user has ticked. Asking for
// the full tv details of each show answered that, but at one request per show:
// fifty round trips on a cold list, every one of them carrying similar shows,
// trailers, keywords and providers the list never reads. This returns the same
// facts for every show at once, stripped to what the reasoning needs.
//
// The reasoning itself stays on the CLIENT on purpose. It lives in
// src/lib/m/progress.ts and is shared by the list and the show page; a second
// copy here would drift, and a show cannot be up to date on one screen and
// behind on the other.

import (
	"log/slog"
	"net/http"
	"strconv"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/watched/addedtocontent"
	"github.com/sbondCo/Watcharr/media/tmdb"
	"github.com/sbondCo/Watcharr/router"
	"github.com/sbondCo/Watcharr/util"
)

// Ceiling on one request, so a malformed client cannot ask for thousands of
// tmdb lookups in a single call.
const maxProgressIds = 300

// Lookups running at once when the cache is cold. Firing all of them at once
// would only move the queue from the client to the server.
const progressConcurrency = 8

type ShowsProgressRequest struct {
	Ids []int `json:"ids"`
}

// POST /content/tv/progress
//
// Answers with one trimmed Media per show that could be resolved, in request
// order. A show tmdb refuses is left out rather than faked: the client already
// knows how to retry, and an invented "up to date" is unrecoverable.
func (r *Router) GetShowsProgress(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	var body ShowsProgressRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest,
			router.ErrorResponse{Error: "failed to get request parameters"})
		return
	}
	if len(body.Ids) <= 0 {
		c.JSON(http.StatusOK, []domain.Media{})
		return
	}
	if len(body.Ids) > maxProgressIds {
		slog.Warn("GetShowsProgress: Truncating request.",
			"asked", len(body.Ids), "max", maxProgressIds)
		body.Ids = body.Ids[:maxProgressIds]
	}

	// Every tick the user has made, in one query.
	pairs := make([]addedtocontent.IdToTypePair, 0, len(body.Ids))
	for _, id := range body.Ids {
		pairs = append(pairs,
			addedtocontent.IdToTypePair{
				Id:   strconv.Itoa(id),
				Type: util.SupportedMediaShow,
			})
	}
	watchedByTmdbId := map[int]entity.Watched{}
	if w, err := r.wp.GetWatchedItemsBySupportedMediaIds(userId, pairs); err == nil {
		for i := range w {
			if w[i].Content != nil {
				watchedByTmdbId[w[i].Content.TmdbID] = w[i]
			}
		}
	} else {
		// Not fatal: the tmdb half is still worth returning, and a show with no
		// ticks simply reads as "nothing watched".
		slog.Error("GetShowsProgress: Failed to get watched items.", "error", err)
	}

	country := c.MustGet("userCountry").(string)
	language := c.MustGet("userLanguage").(string)

	out := make([]*domain.Media, len(body.Ids))
	var wg sync.WaitGroup
	sem := make(chan struct{}, progressConcurrency)
	for i, id := range body.Ids {
		wg.Add(1)
		go func(i int, id int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// Deliberately the SAME options as GetTvDetails: that shares one
			// cache entry with the show page instead of keeping two, so the
			// first tap on a show after the list is already warm.
			details, err := r.tmdb.ShowDetails(tmdb.ShowDetailsOptions{
				ID:       strconv.Itoa(id),
				Country:  country,
				Language: language,
				Params: map[string]string{
					"append_to_response": "videos,watch/providers,similar,external_ids,keywords",
					// This route reads no video at all, but the cache key is
					// built from the params: drop it here and the show page no
					// longer shares this entry, which is the whole point above.
					"include_video_language": includeVideoLanguage(language),
				},
				DontRunDBCache: true,
			})
			if err != nil {
				slog.Error("GetShowsProgress: Show details failed.",
					"tmdbId", id, "error", err)
				return
			}
			full := details.AsMedia()
			// Only the fields the progress rules read. Everything else is what
			// this route exists to stop sending.
			brief := domain.Media{
				Type:             full.Type,
				IDs:              domain.MediaIDs{TMDB: id},
				Status:           full.Status,
				Seasons:          full.Seasons,
				LastEpisodeToAir: full.LastEpisodeToAir,
				NextEpisodeToAir: full.NextEpisodeToAir,
			}
			if w, ok := watchedByTmdbId[id]; ok {
				// Not NewWatchedDtoForContentPage: that adds activity, tags and
				// thoughts, which is most of the weight and none of the answer.
				dto := domain.NewWatchedDtoWithBaseProps(&w)
				dto.WatchedSeasons = w.WatchedSeasons
				dto.WatchedEpisodes = w.WatchedEpisodes
				brief.Watched = dto
			}
			out[i] = &brief
		}(i, id)
	}
	wg.Wait()

	res := make([]domain.Media, 0, len(out))
	for _, m := range out {
		if m != nil {
			res = append(res, *m)
		}
	}
	c.JSON(http.StatusOK, res)
}
