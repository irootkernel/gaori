package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestToolchainScriptDevelopmentSelection(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	scratch := t.TempDir()
	if err := os.Mkdir(filepath.Join(scratch, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"toolchains.env", "scripts/dev-toolchain"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(scratch, name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Fixed fixture pins are independent of future project upgrades.
	if err := os.WriteFile(filepath.Join(scratch, "toolchains.env"), []byte("GO_VERSION=1.27.1\nPYTHON_VERSION=3.14.6\nRELEASE_PYTHON_VERSION=3.14.6\nGOLANGCI_LINT_VERSION=2.13.2\nPYTHON_METADATA_REF=0.12.13\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(scratch, "scripts", "dev-toolchain")
	store := filepath.Join(scratch, "store")
	env := []string{}
	for _, value := range os.Environ() {
		key := strings.SplitN(value, "=", 2)[0]
		switch key {
		case "GO", "PYTHON", "RELEASE_PYTHON", "GOLANGCI_LINT", "GAORI_DEV_TOOLCHAINS_DIR", "GOTOOLCHAIN":
			continue
		}
		env = append(env, value)
	}
	env = append(env, "GAORI_DEV_TOOLCHAINS_DIR="+store, "GOTOOLCHAIN=auto")
	run := func(extra []string, args ...string) (string, error) {
		cmd := exec.Command(launcher, args...)
		cmd.Env = append(append([]string{}, env...), extra...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	t.Run("missing installation never uses PATH", func(t *testing.T) {
		out, err := run(nil, "go", "version")
		if err == nil || !strings.Contains(out, "missing at") {
			t.Fatalf("missing pin: %v %s", err, out)
		}
	})
	writeGo := func(version string) {
		dir := filepath.Join(store, "go", version, "bin")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\nif [ \"$1\" = version ]; then echo 'go version go" + version + " test/test'; else printf '%s\\n' \"$GOTOOLCHAIN\"; fi\n"
		if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeGo("1.27.1")
	t.Run("exact selection disables auto switching", func(t *testing.T) {
		out, err := run(nil, "go", "probe")
		if err != nil || strings.TrimSpace(out) != "local" {
			t.Fatalf("selection: %v %s", err, out)
		}
	})
	t.Run("override cannot bypass version", func(t *testing.T) {
		writeGo("9.9.9")
		out, err := run([]string{"GO=" + filepath.Join(store, "go", "9.9.9", "bin", "go")}, "go", "probe")
		if err == nil || !strings.Contains(out, "version mismatch") {
			t.Fatalf("override: %v %s", err, out)
		}
		out, err = run([]string{"GO=go"}, "go", "probe")
		if err == nil || !strings.Contains(out, "absolute") {
			t.Fatalf("relative override: %v %s", err, out)
		}
	})
	t.Run("pin changes only declaration and requires installation", func(t *testing.T) {
		out, err := run(nil, "pin", "go", "1.27.2")
		if err != nil {
			t.Fatalf("pin: %v %s", err, out)
		}
		out, err = run(nil, "go", "version")
		if err == nil || !strings.Contains(out, "1.27.2 missing") {
			t.Fatalf("stale installation: %v %s", err, out)
		}
		writeGo("1.27.2")
		out, err = run(nil, "go", "version")
		if err != nil || !strings.Contains(out, "go1.27.2") {
			t.Fatalf("changed pin: %v %s", err, out)
		}
		before, _ := os.ReadFile(filepath.Join(scratch, "toolchains.env"))
		for _, value := range []string{"latest", "1.27", "1.27.2;echo unsafe"} {
			if out, err := run(nil, "pin", "go", value); err == nil {
				t.Fatalf("accepted %q: %s", value, out)
			}
		}
		after, _ := os.ReadFile(filepath.Join(scratch, "toolchains.env"))
		if string(before) != string(after) {
			t.Fatal("invalid pin modified manifest")
		}
	})
	t.Run("manifest shell expressions rejected", func(t *testing.T) {
		path := filepath.Join(scratch, "toolchains.env")
		data, _ := os.ReadFile(path)
		if err := os.WriteFile(path, append(data, []byte("GO_VERSION=$(echo unsafe)\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run(nil, "go", "version")
		if err == nil || !strings.Contains(out, "invalid version manifest") {
			t.Fatalf("unsafe manifest: %v %s", err, out)
		}
	})
}

func TestToolchainScriptPinnedEnvironment(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	poison := t.TempDir()
	for _, tool := range []string{"go", "python3", "golangci-lint"} {
		if err := os.WriteFile(filepath.Join(poison, tool), []byte("#!/bin/sh\nexit 99\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(filepath.Join(root, "scripts", "dev-toolchain"), "exec", "--", "sh", "-c", "go version && python3 --version && golangci-lint version")
	cmd.Env = append(os.Environ(), "PATH="+poison+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("poisoned PATH: %v\n%s", err, out)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "toolchains.env"))
	if err != nil {
		t.Fatal(err)
	}
	pins := map[string]string{}
	for _, line := range strings.Split(string(manifest), "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			pins[key] = value
		}
	}
	for _, expected := range []string{"go" + pins["GO_VERSION"], "Python " + pins["PYTHON_VERSION"], pins["GOLANGCI_LINT_VERSION"]} {
		if !strings.Contains(string(out), expected) {
			t.Fatalf("missing %s: %s", expected, out)
		}
	}
	cmd = exec.Command(filepath.Join(root, "scripts", "dev-toolchain"), "release-python", "-I", "-c", "import platform; print(platform.python_version())")
	out, err = cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != pins["RELEASE_PYTHON_VERSION"] {
		t.Fatalf("release Python: %v %s", err, out)
	}
}
