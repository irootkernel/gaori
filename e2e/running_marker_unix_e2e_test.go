//go:build unix

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/testkit"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinaryRunningMarkerLockContentionAndDescendantNonInheritance(t *testing.T) {
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := testkit.NewRepoDir(t)

	// Build a tiny helper binary that spawns a detached (Setsid) sleeping
	// descendant, writes its PID to a file, waits for a release file, and exits.
	// Using a detached session lets the descendant survive Gaori's process-group
	// cleanup so we can prove O_CLOEXEC prevents lock inheritance.
	helperDir := t.TempDir()
	helperSrc := filepath.Join(helperDir, "main.go")
	helperBin := filepath.Join(helperDir, "helper")
	helperCode := `package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "sleep" {
		time.Sleep(30 * time.Second)
		return
	}
	readyFile, releaseFile, pidFile := os.Args[1], os.Args[2], os.Args[3]
	desc := exec.Command(os.Args[0], "sleep")
	desc.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	desc.Stdin = nil
	desc.Stdout = nil
	desc.Stderr = nil
	if err := desc.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d", desc.Process.Pid)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("winner-e2e-line")
	if err := os.WriteFile(readyFile, []byte("ready"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for {
		if _, err := os.Stat(releaseFile); err == nil {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}
`
	if err := os.WriteFile(helperSrc, []byte(helperCode), 0o644); err != nil {
		t.Fatal(err)
	}
	buildHelper := exec.Command(filepath.Join(root, "scripts", "dev-toolchain"), "go", "build", "-o", helperBin, helperSrc)
	buildHelper.Dir = helperDir
	if out, err := buildHelper.CombinedOutput(); err != nil {
		t.Fatalf("build helper binary: %v\n%s", err, out)
	}

	readyFile := filepath.Join(repo, "ready")
	releaseFile := filepath.Join(repo, "release")
	pidFile := filepath.Join(repo, "descendant.pid")

	if err := os.MkdirAll(filepath.Join(repo, ".gaori"), 0o755); err != nil {
		t.Fatal(err)
	}
	configYAML := "version: 2\ncommands:\n  slow:\n    command: [" +
		strconv.Quote(helperBin) + ", " +
		strconv.Quote(readyFile) + ", " +
		strconv.Quote(releaseFile) + ", " +
		strconv.Quote(pidFile) + "]\n" +
		"    tags: [unit, secret_tok123]\n" +
		"    parser: generic\n" +
		"    timeout_sec: 30\n" +
		"  fast:\n" +
		"    command: [\"sh\", \"-c\", \"echo fast-ok\"]\n" +
		"    tags: [unit]\n" +
		"    parser: generic\n" +
		"    timeout_sec: 30\n" +
		"redaction:\n" +
		"  patterns:\n" +
		"    - name: secret\n" +
		"      regex: 'secret_[A-Za-z0-9]+'\n" +
		"      replace: '<redacted>'\n"
	if err := os.WriteFile(filepath.Join(repo, ".gaori", "tester.yaml"), []byte(configYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Start writer 1 on fixed-path --run-id live-slot.
	cmd1 := exec.Command(bin, "--repo", repo, "--run-id", "live-slot", "--json", "run", "slow")
	cmd1.Dir = repo
	var stdout1, stderr1 strings.Builder
	cmd1.Stdout = &stdout1
	cmd1.Stderr = &stderr1
	if err := cmd1.Start(); err != nil {
		t.Fatalf("start writer 1: %v", err)
	}
	defer func() {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		_ = cmd1.Wait()
	}()

	waitForFile := func(path string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err := os.Stat(path); err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s (stderr1=%s)", path, stderr1.String())
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	waitForFile(readyFile)

	pidData, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	descPID, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil || descPID <= 0 {
		t.Fatalf("invalid descendant pid %q: %v", string(pidData), err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(descPID, syscall.SIGKILL)
	})

	slotDir := filepath.Join(repo, ".gaori", "runs", "scoped", "live-slot", "artifacts", "test")
	markerPath := filepath.Join(slotDir, "slow.running.json")
	lockPath := filepath.Join(slotDir, ".slow.running.lock")
	rawPath := filepath.Join(slotDir, "slow.raw.log")

	// 2. While running, probe marker with LOCK_SH|LOCK_NB -> MUST fail with EWOULDBLOCK (Row 3 running).
	probeFile, err := os.Open(markerPath)
	if err != nil {
		t.Fatalf("open live marker: %v", err)
	}
	flockErr := syscall.Flock(int(probeFile.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	_ = probeFile.Close()
	if !errors.Is(flockErr, syscall.EWOULDBLOCK) && !errors.Is(flockErr, syscall.EAGAIN) {
		t.Fatalf("live marker LOCK_SH|LOCK_NB err = %v, want EWOULDBLOCK/EAGAIN", flockErr)
	}
	markerBytes, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(markerBytes), "secret_tok123") || strings.Contains(string(markerBytes), "invocation_id") || strings.Contains(string(markerBytes), "command_argv") {
		t.Fatalf("live marker leaked forbidden field or secret:\n%s", string(markerBytes))
	}
	var liveMarker model.RunningMarker
	if err := json.Unmarshal(markerBytes, &liveMarker); err != nil {
		t.Fatalf("decode live marker: %v", err)
	}

	// 3. Second binary invocation on the same --run-id fails with exit 3 BEFORE touching raw.log.
	cmd2 := exec.Command(bin, "--repo", repo, "--run-id", "live-slot", "run", "slow")
	cmd2.Dir = repo
	runExpectedExit(t, cmd2, 3)

	// Concurrent fixed-path summarize on same slot also fails with exit 3.
	otherRaw := filepath.Join(repo, "slow.raw.log")
	if err := os.WriteFile(otherRaw, []byte("TypeError: foreign\nsrc/f.go:1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sumCmd := exec.Command(bin, "--repo", repo, "--run-id", "live-slot", "summarize", otherRaw)
	sumCmd.Dir = repo
	runExpectedExit(t, sumCmd, 3)

	// 4. Release writer 1 and wait for completion.
	if err := os.WriteFile(releaseFile, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmd1.Wait(); err != nil {
		t.Fatalf("writer 1 failed: %v\nstdout=%s\nstderr=%s", err, stdout1.String(), stderr1.String())
	}

	// Marker must be unlinked, raw.log intact, and attempt_id/started_at match summary.json.
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("marker was not unlinked after writer 1 finished: %v", err)
	}
	rawData, err := os.ReadFile(rawPath)
	if err != nil || string(rawData) != "winner-e2e-line\n" {
		t.Fatalf("winner raw.log altered: %q, %v", rawData, err)
	}
	var res1 binaryRunResult
	if err := json.Unmarshal([]byte(stdout1.String()), &res1); err != nil {
		t.Fatalf("decode writer 1 JSON %q: %v", stdout1.String(), err)
	}
	summaryBytes, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(res1.SummaryJSON)))
	if err != nil {
		t.Fatal(err)
	}
	var summary1 model.Summary
	if err := json.Unmarshal(summaryBytes, &summary1); err != nil {
		t.Fatal(err)
	}
	if summary1.AttemptID != liveMarker.AttemptID || !summary1.StartedAt.Equal(liveMarker.StartedAt) {
		t.Fatalf("marker vs summary mismatch: marker=(%q, %v) summary=(%q, %v)", liveMarker.AttemptID, liveMarker.StartedAt, summary1.AttemptID, summary1.StartedAt)
	}

	// 5. Surviving detached descendant MUST STILL BE ALIVE and MUST NOT hold .running.lock (O_CLOEXEC).
	if err := syscall.Kill(descPID, 0); err != nil {
		t.Fatalf("expected detached descendant pid %d to still be alive: %v", descPID, err)
	}
	lockProbe, err := os.OpenFile(lockPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open slot lock after exit: %v", err)
	}
	lockErr := syscall.Flock(int(lockProbe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	_ = lockProbe.Close()
	if lockErr != nil {
		t.Fatalf("surviving descendant inherited .running.lock (LOCK_EX|LOCK_NB failed: %v)", lockErr)
	}

	// 5b. Real out-of-process SIGKILL crash: detached Setsid descendant survives,
	// marker stays on disk, and NEITHER .running.lock NOR <command-id>.running.json
	// stays locked (O_CLOEXEC + kernel release on SIGKILL -> Row 4 abandoned).
	_ = os.Remove(readyFile)
	_ = os.Remove(releaseFile)
	_ = os.Remove(pidFile)
	cmdKill := exec.Command(bin, "--repo", repo, "--run-id", "live-kill", "run", "slow")
	cmdKill.Dir = repo
	if err := cmdKill.Start(); err != nil {
		t.Fatalf("start SIGKILL target: %v", err)
	}
	waitForFile(readyFile)
	killPidBytes, err := os.ReadFile(pidFile)
	if err != nil {
		_ = cmdKill.Process.Kill()
		_ = cmdKill.Wait()
		t.Fatalf("read SIGKILL descendant pid: %v", err)
	}
	killDescPID, err := strconv.Atoi(strings.TrimSpace(string(killPidBytes)))
	if err != nil || killDescPID <= 0 {
		_ = cmdKill.Process.Kill()
		_ = cmdKill.Wait()
		t.Fatalf("invalid SIGKILL descendant pid %q: %v", string(killPidBytes), err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(killDescPID, syscall.SIGKILL)
	})
	killSlotDir := filepath.Join(repo, ".gaori", "runs", "scoped", "live-kill", "artifacts", "test")
	killMarkerPath := filepath.Join(killSlotDir, "slow.running.json")
	killLockPath := filepath.Join(killSlotDir, ".slow.running.lock")

	// Confirm marker is live-locked before SIGKILL.
	preKillProbe, err := os.Open(killMarkerPath)
	if err != nil {
		_ = cmdKill.Process.Kill()
		_ = cmdKill.Wait()
		t.Fatalf("open pre-SIGKILL marker: %v", err)
	}
	preKillErr := syscall.Flock(int(preKillProbe.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	_ = preKillProbe.Close()
	if !errors.Is(preKillErr, syscall.EWOULDBLOCK) && !errors.Is(preKillErr, syscall.EAGAIN) {
		_ = cmdKill.Process.Kill()
		_ = cmdKill.Wait()
		t.Fatalf("pre-SIGKILL marker LOCK_SH|LOCK_NB err = %v, want EWOULDBLOCK/EAGAIN", preKillErr)
	}

	if err := syscall.Kill(cmdKill.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatalf("SIGKILL gaori process: %v", err)
	}
	_ = cmdKill.Wait()

	if err := syscall.Kill(killDescPID, 0); err != nil {
		t.Fatalf("expected SIGKILL detached descendant pid %d to still be alive: %v", killDescPID, err)
	}
	if _, err := os.Stat(killMarkerPath); err != nil {
		t.Fatalf("marker disappeared after SIGKILL: %v", err)
	}
	postKillMarkerProbe, err := os.Open(killMarkerPath)
	if err != nil {
		t.Fatalf("open post-SIGKILL marker: %v", err)
	}
	postKillMarkerErr := syscall.Flock(int(postKillMarkerProbe.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	_ = postKillMarkerProbe.Close()
	if postKillMarkerErr != nil {
		t.Fatalf("surviving descendant inherited marker lock after SIGKILL (LOCK_SH|LOCK_NB failed: %v)", postKillMarkerErr)
	}
	postKillLockProbe, err := os.OpenFile(killLockPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open post-SIGKILL .running.lock: %v", err)
	}
	postKillLockErr := syscall.Flock(int(postKillLockProbe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	_ = postKillLockProbe.Close()
	if postKillLockErr != nil {
		t.Fatalf("surviving descendant inherited .running.lock after SIGKILL (LOCK_EX|LOCK_NB failed: %v)", postKillLockErr)
	}

	// 6. MCP server start_configured_run & start_ad_hoc_run write markers without invocation_id and unlink on finish.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mcpCmd := exec.Command(bin, "--repo", repo, "mcp")
	mcpCmd.Dir = repo
	client := mcp.NewClient(&mcp.Implementation{Name: "gaori-e2e-marker", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: mcpCmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	// Configured MCP run (uses helper with fresh ready/release files so we can observe live marker).
	_ = os.Remove(readyFile)
	_ = os.Remove(releaseFile)
	_ = os.Remove(pidFile)
	mcpCfg := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_configured_run", map[string]any{"command_id": "slow"})
	waitForFile(readyFile)
	if pid2Data, err := os.ReadFile(pidFile); err == nil {
		if pid2, convErr := strconv.Atoi(strings.TrimSpace(string(pid2Data))); convErr == nil && pid2 > 0 {
			t.Cleanup(func() { _ = syscall.Kill(pid2, syscall.SIGKILL) })
		}
	}
	cfgMarkers, err := filepath.Glob(filepath.Join(repo, ".gaori", "runs", "standalone", "*", "slow.running.json"))
	if err != nil || len(cfgMarkers) != 1 {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("MCP configured live markers = %v, %v", cfgMarkers, err)
	}
	cfgMarkerData, err := os.ReadFile(cfgMarkers[0])
	if err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatal(err)
	}
	if strings.Contains(string(cfgMarkerData), mcpCfg.InvocationID) || strings.Contains(string(cfgMarkerData), "invocation_id") || strings.Contains(string(cfgMarkerData), "secret_tok123") {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("MCP configured marker leaked forbidden value:\n%s", string(cfgMarkerData))
	}
	if err := os.WriteFile(releaseFile, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = awaitMCPFinish(t, ctx, session, mcpCfg)
	if _, err := os.Stat(cfgMarkers[0]); !os.IsNotExist(err) {
		t.Fatalf("MCP configured marker not unlinked after finish: %v", err)
	}

	// Ad-hoc MCP run.
	adHocReady := filepath.Join(repo, "adhoc-ready")
	adHocRelease := filepath.Join(repo, "adhoc-release")
	mcpAdHoc := callMCPTool[mcpBinarySnapshot](t, ctx, session, "start_ad_hoc_run", map[string]any{
		"argv":        []string{"sh", "-c", "touch '" + adHocReady + "'; while [ ! -f '" + adHocRelease + "' ]; do sleep 0.02; done"},
		"tags":        []string{"unit", "secret_tok123"},
		"parser":      "generic",
		"timeout_sec": 30,
	})
	waitForFile(adHocReady)
	adHocMarkers, err := filepath.Glob(filepath.Join(repo, ".gaori", "runs", "standalone", "*", "adhoc-*.running.json"))
	if err != nil || len(adHocMarkers) != 1 {
		_ = os.WriteFile(adHocRelease, []byte("go"), 0o644)
		t.Fatalf("MCP ad-hoc live markers = %v, %v", adHocMarkers, err)
	}
	adHocMarkerData, err := os.ReadFile(adHocMarkers[0])
	if err != nil {
		_ = os.WriteFile(adHocRelease, []byte("go"), 0o644)
		t.Fatal(err)
	}
	if strings.Contains(string(adHocMarkerData), mcpAdHoc.InvocationID) || strings.Contains(string(adHocMarkerData), "invocation_id") || strings.Contains(string(adHocMarkerData), "secret_tok123") {
		_ = os.WriteFile(adHocRelease, []byte("go"), 0o644)
		t.Fatalf("MCP ad-hoc marker leaked forbidden value:\n%s", string(adHocMarkerData))
	}
	if err := os.WriteFile(adHocRelease, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = awaitMCPFinish(t, ctx, session, mcpAdHoc)
	if _, err := os.Stat(adHocMarkers[0]); !os.IsNotExist(err) {
		t.Fatalf("MCP ad-hoc marker not unlinked after finish: %v", err)
	}
}
