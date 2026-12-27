package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

const cleanUsage = "usage: gaori clean [--scope standalone|scoped|all] [--run-id <id>] (--older-than <Nd> | --all) [--include-incomplete] [--dry-run]"

type singleCleanupAge struct {
	value string
	set   bool
}

func (age *singleCleanupAge) String() string {
	return age.value
}

func (age *singleCleanupAge) Set(value string) error {
	if age.set {
		return fmt.Errorf("--older-than may be specified only once")
	}
	age.value = value
	age.set = true
	return nil
}

func cleanCommand(opts globalOptions, args []string, stdout, stderr io.Writer, now time.Time) int {
	if opts.configSet || opts.outputDirSet || opts.ConfigPath != "" || opts.OutputDir != "" {
		writeLine(stderr, "clean supports only the --repo, --run-id, and --json global options")
		return int(model.ExitCodeConfigError)
	}

	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var olderThan singleCleanupAge
	var scope string
	var all, includeIncomplete, dryRun bool
	fs.StringVar(&scope, "scope", artifacts.CleanScopeStandalone, "cleanup scope: standalone, scoped, or all")
	fs.Var(&olderThan, "older-than", "completed runs older than Nd")
	fs.BoolVar(&all, "all", false, "all eligible runs in the selected scope")
	fs.BoolVar(&includeIncomplete, "include-incomplete", false, "include unlocked incomplete or abandoned runs")
	fs.BoolVar(&dryRun, "dry-run", false, "report without deleting")
	if err := fs.Parse(args); err != nil {
		writeLine(stderr, err)
		return int(model.ExitCodeConfigError)
	}
	if len(fs.Args()) != 0 {
		writeLine(stderr, cleanUsage)
		return int(model.ExitCodeConfigError)
	}

	scopeSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "scope" {
			scopeSet = true
		}
	})
	switch scope {
	case artifacts.CleanScopeStandalone, artifacts.CleanScopeScoped, artifacts.CleanScopeAll:
	default:
		writef(stderr, "unsupported cleanup scope %q\n", scope)
		writeLine(stderr, cleanUsage)
		return int(model.ExitCodeConfigError)
	}

	if opts.runIDSet || opts.RunID != "" {
		if !scopeSet || (scope != artifacts.CleanScopeScoped && scope != artifacts.CleanScopeAll) {
			writeLine(stderr, "--run-id requires explicit --scope scoped or --scope all")
			writeLine(stderr, cleanUsage)
			return int(model.ExitCodeConfigError)
		}
		if err := safety.ValidateArtifactIdentifier("run id", opts.RunID); err != nil {
			writeLine(stderr, err)
			writeLine(stderr, cleanUsage)
			return int(model.ExitCodeConfigError)
		}
	}

	if scope != artifacts.CleanScopeStandalone {
		if olderThan.set {
			writeLine(stderr, "--older-than is supported only with --scope standalone")
			writeLine(stderr, cleanUsage)
			return int(model.ExitCodeConfigError)
		}
		if !all {
			writeLine(stderr, "--all is required with --scope scoped or --scope all")
			writeLine(stderr, cleanUsage)
			return int(model.ExitCodeConfigError)
		}
	}

	if (olderThan.set && all) || (!olderThan.set && !all) {
		writeLine(stderr, "clean requires exactly one of --older-than <Nd> or --all")
		writeLine(stderr, cleanUsage)
		return int(model.ExitCodeConfigError)
	}
	if olderThan.set && olderThan.value == "" {
		writef(stderr, "--older-than %q must be a positive whole-day value such as 30d\n", olderThan.value)
		writeLine(stderr, cleanUsage)
		return int(model.ExitCodeConfigError)
	}

	cutoff, err := cleanCutoff(olderThan.value, all, now)
	if err != nil {
		writeLine(stderr, err)
		writeLine(stderr, cleanUsage)
		return int(model.ExitCodeConfigError)
	}
	result, err := artifacts.Clean(opts.RepoRoot, artifacts.CleanOptions{
		Scope:             scope,
		RunID:             opts.RunID,
		Cutoff:            cutoff,
		HasCutoff:         !all,
		IncludeIncomplete: includeIncomplete,
		DryRun:            dryRun,
	})
	if err != nil {
		writeLine(stderr, err)
		return model.ExitCodeFor(err)
	}
	if opts.JSON {
		data, err := json.Marshal(result)
		if err != nil {
			writeLine(stderr, err)
			return int(model.ExitCodeArtifactError)
		}
		writeLine(stdout, string(data))
		return 0
	}
	label := "run(s)"
	switch scope {
	case artifacts.CleanScopeStandalone:
		label = "standalone run(s)"
	case artifacts.CleanScopeScoped:
		label = "scoped run(s)"
	}
	if result.DryRun {
		writef(stdout, "Would remove %d %s (%d bytes); skipped %d run(s).\n", result.SelectedRuns, label, result.SelectedBytes, result.SkippedRuns)
	} else {
		writef(stdout, "Removed %d %s (%d bytes); skipped %d run(s).\n", result.RemovedRuns, label, result.RemovedBytes, result.SkippedRuns)
	}
	return 0
}

func cleanCutoff(olderThan string, all bool, now time.Time) (time.Time, error) {
	if (olderThan == "" && !all) || (olderThan != "" && all) {
		return time.Time{}, fmt.Errorf("clean requires exactly one of --older-than <Nd> or --all")
	}
	now = now.UTC().Truncate(time.Second)
	if all {
		return now, nil
	}
	if !strings.HasSuffix(olderThan, "d") {
		return time.Time{}, fmt.Errorf("--older-than %q must be a positive whole-day value such as 30d", olderThan)
	}
	daysText := strings.TrimSuffix(olderThan, "d")
	if daysText == "" || strings.HasPrefix(daysText, "+") || strings.HasPrefix(daysText, "-") {
		return time.Time{}, fmt.Errorf("--older-than %q must be a positive whole-day value such as 30d", olderThan)
	}
	days, err := strconv.ParseUint(daysText, 10, 64)
	maxDays := uint64(math.MaxInt64 / int64(24*time.Hour))
	if err != nil || days == 0 || days > maxDays {
		return time.Time{}, fmt.Errorf("--older-than %q must be a positive whole-day value such as 30d", olderThan)
	}
	return now.Add(-time.Duration(days) * 24 * time.Hour), nil
}
