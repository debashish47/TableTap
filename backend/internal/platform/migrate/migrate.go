package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// advisoryLockID prevents concurrent instances from running migrations at the same time.
const advisoryLockID int64 = 741852963

// Migration represents a versioned SQL up/down migration pair.
type Migration struct {
	Version int64
	Name    string
	UpSQL   string
	DownSQL string
}

// Parse reads and pairs NNNNNN_name.up.sql and NNNNNN_name.down.sql files from fsys.
func Parse(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	byVersion := make(map[int64]*Migration)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		filename := entry.Name()
		if !strings.HasSuffix(filename, ".sql") {
			continue
		}

		version, name, direction, err := parseFilename(filename)
		if err != nil {
			return nil, err
		}

		content, err := fs.ReadFile(fsys, filepath.Clean(filename))
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", filename, err)
		}

		m, ok := byVersion[version]
		if !ok {
			m = &Migration{Version: version, Name: name}
			byVersion[version] = m
		} else if m.Name != name {
			return nil, fmt.Errorf("migration version %d has mismatched names %q and %q", version, m.Name, name)
		}

		switch direction {
		case "up":
			if m.UpSQL != "" {
				return nil, fmt.Errorf("duplicate up migration for version %d", version)
			}
			m.UpSQL = string(content)
		case "down":
			if m.DownSQL != "" {
				return nil, fmt.Errorf("duplicate down migration for version %d", version)
			}
			m.DownSQL = string(content)
		}
	}

	result := make([]Migration, 0, len(byVersion))
	for _, m := range byVersion {
		if strings.TrimSpace(m.UpSQL) == "" {
			return nil, fmt.Errorf("migration %d (%s) is missing an up.sql file", m.Version, m.Name)
		}
		result = append(result, *m)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Version < result[j].Version
	})
	return result, nil
}

func parseFilename(filename string) (version int64, name string, direction string, err error) {
	var base string
	switch {
	case strings.HasSuffix(filename, ".up.sql"):
		direction = "up"
		base = strings.TrimSuffix(filename, ".up.sql")
	case strings.HasSuffix(filename, ".down.sql"):
		direction = "down"
		base = strings.TrimSuffix(filename, ".down.sql")
	default:
		return 0, "", "", fmt.Errorf("invalid migration filename %q: expected .up.sql or .down.sql", filename)
	}

	parts := strings.SplitN(base, "_", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return 0, "", "", fmt.Errorf("invalid migration filename %q: expected NNNNNN_name.%s.sql", filename, direction)
	}

	version, err = strconv.ParseInt(parts[0], 10, 64)
	if err != nil || version <= 0 {
		return 0, "", "", fmt.Errorf("invalid migration version in %q", filename)
	}
	return version, parts[1], direction, nil
}

// Up applies all pending up migrations inside individual transactions while holding an advisory lock.
func Up(ctx context.Context, db *sql.DB, fsys fs.FS) (int, error) {
	migrations, err := Parse(fsys)
	if err != nil {
		return 0, err
	}

	return withLock(ctx, db, func(conn *sql.Conn) (int, error) {
		if err := ensureTable(ctx, conn); err != nil {
			return 0, err
		}

		applied, err := appliedVersions(ctx, conn)
		if err != nil {
			return 0, err
		}

		count := 0
		for _, m := range migrations {
			if applied[m.Version] {
				continue
			}

			tx, err := conn.BeginTx(ctx, nil)
			if err != nil {
				return count, fmt.Errorf("begin migration %d: %w", m.Version, err)
			}
			if _, err := tx.ExecContext(ctx, m.UpSQL); err != nil {
				_ = tx.Rollback()
				return count, fmt.Errorf("apply migration %d (%s): %w", m.Version, m.Name, err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`, m.Version, m.Name); err != nil {
				_ = tx.Rollback()
				return count, fmt.Errorf("record migration %d: %w", m.Version, err)
			}
			if err := tx.Commit(); err != nil {
				return count, fmt.Errorf("commit migration %d: %w", m.Version, err)
			}
			count++
		}
		return count, nil
	})
}

// Down rolls back the most recently applied migration.
func Down(ctx context.Context, db *sql.DB, fsys fs.FS) (int64, error) {
	migrations, err := Parse(fsys)
	if err != nil {
		return 0, err
	}
	byVersion := make(map[int64]Migration, len(migrations))
	for _, m := range migrations {
		byVersion[m.Version] = m
	}

	var rolledBack int64
	_, err = withLock(ctx, db, func(conn *sql.Conn) (int, error) {
		if err := ensureTable(ctx, conn); err != nil {
			return 0, err
		}

		var version int64
		err := conn.QueryRowContext(ctx, `SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`).Scan(&version)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		if err != nil {
			return 0, fmt.Errorf("query latest migration: %w", err)
		}

		m, ok := byVersion[version]
		if !ok {
			return 0, fmt.Errorf("applied migration %d not found in migration files", version)
		}
		if strings.TrimSpace(m.DownSQL) == "" {
			return 0, fmt.Errorf("migration %d (%s) has no down.sql script", m.Version, m.Name)
		}

		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return 0, fmt.Errorf("begin rollback %d: %w", m.Version, err)
		}
		if _, err := tx.ExecContext(ctx, m.DownSQL); err != nil {
			_ = tx.Rollback()
			return 0, fmt.Errorf("rollback migration %d (%s): %w", m.Version, m.Name, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version = $1`, m.Version); err != nil {
			_ = tx.Rollback()
			return 0, fmt.Errorf("delete migration record %d: %w", m.Version, err)
		}
		if err := tx.Commit(); err != nil {
			return 0, fmt.Errorf("commit rollback %d: %w", m.Version, err)
		}
		rolledBack = m.Version
		return 1, nil
	})
	return rolledBack, err
}

func withLock(ctx context.Context, db *sql.DB, fn func(*sql.Conn) (int, error)) (int, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire db connection: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, advisoryLockID); err != nil {
		return 0, fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, advisoryLockID)
	}()

	return fn(conn)
}

func ensureTable(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    BIGINT PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}
	return nil
}

func appliedVersions(ctx context.Context, conn *sql.Conn) (map[int64]bool, error) {
	rows, err := conn.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("list applied migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[int64]bool)
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("scan applied migration version: %w", err)
		}
		applied[version] = true
	}
	return applied, rows.Err()
}
