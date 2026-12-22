package e2e

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/irootkernel/gaori/internal/config"
	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

func TestBinaryRejectsUnknownConfigFields(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	writeE2EConfig(t, repo, "#!/bin/sh\ntouch command-ran\n")
	configPath := filepath.Join(repo, ".gaori", "tester.yaml")
	file, err := os.OpenFile(configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString("redactions:\n  patterns: []\n")
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("append unknown config field: write=%v close=%v", writeErr, closeErr)
	}
	out, err := exec.Command(bin, "--repo", repo, "run", "unit").CombinedOutput()
	requireExitCode(t, err, int(model.ExitCodeConfigError), out)
	if _, err := os.Stat(filepath.Join(repo, "command-ran")); !os.IsNotExist(err) {
		t.Fatalf("command ran after invalid config: %v", err)
	}
}

func TestBinaryEnforcesRuleAndConfigInputSizeLimits(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)

	t.Run("config fails before command execution", func(t *testing.T) {
		repo := t.TempDir()
		writeE2EConfig(t, repo, "#!/bin/sh\ntouch command-ran\n")
		configPath := filepath.Join(repo, ".gaori", "tester.yaml")
		config, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(configPath, padYAMLToSize(config, safety.MaxConfigRuleInputBytes+1), 0o644); err != nil {
			t.Fatal(err)
		}
		requireRunConfigErrorBeforeExecution(t, bin, repo)
	})

	t.Run("stored rule fails before command execution", func(t *testing.T) {
		repo := t.TempDir()
		writeE2EConfig(t, repo, "#!/bin/sh\ntouch command-ran\n")
		rulesDir := filepath.Join(repo, ".gaori", "tester", "rules")
		if err := os.MkdirAll(rulesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		rule := padYAMLToSize([]byte(auditRuleYAML("oversized-v1", 20, 0, 0)), safety.MaxConfigRuleInputBytes+1)
		if err := os.WriteFile(filepath.Join(rulesDir, "oversized-v1.yaml"), rule, 0o644); err != nil {
			t.Fatal(err)
		}
		requireRunConfigErrorBeforeExecution(t, bin, repo)
	})

	t.Run("rule source does not create rule", func(t *testing.T) {
		repo := t.TempDir()
		inputPath := filepath.Join(repo, "oversized.yaml")
		rule := padYAMLToSize([]byte(auditRuleYAML("oversized-v1", 20, 0, 0)), safety.MaxConfigRuleInputBytes+1)
		if err := os.WriteFile(inputPath, rule, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "--repo", repo, "rules", "create", "--file", inputPath).CombinedOutput()
		requireExitCode(t, err, int(model.ExitCodeConfigError), out)
		if _, err := os.Stat(filepath.Join(repo, ".gaori", "tester", "rules", "oversized-v1.yaml")); !os.IsNotExist(err) {
			t.Fatalf("oversized source created rule: %v", err)
		}
	})

	t.Run("propose accepts large raw log and guards selected bytes", func(t *testing.T) {
		repo := t.TempDir()
		head := "TypeError: boom\nsrc/a.ts:1\n"
		raw := []byte(head + strings.Repeat("x", safety.MaxProposalSpanBytes+1-len(head)-1) + "\n")
		rawPath := filepath.Join(repo, "large.raw.log")
		if err := os.WriteFile(rawPath, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "--repo", repo, "rules", "propose", "--tag", "unit", "--parser", "generic", "--raw-log", rawPath, "--span", "1:2").CombinedOutput()
		if err != nil {
			t.Fatalf("large raw log with small selection failed: %v\n%s", err, out)
		}
		proposals, err := filepath.Glob(filepath.Join(repo, ".gaori", "rule-proposals", "*.yaml"))
		if err != nil || len(proposals) != 1 {
			t.Fatalf("proposals=%v err=%v", proposals, err)
		}
		proposal, err := os.ReadFile(proposals[0])
		if err != nil || !strings.Contains(string(proposal), fmt.Sprintf("source_log_sha256: sha256:%x", sha256.Sum256(raw))) {
			t.Fatalf("proposal does not record the complete raw digest: err=%v\n%s", err, proposal)
		}

		repo = t.TempDir()
		selectionPath := filepath.Join(repo, "oversized-selection.raw.log")
		selection := "TypeError: big\n" + strings.Repeat("y", safety.MaxProposalSpanBytes+1-len("TypeError: big\n")) + "\nafter\n"
		if err := os.WriteFile(selectionPath, []byte(selection), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err = exec.Command(bin, "--repo", repo, "rules", "propose", "--tag", "unit", "--parser", "generic", "--raw-log", selectionPath, "--span", "1:2").CombinedOutput()
		requireExitCode(t, err, int(model.ExitCodeConfigError), out)
		if _, err := os.Stat(filepath.Join(repo, ".gaori", "rule-proposals")); !os.IsNotExist(err) {
			t.Fatalf("oversized selection created proposal directory: %v", err)
		}
	})

	t.Run("rule test analyzes complete fixture", func(t *testing.T) {
		repo := t.TempDir()
		rulesDir := filepath.Join(repo, ".gaori", "tester", "rules")
		if err := os.MkdirAll(rulesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(rulesDir, "bounded-v1.yaml"), []byte(auditRuleYAML("bounded-v1", 20, 0, 0)), 0o644); err != nil {
			t.Fatal(err)
		}
		filler := strings.Repeat("x", safety.MaxRegexInputBytes+1)
		rawPath := filepath.Join(repo, "large.raw.log")
		if err := os.WriteFile(rawPath, []byte(filler+"\nMARKER\n\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "--repo", repo, "rules", "test", "--rule", "bounded-v1", "--log", rawPath, "--expect-span", "2:3").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "PASS bounded-v1 expected=2:3 actual=2:3") {
			t.Fatalf("large fixture did not pass: %v\n%.400s", err, out)
		}
		if err := os.WriteFile(rawPath, []byte("MARKER\n\n"+filler+"\nMARKER\n\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err = exec.Command(bin, "--repo", repo, "rules", "test", "--rule", "bounded-v1", "--log", rawPath, "--expect-span", "1:2").CombinedOutput()
		requireExitCode(t, err, int(model.ExitCodeParserError), out)
		if !strings.Contains(string(out), "overmatched 2 failure spans") {
			t.Fatalf("late second span was not counted: %.400s", out)
		}
	})
}

func TestRequirementTraceabilityMatrixCoversCompletedRequirements(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	specData, err := os.ReadFile(filepath.Join(root, "docs", "specs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	matrixData, err := os.ReadFile(filepath.Join(root, "docs", "requirements-test-matrix.md"))
	if err != nil {
		t.Fatal(err)
	}
	testFunctions, err := repositoryTestFunctions(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, message := range requirementTraceabilityErrors(specData, matrixData, testFunctions, nonTestEvidenceRequirements) {
		t.Error(message)
	}
}

func TestRequirementTraceabilityAuditRejectsInvalidEvidence(t *testing.T) {
	t.Parallel()
	testFunctions := map[string]bool{"TestPresent": true}
	testCases := []struct {
		name       string
		spec       string
		matrix     string
		exceptions map[string]bool
		want       string
	}{
		{
			name:   "unresolved test citation",
			spec:   "- [x] `GAORI-REQ-RQCLI-001` Example.\n",
			matrix: "| `GAORI-REQ-RQCLI-001` | `TestMissing` |\n",
			want:   "references missing test TestMissing",
		},
		{
			name:   "unapproved non-test evidence",
			spec:   "- [x] `GAORI-REQ-RQCLI-001` Example.\n",
			matrix: "| `GAORI-REQ-RQCLI-001` | `make test` |\n",
			want:   "has no cited test and is not an explicit non-test exception",
		},
		{
			name:       "stale non-test exception",
			spec:       "- [x] `GAORI-REQ-RQDOC-004` Example.\n",
			matrix:     "| `GAORI-REQ-RQDOC-004` | `TestPresent` |\n",
			exceptions: map[string]bool{"GAORI-REQ-RQDOC-004": true},
			want:       "explicit non-test exception now cites a test",
		},
		{
			name:       "orphaned non-test exception",
			spec:       "- [x] `GAORI-REQ-RQCLI-001` Example.\n",
			matrix:     "| `GAORI-REQ-RQCLI-001` | `TestPresent` |\n",
			exceptions: map[string]bool{"GAORI-REQ-RQDOC-004": true},
			want:       "explicit non-test exception has no traceability row",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			messages := requirementTraceabilityErrors([]byte(testCase.spec), []byte(testCase.matrix), testFunctions, testCase.exceptions)
			if got := strings.Join(messages, "\n"); !strings.Contains(got, testCase.want) {
				t.Fatalf("expected %q in audit errors:\n%s", testCase.want, got)
			}
		})
	}
}

func TestRepositoryTestFunctions(t *testing.T) {
	t.Parallel()

	t.Run("finds only runnable Go tests", func(t *testing.T) {
		root := t.TempDir()
		writeAuditGoFixture(t, root, "functions_test.go", `package fixture

import "testing"

func TestValid(t *testing.T) {}

type suite struct{}

func TesticularCancer(t *testing.T) {}
func TestWrongSignature() {}
func TestReturnsValue(t *testing.T) error { return nil }
func TestTwoArguments(t *testing.T, value string) {}
func TestValueArgument(t testing.T) {}
func (suite) TestMethod(t *testing.T) {}
`)
		writeAuditGoFixture(t, root, "aliased_test.go", `package fixture

import testpkg "testing"

func TestAliased(t *testpkg.T) {}
`)
		writeAuditGoFixture(t, root, "false_positives_test.go", `package fixture

import custom "example.com/custom"

type T struct{}

func TestLocalType(t *T) {}
func TestForeignType(t *custom.T) {}
`)
		writeAuditGoFixture(t, root, "misleading_alias_test.go", `package fixture

import testing "example.com/custom"

func TestMisleadingAlias(t *testing.T) {}
`)
		writeAuditGoFixture(t, root, "production.go", `package fixture

import "testing"

func TestProductionFunction(t *testing.T) {}
`)
		const ignoredTest = `package fixture

import "testing"

func TestIgnored(t *testing.T) {}
`
		for _, directory := range []string{".gaori", ".mulgae", "vendor"} {
			writeAuditGoFixture(t, root, filepath.Join(directory, "hidden_test.go"), ignoredTest)
		}

		functions, err := repositoryTestFunctions(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(functions) != 2 || !functions["TestValid"] || !functions["TestAliased"] {
			t.Fatalf("expected TestValid and TestAliased, got %v", functions)
		}
	})

	t.Run("reports malformed test files", func(t *testing.T) {
		root := t.TempDir()
		writeAuditGoFixture(t, root, "malformed_test.go", "package fixture\nfunc TestMalformed(")
		if _, err := repositoryTestFunctions(root); err == nil || !strings.Contains(err.Error(), "parse Go test file") {
			t.Fatalf("expected Go test parse error, got %v", err)
		}
	})
}

func TestRepositoryTestStageClassification(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	testFunctions, err := repositoryTestFunctions(filepath.Join(root, "e2e"))
	if err != nil {
		t.Fatal(err)
	}
	for name := range testFunctions {
		isGuardrail := guardrailTestPattern.MatchString(name)
		isE2E := e2eTestPattern.MatchString(name)
		if isGuardrail == isE2E {
			t.Errorf("e2e package test %s must match exactly one test stage", name)
		}
	}

	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	makePattern := strings.ReplaceAll(guardrailTestPatternText, "$", "$$")
	if !strings.Contains(string(makefile), "GUARDRAIL_TEST_PATTERN := "+makePattern) {
		t.Error("Makefile guardrail selector differs from the audited stage classification")
	}
	makeText := string(makefile)
	if !strings.Contains(makeText, "\n.NOTPARALLEL:\n") {
		t.Error("Makefile must declare .NOTPARALLEL: so make -j preserves serial stage execution")
	}
	for _, envToken := range []string{"GOPROXY=off", "GOSUMDB=off", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=file"} {
		if !strings.Contains(makeText, envToken) {
			t.Errorf("Makefile NO_NETWORK_ENV must include %s", envToken)
		}
	}
	for _, forbiddenTarget := range []string{"test-offline", "test-online", "test-memory"} {
		if strings.Contains(makeText, "\n"+forbiddenTarget+":") || strings.Contains(makeText, " "+forbiddenTarget+" ") {
			t.Errorf("Makefile must not define or advertise obsolete target %s", forbiddenTarget)
		}
	}
	testStart := strings.Index(makeText, "\ntest:\n")
	testEnd := strings.Index(makeText, "\ntest-prepare:\n")
	if testStart < 0 || testEnd <= testStart {
		t.Error("Makefile test aggregate target is missing or out of order")
	} else {
		wantTestRecipe := "test:\n\t$(MAKE) test-prepare\n\t$(MAKE) test-unit\n\t$(MAKE) test-int\n\t$(MAKE) test-e2e"
		if strings.TrimSpace(makeText[testStart:testEnd]) != wantTestRecipe {
			t.Errorf("Makefile test recipe must run test-prepare, test-unit, test-int, and test-e2e serially; got:\n%s", strings.TrimSpace(makeText[testStart:testEnd]))
		}
	}
	completionHandlers := []struct {
		target    string
		next      string
		required  string
		forbidden string
		marker    string
	}{
		{target: "test-prepare", next: "format", required: "\t$(MAKE) format-check", forbidden: "\t$(MAKE) format\n", marker: `[test] test-prepare complete`},
		{target: "test-unit", next: "test-int", required: `	env $(NO_NETWORK_ENV) "$(DEV_TOOLCHAIN)" go test`, marker: `[test] test-unit complete`},
		{target: "test-int", next: "test-e2e", required: `	env $(NO_NETWORK_ENV) "$(DEV_TOOLCHAIN)" go test`, marker: `[test] test-int complete`},
		{target: "test-e2e", next: "test-e2e-system", required: "\t$(MAKE) test-e2e-system", marker: `[test] test-e2e complete`},
		{target: "test-e2e-system", next: "test-deploy", marker: `[test] test-e2e-system complete`},
		{target: "test-deploy", next: "test-deploy-e2e", required: "\t$(MAKE) test-deploy-e2e", marker: `[test] test-deploy complete`},
		{target: "test-deploy-e2e", next: "clean", marker: `[test] test-deploy-e2e complete`},
	}
	for _, handler := range completionHandlers {
		start := strings.Index(makeText, "\n"+handler.target+":\n")
		end := strings.Index(makeText, "\n"+handler.next+":\n")
		if start < 0 || end <= start {
			t.Errorf("Makefile stage section %s is missing or out of order", handler.target)
			continue
		}
		section := makeText[start:end]
		if handler.required != "" && !strings.Contains(section, handler.required) {
			t.Errorf("Makefile stage %s must invoke %q", handler.target, strings.TrimSpace(handler.required))
		}
		if handler.forbidden != "" && strings.Contains(section, handler.forbidden) {
			t.Errorf("Makefile stage %s must remain read-only on tracked files and must not invoke %q", handler.target, strings.TrimSpace(handler.forbidden))
		}
		markerLine := "\t@echo \"" + handler.marker + "\""
		if strings.Count(section, markerLine) != 1 || !strings.HasSuffix(strings.TrimSpace(section), markerLine) {
			t.Errorf("Makefile stage %s must end with exactly one completion marker", handler.target)
		}
	}

	verifyTestPackageTierOwnership(t, root, makeText)
	verifyTesterConfigStageParity(t, root)
	verifyRepositoryMarkdownLinks(t, root)
}

func parseMakefilePackageList(t *testing.T, makeText, varName string) map[string]bool {
	t.Helper()
	prefix := varName + " :="
	for line := range strings.SplitSeq(makeText, "\n") {
		if strings.HasPrefix(line, prefix) {
			items := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, prefix)))
			if len(items) == 0 {
				t.Fatalf("Makefile %s is empty", varName)
			}
			set := make(map[string]bool, len(items))
			for _, item := range items {
				if set[item] {
					t.Errorf("Makefile %s duplicates package %s", varName, item)
				}
				set[item] = true
			}
			return set
		}
	}
	t.Fatalf("Makefile does not define %s", varName)
	return nil
}

func classifyGoTestBuildModes(path string) (activeDefault, activeIntegration bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false, err
	}
	var expr constraint.Expr
	for line := range strings.SplitSeq(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			break
		}
		if constraint.IsGoBuild(trimmed) {
			parsed, parseErr := constraint.Parse(trimmed)
			if parseErr != nil {
				return false, false, fmt.Errorf("parse //go:build in %s: %w", path, parseErr)
			}
			expr = parsed
			break
		}
	}
	if expr == nil {
		return true, true, nil
	}
	for _, unixVal := range []bool{true, false} {
		if expr.Eval(func(tag string) bool {
			return tag == "unix" && unixVal
		}) {
			activeDefault = true
		}
		if expr.Eval(func(tag string) bool {
			return tag == "integration" || (tag == "unix" && unixVal)
		}) {
			activeIntegration = true
		}
	}
	return activeDefault, activeIntegration, nil
}

func verifyTestPackageTierOwnership(t *testing.T, root, makeText string) {
	t.Helper()
	unitPkgs := parseMakefilePackageList(t, makeText, "UNIT_PACKAGES")
	intPkgs := parseMakefilePackageList(t, makeText, "INTEGRATION_PACKAGES")
	e2ePkgs := parseMakefilePackageList(t, makeText, "E2E_PACKAGES")
	deployE2EPkgs := parseMakefilePackageList(t, makeText, "DEPLOY_E2E_PACKAGES")

	defaultTierOwner := make(map[string]string)
	for tierName, pkgs := range map[string]map[string]bool{
		"UNIT_PACKAGES":       unitPkgs,
		"E2E_PACKAGES":        e2ePkgs,
		"DEPLOY_E2E_PACKAGES": deployE2EPkgs,
	} {
		for pkg := range pkgs {
			if prev, clash := defaultTierOwner[pkg]; clash {
				t.Errorf("package %s is listed in both %s and %s", pkg, prev, tierName)
			}
			defaultTierOwner[pkg] = tierName
		}
	}

	type pkgTestModes struct {
		hasDefault     bool
		hasIntegration bool
	}
	discovered := make(map[string]*pkgTestModes)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && (skippedTestScanDirectories[entry.Name()] || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		relDir, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		pkg := "."
		if relDir != "." {
			pkg = "./" + filepath.ToSlash(relDir)
		}
		activeDefault, activeIntegration, err := classifyGoTestBuildModes(path)
		if err != nil {
			return err
		}
		modes := discovered[pkg]
		if modes == nil {
			modes = &pkgTestModes{}
			discovered[pkg] = modes
		}
		modes.hasDefault = modes.hasDefault || activeDefault
		modes.hasIntegration = modes.hasIntegration || activeIntegration

		relFile, _ := filepath.Rel(root, path)
		hasRunnable, err := fileHasRunnableGoTests(path)
		if err != nil {
			return err
		}
		if hasRunnable && defaultTierOwner[pkg] != "" && intPkgs[pkg] && activeDefault && activeIntegration {
			t.Errorf("%s in dual-stage package %s has runnable Test* functions without //go:build !integration or //go:build integration and would execute in two stages", filepath.ToSlash(relFile), pkg)
		}
		if hasRunnable && !intPkgs[pkg] && !activeDefault && activeIntegration {
			t.Errorf("%s has integration build tag in package %s not listed in INTEGRATION_PACKAGES", filepath.ToSlash(relFile), pkg)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for pkg, modes := range discovered {
		if modes.hasDefault && defaultTierOwner[pkg] == "" {
			t.Errorf("test package %s contains default-build *_test.go files but is missing from UNIT_PACKAGES, E2E_PACKAGES, and DEPLOY_E2E_PACKAGES", pkg)
		}
	}
	for pkg, tierName := range defaultTierOwner {
		if modes := discovered[pkg]; modes == nil || !modes.hasDefault {
			t.Errorf("Makefile %s lists %s, which has no default-build *_test.go files", tierName, pkg)
		}
	}
	for pkg := range intPkgs {
		if modes := discovered[pkg]; modes == nil || !modes.hasIntegration {
			t.Errorf("Makefile INTEGRATION_PACKAGES lists %s, which has no integration-build *_test.go files", pkg)
		}
	}
}

func fileHasRunnableGoTests(path string) (bool, error) {
	fileSet := token.NewFileSet()
	parsed, err := parser.ParseFile(fileSet, path, nil, 0)
	if err != nil {
		return false, fmt.Errorf("parse Go test file %s: %w", path, err)
	}
	qualifier := testingPackageQualifier(parsed)
	if qualifier == "" {
		return false, nil
	}
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && isRunnableGoTest(fn, qualifier) {
			return true, nil
		}
	}
	return false, nil
}

func verifyTesterConfigStageParity(t *testing.T, root string) {
	t.Helper()
	cfg, _, err := config.Load(root, "", false)
	if err != nil {
		t.Fatalf("load .gaori/tester.yaml: %v", err)
	}
	canonicalStages := []string{
		"test", "test-prepare", "test-unit", "test-int",
		"test-e2e", "test-e2e-system", "test-deploy", "test-deploy-e2e",
	}
	for _, stage := range canonicalStages {
		entry, ok := cfg.Commands[stage]
		if !ok {
			t.Errorf(".gaori/tester.yaml is missing canonical stage command %q", stage)
			continue
		}
		wantArgv := []string{"make", stage}
		if !slices.Equal(entry.Command, wantArgv) {
			t.Errorf(".gaori/tester.yaml command %q argv = %v, want %v", stage, entry.Command, wantArgv)
		}
	}
	for _, forbidden := range []string{"test-offline", "test-online", "test-memory"} {
		if _, exists := cfg.Commands[forbidden]; exists {
			t.Errorf(".gaori/tester.yaml must not define obsolete command %q", forbidden)
		}
	}
	timeoutSums := []struct {
		parent   string
		children []string
	}{
		{parent: "test", children: []string{"test-prepare", "test-unit", "test-int", "test-e2e"}},
		{parent: "test-e2e", children: []string{"test-e2e-system"}},
		{parent: "test-deploy", children: []string{"test-deploy-e2e"}},
	}
	for _, hierarchy := range timeoutSums {
		parentCmd, ok := cfg.Commands[hierarchy.parent]
		if !ok {
			continue
		}
		var childSum int
		for _, child := range hierarchy.children {
			childSum += cfg.Commands[child].TimeoutSec
		}
		if parentCmd.TimeoutSec < childSum {
			t.Errorf(".gaori/tester.yaml %s timeout_sec (%d) is smaller than sequential children sum (%d)", hierarchy.parent, parentCmd.TimeoutSec, childSum)
		}
	}
}

var (
	markdownHeadingPattern    = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.+?)\s*#*$`)
	markdownInlineLinkPattern = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	markdownInlineCodePattern = regexp.MustCompile("`[^`]+`")
)

func stripMarkdownCodeFences(text string) string {
	var out strings.Builder
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			if n >= 3 {
				if !inFence {
					inFence = true
					fenceChar = ch
					fenceLen = n
					continue
				} else if ch == fenceChar && n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
					inFence = false
					continue
				}
			}
		}
		if !inFence {
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func gfmHeadingSlug(heading string) string {
	cleaned := markdownInlineLinkPattern.ReplaceAllString(heading, "$1")
	cleaned = strings.ReplaceAll(cleaned, "`", "")
	cleaned = strings.ToLower(strings.TrimSpace(cleaned))
	var slug strings.Builder
	for _, r := range cleaned {
		switch {
		case r == ' ' || r == '-':
			slug.WriteByte('-')
		case r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			slug.WriteRune(r)
		}
	}
	return slug.String()
}

func verifyRepositoryMarkdownLinks(t *testing.T, root string) {
	t.Helper()
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	var mdFiles []string
	strippedByFile := make(map[string]string)
	anchorsByFile := make(map[string]map[string]bool)

	err = filepath.WalkDir(canonicalRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != canonicalRoot && (skippedTestScanDirectories[entry.Name()] || strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		stripped := stripMarkdownCodeFences(string(data))
		mdFiles = append(mdFiles, path)
		strippedByFile[path] = stripped

		counts := make(map[string]int)
		anchors := make(map[string]bool)
		for line := range strings.SplitSeq(stripped, "\n") {
			match := markdownHeadingPattern.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			base := gfmHeadingSlug(match[1])
			n := counts[base]
			counts[base] = n + 1
			if n == 0 {
				anchors[base] = true
			} else {
				anchors[fmt.Sprintf("%s-%d", base, n)] = true
			}
		}
		anchorsByFile[path] = anchors
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, mdPath := range mdFiles {
		relSource, _ := filepath.Rel(canonicalRoot, mdPath)
		scannable := markdownInlineCodePattern.ReplaceAllString(strippedByFile[mdPath], "")
		for _, loc := range markdownInlineLinkPattern.FindAllStringSubmatchIndex(scannable, -1) {
			if loc[0] > 0 && scannable[loc[0]-1] == '!' {
				continue
			}
			target := scannable[loc[4]:loc[5]]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			pathPart, frag, hasFrag := strings.Cut(target, "#")
			targetPath := mdPath
			if pathPart != "" {
				targetPath = filepath.Clean(filepath.Join(filepath.Dir(mdPath), filepath.FromSlash(pathPart)))
			}
			relTarget, relErr := filepath.Rel(canonicalRoot, targetPath)
			if relErr != nil || !filepath.IsLocal(relTarget) && relTarget != "." {
				t.Errorf("%s links outside repository root: %s", filepath.ToSlash(relSource), target)
				continue
			}
			if _, statErr := os.Stat(targetPath); statErr != nil {
				t.Errorf("%s has broken relative link %q", filepath.ToSlash(relSource), target)
				continue
			}
			if hasFrag && strings.HasSuffix(targetPath, ".md") {
				known := anchorsByFile[targetPath]
				if !known[frag] {
					t.Errorf("%s links to missing heading anchor #%s in %s", filepath.ToSlash(relSource), frag, filepath.ToSlash(relTarget))
				}
			}
		}
	}
}

func TestRepositoryUsesGaoriIdentity(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	previousIdentity := "man" + "ta"
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && skippedTestScanDirectories[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(relative), previousIdentity) {
			t.Errorf("repository path retains pre-v0.1.6 identity: %s", relative)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(bytes.ToLower(content), []byte(previousIdentity)) {
			t.Errorf("repository file retains pre-v0.1.6 identity: %s", relative)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func writeAuditGoFixture(t *testing.T, root, relativePath, contents string) {
	t.Helper()
	path := filepath.Join(root, relativePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

const (
	guardrailTestPatternText = `^(TestAwaitRunDocumentationContract|TestMCPDocumentationAndSkillContract|TestParserSupportDocumentationContract|TestRepositoryTestFunctions|TestRepositoryTestStageClassification|TestRepositoryUsesGaoriIdentity|TestRequirementTraceabilityAuditRejectsInvalidEvidence|TestRequirementTraceabilityMatrixCoversCompletedRequirements|TestUseGaoriCleanupAdvisoryContract|TestUseGaoriStatusSkillContract)$`
	e2eTestPatternText       = `^(TestArchitectureJSONContractExamplesMatchFreshRunArtifacts|TestBinary.*|TestDocumentedCLIWorkflowAgainstFreshFixture|TestMakeInstallTargetsAndResolver|TestToolchainScript.*)$`
)

var (
	completedRequirementPattern = regexp.MustCompile(`(?m)^- \[x\] \x60(GAORI-REQ-[A-Z0-9-]+)\x60`)
	traceabilityRowPattern      = regexp.MustCompile(`(?m)^\| \x60(GAORI-REQ-[A-Z0-9-]+)\x60 \| ([^|]+) \|$`)
	testCitationPattern         = regexp.MustCompile(`\x60(Test[A-Za-z0-9_]*)\x60`)
	guardrailTestPattern        = regexp.MustCompile(guardrailTestPatternText)
	e2eTestPattern              = regexp.MustCompile(e2eTestPatternText)
	nonTestEvidenceRequirements = map[string]bool{
		"GAORI-REQ-RQDOC-004": true,
		"GAORI-REQ-RQHAR-007": true,
	}
	skippedTestScanDirectories = map[string]bool{
		".git":                     true,
		"." + "man" + "ta":         true,
		".gaori":                   true,
		".toolchains":              true,
		".mulgae":                  true,
		".gjc":                     true,
		".kat":                     true,
		".codegraph":               true,
		".omx":                     true,
		".omc":                     true,
		".external-review-sidecar": true,
		"bin":                      true,
		"vendor":                   true,
	}
)

func repositoryTestFunctions(root string) (map[string]bool, error) {
	testFunctions := make(map[string]bool)
	fileSet := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && skippedTestScanDirectories[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse Go test file %s: %w", path, err)
		}
		testingQualifier := testingPackageQualifier(parsed)
		if testingQualifier == "" {
			return nil
		}
		for _, declaration := range parsed.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if ok && isRunnableGoTest(function, testingQualifier) {
				testFunctions[function.Name.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan repository Go tests: %w", err)
	}
	return testFunctions, nil
}

func testingPackageQualifier(file *ast.File) string {
	for _, importSpec := range file.Imports {
		importPath, err := strconv.Unquote(importSpec.Path.Value)
		if err != nil || importPath != "testing" {
			continue
		}
		if importSpec.Name == nil {
			return "testing"
		}
		if importSpec.Name.Name != "." && importSpec.Name.Name != "_" {
			return importSpec.Name.Name
		}
	}
	return ""
}

func isRunnableGoTest(function *ast.FuncDecl, testingQualifier string) bool {
	if function.Recv != nil || !isGoTestName(function.Name.Name) {
		return false
	}
	if function.Type.Results != nil && len(function.Type.Results.List) > 0 ||
		function.Type.Params.List == nil ||
		len(function.Type.Params.List) != 1 ||
		len(function.Type.Params.List[0].Names) > 1 {
		return false
	}
	pointer, ok := function.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	if selector, ok := pointer.X.(*ast.SelectorExpr); ok {
		qualifier, ok := selector.X.(*ast.Ident)
		return ok && qualifier.Name == testingQualifier && selector.Sel.Name == "T"
	}
	return false
}

func isGoTestName(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	if len(name) == len("Test") {
		return true
	}
	firstRune, _ := utf8.DecodeRuneInString(name[len("Test"):])
	return !unicode.IsLower(firstRune)
}

func requirementTraceabilityErrors(specData, matrixData []byte, testFunctions map[string]bool, nonTestExceptions map[string]bool) []string {
	completed := make(map[string]bool)
	for _, match := range completedRequirementPattern.FindAllSubmatch(specData, -1) {
		completed[string(match[1])] = true
	}
	mapped := make(map[string]bool)
	var errors []string
	for _, match := range traceabilityRowPattern.FindAllSubmatch(matrixData, -1) {
		id := string(match[1])
		if mapped[id] {
			errors = append(errors, fmt.Sprintf("duplicate traceability row for %s", id))
		}
		mapped[id] = true
		evidence := strings.TrimSpace(string(match[2]))
		if evidence == "" {
			errors = append(errors, fmt.Sprintf("empty evidence for %s", id))
		}
		citations := testCitationPattern.FindAllStringSubmatch(evidence, -1)
		isNonTestException := nonTestExceptions[id]
		if len(citations) == 0 && !isNonTestException {
			errors = append(errors, fmt.Sprintf("traceability row %s has no cited test and is not an explicit non-test exception", id))
		}
		if len(citations) > 0 && isNonTestException {
			errors = append(errors, fmt.Sprintf("traceability row %s explicit non-test exception now cites a test", id))
		}
		for _, citation := range citations {
			name := citation[1]
			if !testFunctions[name] {
				errors = append(errors, fmt.Sprintf("traceability row %s references missing test %s", id, name))
			}
		}
	}
	for id := range completed {
		if !mapped[id] {
			errors = append(errors, fmt.Sprintf("completed requirement missing from traceability matrix: %s", id))
		}
	}
	for id := range mapped {
		if !completed[id] {
			errors = append(errors, fmt.Sprintf("traceability matrix references unknown or incomplete requirement: %s", id))
		}
	}
	if len(completed) != len(mapped) {
		errors = append(errors, fmt.Sprintf("traceability count mismatch: completed=%d mapped=%d", len(completed), len(mapped)))
	}
	for id := range nonTestExceptions {
		if !mapped[id] {
			errors = append(errors, fmt.Sprintf("explicit non-test exception has no traceability row: %s", id))
		}
	}
	return errors
}

func TestBinaryRuleTestDoesNotUseParserFallback(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	rulesDir := filepath.Join(repo, ".gaori", "tester", "rules")
	if err := os.MkdirAll(rulesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rule := strings.Join([]string{
		"id: never-match",
		"tags: [unit]",
		"parser: generic",
		"status: active",
		"provenance:",
		"  created_by: auditor",
		"  source_run: local-audit",
		"  source_command: unit",
		"  source_log_sha256: sha256:abc",
		"  source_span:",
		"    start_line: 1",
		"    end_line: 1",
		"  reason: audit fixture",
		"match:",
		"  start:",
		"    regex: '^THIS-WILL-NEVER-MATCH$'",
		"  end:",
		"    max_block_lines: 8",
		"  include_context:",
		"    before: 0",
		"    after: 0",
		"extract: {}",
		"confidence: medium",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(rulesDir, "never-match.yaml"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	rawPath := filepath.Join(repo, "fixture.raw.log")
	if err := os.WriteFile(rawPath, []byte("Error: generic fallback must not count\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "--repo", repo, "rules", "test", "--rule", "never-match", "--log", rawPath, "--expect-span", "1:1").CombinedOutput()
	requireExitCode(t, err, int(model.ExitCodeParserError), out)
	if !strings.Contains(string(out), "produced no failures") {
		t.Fatalf("unexpected rule-test diagnostic: %s", out)
	}
}

func TestBinaryRejectsOversizedRuleContext(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)

	t.Run("create and update fail closed", func(t *testing.T) {
		repo := t.TempDir()
		validPath := filepath.Join(repo, "valid.yaml")
		invalidPath := filepath.Join(repo, "invalid.yaml")
		if err := os.WriteFile(validPath, []byte(auditRuleYAML("bounded-v1", 20, 0, 0)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(invalidPath, []byte(auditRuleYAML("bounded-v1", 160, 0, 1)), 0o644); err != nil {
			t.Fatal(err)
		}

		createOut, createErr := exec.Command(bin, "--repo", repo, "rules", "create", "--file", invalidPath).CombinedOutput()
		requireExitCode(t, createErr, int(model.ExitCodeConfigError), createOut)
		if _, err := os.Stat(filepath.Join(repo, ".gaori", "tester", "rules", "bounded-v1.yaml")); !os.IsNotExist(err) {
			t.Fatalf("invalid create wrote a rule file: %v", err)
		}

		runExpectedExit(t, exec.Command(bin, "--repo", repo, "rules", "create", "--file", validPath), 0)
		updateOut, updateErr := exec.Command(bin, "--repo", repo, "rules", "update", "bounded-v1", "--file", invalidPath).CombinedOutput()
		requireExitCode(t, updateErr, int(model.ExitCodeConfigError), updateOut)
		stored, err := os.ReadFile(filepath.Join(repo, ".gaori", "tester", "rules", "bounded-v1.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(stored), "max_block_lines: 160") {
			t.Fatalf("invalid update overwrote the valid rule:\n%s", stored)
		}
	})

	t.Run("test and run reject discovered invalid rule", func(t *testing.T) {
		repo := t.TempDir()
		rulesDir := filepath.Join(repo, ".gaori", "tester", "rules")
		if err := os.MkdirAll(rulesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		invalid := auditRuleYAML("overflow-v1", 1, 0, int(^uint(0)>>1))
		if err := os.WriteFile(filepath.Join(rulesDir, "overflow-v1.yaml"), []byte(invalid), 0o644); err != nil {
			t.Fatal(err)
		}
		rawPath := filepath.Join(repo, "fixture.raw.log")
		if err := os.WriteFile(rawPath, []byte("MARKER\n\nafter\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		testOut, testErr := exec.Command(bin, "--repo", repo, "rules", "test", "--rule", "overflow-v1", "--log", rawPath, "--expect-span", "1:3").CombinedOutput()
		requireExitCode(t, testErr, int(model.ExitCodeConfigError), testOut)
		if strings.Contains(string(testOut), "panic:") {
			t.Fatalf("rules test panicked:\n%s", testOut)
		}

		writeE2EConfig(t, repo, "#!/bin/sh\ntouch command-ran\n")
		runOut, runErr := exec.Command(bin, "--repo", repo, "run", "unit").CombinedOutput()
		requireExitCode(t, runErr, int(model.ExitCodeConfigError), runOut)
		if strings.Contains(string(runOut), "panic:") {
			t.Fatalf("configured run panicked:\n%s", runOut)
		}
		if _, err := os.Stat(filepath.Join(repo, "command-ran")); !os.IsNotExist(err) {
			t.Fatalf("command ran after invalid rule discovery: %v", err)
		}
	})
}

func TestBinaryPreservesConcurrentRuleProposals(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	bin := buildBinary(t, root)
	repo := t.TempDir()
	rawPath := filepath.Join(repo, "fixture.raw.log")
	if err := os.WriteFile(rawPath, []byte("TypeError: boom\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	const count = 12
	errs := make(chan error, count)
	var wg sync.WaitGroup
	for range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(bin, "--repo", repo, "rules", "propose", "--tag", "unit", "--parser", "generic", "--raw-log", rawPath, "--span", "1:1")
			if out, err := cmd.CombinedOutput(); err != nil {
				errs <- fmt.Errorf("%w: %s", err, out)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("proposal command failed: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".gaori", "rule-proposals"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != count {
		t.Fatalf("proposal files = %d, want %d", len(entries), count)
	}
}

func auditRuleYAML(id string, maxBlockLines, before, after int) string {
	return fmt.Sprintf(`id: %s
tags: [unit]
parser: generic
status: active
provenance:
  created_by: auditor
  source_run: local-audit
  source_command: unit
  source_log_sha256: sha256:abc
  source_span:
    start_line: 1
    end_line: 2
  reason: audit fixture
match:
  start:
    regex: '^MARKER$'
  end:
    any_of:
      - regex: '^$'
    max_block_lines: %d
  include_context:
    before: %d
    after: %d
extract: {}
confidence: medium
`, id, maxBlockLines, before, after)
}

func padYAMLToSize(data []byte, size int) []byte {
	padded := append(append([]byte(nil), data...), '#')
	return append(padded, bytes.Repeat([]byte("x"), size-len(padded))...)
}

func requireRunConfigErrorBeforeExecution(t *testing.T, bin, repo string) {
	t.Helper()
	out, err := exec.Command(bin, "--repo", repo, "run", "unit").CombinedOutput()
	requireExitCode(t, err, int(model.ExitCodeConfigError), out)
	if _, err := os.Stat(filepath.Join(repo, "command-ran")); !os.IsNotExist(err) {
		t.Fatalf("command ran after config error: %v", err)
	}
}
