package authmiddleware

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// An account that never picked a language has NULL there: English, silently.
func TestWithLanguage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, language TEXT, deleted_at DATETIME);
		INSERT INTO users (id, language) VALUES (1, 'fr'), (2, 'en'), (3, NULL), (4, '')`).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	previous := slog.Default()
	defer slog.SetDefault(previous)

	for _, c := range []struct {
		user   uint
		want   string
		logged bool
	}{{1, "fr", false}, {2, "en", false}, {3, "en", false}, {4, "en", false}, {9, "en", true}} {
		var logs bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Set("userId", c.user)
		WithLanguage(db)(ctx)
		if got := ctx.GetString("userLanguage"); got != c.want {
			t.Errorf("user %d: got %q, want %q", c.user, got, c.want)
		}
		if logged := bytes.Contains(logs.Bytes(), []byte("WithLanguage")); logged != c.logged {
			t.Errorf("user %d: error logged = %v, want %v: %s", c.user, logged, c.logged, logs.String())
		}
	}
}
