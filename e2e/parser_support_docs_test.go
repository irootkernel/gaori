package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irootkernel/gaori/internal/extract"
)

func TestParserSupportDocumentationContract(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)

	matrix := readParserSupportDocument(t, root, "docs/parser-support.md")
	// The code-owned catalog is the support-tier source of truth; the operator
	// matrix must render exactly one row per catalog entry with a matching tier.
	var supported int
	var experimentalLabels []string
	for _, entry := range extract.ParserCatalog() {
		var row string
		switch entry.Tier {
		case extract.ParserTierSupported:
			supported++
			row = "`" + entry.Label + "` | Supported |"
		case extract.ParserTierExperimental:
			experimentalLabels = append(experimentalLabels, entry.Label)
			row = "`" + entry.Label + "` | Experimental |"
		default:
			t.Fatalf("catalog entry %s has unknown tier %q", entry.Label, entry.Tier)
		}
		if !strings.Contains(matrix, row) {
			t.Errorf("parser support matrix is missing row %q", row)
		}
	}
	if count := strings.Count(matrix, " | Supported |"); count != supported {
		t.Errorf("parser support matrix has %d Supported rows, want %d", count, supported)
	}
	if count := strings.Count(matrix, " | Experimental |"); count != len(experimentalLabels) {
		t.Errorf("parser support matrix has %d Experimental rows, want %d", count, len(experimentalLabels))
	}

	for _, relative := range []string{
		"README.md", "docs/README.md", "docs/architecture/README.md", "docs/integration-guide.md",
		"docs/user-interface.md", "docs/implementation-tips/README.md", "docs/deferred-feedback/README.md",
	} {
		text := readParserSupportDocument(t, root, relative)
		if !strings.Contains(text, "parser-support.md") {
			t.Errorf("%s does not link to the parser support matrix", relative)
		}
	}

	readme := readParserSupportDocument(t, root, "README.md")
	for _, detailedRow := range []string{"| `dotnet test` | `dotnet-test` |", "| Gradle test | `gradle-test` |"} {
		if strings.Contains(readme, detailedRow) {
			t.Errorf("README repeats full parser matrix row %q", detailedRow)
		}
	}
	for _, surface := range []string{"README.md", "skills/use-gaori/references/authoring.md"} {
		text := readParserSupportDocument(t, root, surface)
		if !strings.Contains(text, "Experimental") {
			t.Errorf("%s does not disclose Experimental parser tier", surface)
		}
		for _, label := range experimentalLabels {
			if !strings.Contains(text, "`"+label+"`") {
				t.Errorf("%s does not list Experimental parser label `%s` from extract.ParserCatalog()", surface, label)
			}
		}
	}

	requirements := readParserSupportDocument(t, root, "docs/specs/README.md")
	if !strings.Contains(requirements, "GAORI-REQ-RQEXT-009") {
		t.Error("requirements do not define parser support tiers")
	}
}

func readParserSupportDocument(t *testing.T, root, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
