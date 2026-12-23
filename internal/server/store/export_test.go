package store

import "github.com/jackc/pgx/v5/pgxpool"

// Pool lets a test look at the connections the store hands out.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }
