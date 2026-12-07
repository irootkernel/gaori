package e2e

import (
	"os/exec"
	"strings"
	"testing"
)

func TestBinaryHelpHierarchy(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	for _, test := range []struct {
		args []string
		want string
	}{
		{args: []string{"--help"}, want: "Usage: gaori"},
		{args: []string{"help", "run"}, want: "gaori run <command-id>"},
		{args: []string{"--json", "help", "run"}, want: "gaori run <command-id>"},
		{args: []string{"help", "run", "--json"}, want: "gaori run <command-id>"},
		{args: []string{"rules", "propose", "--help"}, want: "--span <start:end>"},
		{args: []string{"rules", "search", "tag", "--help"}, want: "gaori rules search"},
		{args: []string{"runs", "show", "--help"}, want: "gaori.runs-show/v1"},
		{args: []string{"runs", "list", "--help"}, want: "--scope standalone|scoped|all"},
		{args: []string{"runs", "list", "--help"}, want: "--cursor <token>"},
		{args: []string{"runs", "list", "--help"}, want: "defaults to 20 and accepts 1 through 50"},
		{args: []string{"runs", "list", "--help"}, want: "gaori.runs-list/v1"},
		{args: []string{"--json", "runs", "--help"}, want: "gaori runs <command>"},
		{args: []string{"help", "excerpt"}, want: "--summary <summary.json> <failure-id>"},
		{args: []string{"excerpt", "--help"}, want: "gaori.excerpt/v1"},
	} {
		output, err := exec.Command(bin, test.args...).CombinedOutput()
		if err != nil {
			t.Fatalf("gaori %v failed: %v output=%s", test.args, err, output)
		}
		if !strings.Contains(string(output), test.want) {
			t.Fatalf("gaori %v output=%q, want %q", test.args, output, test.want)
		}
	}
}

func TestBinaryHelpRejectsInvalidCommandPaths(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	for _, args := range [][]string{{"bogus", "--help"}, {"rules", "bogus", "--help"}} {
		output, err := exec.Command(bin, args...).CombinedOutput()
		requireExitCode(t, err, 2, output)
		if strings.Contains(string(output), "Usage:") {
			t.Fatalf("gaori %v returned help for invalid path: %s", args, output)
		}
	}
	repo := t.TempDir()
	for _, args := range [][]string{{"--json", "bogus", "--help"}, {"--json", "runs", "bogus", "--help"}} {
		requireBinaryObservationError(t, invokeObservationBinary(t, bin, repo, 2, args...), "invalid_arguments")
	}
	if stdout := invokeObservationBinary(t, bin, repo, 2, "--json", "help", "bogus"); len(stdout) != 0 {
		t.Fatalf("explicit help wrote to stdout: %s", stdout)
	}
}
