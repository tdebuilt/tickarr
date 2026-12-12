package migrate

import (
	"log/slog"

	"github.com/sbondCo/Watcharr/database/entity"
	"gorm.io/gorm"
)

// This fork's migrations, run after upstream's: appended at init so
// migrations.go stays upstream's. IDs carry a "fork" suffix so they can never
// match one of upstream's.
func init() {
	migrations = append(migrations, forkMigrations...)
}

var forkMigrations = []Migration{
	{
		// The Silo sync wrote IMPORTED_WATCHED_SILO and EPISODE_ADDED_SILO
		// before upstream dropped activity type affixes for `created_by`
		// (upstream migration 202608181937_0005, which handles the _PLEX ones
		// our Plex sync wrote: they become Plex import activities). Same move
		// for the Silo ones, as Silo sync activities.
		ID: "202612121200_fork_0001",
		Up: func(tx *gorm.DB) error {
			migID := "202612121200_fork_0001"
			slog.Info("Migration is starting.", "mig", migID)
			for from, to := range map[string]entity.ActivityType{
				"IMPORTED_WATCHED_SILO": entity.ADDED_WATCHED,
				"EPISODE_ADDED_SILO":    entity.EPISODE_ADDED,
			} {
				res := tx.
					Model(&entity.Activity{}).
					Where("type = ?", from).
					Updates(map[string]any{
						"type":       to,
						"created_by": entity.ActivityCreatedBySiloSync,
					})
				if res.Error != nil {
					slog.Error("Update failed!", "mig", migID, "from", from)
					return res.Error
				}
				slog.Info("Activities moved.", "mig", migID, "from", from,
					"to", to, "count", res.RowsAffected)
			}
			slog.Info("Migration complete.", "mig", migID)
			return nil
		},
	},
}
