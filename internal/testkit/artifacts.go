package testkit

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	fallbackArtifactEnvVar = "GAORI_TEST_ARTIFACT_DIR"
	defaultFallbackDirName = "gaori-failed-tests"
	maxStatusReadBytes     = 1 << 20
	maxSanitizedNameLen    = 64
)

type preserveOptions struct {
	useArtifactDir func() bool
	artifactDir    func() string
	fallbackEnv    func() string
	tempDir        func() string
	now            func() time.Time
}

type statusDiagnostic struct {
	CommandID       string `json:"command_id"`
	Status          string `json:"status"`
	ExitCode        *int   `json:"exit_code"`
	ExtractorStatus string `json:"extractor_status"`
}

// NewRepoDir creates a test-owned temporary repository directory and registers
// failure-only preservation of its .gaori/runs directory before t.TempDir removes it.
func NewRepoDir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	PreserveRunsOnFailure(t, dir)
	return dir
}

// PreserveRunsOnFailure registers a test cleanup hook that preserves regular files
// under <repoDir>/.gaori/runs only when t fails. Passing tests leave zero residue.
func PreserveRunsOnFailure(t testing.TB, repoDir string) {
	t.Helper()
	t.Cleanup(func() {
		preserveRunsOnFailureWithOptions(t, repoDir, defaultPreserveOptions(t))
	})
}

func defaultPreserveOptions(t testing.TB) preserveOptions {
	return preserveOptions{
		useArtifactDir: artifactsFlagEnabled,
		artifactDir:    t.ArtifactDir,
		fallbackEnv: func() string {
			return os.Getenv(fallbackArtifactEnvVar)
		},
		tempDir: os.TempDir,
		now: func() time.Time {
			return time.Now().UTC()
		},
	}
}

func artifactsFlagEnabled() bool {
	f := flag.Lookup("test.artifacts")
	return f != nil && f.Value.String() == "true"
}

func preserveRunsOnFailureWithOptions(t testing.TB, repoDir string, opts preserveOptions) {
	t.Helper()
	if !t.Failed() || strings.TrimSpace(repoDir) == "" {
		return
	}

	gaoriDir := filepath.Join(repoDir, ".gaori")
	gaoriInfo, err := os.Lstat(gaoriDir)
	if err != nil || gaoriInfo.Mode()&os.ModeSymlink != 0 || !gaoriInfo.IsDir() {
		return
	}
	runsDir := filepath.Join(gaoriDir, "runs")
	runsInfo, err := os.Lstat(runsDir)
	if err != nil || runsInfo.Mode()&os.ModeSymlink != 0 || !runsInfo.IsDir() {
		return
	}

	root, err := os.OpenRoot(runsDir)
	if err != nil {
		t.Logf("gaori testkit: open runs dir %s: %v", runsDir, err)
		return
	}
	defer func() {
		_ = root.Close()
	}()

	destDir, err := createPreserveDestDir(t, opts)
	if err != nil {
		t.Logf("gaori testkit: create preservation dir: %v", err)
		return
	}

	var copiedFiles []string
	walkErr := filepath.WalkDir(runsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == runsDir {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(runsDir, path)
		if err != nil || rel == "." {
			return nil
		}
		info, err := root.Lstat(rel)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		if info.IsDir() {
			_ = os.MkdirAll(filepath.Join(destDir, rel), 0o755)
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if err := copyRegularFileFromRoot(root, rel, filepath.Join(destDir, rel)); err != nil {
			return nil
		}
		copiedFiles = append(copiedFiles, filepath.ToSlash(rel))
		return nil
	})
	if walkErr != nil {
		t.Logf("gaori testkit: walk %s: %v", runsDir, walkErr)
		return
	}

	slices.Sort(copiedFiles)
	var statusSummaries []string
	var runningMarkers []string
	for _, relSlash := range copiedFiles {
		relNative := filepath.FromSlash(relSlash)
		base := filepath.Base(relNative)
		if strings.HasSuffix(base, ".status.json") {
			statusSummaries = append(statusSummaries, summarizeStatusFile(root, relNative, relSlash))
		}
		if strings.HasSuffix(base, ".running.json") {
			runningMarkers = append(runningMarkers, relSlash)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "gaori testkit: preserved .gaori/runs to %s", destDir)
	if len(statusSummaries) == 0 {
		b.WriteString("\n  status.json: none")
	} else {
		for _, line := range statusSummaries {
			fmt.Fprintf(&b, "\n  status.json: %s", line)
		}
	}
	if len(runningMarkers) == 0 {
		b.WriteString("\n  .running.json: none")
	} else {
		fmt.Fprintf(&b, "\n  .running.json: %s", strings.Join(runningMarkers, ", "))
	}
	t.Logf("%s", b.String())
}

func createPreserveDestDir(t testing.TB, opts preserveOptions) (string, error) {
	if opts.useArtifactDir != nil && opts.useArtifactDir() {
		base := ""
		if opts.artifactDir != nil {
			base = opts.artifactDir()
		}
		if strings.TrimSpace(base) == "" {
			return "", fmt.Errorf("empty artifact directory")
		}
		if err := os.MkdirAll(base, 0o755); err != nil {
			return "", err
		}
		return os.MkdirTemp(base, "gaori-runs-*")
	}

	base := ""
	if opts.fallbackEnv != nil {
		base = strings.TrimSpace(opts.fallbackEnv())
	}
	if base == "" {
		tempDir := os.TempDir()
		if opts.tempDir != nil {
			tempDir = opts.tempDir()
		}
		base = filepath.Join(tempDir, defaultFallbackDirName)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if opts.now != nil {
		now = opts.now().UTC()
	}
	prefix := fmt.Sprintf("%s-%s-*", now.Format("20060102T150405Z"), sanitizeTestName(t.Name()))
	return os.MkdirTemp(base, prefix)
}

func copyRegularFileFromRoot(root *os.Root, rel, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	src, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer func() {
		_ = src.Close()
	}()

	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func summarizeStatusFile(root *os.Root, relNative, relSlash string) string {
	f, err := root.Open(relNative)
	if err != nil {
		return fmt.Sprintf("%s: parse error (%v)", relSlash, err)
	}
	defer func() {
		_ = f.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(f, maxStatusReadBytes+1))
	if err != nil {
		return fmt.Sprintf("%s: parse error (%v)", relSlash, err)
	}
	if len(data) > maxStatusReadBytes {
		return fmt.Sprintf("%s: parse error (status file exceeds %d bytes)", relSlash, maxStatusReadBytes)
	}

	var diag statusDiagnostic
	if err := json.Unmarshal(data, &diag); err != nil {
		return fmt.Sprintf("%s: parse error (%v)", relSlash, err)
	}
	exitCode := "<missing>"
	if diag.ExitCode != nil {
		exitCode = strconv.Itoa(*diag.ExitCode)
	}
	return fmt.Sprintf("%s: command_id=%q status=%q exit_code=%s extractor_status=%q",
		relSlash, diag.CommandID, diag.Status, exitCode, diag.ExtractorStatus)
}

func sanitizeTestName(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range name {
		isSafe := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '_' || r == '-'
		if isSafe {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= maxSanitizedNameLen {
			break
		}
	}
	cleaned := strings.Trim(b.String(), "-")
	if cleaned == "" {
		return "test"
	}
	return cleaned
}
