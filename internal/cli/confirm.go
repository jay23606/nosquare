package cli

import (
	"context"
	"errors"
	"flag"
	"math"
	"slices"
	"strings"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/canon"
	"github.com/layer87-labs/nosquare/check"
	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/geometry"
)

const findingsPath = "findings.yaml"

// band is how far a confirmed value may move before the finding opens again, by unit.
var band = map[string]float64{"degrees": 1, "mm": 10, "mm/m": 3}

// confirmCommand records that a person says an unusual value is real.
func confirmCommand(a *app, flags *flag.FlagSet) func(context.Context, []string) (result, error) {
	by := flags.String("by", "", "who confirmed it (required)")
	statement := flags.String("statement", "", "what they said (required)")
	date := flags.String("date", today(), "when, as YYYY-MM-DD")
	within := flags.Float64("within", 0, "reopen when the value moves by more than this, in the unit of the finding")
	return a.withResult(1, func(ctx context.Context, d derived, args []string) (result, error) {
		if len(args) == 0 || *by == "" || *statement == "" {
			return result{}, fault.New(fault.Usage, "confirm", "a finding, --by and --statement are needed")
		}
		if *within < 0 || math.IsNaN(*within) || math.IsInf(*within, 0) {
			return result{}, fault.New(fault.Usage, "--within", "has to be a positive number")
		}
		found, err := d.findings(ctx)
		if err != nil {
			return result{}, err
		}
		i := slices.IndexFunc(found, func(f check.Finding) bool { return f.ID == args[0] })
		if i < 0 {
			return result{}, fault.New(fault.Ref, args[0], "no such finding; nosquare check lists them")
		}
		f := found[i]
		if f.Class != check.Anomaly || f.Value == nil {
			return result{}, fault.New(fault.Usage, f.ID, "only something unusual but possible can be confirmed; this needs a measurement")
		}
		tolerance := *within
		if tolerance == 0 {
			tolerance = max(band[f.Unit], 1)
		}
		entry, err := canon.FromValue(map[string]any{
			"id": f.ID, "rule": f.Rule, "objects": f.Objects, "status": string(check.Confirmed),
			"derived":      map[string]any{"value": *f.Value, "unit": f.Unit},
			"confirmation": map[string]any{"statement": *statement, "by": *by, "at": *date, "valid_within": tolerance},
		})
		if err != nil {
			return result{}, fault.Wrap(fault.Usage, f.ID, err)
		}
		if err := record(ctx, d, f.ID, entry); err != nil {
			return result{}, err
		}
		return result{
			data: struct {
				Finding string  `json:"finding"`
				Within  float64 `json:"valid_within"`
			}{f.ID, tolerance},
			lines: []string{a.t("confirmed %s: it opens again when the value moves by more than %v %s", f.ID, tolerance, a.t(f.Unit))},
			next:  "nosquare check",
		}, nil
	})
}

// record puts an entry into findings.yaml and derives again where a geometry is stored, so that it stays current.
func record(ctx context.Context, d derived, id string, entry *canon.Node) (err error) {
	content := []byte("findings: []\n")
	before, err := building.ReadFile(ctx, d.store, findingsPath, building.DefaultLimits.FileBytes)
	existed := err == nil
	if existed {
		content = before
	} else if !strings.Contains(err.Error(), findingsPath) {
		return err
	}
	root, err := canon.ParseYAML(content, findingsPath)
	if err != nil {
		return err
	}
	list := root.Get("findings")
	if list == nil || list.Kind != canon.List {
		list = &canon.Node{Kind: canon.List}
		root.Set("findings", list)
	}
	list.Items = slices.DeleteFunc(list.Items, func(n *canon.Node) bool {
		old := n.Get("id")
		return old != nil && old.Text == id
	})
	list.Items = append(list.Items, entry)
	if err := d.store.Write(ctx, findingsPath, root.YAML()); err != nil {
		return fault.Wrap(fault.IO, findingsPath, err)
	}
	stored, err := geometry.StoredHash(ctx, d.store)
	if err != nil || stored == "" {
		return err
	}
	b, err := building.Load(ctx, d.store, building.Limits{})
	if err != nil {
		if existed {
			err = errors.Join(err, d.store.Write(ctx, findingsPath, before))
		}
		return err
	}
	g, err := geometry.Derive(ctx, b, geometry.Options{})
	if err != nil {
		return err
	}
	return g.Write(ctx, d.store)
}
