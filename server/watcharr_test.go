package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUIProxyCacheControl(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "ui")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	ui := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hashed.js" {
			w.Header().Set("Cache-Control", "public,max-age=31536000,immutable")
		}
	})}
	go ui.Serve(ln)
	defer ui.Close()

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.NoRoute(socketReverseProxy(socket))
	srv := httptest.NewServer(engine)
	defer srv.Close()

	for path, want := range map[string]string{
		"/tickarr.webmanifest": "no-cache",
		"/hashed.js":           "public,max-age=31536000,immutable",
	} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("Cache-Control"); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
}
