//go:build !integration

package cli

import (
	"slices"
	"testing"
)

func TestParseGlobalOptionsAcceptsFlexiblePositions(t *testing.T) {
	t.Parallel()
	opts, remaining, err := parseGlobalOptions([]string{
		"rules", "show", "rule-1", "--json", "--repo=project", "--config", "config.yaml", "--run-id", "run-1", "--output-dir=out",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.JSON || opts.RepoRoot != "project" || opts.ConfigPath != "config.yaml" || opts.RunID != "run-1" || opts.OutputDir != "out" {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if !slices.Equal(remaining, []string{"rules", "show", "rule-1"}) {
		t.Fatalf("remaining=%q", remaining)
	}
}

func TestParseGlobalOptionsDoesNotTreatPositionalOptionNamesAsFlags(t *testing.T) {
	t.Parallel()
	opts, remaining, err := parseGlobalOptions([]string{"rules", "search", "tag", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.JSON {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if !slices.Equal(remaining, []string{"rules", "search", "tag"}) {
		t.Fatalf("remaining=%q", remaining)
	}

	if _, _, err := parseGlobalOptions([]string{"rules", "search", "tag", "--verbose", "--version"}); err == nil {
		t.Fatal("removed global option after positional operand was accepted")
	}
}

func TestParseGlobalOptionsPreservesCommandValuesAndChildBoundary(t *testing.T) {
	t.Parallel()
	readOpts, readArgs, err := parseGlobalOptions([]string{"runs", "show", "--attempt-id", "--json", "--repo", "project", "--", "--config"})
	if err != nil || readOpts.JSON || readOpts.readForbidden || readOpts.RepoRoot != "project" ||
		!slices.Equal(readArgs, []string{"runs", "show", "--attempt-id", "--json", "--", "--config"}) {
		t.Fatalf("read opts=%+v args=%v err=%v", readOpts, readArgs, err)
	}
	opts, remaining, err := parseGlobalOptions([]string{
		"rules", "delete", "rule-1", "--reason", "--json", "--repo", "project",
	})
	if err != nil {
		t.Fatal(err)
	}
	if opts.JSON || opts.RepoRoot != "project" {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if !slices.Equal(remaining, []string{"rules", "delete", "rule-1", "--reason", "--json"}) {
		t.Fatalf("remaining=%q", remaining)
	}

	opts, remaining, err = parseGlobalOptions([]string{"rules", "delete", "rule-1", "--reason", "--verbose", "--version"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.ShowVersion {
		t.Fatalf("unexpected value options: %+v", opts)
	}
	if !slices.Equal(remaining, []string{"rules", "delete", "rule-1", "--reason", "--verbose"}) {
		t.Fatalf("value remaining=%q", remaining)
	}

	opts, remaining, err = parseGlobalOptions([]string{"run", "--json", "--tag", "unit", "--", "tool", "--json", "--repo", "child", "--verbose", "--lane", "--version"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.JSON || opts.RepoRoot != "" || opts.ShowVersion {
		t.Fatalf("unexpected boundary options: %+v", opts)
	}
	if !slices.Equal(remaining, []string{"run", "--tag", "unit", "--", "tool", "--json", "--repo", "child", "--verbose", "--lane", "--version"}) {
		t.Fatalf("boundary remaining=%q", remaining)
	}

	opts, remaining, err = parseGlobalOptions([]string{"run", "unit", "--context-ref", "--json", "--repo", "project"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.JSON || opts.RepoRoot != "project" || !slices.Equal(remaining, []string{"run", "unit", "--context-ref", "--json"}) {
		t.Fatalf("run context-ref value opts=%+v remaining=%q", opts, remaining)
	}

	opts, remaining, err = parseGlobalOptions([]string{"summarize", "--context-ref", "--json", "raw.log", "--repo", "project"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.JSON || opts.RepoRoot != "project" || !slices.Equal(remaining, []string{"summarize", "--context-ref", "--json", "raw.log"}) {
		t.Fatalf("summarize context-ref value opts=%+v remaining=%q", opts, remaining)
	}
}

func TestParseGlobalOptionsPreservesExplicitSearchOperandBoundary(t *testing.T) {
	t.Parallel()
	opts, remaining, err := parseGlobalOptions([]string{"rules", "search", "--repo", "project", "--", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.RepoRoot != "project" || opts.JSON {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if !slices.Equal(remaining, []string{"rules", "search", "--", "--json"}) {
		t.Fatalf("remaining=%q", remaining)
	}
}

func TestParseGlobalOptionsRejectsInvalidValues(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"run", "unit", "--repo"},
		{"run", "unit", "--json=maybe"},
		{"--verbose", "--version"},
		{"run", "--verbose", "unit", "--version"},
		{"run", "unit", "--no-color=false", "--version"},
		{"run", "--lane", "unit", "--version"},
	} {
		if _, _, err := parseGlobalOptions(args); err == nil {
			t.Fatalf("expected %q to fail", args)
		}
	}
}
