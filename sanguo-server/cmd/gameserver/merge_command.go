package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/game"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pkg/clock"
)

func runMergeCommand(service *liveops.MergeService, arguments []string) error {
	flags := flag.NewFlagSet("gameserver merge", flag.ContinueOnError)
	phase := flags.String("phase", "preview", "preview, prepare, or apply")
	group := flags.String("servers", "", "comma-separated source server IDs, including the retained server")
	target := flags.Int64("target", 0, "retained logical server")
	batch := flags.String("batch", "", "durable merge batch identifier")
	monday := flags.String("monday", "", "Shanghai maintenance date in YYYY-MM-DD format")
	confirm := flags.Bool("confirm-neighborhood", false, "operator confirmed geographic and opening-date proximity")
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *group == "" {
		return errors.New("provide --servers, --target and --batch for a merge plan")
	}
	request := liveops.MergeRequest{BatchID: *batch, Target: *target, WindowMonday: *monday, ConfirmNeighborhood: *confirm}
	for _, raw := range strings.Split(*group, ",") {
		n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || n <= 0 {
			return errors.New("invalid source server ID")
		}
		request.Sources = append(request.Sources, n)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	var plan liveops.MergePlan
	var err error
	switch *phase {
	case "preview":
		plan, err = service.Preview(ctx, request)
	case "prepare":
		plan, err = service.Prepare(ctx, request)
	case "apply":
		plan, err = service.Apply(ctx, request)
	default:
		return errors.New("merge --phase must be preview, prepare, or apply")
	}
	if err != nil {
		return err
	}
	report := json.NewEncoder(os.Stdout)
	report.SetIndent("", "  ")
	return report.Encode(plan)
}

func mergeBoundary(jobs []realmJob) func(context.Context, int64, time.Time) error {
	return func(ctx context.Context, server int64, at time.Time) error {
		oldWeek := clock.WeekStart(at).Add(-time.Second)
		for _, job := range jobs {
			var due time.Time
			switch job.name {
			case "sandtable_phase", "imperial_phase":
				due = oldWeek
			case "arena_rank", "demon_rank", "sheji_week":
				due = at
			default:
				continue
			}
			if err := job.run(ctx, server, due); err != nil {
				return err
			}
		}
		return nil
	}
}

func bindRealmJobs(live realmOperations, server int64, jobs []realmJob) []game.Job {
	out := make([]game.Job, 0, len(jobs)+1)
	out = append(out, game.Job{Name: "merge_recovery", Run: live.merge.RecoverExpired})
	for _, job := range jobs {
		out = append(out, game.Job{Name: job.name, Run: func(ctx context.Context, at time.Time) error {
			allowed, err := live.merge.AllowJob(ctx, server, job.name, at)
			if err != nil || !allowed {
				return err
			}
			if err = job.run(ctx, server, at); err != nil {
				return err
			}
			if job.name != "liveops_commercial" {
				return nil
			}
			sources, err := live.merge.FoldedSources(ctx, server)
			if err != nil {
				return err
			}
			for _, source := range sources {
				if err := live.commercial.TickMergedSource(ctx, source.ServerID, source.Cutover, at); err != nil {
					return err
				}
			}
			return nil
		}})
	}
	return out
}
