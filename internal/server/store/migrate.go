package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations
var migrationFiles embed.FS

type migration struct {
	version        int
	name, sql, sum string
}

// migrations returns the numbered files in order. A gap or a double number is a mistake in the source tree.
func migrations() []migration {
	names, err := fs.Glob(migrationFiles, "migrations/[0-9]*.sql")
	if err != nil {
		panic(err)
	}
	var all []migration
	for i, name := range names {
		data, err := migrationFiles.ReadFile(name)
		if err != nil {
			panic(err)
		}
		short := strings.TrimPrefix(name, "migrations/")
		version, err := strconv.Atoi(strings.SplitN(short, "_", 2)[0])
		if err != nil || version != i+1 {
			panic("store: migrations are not numbered in order: " + short)
		}
		sum := sha256.Sum256(data)
		all = append(all, migration{version, short, string(data), hex.EncodeToString(sum[:])})
	}
	return all
}

func latest() int { return len(migrations()) }

// Migrate brings the schema up to date as the owner of the tables and grants the server role what it needs. It
// returns the names of the migrations it applied. Running it again changes nothing.
func Migrate(ctx context.Context, ownerURL, serverURL string) ([]string, error) {
	server, err := pgx.ParseConfig(serverURL)
	if err != nil {
		return nil, fmt.Errorf("the database URL of the server is not valid")
	}
	config, err := pgx.ParseConfig(ownerURL)
	if err != nil {
		return nil, fmt.Errorf("the database URL of the owner is not valid")
	}
	if server.User == config.User {
		return nil, fmt.Errorf("the server needs a database role of its own, not the owner %q", config.User)
	}
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var applied []string
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('nosquare migrate'))`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `create table if not exists schema_migrations (version integer primary key, name text not null,
			checksum text not null, applied_at timestamptz not null default now())`); err != nil {
			return err
		}
		done, err := recorded(ctx, tx)
		if err != nil {
			return err
		}
		for _, m := range migrations() {
			if sum, ok := done[m.version]; ok {
				if sum != m.sum {
					return fmt.Errorf("migration %s was applied with other content", m.name)
				}
				continue
			}
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return fmt.Errorf("migration %s: %w", m.name, err)
			}
			if _, err := tx.Exec(ctx, `insert into schema_migrations (version, name, checksum) values ($1, $2, $3)`,
				m.version, m.name, m.sum); err != nil {
				return err
			}
			applied = append(applied, m.name)
		}
		grants, err := migrationFiles.ReadFile("migrations/grants.sql")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, strings.ReplaceAll(string(grants), "{{role}}", pgx.Identifier{server.User}.Sanitize()))
		if err != nil {
			return fmt.Errorf("grant rights to role %q: %w", server.User, err)
		}
		return nil
	})
	return applied, err
}

func recorded(ctx context.Context, tx pgx.Tx) (map[int]string, error) {
	rows, err := tx.Query(ctx, `select version, checksum from schema_migrations`)
	if err != nil {
		return nil, err
	}
	done := map[int]string{}
	var version int
	var sum string
	_, err = pgx.ForEachRow(rows, []any{&version, &sum}, func() error {
		done[version] = sum
		return nil
	})
	return done, err
}
