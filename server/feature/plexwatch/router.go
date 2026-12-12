package plexwatch

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/feature/auth/authmiddleware"
	"github.com/sbondCo/Watcharr/router"
)

type Router struct {
	br *router.BaseRouter
	s  *Service
}

func NewRouter(br *router.BaseRouter, s *Service) *Router {
	return &Router{br, s}
}

type stateResponse struct {
	// The admin has set a Plex host and token.
	Configured bool      `json:"configured"`
	Accounts   []Account `json:"accounts"`
	// Set when the accounts could not be listed.
	AccountsError string `json:"accountsError,omitempty"`
	// The user's linked account, 0 for none.
	AccountID int    `json:"accountId"`
	Running   bool   `json:"running"`
	Status    Status `json:"status"`
}

type setAccountRequest struct {
	AccountID *int `json:"accountId" binding:"required"`
}

func (r *Router) AddRoutes() {
	g := r.br.Router.Group("/plexwatch").
		Use(authmiddleware.AuthRequired(r.br.Cfg))
	g.GET("", r.getState)
	g.POST("/account", r.setAccount)
	g.POST("/sync", r.syncNow)
}

func (r *Router) state(userId uint) (stateResponse, error) {
	resp := stateResponse{
		Configured: r.s.Configured(),
		Accounts:   []Account{},
		Running:    r.s.IsRunning(userId),
		Status:     r.s.Status(userId),
	}
	var u entity.User
	if res := r.br.DB.Select("id", "plex_sync_account").Take(&u, userId); res.Error != nil {
		return resp, res.Error
	}
	resp.AccountID = u.PlexSyncAccount
	if resp.Configured {
		a, err := r.s.Accounts()
		if err != nil {
			resp.AccountsError = err.Error()
		} else {
			resp.Accounts = a
		}
	}
	return resp, nil
}

func (r *Router) getState(c *gin.Context) {
	resp, err := r.state(c.MustGet("userId").(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: "failed to read user"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (r *Router) setAccount(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	var req setAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	id := *req.AccountID
	if id != 0 {
		// Only an account this server actually has.
		accounts, err := r.s.Accounts()
		if err != nil {
			c.JSON(http.StatusBadGateway, router.ErrorResponse{Error: err.Error()})
			return
		}
		known := false
		for _, a := range accounts {
			if a.ID == id {
				known = true
				break
			}
		}
		if !known {
			c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "unknown plex account"})
			return
		}
	}
	if err := r.s.SetAccount(userId, id); err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: "failed to save"})
		return
	}
	if id != 0 {
		// The first run reads the whole history: not something to wait on.
		go r.s.SyncUser(userId)
	}
	r.getState(c)
}

func (r *Router) syncNow(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	_, err := r.s.SyncUser(userId)
	if errors.Is(err, ErrNotConfigured) {
		c.JSON(http.StatusServiceUnavailable, router.ErrorResponse{Error: err.Error()})
		return
	}
	if errors.Is(err, ErrRunning) {
		c.JSON(http.StatusConflict, router.ErrorResponse{Error: err.Error()})
		return
	}
	// A failed run is reported in the state, not as a request error.
	r.getState(c)
}
