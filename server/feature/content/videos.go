package content

import (
	"sort"
	"strings"

	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/media/tmdb"
)

// tmdb answers with the videos of the REQUESTED language only: a show with no
// french trailer comes back with none at all, and the english one it does have
// is never mentioned. Measured against tmdb on 2026-09-21 - Rick and Morty
// returns 0 videos in fr-FR and 1 in en-US, Grey's Anatomy 1 and 0.
//
// So the details requests ask for the union, and the two functions below put
// the user's own language back in front of it.

// includeVideoLanguage is the value for tmdb's `include_video_language`.
// `null` is tmdb's own spelling for the videos it files under no language at
// all, which are usually the ones worth having when nothing else matches.
func includeVideoLanguage(language string) string {
	l := iso6391(language)
	if l == "en" {
		return "en,null"
	}
	return l + ",en,null"
}

// iso6391 reduces "fr-FR" to "fr", which is what tmdb expects here - unlike
// `language`, which wants the full tag.
func iso6391(language string) string {
	if len(language) < 2 {
		return "en"
	}
	return strings.ToLower(language[:2])
}

// videoLanguagesByKey pulls each video's language out of the raw tmdb payload,
// keyed by its youtube key.
//
// The language is deliberately NOT carried on domain.MediaVideo: that would put
// a field in an upstream file for something no client ever needs to know, and
// it is the only reason this one function knows about tmdb's structs at all -
// which is what keeps the rule below testable on its own.
func videoLanguagesByKey(raw tmdb.ContentVideos) map[string]string {
	byKey := make(map[string]string, len(raw.Results))
	for i := range raw.Results {
		byKey[raw.Results[i].Key] = strings.ToLower(raw.Results[i].Iso6391)
	}
	return byKey
}

// preferVideoLanguage reorders the trailers, preferred language first, and
// REWRITES `Best`.
//
// Rewriting it is the point: the trailer buttons sort on that flag alone, so an
// english "Official Trailer" would win over a french one whatever the order of
// the slice - `Best` is set by a name heuristic that only ever matches english.
// The field is documented as "the best video to present to the user first", so
// deciding it with the language in hand is what it is for.
func preferVideoLanguage(m *domain.Media, byKey map[string]string, language string) {
	if len(m.Videos) == 0 {
		return
	}
	want := iso6391(language)
	// Stable, so tmdb's own order still decides between two videos alike on
	// both counts.
	sort.SliceStable(m.Videos, func(a, b int) bool {
		va, vb := m.Videos[a], m.Videos[b]
		wa, wb := byKey[va.ID] == want, byKey[vb.ID] == want
		if wa != wb {
			return wa
		}
		return va.Best && !vb.Best
	})
	for i := range m.Videos {
		m.Videos[i].Best = i == 0
	}
}
