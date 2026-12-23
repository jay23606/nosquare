package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/canon"
	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/internal/i18n"
	"github.com/layer87-labs/nosquare/storage"
)

func initCommand(a *app, flags *flag.FlagSet) func(context.Context, []string) (result, error) {
	name := flags.String("name", "New building", "display name")
	locale := flags.String("locale", "en", "language of the building")
	return func(ctx context.Context, args []string) (r result, err error) {
		dir, err := directory(args, 0)
		if err != nil {
			return result{}, err
		}
		if err := os.MkdirAll(filepath.Join(dir, "observations"), 0o755); err != nil {
			return result{}, fault.Wrap(fault.IO, dir, err)
		}
		store, err := storage.OpenDir(dir)
		if err != nil {
			return result{}, fault.Wrap(fault.IO, dir, err)
		}
		defer func() { err = errors.Join(err, store.Close()) }()
		files, err := building.Create(ctx, store, *name, *locale)
		if err != nil {
			return result{}, err
		}
		if a.lang == "" {
			a.lang = i18n.Language(*locale)
		}
		return result{
			data: struct {
				Directory string   `json:"directory"`
				Files     []string `json:"files"`
			}{dir, files},
			lines: []string{a.t("created %s", dir)},
			next:  "describe rooms and walls in model/storeys/ground.yaml, then nosquare obs add",
		}, nil
	}
}

func addCommand(a *app, flags *flag.FlagSet) func(context.Context, []string) (result, error) {
	session := flags.String("session", "", "e.g. 2026-12-23-a; one session has one writer (required)")
	file := flags.String("file", "", "JSON array, single object or JSONL; default: standard input")
	confirmed := flags.Bool("confirmed", false, "accept values outside the expectation window")
	by := flags.String("by", "", "who measured")
	return func(ctx context.Context, args []string) (r result, err error) {
		dir, err := directory(args, 0)
		if err != nil {
			return result{}, err
		}
		if *session == "" {
			return result{}, fault.New(fault.Usage, "--session", "is required")
		}
		store, _, err := a.open(dir)
		if err != nil {
			return result{}, err
		}
		defer func() { err = errors.Join(err, store.Close()) }()
		b, err := building.Load(ctx, store, building.Limits{})
		if err != nil {
			return result{}, err
		}
		rows, err := a.readRows(*file)
		if err != nil {
			return result{}, err
		}
		expect, err := storedDistances(ctx, store)
		if err != nil {
			return result{}, err
		}
		added, err := b.Add(ctx, store, *session, rows, building.AddOptions{
			By: *by, Time: time.Now().UTC().Format("2006-01-02T15:04:05-07:00"), Confirmed: *confirmed, Expect: expect,
		})
		if err != nil {
			return result{}, err
		}
		ids, lines := []string{}, []string{}
		for _, row := range added {
			ids = append(ids, row.Get("id").Text)
			lines = append(lines, a.t("added %s", row.Get("id").Text))
		}
		return result{data: struct {
			Added []string `json:"added"`
		}{ids}, lines: lines, next: "nosquare plan"}, nil
	}
}

func (a *app) readRows(file string) ([]*canon.Node, error) {
	in, place := a.In, "standard input"
	if file != "" {
		opened, err := os.Open(file)
		if err != nil {
			return nil, fault.Wrap(fault.IO, file, err)
		}
		defer func() { _ = opened.Close() }() // only read
		in, place = opened, file
	}
	data, err := io.ReadAll(io.LimitReader(in, building.DefaultLimits.FileBytes))
	if err != nil {
		return nil, fault.Wrap(fault.IO, place, err)
	}
	if json.Valid(data) {
		node, err := canon.ParseJSON(data, place)
		if err != nil {
			return nil, err
		}
		if node.Kind == canon.List {
			return node.Items, nil
		}
		return []*canon.Node{node}, nil
	}
	rows, _, err := canon.ParseJSONL(data, place)
	return rows, err
}

// storedDistances compares new measurements with the geometry that was derived last. Without one, or with one that
// is not readable, nothing is expected.
func storedDistances(ctx context.Context, store building.Reader) (func(from, to string) (float64, bool), error) {
	data, err := building.ReadFile(ctx, store, "derived/geometry.json", 1<<30)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var stored struct {
		Points []struct {
			ID   string
			X, Y *float64
		}
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fault.Wrap(fault.Parse, "derived/geometry.json", err)
	}
	at := map[string][2]float64{}
	for _, p := range stored.Points {
		if p.X != nil && p.Y != nil {
			at[p.ID] = [2]float64{*p.X, *p.Y}
		}
	}
	return func(from, to string) (float64, bool) {
		p, okFrom := at[from]
		q, okTo := at[to]
		return math.Hypot(p[0]-q[0], p[1]-q[1]), okFrom && okTo
	}, nil
}
