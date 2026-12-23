package store_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/layer87-labs/nosquare/internal/server/store"
)

// Whoever checks a running instance must not be told about damage that is only somebody at work.
func TestVerifyWhileEverythingChanges(t *testing.T) {
	w := newWorld(t)
	duration := 4 * time.Second
	if s := os.Getenv("NOSQUARE_VERIFY_SOAK"); s != "" { // for a longer search by hand, e.g. 5m
		duration, _ = time.ParseDuration(s)
	}
	end := time.Now().Add(duration)
	few := limits
	few.Versions, few.PerDay = 5, 1<<30 // so that old versions and their contents go all the time
	var work sync.WaitGroup
	for n := range 3 {
		owner := w.account(fmt.Sprintf("owner%d@example.org", n))
		work.Go(func() {
			ctx := context.Background()
			for round := 0; time.Now().Before(end); round++ {
				var id string
				if err := w.Store.As(ctx, owner, func(tx *store.Tx) (err error) {
					id, err = tx.CreateBuilding(ctx, "House", 1<<20)
					return err
				}); err != nil {
					t.Error(err)
					return
				}
				head := ""
				for i := range 12 {
					files := map[string][]byte{"nosquare.yaml": []byte("schema: 1"), "observations/a.jsonl": fmt.Appendf(nil, "%d %d %d", n, round, i),
						"observations/b.jsonl": fmt.Appendf(make([]byte, 20000), "%d %d %d", i, n, round)}
					if err := w.Store.As(ctx, owner, func(tx *store.Tx) error {
						v, _, err := tx.AddVersion(ctx, version(id, head, files), few)
						head = v.ID
						return err
					}); err != nil {
						t.Error(err)
						return
					}
				}
				if err := w.Store.As(ctx, owner, func(tx *store.Tx) error { return tx.DeleteBuilding(ctx, id) }); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	work.Go(func() {
		for time.Now().Before(end) {
			w.owner(`update buildings set deleted_at = deleted_at - interval '31 days' where deleted_at is not null`)
			if err := w.Store.As(context.Background(), store.System, func(tx *store.Tx) error { return tx.Sweep(context.Background()) }); err != nil {
				t.Error(err)
			}
		}
	})
	runs, versions := 0, 0
	for time.Now().Before(end) {
		v, err := store.Verify(t.Context(), w.OwnerURL)
		if err != nil || len(v.Problems) > 0 {
			t.Errorf("run %d: %d problems, first %.1q, %v", runs, len(v.Problems), v.Problems, err)
			break
		}
		runs, versions = runs+1, versions+v.Versions
	}
	work.Wait()
	t.Logf("%d runs, %d versions checked", runs, versions)
	if versions == 0 {
		t.Error("nothing was checked")
	}
}
