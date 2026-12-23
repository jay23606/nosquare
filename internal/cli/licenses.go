package cli

import (
	"context"
	"flag"
	"strings"

	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/internal/licenses"
)

func licensesCommand(*app, *flag.FlagSet) func(context.Context, []string) (result, error) {
	return func(_ context.Context, args []string) (result, error) {
		if len(args) > 0 {
			return result{}, fault.New(fault.Usage, "", "this command takes no argument")
		}
		return result{data: struct {
			Text string `json:"text"`
		}{licenses.Text}, lines: strings.Split(strings.TrimRight(licenses.Text, "\n"), "\n")}, nil
	}
}
