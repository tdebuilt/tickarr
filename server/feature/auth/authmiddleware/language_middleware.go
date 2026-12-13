package authmiddleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"gorm.io/gorm"
)

// WithLanguage sets "userLanguage" in the request context, the language
// asked of TMDB for titles, summaries and credits. Upstream's AuthRequired
// used to load it with the rest of the user; it no longer loads the user at
// all, so this fork-only middleware runs after it on the routes that need it.
// Must be ran after AuthRequired.
func WithLanguage(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		language := "en"
		// A struct, not a bare *string: gorm fails to scan a NULL into the latter.
		var stored struct{ Language *string }
		err := db.
			Model(&entity.User{}).
			Select("language").
			Where("id = ?", c.MustGet("userId").(uint)).
			Take(&stored).
			Error
		if err != nil {
			slog.Error("WithLanguage: Query failed, using en", "error", err)
		} else if stored.Language != nil && *stored.Language != "" {
			language = *stored.Language
		}
		c.Set("userLanguage", language)
		c.Next()
	}
}
