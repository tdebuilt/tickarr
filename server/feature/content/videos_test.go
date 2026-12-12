package content

import (
	"testing"

	"github.com/sbondCo/Watcharr/domain"
)

func TestIncludeVideoLanguage(t *testing.T) {
	cases := map[string]string{
		"fr-FR": "fr,en,null",
		"fr":    "fr,en,null",
		"de-DE": "de,en,null",
		// English must not be asked for twice, and must still carry `null`.
		"en-US": "en,null",
		"":      "en,null",
	}
	for in, want := range cases {
		if got := includeVideoLanguage(in); got != want {
			t.Errorf("includeVideoLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func ids(m *domain.Media) []string {
	out := make([]string, 0, len(m.Videos))
	for _, v := range m.Videos {
		out = append(out, v.ID)
	}
	return out
}

func bestCount(m *domain.Media) int {
	n := 0
	for _, v := range m.Videos {
		if v.Best {
			n++
		}
	}
	return n
}

// The french trailer wins over an english one flagged Best, which is the whole
// point: Best is set by a name heuristic that only ever matches english.
func TestPreferVideoLanguagePutsTheUsersLanguageFirst(t *testing.T) {
	m := &domain.Media{Videos: []domain.MediaVideo{
		{ID: "en1", Best: true},
		{ID: "fr1"},
	}}
	preferVideoLanguage(m, map[string]string{"en1": "en", "fr1": "fr"}, "fr-FR")
	if got := ids(m); got[0] != "fr1" {
		t.Fatalf("order = %v, want fr1 first", got)
	}
	if !m.Videos[0].Best || bestCount(m) != 1 {
		t.Fatalf("exactly the first video must carry Best, got %+v", m.Videos)
	}
}

// Within one language Best still decides, and tmdb's own order breaks what is
// left - which is why the sort has to be stable.
func TestPreferVideoLanguageKeepsBestAndOrderWithinALanguage(t *testing.T) {
	m := &domain.Media{Videos: []domain.MediaVideo{
		{ID: "fr1"},
		{ID: "fr2", Best: true},
		{ID: "fr3"},
	}}
	byKey := map[string]string{"fr1": "fr", "fr2": "fr", "fr3": "fr"}
	preferVideoLanguage(m, byKey, "fr-FR")
	want := []string{"fr2", "fr1", "fr3"}
	got := ids(m)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

// The case that made this change necessary: Rick and Morty answers 0 videos in
// fr-FR and 1 in en-US, so the fallback must still be presented.
func TestPreferVideoLanguageFallsBackWhenNoneMatch(t *testing.T) {
	m := &domain.Media{Videos: []domain.MediaVideo{{ID: "en1"}}}
	preferVideoLanguage(m, map[string]string{"en1": "en"}, "fr-FR")
	if len(m.Videos) != 1 || !m.Videos[0].Best {
		t.Fatalf("the lone english trailer must be picked, got %+v", m.Videos)
	}
}

// A key tmdb did not describe must not be read as a match for the empty string.
func TestPreferVideoLanguageIgnoresUnknownKeys(t *testing.T) {
	m := &domain.Media{Videos: []domain.MediaVideo{
		{ID: "unknown"},
		{ID: "fr1"},
	}}
	preferVideoLanguage(m, map[string]string{"fr1": "fr"}, "fr-FR")
	if got := ids(m); got[0] != "fr1" {
		t.Fatalf("order = %v, want fr1 first", got)
	}
}

func TestPreferVideoLanguageOnEmpty(t *testing.T) {
	m := &domain.Media{}
	preferVideoLanguage(m, nil, "fr-FR")
	if len(m.Videos) != 0 {
		t.Fatalf("expected no videos, got %+v", m.Videos)
	}
}
