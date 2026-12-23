package store

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Verified counts what was checked and lists what is wrong.
type Verified struct {
	Blobs      int      `json:"blobs"`
	Versions   int      `json:"versions"`
	Geometries int      `json:"geometries"`
	Problems   []string `json:"problems"`
}

// Verify reads every blob and every manifest as the owner of the tables. It changes nothing. It sees the database as it
// was at one moment, so it may run beside a working server. An error means that the check did not finish, and says where;
// damage is never an error but a problem.
func Verify(ctx context.Context, ownerURL string) (Verified, error) {
	v := Verified{Problems: []string{}}
	pool, err := connect(ctx, ownerURL)
	if err != nil {
		return v, err
	}
	defer pool.Close()
	step := "begin"
	if err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		// an error is better than a check that silently skips what row-level security hides
		if _, err := tx.Exec(ctx, `set local row_security = off; set local statement_timeout = 0`); err != nil {
			return err
		}
		known := map[string]int64{}
		step = "blobs"
		if err := v.contents(ctx, tx, step, &v.Blobs, known); err != nil {
			return err
		}
		step = "geometries"
		if err := v.contents(ctx, tx, step, &v.Geometries, nil); err != nil {
			return err
		}
		step = "versions"
		return v.manifests(ctx, tx, known)
	}); err != nil {
		return v, fmt.Errorf("the check stopped in %s, after %d files, %d results and %d versions with %d problems: %w",
			step, v.Blobs, v.Geometries, v.Versions, len(v.Problems), err)
	}
	slices.Sort(v.Problems)
	return v, nil
}

func (v *Verified) problem(format string, args ...any) {
	v.Problems = append(v.Problems, fmt.Sprintf(format, args...))
}

func (v *Verified) contents(ctx context.Context, tx pgx.Tx, table string, count *int, known map[string]int64) error {
	rows, err := tx.Query(ctx, `select building_id::text, hash, raw_size, data from `+table)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var building string
		var hash, data []byte
		var size int64
		if err := rows.Scan(&building, &hash, &size, &data); err != nil {
			return err
		}
		*count++
		name := hex.EncodeToString(hash)
		if raw, err := Unpack(data, size, name); err != nil {
			v.problem("building %s, %s %s, %d bytes stored: %v", building, table, name, len(data), err)
		} else if int64(len(raw)) != size {
			v.problem("building %s, %s %s: size is %d, not %d", building, table, name, len(raw), size)
		}
		if known != nil {
			known[building+"/"+name] = size
		}
	}
	return rows.Err()
}

func (v *Verified) manifests(ctx context.Context, tx pgx.Tx, known map[string]int64) error {
	rows, err := tx.Query(ctx, `select building_id::text, id::text, seq, created_at::text, manifest from versions`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var building, id, at string
		var seq int
		var raw []byte
		if err := rows.Scan(&building, &id, &seq, &at, &raw); err != nil {
			return err
		}
		v.Versions++
		where := fmt.Sprintf("building %s, version %d (%s) of %s", building, seq, id, at)
		var manifest Manifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			v.problem("%s: the list of files is not readable: %v", where, err)
			continue
		}
		for path, entry := range manifest {
			if size, ok := known[building+"/"+entry.Hash]; !ok {
				v.problem("%s: the content %s of %s is missing", where, entry.Hash, path)
			} else if size != entry.Size {
				v.problem("%s: %s has %d bytes, not %d", where, path, size, entry.Size)
			}
		}
	}
	return rows.Err()
}
