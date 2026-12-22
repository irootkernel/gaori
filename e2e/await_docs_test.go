package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAwaitRunDocumentationContract(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	currentSurfaces := []string{
		"README.md",
		"docs/README.md",
		"docs/architecture/README.md",
		"docs/implementation-tips/README.md",
		"docs/integration-guide.md",
		"docs/user-interface.md",
		"skills/use-gaori/SKILL.md",
		"skills/use-gaori/references/lifecycle.md",
		"skills/use-gaori/references/recovery.md",
	}
	retiredPreAwaitTokens := []string{
		"current binary does not yet expose `await_run`",
		"current seven-tool MCP surface",
		"seven currently implemented MCP tools",
		"Planned AWAIT extension (not implemented)",
	}
	for _, relative := range currentSurfaces {
		content := readAwaitDocument(t, root, relative)
		if !strings.Contains(content, "`await_run`") {
			t.Errorf("%s does not reference `await_run`", relative)
		}
		for _, retired := range retiredPreAwaitTokens {
			if strings.Contains(content, retired) {
				t.Errorf("%s retains pre-AWAIT marker %q", relative, retired)
			}
		}
	}

	// Verify structural YAML frontmatter, 1:1 reference-file topology, and
	// cockpit non-polling boundary tokens on skills/use-gaori/.
	skillEntrypoint := readAwaitDocument(t, root, "skills/use-gaori/SKILL.md")
	assertSkillFrontmatter(t, "skills/use-gaori/SKILL.md", skillEntrypoint, "use-gaori")
	for _, token := range []string{"`await_run`", ".running.json", "`--repo <target-root>`"} {
		if !strings.Contains(skillEntrypoint, token) {
			t.Errorf("skills/use-gaori/SKILL.md is missing contract token %s", token)
		}
	}

	refsDir := filepath.Join(root, "skills", "use-gaori", "references")
	entries, err := os.ReadDir(refsDir)
	if err != nil {
		t.Fatal(err)
	}
	wantRefs := []string{
		"authoring.md",
		"existing-logs.md",
		"fallbacks.md",
		"lifecycle.md",
		"read-json.md",
		"recovery.md",
		"retention.md",
	}
	var gotRefs []string
	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("skills/use-gaori/references contains unexpected directory %q", entry.Name())
			continue
		}
		gotRefs = append(gotRefs, entry.Name())
	}
	slices.Sort(gotRefs)
	if !slices.Equal(gotRefs, wantRefs) {
		t.Errorf("skills/use-gaori/references files = %v, want %v", gotRefs, wantRefs)
	}
	for _, ref := range wantRefs {
		if !strings.Contains(skillEntrypoint, "(references/"+ref) {
			t.Errorf("skills/use-gaori/SKILL.md does not link to references/%s", ref)
		}
	}
}

func assertSkillFrontmatter(t *testing.T, relativePath, content, wantName string) {
	t.Helper()
	if !strings.HasPrefix(content, "---\n") {
		t.Fatalf("%s is missing opening YAML frontmatter delimiter", relativePath)
	}
	rest := content[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		t.Fatalf("%s is missing closing YAML frontmatter delimiter", relativePath)
	}
	frontmatter := rest[:end]
	fields := make(map[string]string)
	for line := range strings.SplitSeq(frontmatter, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			t.Errorf("%s frontmatter line %q is not key: value", relativePath, line)
			continue
		}
		fields[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	if fields["name"] != wantName {
		t.Errorf("%s frontmatter name = %q, want %q", relativePath, fields["name"], wantName)
	}
	if fields["description"] == "" {
		t.Errorf("%s frontmatter description must not be empty", relativePath)
	}
}

func readAwaitDocument(t *testing.T, root, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
