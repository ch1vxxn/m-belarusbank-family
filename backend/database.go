package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

const schemaVersion = 2

func openDB(path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	dbPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(dbPath, "/") {
		dbPath = "/" + dbPath
	}
	address := url.URL{Scheme: "file", Path: dbPath}
	address.RawQuery = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB, command string) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version > schemaVersion {
		return version, fmt.Errorf("database version %d is newer than supported version %d", version, schemaVersion)
	}

	path := ""
	nextVersion := version
	switch command {
	case "up":
		if version == 0 {
			path, nextVersion = "migrations/001_family.up.sql", 1
		} else if version == 1 {
			path, nextVersion = "migrations/002_archive_children.up.sql", 2
		}
	case "down":
		if version == 2 {
			path, nextVersion = "migrations/002_archive_children.down.sql", 1
		} else if version == 1 {
			path, nextVersion = "migrations/001_family.down.sql", 0
		}
	case "status":
		return version, nil
	default:
		return version, fmt.Errorf("unknown migration command %q (use up, down or status)", command)
	}
	if path != "" {
		body, err := migrations.ReadFile(path)
		if err != nil {
			return version, err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			return version, fmt.Errorf("%s: %w", path, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", nextVersion)); err != nil {
			return version, err
		}
	}
	if err := tx.Commit(); err != nil {
		return version, err
	}
	if command == "up" && nextVersion < schemaVersion {
		return migrate(ctx, db, command)
	}
	return nextVersion, nil
}
