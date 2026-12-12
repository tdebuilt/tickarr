package entity

// Creators of this fork's sync tasks. Kept far from upstream's iota values
// (1, 2, ...) so a creator upstream appends later never takes one of them:
// they are stored in activities.created_by.
const (
	// Plex watch history sync (feature/plexwatch).
	ActivityCreatedByPlexSync ActivityCreatedBy = 1001
	// Silo viewing sync (feature/silowatch).
	ActivityCreatedBySiloSync ActivityCreatedBy = 1002
)
