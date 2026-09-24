package database

import (
	"cabrito/config"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Arbitrary key so concurrent server instances don't apply migrations at the same time.
const migrationLockKey = 7318423001

func RunMigration() {
	cfg := config.GetConfig()
	ctx := context.Background()

	conn, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect for migrations: %v", err)
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, "select pg_advisory_lock($1)", migrationLockKey); err != nil {
		log.Fatalf("failed to acquire migration lock: %v", err)
	}
	defer conn.Exec(ctx, "select pg_advisory_unlock($1)", migrationLockKey)

	if _, err := conn.Exec(ctx, `create table if not exists public.schema_migrations (
		version    varchar(32) primary key,
		name       varchar(255) not null,
		applied_at timestamp not null default current_timestamp
	)`); err != nil {
		log.Fatalf("failed to create schema_migrations table: %v", err)
	}

	if err := importAtlasRevisions(ctx, conn); err != nil {
		log.Fatalf("failed to import atlas revisions: %v", err)
	}

	applied, err := appliedVersions(ctx, conn)
	if err != nil {
		log.Fatalf("failed to read applied migrations: %v", err)
	}

	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		log.Fatalf("failed to list migrations: %v", err)
	}
	sort.Strings(files)

	count := 0
	for _, file := range files {
		name := strings.TrimPrefix(file, "migrations/")
		version, _, _ := strings.Cut(strings.TrimSuffix(name, ".sql"), "_")

		if applied[version] {
			continue
		}

		if err := applyMigration(ctx, conn, file, version, name); err != nil {
			log.Fatalf("failed to apply migration %s: %v", name, err)
		}

		log.Printf("Applied migration %s", name)
		count++
	}

	fmt.Printf("Applied %d migrations\n", count)
}

func applyMigration(ctx context.Context, conn *pgx.Conn, file, version, name string) error {
	content, err := migrations.ReadFile(file)
	if err != nil {
		return err
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// No arguments, so pgx uses the simple protocol, which allows multiple statements.
	if _, err := tx.Exec(ctx, string(content)); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		"insert into public.schema_migrations (version, name) values ($1, $2)",
		version, name); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func appliedVersions(ctx context.Context, conn *pgx.Conn) (map[string]bool, error) {
	rows, err := conn.Query(ctx, "select version from public.schema_migrations")
	if err != nil {
		return nil, err
	}

	versions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}

	applied := make(map[string]bool, len(versions))
	for _, version := range versions {
		applied[version] = true
	}

	return applied, nil
}

// importAtlasRevisions carries over migrations already applied by Atlas, which
// previously managed this database, so they are not run a second time.
func importAtlasRevisions(ctx context.Context, conn *pgx.Conn) error {
	var exists bool
	if err := conn.QueryRow(ctx,
		"select to_regclass('atlas_schema_revisions.atlas_schema_revisions') is not null",
	).Scan(&exists); err != nil {
		return err
	}

	if !exists {
		return nil
	}

	_, err := conn.Exec(ctx, `insert into public.schema_migrations (version, name)
		select version, version || '_' || description || '.sql'
		from atlas_schema_revisions.atlas_schema_revisions
		where applied = total and coalesce(error, '') = ''
		on conflict (version) do nothing`)

	return err
}
