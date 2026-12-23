// Package testdb gives every test a PostgreSQL database of its own.
package testdb

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/layer87-labs/nosquare/internal/server/store"
)

// DB is a migrated, empty database.
type DB struct {
	OwnerURL  string // role that owns the tables
	ServerURL string // restricted role of the server
	Store     *store.Store
}

// New creates a database and drops it after the test. It needs NOSQUARE_TEST_DATABASE_URL with a superuser, e.g. of
// `docker run --rm -e POSTGRES_PASSWORD=test -p 127.0.0.1:55432:5432 postgres:18-alpine`; without it the test is skipped.
func New(t testing.TB) *DB {
	t.Helper()
	db := Empty(t)
	if _, err := store.Migrate(t.Context(), db.OwnerURL, db.ServerURL); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(t.Context(), db.ServerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	db.Store = s
	return db
}

// Empty creates a database without tables.
func Empty(t testing.TB) *DB {
	t.Helper()
	admin := os.Getenv("NOSQUARE_TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("NOSQUARE_TEST_DATABASE_URL is not set")
	}
	name := "test_" + strings.ReplaceAll(store.NewID(), "-", "")
	run := func(ctx context.Context, sql ...string) {
		conn, err := pgx.Connect(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(ctx) }()
		for _, statement := range sql {
			if _, err := conn.Exec(ctx, statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}
	run(t.Context(),
		`create role `+name+`_owner login password 'test'`, `create role `+name+`_server login password 'test'`,
		`create database `+name+` owner `+name+`_owner`)
	t.Cleanup(func() {
		run(context.Background(), `drop database `+name+` with (force)`, `drop role `+name+`_owner`, `drop role `+name+`_server`)
	})
	as := func(role string) string {
		u, err := url.Parse(admin)
		if err != nil {
			t.Fatal(err)
		}
		u.User, u.Path = url.UserPassword(name+role, "test"), "/"+name
		return u.String()
	}
	return &DB{OwnerURL: as("_owner"), ServerURL: as("_server")}
}
