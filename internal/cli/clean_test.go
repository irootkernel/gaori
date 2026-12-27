//go:build !integration

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/artifacts"
	"github.com/irootkernel/gaori/internal/model"
)

func TestCleanScopeAndFlagValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.August, 9, 12, 0, 0, 0, time.UTC)

	t.Run("flag validation matrix", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			opts globalOptions
			args []string
		}{
			{name: "unknown scope", args: []string{"--scope", "other", "--all"}},
			{name: "run-id without scope", opts: globalOptions{RunID: "slot", runIDSet: true}, args: []string{"--all"}},
			{name: "run-id explicit standalone", opts: globalOptions{RunID: "slot", runIDSet: true}, args: []string{"--scope", "standalone", "--all"}},
			{name: "empty run-id scoped", opts: globalOptions{runIDSet: true}, args: []string{"--scope", "scoped", "--all"}},
			{name: "invalid run-id scoped", opts: globalOptions{RunID: "bad/id", runIDSet: true}, args: []string{"--scope", "scoped", "--all"}},
			{name: "scoped missing all", args: []string{"--scope", "scoped"}},
			{name: "all missing all", args: []string{"--scope", "all"}},
			{name: "scoped older-than", args: []string{"--scope", "scoped", "--older-than", "7d"}},
			{name: "all older-than", args: []string{"--scope", "all", "--older-than", "7d"}},
			{name: "scoped older-than with all", args: []string{"--scope", "scoped", "--all", "--older-than", "7d"}},
			{name: "empty older-than alone", args: []string{"--older-than="}},
			{name: "all with empty older-than", args: []string{"--all", "--older-than=", "--include-incomplete"}},
			{name: "scoped all with empty older-than", args: []string{"--scope", "scoped", "--all", "--older-than="}},
			{name: "config rejected", opts: globalOptions{ConfigPath: "c.yaml", configSet: true}, args: []string{"--all"}},
			{name: "output-dir rejected", opts: globalOptions{OutputDir: "out", outputDirSet: true}, args: []string{"--all"}},
			{name: "include-incomplete alone", args: []string{"--include-incomplete"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				opts := tc.opts
				opts.RepoRoot = t.TempDir()
				var stdout, stderr bytes.Buffer
				if code := cleanCommand(opts, tc.args, &stdout, &stderr, now); code != int(model.ExitCodeConfigError) {
					t.Fatalf("exit=%d stdout=%q stderr=%q, want 2", code, stdout.String(), stderr.String())
				}
			})
		}
	})

	t.Run("scope value parsing is position independent", func(t *testing.T) {
		t.Parallel()
		opts, remaining, err := parseGlobalOptions([]string{"clean", "--scope", "scoped", "--run-id", "slot", "--all", "--json"})
		if err != nil {
			t.Fatalf("parseGlobalOptions: %v", err)
		}
		if opts.RunID != "slot" || !opts.runIDSet || !opts.JSON {
			t.Fatalf("unexpected global opts: %+v", opts)
		}
		if len(remaining) != 4 || remaining[0] != "clean" || remaining[1] != "--scope" || remaining[2] != "scoped" || remaining[3] != "--all" {
			t.Fatalf("unexpected remaining args: %v", remaining)
		}
	})

	t.Run("human wording json fields and absent scoped dry-runs", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		standalone := filepath.Join(repo, ".gaori", "runs", "standalone", "20260701T000000")
		if err := os.MkdirAll(standalone, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(standalone, "unit.status.json"), []byte("done\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		// Absent scoped dir under --scope all still selects standalone.
		var stdout, stderr bytes.Buffer
		code := cleanCommand(globalOptions{RepoRoot: repo}, []string{"--scope", "all", "--all", "--dry-run"}, &stdout, &stderr, now)
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
		if got := stdout.String(); got != "Would remove 1 run(s) (5 bytes); skipped 0 run(s).\n" {
			t.Fatalf("unexpected all human output %q", got)
		}

		// Scoped directory exists; missing --run-id under --scope all still selects standalone.
		scopedSlot := filepath.Join(repo, ".gaori", "runs", "scoped", "slot-1", "artifacts", "test")
		if err := os.MkdirAll(scopedSlot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(scopedSlot, "unit.status.json"), []byte("ok\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		stdout.Reset()
		stderr.Reset()
		code = cleanCommand(globalOptions{RepoRoot: repo, JSON: true}, []string{"--scope", "all", "--all", "--dry-run"}, &stdout, &stderr, now)
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(stdout.Bytes(), &fields); err != nil || len(fields) != 6 {
			t.Fatalf("expected 6-field JSON, got %q err=%v", stdout.String(), err)
		}
		var res artifacts.CleanupResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil || res.SelectedRuns != 2 || res.SelectedBytes != 8 {
			t.Fatalf("unexpected json result %+v err=%v", res, err)
		}

		stdout.Reset()
		stderr.Reset()
		code = cleanCommand(globalOptions{RepoRoot: repo, RunID: "absent", runIDSet: true}, []string{"--scope", "all", "--all", "--dry-run"}, &stdout, &stderr, now)
		if code != 0 || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), "Would remove 1 run(s) (5 bytes)") {
			t.Fatalf("absent run-id under all: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		code = cleanCommand(globalOptions{RepoRoot: repo}, []string{"--scope", "scoped", "--all"}, &stdout, &stderr, now)
		if code != 0 || stderr.Len() != 0 || stdout.String() != "Removed 1 scoped run(s) (3 bytes); skipped 0 run(s).\n" {
			t.Fatalf("scoped remove: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		code = cleanCommand(globalOptions{RepoRoot: repo}, []string{"--scope", "standalone", "--older-than", "7d", "--include-incomplete"}, &stdout, &stderr, now)
		if code != 0 || stderr.Len() != 0 || stdout.String() != "Removed 1 standalone run(s) (5 bytes); skipped 0 run(s).\n" {
			t.Fatalf("standalone remove: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
}
