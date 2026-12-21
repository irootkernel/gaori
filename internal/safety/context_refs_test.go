package safety

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/irootkernel/gaori/internal/model"
)

func TestValidateContextRefGrammarAndBounds(t *testing.T) {
	t.Parallel()

	maxTool := "a" + strings.Repeat("b", 31)               // 32 bytes
	maxKind := "c" + strings.Repeat("d-", 15) + "e"        // 32 bytes
	maxNativeID := "N" + strings.Repeat("0._-", 46) + "ab" // 1 + 184 + 2 = 187 bytes
	exactMaxRef := "aq:" + maxTool + ":" + maxKind + ":" + maxNativeID
	if len(exactMaxRef) != MaxContextRefBytes {
		t.Fatalf("exactMaxRef length = %d, want %d", len(exactMaxRef), MaxContextRefBytes)
	}

	valid := []string{
		"aq:a:b:1",
		"aq:gaori:run:20261129T014755",
		"aq:gaori:run:20261129T014755-001",
		"aq:gaori:run:scoped.run-1.unit_test",
		"aq:git:repo:" + strings.Repeat("a", 64),
		"aq:git:worktree:" + strings.Repeat("0", 64),
		"aq:dolgorae:session:sess_123.abc-456",
		exactMaxRef,
	}
	for _, ref := range valid {
		if err := ValidateContextRef(ref); err != nil {
			t.Errorf("ValidateContextRef(%q) unexpected error: %v", ref, err)
		}
	}

	invalid := []struct {
		name string
		ref  string
	}{
		{name: "empty", ref: ""},
		{name: "missing prefix", ref: "gaori:run:123"},
		{name: "wrong prefix", ref: "xx:gaori:run:123"},
		{name: "uppercase tool", ref: "aq:Gaori:run:123"},
		{name: "hyphen in tool", ref: "aq:my-tool:run:123"},
		{name: "leading digit in tool", ref: "aq:1tool:run:123"},
		{name: "tool 33 bytes", ref: "aq:" + strings.Repeat("a", 33) + ":run:123"},
		{name: "uppercase kind", ref: "aq:gaori:Run:123"},
		{name: "underscore in kind", ref: "aq:gaori:run_id:123"},
		{name: "leading hyphen in kind", ref: "aq:gaori:-run:123"},
		{name: "kind 33 bytes", ref: "aq:gaori:" + strings.Repeat("a", 33) + ":123"},
		{name: "empty native id", ref: "aq:gaori:run:"},
		{name: "leading dot in native id", ref: "aq:gaori:run:.abc"},
		{name: "leading underscore in native id", ref: "aq:gaori:run:_abc"},
		{name: "leading hyphen in native id", ref: "aq:gaori:run:-abc"},
		{name: "slash in native id", ref: "aq:gaori:run:a/b"},
		{name: "extra colon", ref: "aq:gaori:run:a:b"},
		{name: "space in native id", ref: "aq:gaori:run:a b"},
		{name: "newline in native id", ref: "aq:gaori:run:a\nb"},
		{name: "non-ascii", ref: "aq:gaori:run:한글"},
		{name: "native id 188 bytes", ref: "aq:a:b:" + strings.Repeat("x", 188)},
		{name: "total 257 bytes", ref: exactMaxRef + "z"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateContextRef(tc.ref)
			if err == nil {
				t.Fatalf("expected error for %q", tc.ref)
			}
			if got := model.ExitCodeFor(err); got != int(model.ExitCodeConfigError) {
				t.Fatalf("exit code = %d, want %d (err=%v)", got, model.ExitCodeConfigError, err)
			}
			if tc.ref != "" && strings.Contains(err.Error(), tc.ref) {
				t.Fatalf("error echoed invalid ref text: %v", err)
			}
		})
	}
}

func TestValidateExplicitContextRefsCountCap(t *testing.T) {
	t.Parallel()

	if err := ValidateExplicitContextRefs(nil); err != nil {
		t.Fatalf("nil refs error: %v", err)
	}
	sixteen := make([]string, MaxContextRefs)
	for i := range sixteen {
		sixteen[i] = fmt.Sprintf("aq:tool:item:ref-%02d", i)
	}
	if err := ValidateExplicitContextRefs(sixteen); err != nil {
		t.Fatalf("16 refs error: %v", err)
	}

	seventeenDistinct := append(slices.Clone(sixteen), "aq:tool:item:ref-16")
	if err := ValidateExplicitContextRefs(seventeenDistinct); model.ExitCodeFor(err) != int(model.ExitCodeConfigError) {
		t.Fatalf("17 distinct refs err=%v, want exit 2", err)
	}

	// Pre-dedup count > 16 must fail closed even when all entries are identical.
	seventeenDuplicates := slices.Repeat([]string{"aq:tool:item:same"}, MaxContextRefs+1)
	if err := ValidateExplicitContextRefs(seventeenDuplicates); model.ExitCodeFor(err) != int(model.ExitCodeConfigError) {
		t.Fatalf("17 duplicate refs err=%v, want exit 2", err)
	}
}

