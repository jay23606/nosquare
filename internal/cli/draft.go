package cli

import (
	"context"
	"errors"
	"flag"

	"github.com/layer87-labs/nosquare/draft"
	"github.com/layer87-labs/nosquare/fault"
)

func draftCommand(a *app, flags *flag.FlagSet) func(context.Context, []string) (result, error) {
	replace := flags.Bool("replace", false, "write a revision again that is already drafted")
	return func(ctx context.Context, args []string) (r result, err error) {
		if len(args) == 0 {
			return result{}, fault.New(fault.Usage, "", "the sheet of the drawing is missing, a YAML file")
		}
		dir, err := directory(args, 1)
		if err != nil {
			return result{}, err
		}
		data, err := readLimited(args[0])
		if err != nil {
			return result{}, err
		}
		store, _, err := a.open(dir)
		if err != nil {
			return result{}, err
		}
		defer func() { err = errors.Join(err, store.Close()) }()
		made, err := draft.Apply(ctx, store, data, args[0], *replace)
		if err != nil {
			return result{}, err
		}
		lines := []string{a.t("%d rooms, %d walls, %d openings", len(made.Rooms), len(made.Walls), len(made.Openings))}
		remarks := []string{}
		for _, remark := range made.Remarks {
			remarks = append(remarks, remark.In(a.lang))
			lines = append(lines, a.t("look at: %s", remark.In(a.lang)))
		}
		return result{
			data: struct {
				Files    []string `json:"files"`
				Rooms    []string `json:"rooms"`
				Walls    []string `json:"walls"`
				Openings []string `json:"openings"`
				Remarks  []string `json:"remarks"`
			}{made.Files, made.Rooms, made.Walls, made.Openings, remarks},
			lines: lines, next: "nosquare derive",
		}, nil
	}
}
