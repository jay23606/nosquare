// Command benchmark measures the solver on synthetic houses with known coordinates. It is a tool for development and
// not part of a release.
//
//	go run ./internal/cmd/benchmark -conditions lived-in -profiles normal,full -houses 40
//	go run ./internal/cmd/benchmark -advice -houses 12
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/layer87-labs/nosquare/internal/synth"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	houses := flag.Int("houses", 40, "number of houses")
	first := flag.Int("first-seed", 0, "seed of the first house; develop on seeds from 10000, accept on 0 to 199")
	mistakes := flag.Int("mistakes", 5, "wrong values per house, one at a time")
	profiles := flag.String("profiles", strings.Join(synth.ProfileNames(), ","), "comma separated")
	conditions := flag.String("conditions", strings.Join(slices.Sorted(maps.Keys(synth.Conditions)), ","), "comma separated")
	advice := flag.Bool("advice", false, "compare the advised order of measurements with a random one instead")
	flag.Parse()
	if *houses < 1 {
		return fmt.Errorf("-houses has to be at least 1")
	}
	out := json.NewEncoder(os.Stdout)
	if *advice {
		return follow(ctx, out, *first, *houses)
	}
	for _, condition := range strings.Split(*conditions, ",") {
		for _, profile := range strings.Split(*profiles, ",") {
			start := time.Now()
			results, err := synth.Each(ctx, *first, *houses, func(ctx context.Context, seed uint64) (*synth.Result, error) {
				return synth.Run(ctx, profile, condition, seed, *mistakes)
			})
			if err != nil {
				return fmt.Errorf("%s, %s: %w", condition, profile, err)
			}
			err = out.Encode(struct {
				Condition string        `json:"condition"`
				Profile   string        `json:"profile"`
				FirstSeed int           `json:"first_seed"`
				Seconds   int           `json:"seconds"`
				Result    synth.Summary `json:"result"`
			}{condition, profile, *first, int(time.Since(start).Seconds()), synth.Summarise(results)})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func follow(ctx context.Context, out *json.Encoder, first, houses int) error {
	const most = 100
	for _, order := range []string{"advised", "random"} {
		results, err := synth.Each(ctx, first, houses, func(ctx context.Context, seed uint64) ([]float64, error) {
			return synth.Follow(ctx, seed, order == "advised", most)
		})
		if err != nil {
			return err
		}
		means := make([]float64, len(results[0]))
		for i := range means {
			errors := make([]float64, len(results))
			for k, r := range results {
				errors[k] = r[i]
			}
			means[i] = float64(int(synth.RMS(errors)*10+0.5)) / 10
		}
		err = out.Encode(struct {
			Order     string    `json:"order"`
			FirstSeed int       `json:"first_seed"`
			Houses    int       `json:"houses"`
			Storey    []float64 `json:"storey_rms_after_every_10_values"`
		}{order, first, houses, means})
		if err != nil {
			return err
		}
	}
	return nil
}
