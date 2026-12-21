package sqlite

import (
	"context"
	"database/sql"
	"io"

	"github.com/openclaw/clickclack/apps/api/internal/store/internal/sqlstore"
)

func (s *Store) Backup(ctx context.Context, outPath string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, outPath)
	return err
}

func (s *Store) ExportJSON(ctx context.Context, writer io.Writer) error {
	return sqlstore.ExportJSON(ctx, s.db, sql.LevelDefault, writer)
}
