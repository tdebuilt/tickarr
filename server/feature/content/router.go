package content

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/auth/authmiddleware"
	"github.com/sbondCo/Watcharr/feature/user/usermiddleware"
	"github.com/sbondCo/Watcharr/feature/watched/addedtocontent"
	"github.com/sbondCo/Watcharr/media/tmdb"
	"github.com/sbondCo/Watcharr/router"
	"github.com/sbondCo/Watcharr/util"
)

type WatchedProvider interface {
	UpdateWatchedLastViewedSeason(userId uint, id uint, seasonNum int) error
	GetWatchedItemBySupportedMediaId(userId uint, id string, t util.SupportedMedia) (entity.Watched, error)
	GetWatchedItemsBySupportedMediaIds(userId uint, c []addedtocontent.IdToTypePair) ([]entity.Watched, error)
}

type Router struct {
	br   *router.BaseRouter
	cs   *Service
	wp   WatchedProvider
	tmdb *tmdb.TMDB
}

func NewRouter(
	br *router.BaseRouter,
	cs *Service,
	wp WatchedProvider,
	tmdb *tmdb.TMDB,
) *Router {
	return &Router{
		br:   br,
		cs:   cs,
		wp:   wp,
		tmdb: tmdb,
	}
}

func (r *Router) AddRoutes() {
	content := r.br.Router.Group("/content").Use(authmiddleware.AuthRequired(r.br.Cfg), authmiddleware.WithLanguage(r.br.DB))
	// Upstream caches credits and person pages with cache.CachePage, keyed by
	// URL only: dropped here, their text depends on the user's language.

	// Get movie details (for movie page)
	content.GET("/movie/:id", usermiddleware.WithUser(r.br.DB), router.WhereaboutsRequired(r.br.Cfg), r.GetMovieDetails)
	// Get movie cast
	content.GET("/movie/:id/credits", r.GetMovieCredits)
	// Get tv details (for tv page)
	content.GET("/tv/:id", usermiddleware.WithUser(r.br.DB), router.WhereaboutsRequired(r.br.Cfg), r.GetTvDetails)
	// Batch progress digest for the mobile list (see progress.go).
	// POST because the id list belongs in a body, and the route lives in the
	// POST tree, so it never competes with the `/tv/:id` wildcard above.
	content.POST("/tv/progress", usermiddleware.WithUser(r.br.DB), router.WhereaboutsRequired(r.br.Cfg), r.GetShowsProgress)
	// Get tv cast
	content.GET("/tv/:id/credits", r.GetTvCredits)
	// Get season details
	// Supports `watchedId` query parameter for saving the requested season as `LastViewedSeason`.
	content.GET("/tv/:id/season/:num", r.GetSeasonDetails)
	// Get person details
	content.GET("/person/:id", r.GetPerson)
	// Get person credits
	content.GET("/person/:id/credits", r.GetPersonCredits)
	// Available regions for watch providers
	content.GET("/regions", r.GetRegions)
}

