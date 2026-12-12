package tmdb

import "github.com/sbondCo/Watcharr/domain"

// A cast credit carries the character played, shown under the poster on a
// person's page. Upstream's AsMedia is shared with crew credits and leaves
// the role empty.
func (t *PersonCreditCast) AsMedia() domain.Media {
	m := t.PersonCredit.AsMedia()
	m.Role = t.Character
	return m
}
