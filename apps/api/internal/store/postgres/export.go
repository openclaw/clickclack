package postgres

import (
	"context"
	"database/sql"
	"errors"
	"io"

	"github.com/openclaw/clickclack/apps/api/internal/store/internal/sqlstore"
)

func (s *Store) Backup(ctx context.Context, outPath string) error {
	return errors.New("Postgres backups must be taken with pg_dump or provider snapshots")
}

func (s *Store) ExportJSON(ctx context.Context, writer io.Writer) error {
	return sqlstore.ExportJSON(ctx, s.db, sql.LevelRepeatableRead, writer)
}
