//go:build !integration

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
)

func TestMCPManagerDrainWaitDefaults(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		drainWait time.Duration
		want      time.Duration
	}{
		{name: "constructor_zero", drainWait: 0, want: mcpDrainWait},
		{name: "negative", drainWait: -50 * time.Millisecond, want: mcpDrainWait},
		{name: "positive_override", drainWait: 50 * time.Millisecond, want: 50 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			manager := newMCPManager(globalOptions{RepoRoot: t.TempDir()})
			manager.drainWait = tc.drainWait
			if got := manager.effectiveDrainWait(); got != tc.want {
				t.Fatalf("effectiveDrainWait(%v) = %v, want %v", tc.drainWait, got, tc.want)
			}
		})
	}

	if mcpDrainWait != 3*time.Second {
		t.Fatalf("mcpDrainWait = %v, want 3s", mcpDrainWait)
	}
	if got := (&mcpManager{}).effectiveDrainWait(); got != 3*time.Second {
		t.Fatalf("zero-value mcpManager effectiveDrainWait = %v, want 3s", got)
	}
}

func TestRuntimeDepsZeroAndDefaultLookupEnvParity(t *testing.T) {
	// Intentionally non-parallel: verifies nil/zero-default lookupEnv falls back to real os.LookupEnv.
	const osAmbient = `{"v":1,"refs":["aq:dolgorae:session:os-env-1"]}`
	t.Setenv("AQUARIUM_CONTEXT", osAmbient)

	for _, tc := range []struct {
		name string
		deps runtimeDeps
	}{
		{name: "zero_value", deps: runtimeDeps{}},
		{name: "default_deps", deps: defaultRuntimeDeps()},
	} {
		got, ok := tc.deps.envLookup()("AQUARIUM_CONTEXT")
		if !ok || got != osAmbient {
			t.Fatalf("%s envLookup(AQUARIUM_CONTEXT) = (%q, %v), want (%q, true)", tc.name, got, ok, osAmbient)
		}
	}

	repo := t.TempDir()
	rawFixture := filepath.Join(repo, "sample.raw.log")
	if err := os.WriteFile(rawFixture, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := NewBuildInfo("gaori", "0.1.20", "test", "now")

	// Zero-value runtimeDeps{} matches Run() default os.LookupEnv on summarize.
	var zeroOut, zeroErr bytes.Buffer
	if code := runWithDeps([]string{"--repo", repo, "--run-id", "zero-parity", "--json", "summarize", rawFixture}, &zeroOut, &zeroErr, info, runtimeDeps{}); code != 0 || zeroErr.Len() != 0 {
		t.Fatalf("runWithDeps zero-value summarize failed: code=%d stderr=%q", code, zeroErr.String())
	}
	var zeroRes runResult
	if err := json.Unmarshal(zeroOut.Bytes(), &zeroRes); err != nil {
		t.Fatal(err)
	}
	var zeroStatus model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(zeroRes.StatusJSON)), &zeroStatus)
	if !slices.Equal(zeroStatus.ContextRefs, []string{"aq:dolgorae:session:os-env-1"}) {
		t.Fatalf("zero-value runtimeDeps status context_refs = %v, want [aq:dolgorae:session:os-env-1]", zeroStatus.ContextRefs)
	}

	// Zero-value executionObserver{} falls back to os.LookupEnv on executeRunContext.
	stubExec := func(_ context.Context, _, commandID string, tags []string, parser string, argv []string, _ int, _ io.Writer) (model.RunOutput, error) {
		return model.RunOutput{
			Metadata: model.RunMetadata{CommandID: commandID, Tags: tags, Parser: parser, CommandArgv: argv},
			Status:   model.RunStatusPassed,
			Evidence: capturedTestEvidence(t, []byte("ok\n")),
		}, nil
	}
	execRes, execCode, err := executeRunContext(context.Background(), model.RunRequest{
		RepoRoot:    repo,
		RunID:       "zero-exec-parity",
		Mode:        model.RunModeAdHoc,
		Tags:        []string{"unit"},
		Parser:      "generic",
		CommandArgv: []string{"true"},
	}, stubExec, executionObserver{})
	if err != nil || execCode != 0 {
		t.Fatalf("executeRunContext zero-value observer failed: code=%d err=%v", execCode, err)
	}
	var execStatus model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(execRes.StatusJSON)), &execStatus)
	if !slices.Equal(execStatus.ContextRefs, []string{"aq:dolgorae:session:os-env-1"}) {
		t.Fatalf("zero-value executionObserver status context_refs = %v, want [aq:dolgorae:session:os-env-1]", execStatus.ContextRefs)
	}

	// Explicit lookupEnv override isolates from ambient OS AQUARIUM_CONTEXT.
	const injectedAmbient = `{"v":1,"refs":["aq:dolgorae:session:injected-1"]}`
	injectedDeps := runtimeDeps{
		lookupEnv: func(key string) (string, bool) {
			if key == "AQUARIUM_CONTEXT" {
				return injectedAmbient, true
			}
			return "", false
		},
	}
	var injOut, injErr bytes.Buffer
	if code := runWithDeps([]string{"--repo", repo, "--run-id", "injected-parity", "--json", "summarize", rawFixture}, &injOut, &injErr, info, injectedDeps); code != 0 || injErr.Len() != 0 {
		t.Fatalf("runWithDeps injected summarize failed: code=%d stderr=%q", code, injErr.String())
	}
	var injRes runResult
	if err := json.Unmarshal(injOut.Bytes(), &injRes); err != nil {
		t.Fatal(err)
	}
	var injStatus model.Status
	readJSONArtifact(t, filepath.Join(repo, filepath.FromSlash(injRes.StatusJSON)), &injStatus)
	if !slices.Equal(injStatus.ContextRefs, []string{"aq:dolgorae:session:injected-1"}) {
		t.Fatalf("injected lookupEnv status context_refs = %v, want [aq:dolgorae:session:injected-1]", injStatus.ContextRefs)
	}
}