func (r *Router) GetMovieDetails(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	if c.Param("id") == "" {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "an id was not provided"})
		return
	}
	language := c.MustGet("userLanguage").(string)
	content, err := r.tmdb.MovieDetails(tmdb.MovieDetailsOptions{
		ID:       c.Param("id"),
		Country:  c.MustGet("userCountry").(string),
		Language: language,
		Params: map[string]string{
			"append_to_response": "videos,watch/providers,similar",
			// See videos.go: without it a title with no trailer in the user's
			// language has no trailer at all.
			"include_video_language": includeVideoLanguage(language),
		},
		DontRunDBCache: true,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	contentAsMedia := content.AsMedia()
	preferVideoLanguage(&contentAsMedia, videoLanguagesByKey(content.Videos), language)
	if err := addedtocontent.AddSingularAndList(
		r.wp,
		userId,
		contentAsMedia,
		func(w *entity.Watched) {
			contentAsMedia.Watched = domain.NewWatchedDtoForContentPage(w)
		},
		[]*addedtocontent.AddListCall[domain.Media]{
			addedtocontent.NewAddListCall(
				contentAsMedia.Similar,
				func(i int, w *entity.Watched) {
					contentAsMedia.Similar[i].Watched = domain.NewWatchedDtoForLists(w)
				},
			),
		},
	); err != nil {
		slog.Error("GetMovieDetails: Failed to add watched to content!", "error", err)
		c.JSON(
			http.StatusInternalServerError,
			router.ErrorResponse{Error: "failed to add watched data to response"},
		)
		return
	}
	c.JSON(http.StatusOK, contentAsMedia)
}

func (r *Router) GetMovieCredits(c *gin.Context) {
	if c.Param("id") == "" {
		c.Status(400)
		return
	}
	content, err := r.tmdb.MovieCredits(c.Param("id"), c.MustGet("userLanguage").(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, content)
}

func (r *Router) GetTvDetails(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	if c.Param("id") == "" {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "an id was not provided"})
		return
	}
	// 1. Get details
	language := c.MustGet("userLanguage").(string)
	content, err := r.tmdb.ShowDetails(tmdb.ShowDetailsOptions{
		ID:       c.Param("id"),
		Country:  c.MustGet("userCountry").(string),
		Language: language,
		Params: map[string]string{
			"append_to_response": "videos,watch/providers,similar,external_ids,keywords",
			// See videos.go: without it a title with no trailer in the user's
			// language has no trailer at all.
			"include_video_language": includeVideoLanguage(language),
		},
		DontRunDBCache: true,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	contentAsMedia := content.AsMedia()
	preferVideoLanguage(&contentAsMedia, videoLanguagesByKey(content.Videos), language)
	if err := addedtocontent.AddSingularAndList(
		r.wp,
		userId,
		contentAsMedia,
		func(w *entity.Watched) {
			contentAsMedia.Watched = domain.NewWatchedDtoForContentPage(w)
		},
		[]*addedtocontent.AddListCall[domain.Media]{
			addedtocontent.NewAddListCall(
				contentAsMedia.Similar,
				func(i int, w *entity.Watched) {
					contentAsMedia.Similar[i].Watched = domain.NewWatchedDtoForLists(w)
				},
			),
		},
	); err != nil {
		slog.Error("GetTvDetails: Failed to add watched to content!", "error", err)
		c.JSON(
			http.StatusInternalServerError,
			router.ErrorResponse{Error: "failed to add watched data to response"},
		)
		return
	}
	c.JSON(http.StatusOK, contentAsMedia)
}

func (r *Router) GetTvCredits(c *gin.Context) {
	if c.Param("id") == "" {
		c.Status(400)
		return
	}
	content, err := r.tmdb.ShowCredits(c.Param("id"), c.MustGet("userLanguage").(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, content)
}

// Get season details
// Supports `watchedId` query parameter for saving the requested season as `LastViewedSeason`.
func (r *Router) GetSeasonDetails(c *gin.Context) {
	if c.Param("id") == "" || c.Param("num") == "" {
		c.Status(400)
		return
	}
	// The client may ask for a language other than the user's: tmdb answers with
	// an EMPTY overview for an untranslated episode instead of falling back, so
	// the mobile show page refetches a season in english to fill the blanks.
	// normalizeLanguage maps anything unknown onto en-US, so an arbitrary value
	// cannot reach tmdb.
	lang := c.MustGet("userLanguage").(string)
	if q := c.Query("language"); q != "" {
		lang = q
	}
	content, err := r.tmdb.SeasonDetails(c.Param("id"), c.Param("num"), lang)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	// If a `watchedId` is passed, we should update it with this season
	// number, so the LastViewedSeason field is up to date (this seemed
	// better than making a new request for just saving this).
	// We will attach a `watcharr-lastviewedseason-saved` header if
	// this part succeeds so the client can decide on showing an error.
	if watchedIdQ := c.Query("watchedId"); watchedIdQ != "" {
		userId := c.MustGet("userId").(uint)
		watchedId, err := strconv.ParseUint(watchedIdQ, 10, 64)
		if err != nil {
			slog.Error("get season details route: Processing watchedId param failed", "error", err.Error(), "id", watchedIdQ)
		} else {
			if seasonNum, err := strconv.ParseInt(c.Param("num"), 10, 64); err == nil {
				if err = r.wp.UpdateWatchedLastViewedSeason(
					userId, uint(watchedId), int(seasonNum),
				); err == nil {
					c.Header("watcharr-lastviewedseason-saved", "1")
				}
			} else {
				slog.Error("get season details route: Parsing season number as int failed", "error", err.Error(), "season_num", c.Param("num"))
			}
		}
	} else {
		slog.Debug("get season details route: No watchedId parameter found.. not doing anything.")
	}
	c.JSON(http.StatusOK, content)
}

func (r *Router) GetPerson(c *gin.Context) {
	personID := c.Param("id")
	if personID == "" {
		c.Status(400)
		return
	}
	language := c.MustGet("userLanguage").(string)
	person, err := r.tmdb.PersonDetails(personID, language)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	credits, err := r.tmdb.PersonCredits(personID, language)
	if err != nil {
		// not fatal to response
		slog.Error("GetPerson: Failed to get credits! Full response can't be created.",
			"error", err)
	}
	c.JSON(http.StatusOK, person.AsPersonDetailsResponse(credits))
}

// The crew jobs worth a person's page. Producer, editor or "Thanks" would
// bury the few films someone actually made under dozens of side credits.
var personCrewJobs = map[string]bool{
	"Director":   true,
	"Creator":    true,
	"Screenplay": true,
	"Writer":     true,
}

// Get person credits.
// Accepts "type" (creditType) query parameter: Case sensitive. when empty
// returns all, otherwise filters to the department specified. "Acting" = cast
// credits.
func (r *Router) GetPersonCredits(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	if c.Param("id") == "" {
		c.Status(400)
		return
	}
	content, err := r.tmdb.PersonCredits(c.Param("id"), c.MustGet("userLanguage").(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	creditType := c.Query("type")
	slog.Debug("GetPersonCredits", "credit_type", creditType)
	// Add content into response struct then add watched entries
	resp := domain.PersonCreditsResponse{}
	switch creditType {
	case "":
		// no filter = return all
		for i := range content.Cast {
			resp.Credits = append(resp.Credits, content.Cast[i].AsMedia())
		}
		for i := range content.Crew {
			resp.Credits = append(resp.Credits, content.Crew[i].AsMedia())
		}
	case domain.CreditTypeActing:
		for i := range content.Cast {
			resp.Credits = append(resp.Credits, content.Cast[i].AsMedia())
		}
	default:
		for i := range content.Crew {
			v := &content.Crew[i]
			if v.Department != creditType {
				continue
			}
			resp.Credits = append(resp.Credits, v.AsMedia())
		}
	}
	// Without this a director's page lists only their cameos: tmdb files
	// Nolan's nineteen films as crew, and his cast credits are documentaries.
	for i := range content.Crew {
		if !personCrewJobs[content.Crew[i].Job] {
			continue
		}
		m := content.Crew[i].AsMedia()
		m.Role = content.Crew[i].Job
		resp.Crew = append(resp.Crew, m)
	}
	for _, list := range []*[]domain.Media{&resp.Credits, &resp.Crew} {
		if err := addedtocontent.AddList(
			r.wp,
			userId,
			*list,
			func(i int, w *entity.Watched) {
				(*list)[i].Watched = domain.NewWatchedDtoForLists(w)
			},
		); err != nil {
			slog.Error("GetPersonCredits: Failed to add watched to content!", "error", err)
			c.JSON(
				http.StatusInternalServerError,
				router.ErrorResponse{Error: "failed to add watched data to response"},
			)
			return
		}
	}
	c.JSON(http.StatusOK, resp)
}

func (r *Router) GetRegions(c *gin.Context) {
	re, err := r.tmdb.Regions()
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, re)
}
