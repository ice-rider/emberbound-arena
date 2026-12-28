// Package health checks whether the API can use its required storage schema.
package health

import (
	"context"
	"database/sql"
)

// Schema succeeds only if the database is reachable and the required earned recruitment migration is present.
func Schema(ctx context.Context, db *sql.DB) error {
	var version int
	return db.QueryRowContext(ctx, "SELECT version FROM schema_migrations WHERE version = 6").Scan(&version)
}
