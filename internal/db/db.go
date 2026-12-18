// Package db is the SQLite persistence layer.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver, no CGO
)

// DB wraps the SQLite handle.
type DB struct {
	sql *sql.DB
}

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Open opens (and migrates) the database at path.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_txlock=immediate"
	s, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection: SQLite serialises writers anyway, and this keeps
	// memory use minimal.
	s.SetMaxOpenConns(1)
	d := &DB{sql: s}
	if err := d.migrate(context.Background()); err != nil {
		s.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	return d, nil
}

// Close closes the database.
func (d *DB) Close() error { return d.sql.Close() }

// migrations are applied in order; never edit a released entry, only append.
var migrations = []string{
	// 1: initial schema
	`CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE forwards (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		name             TEXT    NOT NULL DEFAULT '',
		protocol         TEXT    NOT NULL,
		listen_port      INTEGER NOT NULL,
		target_ip        TEXT    NOT NULL,
		target_port      INTEGER NOT NULL,
		enabled          INTEGER NOT NULL DEFAULT 1,
		backend          TEXT    NOT NULL DEFAULT 'nft',
		note             TEXT    NOT NULL DEFAULT '',
		upload           INTEGER NOT NULL DEFAULT 0,
		download         INTEGER NOT NULL DEFAULT 0,
		traffic_reset_at INTEGER NOT NULL DEFAULT 0,
		created_at       INTEGER NOT NULL,
		updated_at       INTEGER NOT NULL
	);
	CREATE INDEX forwards_listen ON forwards(listen_port);
	CREATE TABLE audit_log (
		id     INTEGER PRIMARY KEY AUTOINCREMENT,
		ts     INTEGER NOT NULL,
		ip     TEXT    NOT NULL DEFAULT '',
		action TEXT    NOT NULL,
		detail TEXT    NOT NULL DEFAULT ''
	);`,
	// 2: what runs behind a forward
	`ALTER TABLE forwards ADD COLUMN kind TEXT NOT NULL DEFAULT '';`,
}

func (d *DB) migrate(ctx context.Context) error {
	if _, err := d.sql.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (v INTEGER NOT NULL)`); err != nil {
		return err
	}
	var v int
	err := d.sql.QueryRowContext(ctx, `SELECT v FROM schema_version`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := d.sql.ExecContext(ctx, `INSERT INTO schema_version (v) VALUES (0)`); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("database schema v%d is newer than this binary (v%d); upgrade PortPanel", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		tx, err := d.sql.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE schema_version SET v = ?`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ---- settings ----

// Get returns a setting or def if unset.
func (d *DB) Get(ctx context.Context, key, def string) string {
	var v string
	if err := d.sql.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

// GetInt returns an integer setting or def.
func (d *DB) GetInt(ctx context.Context, key string, def int64) int64 {
	n, err := strconv.ParseInt(d.Get(ctx, key, ""), 10, 64)
	if err != nil {
		return def
	}
	return n
}

// Set stores one or more key/value pairs atomically.
func (d *DB) Set(ctx context.Context, kv map[string]string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range kv {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO settings (key, value) VALUES (?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Audit records an administrative action. Errors are ignored by design.
func (d *DB) Audit(ctx context.Context, ip, action, detail string) {
	_, _ = d.sql.ExecContext(ctx,
		`INSERT INTO audit_log (ts, ip, action, detail) VALUES (?, ?, ?, ?)`,
		time.Now().Unix(), ip, action, detail)
	// keep the log bounded
	_, _ = d.sql.ExecContext(ctx,
		`DELETE FROM audit_log WHERE id <= (SELECT MAX(id) FROM audit_log) - 5000`)
}