func TestResolveContextRefsMergeOrderDedupAndRedaction(t *testing.T) {
	t.Parallel()

	redactor, err := NewRedactor([]model.RedactionPattern{
		{Name: "secret", Regex: `SECRET[0-9]+`, Replace: "<redacted>"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Explicit first, then ambient, deduplicated keeping first occurrence.
	explicit := []string{"aq:t:k:exp-1", "aq:t:k:shared", "aq:t:k:exp-1", "aq:t:k:exp-2"}
	ambient := `{"v":1,"refs":["aq:t:k:amb-1","aq:t:k:shared","aq:t:k:amb-2","aq:t:k:amb-1"]}`
	merged, diag, err := ResolveContextRefs(explicit, ambient, true, redactor)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if diag != "" {
		t.Fatalf("unexpected diagnostic: %q", diag)
	}
	want := []string{"aq:t:k:exp-1", "aq:t:k:shared", "aq:t:k:exp-2", "aq:t:k:amb-1", "aq:t:k:amb-2"}
	if !slices.Equal(merged, want) {
		t.Fatalf("merged = %v, want %v", merged, want)
	}

	// Explicit redaction collision fails closed with exit 2 and never echoes the ref.
	colliding := "aq:t:k:token-SECRET999"
	_, _, err = ResolveContextRefs([]string{"aq:t:k:ok", colliding}, "", false, redactor)
	if err == nil {
		t.Fatal("expected error on explicit redaction collision")
	}
	if got := model.ExitCodeFor(err); got != int(model.ExitCodeConfigError) {
		t.Fatalf("exit code = %d, want 2 (err=%v)", got, err)
	}
	if strings.Contains(err.Error(), "SECRET999") || strings.Contains(err.Error(), colliding) {
		t.Fatalf("error echoed colliding ref: %v", err)
	}
}

func TestResolveContextRefsAmbientEnvelopeAndDrops(t *testing.T) {
	t.Parallel()

	redactor, err := NewRedactor([]model.RedactionPattern{
		{Name: "secret", Regex: `SECRET[0-9]+`, Replace: "<redacted>"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unknown top-level keys ignored; empty refs array is valid with no warning.
	merged, diag, err := ResolveContextRefs(nil, `{"v":1,"refs":[],"extra":{"ignored":true}}`, true, redactor)
	if err != nil || diag != "" || len(merged) != 0 {
		t.Fatalf("empty valid ambient: merged=%v diag=%q err=%v", merged, diag, err)
	}

	// Pretty-printed RFC 8259 whitespace (spaces, tabs, CR, LF) is accepted cleanly.
	prettyAmbient := " \t\r\n{\n\t\"v\" : 1 ,\r\n\t\"refs\" : [ \"aq:t:k:pretty\" ]\n} \r\n"
	merged, diag, err = ResolveContextRefs(nil, prettyAmbient, true, redactor)
	if err != nil || diag != "" || !slices.Equal(merged, []string{"aq:t:k:pretty"}) {
		t.Fatalf("pretty-printed ambient: merged=%v diag=%q err=%v", merged, diag, err)
	}

	// Exact 4096-byte valid ambient JSON is accepted.
	prefix := `{"v":1,"refs":["aq:t:k:exact4096"],"pad":"`
	suffix := `"}`
	exact4096 := prefix + strings.Repeat("p", MaxAmbientContextBytes-len(prefix)-len(suffix)) + suffix
	if len(exact4096) != MaxAmbientContextBytes {
		t.Fatalf("exact4096 len = %d, want %d", len(exact4096), MaxAmbientContextBytes)
	}
	merged, diag, err = ResolveContextRefs(nil, exact4096, true, redactor)
	if err != nil || diag != "" || !slices.Equal(merged, []string{"aq:t:k:exact4096"}) {
		t.Fatalf("exact 4096 ambient: merged=%v diag=%q err=%v", merged, diag, err)
	}

	// Whole-variable invalid cases preserve explicit refs and return ONE non-echoing diagnostic.
	wholeInvalid := []struct {
		name string
		raw  string
	}{
		{name: "over 4096 bytes", raw: prefix + strings.Repeat("p", MaxAmbientContextBytes-len(prefix)-len(suffix)+1) + suffix},
		{name: "invalid utf-8", raw: "{\"v\":1,\"refs\":[\"aq:t:k:ok\"],\"bad\":\"\xff\"}"},
		{name: "empty string", raw: ""},
		{name: "null", raw: "null"},
		{name: "array", raw: `["aq:t:k:ok"]`},
		{name: "trailing data", raw: `{"v":1,"refs":[]} trailing`},
		{name: "vertical tab whitespace", raw: "\v" + `{"v":1,"refs":[]}`},
		{name: "nbsp whitespace", raw: "\u00a0" + `{"v":1,"refs":[]}`},
		{name: "malformed json", raw: `{"v":1,"refs":[`},
		{name: "missing v", raw: `{"refs":[]}`},
		{name: "float v 1.0", raw: `{"v":1.0,"refs":[]}`},
		{name: "exponent v 1e0", raw: `{"v":1e0,"refs":[]}`},
		{name: "string v", raw: `{"v":"1","refs":[]}`},
		{name: "v 2", raw: `{"v":2,"refs":[]}`},
		{name: "bool v", raw: `{"v":true,"refs":[]}`},
		{name: "missing refs", raw: `{"v":1}`},
		{name: "null refs", raw: `{"v":1,"refs":null}`},
		{name: "object refs", raw: `{"v":1,"refs":{}}`},
		{name: "string refs", raw: `{"v":1,"refs":"aq:t:k:ok"}`},
	}
	for _, tc := range wholeInvalid {
		t.Run("whole_invalid/"+tc.name, func(t *testing.T) {
			got, gotDiag, gotErr := ResolveContextRefs([]string{"aq:t:k:keep"}, tc.raw, true, redactor)
			if gotErr != nil {
				t.Fatalf("unexpected error: %v", gotErr)
			}
			if !slices.Equal(got, []string{"aq:t:k:keep"}) {
				t.Fatalf("explicit refs lost: got=%v", got)
			}
			if gotDiag != ignoredAmbientContextDiagnostic {
				t.Fatalf("diag = %q, want %q", gotDiag, ignoredAmbientContextDiagnostic)
			}
		})
	}

	// Individual drops: non-strings, invalid grammar, redaction collision -> single non-echoing diagnostic.
	mixedAmbient := `{"v":1,"refs":[123,null,{},[],true,"bad-ref","aq:t:k:SECRET42","aq:t:k:good-1","aq:t:k:good-2"]}`
	merged, diag, err = ResolveContextRefs(nil, mixedAmbient, true, redactor)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(merged, []string{"aq:t:k:good-1", "aq:t:k:good-2"}) {
		t.Fatalf("merged = %v", merged)
	}
	if diag != droppedAmbientContextDiagnostic {
		t.Fatalf("diag = %q, want %q", diag, droppedAmbientContextDiagnostic)
	}
	if strings.Contains(diag, "SECRET42") || strings.Contains(diag, "bad-ref") {
		t.Fatalf("diagnostic echoed dropped ref: %q", diag)
	}

	// Overflow beyond 16 total unique refs drops excess with single warning,
	// whereas duplicates of already-kept refs do not trigger a warning.
	sixteen := make([]string, MaxContextRefs)
	for i := range sixteen {
		sixteen[i] = fmt.Sprintf("aq:t:k:r-%02d", i)
	}
	merged, diag, err = ResolveContextRefs(sixteen, `{"v":1,"refs":["aq:t:k:r-00","aq:t:k:r-15"]}`, true, redactor)
	if err != nil || diag != "" || !slices.Equal(merged, sixteen) {
		t.Fatalf("16 explicit + ambient duplicates: merged=%d diag=%q err=%v", len(merged), diag, err)
	}

	merged, diag, err = ResolveContextRefs(sixteen[:14], `{"v":1,"refs":["aq:t:k:r-00","aq:t:k:a-1","aq:t:k:a-2","aq:t:k:a-3"]}`, true, redactor)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if diag != droppedAmbientContextDiagnostic {
		t.Fatalf("diag = %q, want %q", diag, droppedAmbientContextDiagnostic)
	}
	wantOverflow := append(slices.Clone(sixteen[:14]), "aq:t:k:a-1", "aq:t:k:a-2")
	if !slices.Equal(merged, wantOverflow) {
		t.Fatalf("merged = %v, want %v", merged, wantOverflow)
	}
}
