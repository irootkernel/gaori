package safety

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"unicode/utf8"

	"github.com/irootkernel/gaori/internal/model"
)

const (
	MaxContextRefs             = 16
	MaxContextRefBytes         = 256
	MaxAmbientContextBytes     = 4096
	MaxContextRefNativeIDBytes = 187
	MaxContextRefsBytes        = 8 * 1024
	MaxStatusBytes             = MaxSummaryBytes + MaxContextRefsBytes
	MaxRunningMarkerBytes      = MaxSummaryBytes + MaxContextRefsBytes

	ignoredAmbientContextDiagnostic = "warning: ignored invalid AQUARIUM_CONTEXT"
	droppedAmbientContextDiagnostic = "warning: dropped invalid, redacted, or excess ambient AQUARIUM_CONTEXT refs"
)

// contextRefPattern matches Aquarium interface set v1 §7.1:
// aq:<tool>:<kind>:<native-id>.
var contextRefPattern = regexp.MustCompile(`^aq:[a-z][a-z0-9]{0,31}:[a-z][a-z0-9-]{0,31}:[A-Za-z0-9][A-Za-z0-9._-]{0,186}$`)

// ValidateContextRef validates one correlation context ref against §7.1 grammar
// and the 256-byte limit. Errors never echo the supplied ref text.
func ValidateContextRef(ref string) error {
	if len(ref) == 0 || len(ref) > MaxContextRefBytes || !contextRefPattern.MatchString(ref) {
		return model.NewGaoriError(
			model.ExitCodeConfigError,
			"validate context ref",
			fmt.Errorf("context ref violates grammar or %d-byte limit", MaxContextRefBytes),
		)
	}
	return nil
}

// ValidateExplicitContextRefs validates caller-supplied refs before deduplication
// or redaction checks: at most 16 explicit refs, each matching §7.1 grammar and
// the 256-byte limit.
func ValidateExplicitContextRefs(explicit []string) error {
	if len(explicit) > MaxContextRefs {
		return model.NewGaoriError(
			model.ExitCodeConfigError,
			"validate context refs",
			fmt.Errorf("at most %d explicit context refs are allowed", MaxContextRefs),
		)
	}
	for _, ref := range explicit {
		if err := ValidateContextRef(ref); err != nil {
			return err
		}
	}
	return nil
}

// ResolveContextRefs validates explicit refs (failing closed with exit 2 on
// grammar, bound, count, or configured redaction collision with non-echoing
// errors), then optionally parses and merges ambient AQUARIUM_CONTEXT refs in
// explicit-then-ambient first-occurrence order up to MaxContextRefs.
//
// Ambient problems never fail or alter a run; they return at most one
// non-echoing diagnostic warning.
func ResolveContextRefs(explicit []string, ambientRaw string, ambientPresent bool, redactor Redactor) ([]string, string, error) {
	if err := ValidateExplicitContextRefs(explicit); err != nil {
		return nil, "", err
	}

	seen := make(map[string]struct{}, MaxContextRefs)
	merged := make([]string, 0, len(explicit))
	for _, ref := range explicit {
		if redactor.Apply(ref) != ref {
			return nil, "", model.NewGaoriError(
				model.ExitCodeConfigError,
				"validate context refs",
				fmt.Errorf("explicit context ref collides with configured redaction"),
			)
		}
		if _, dup := seen[ref]; dup {
			continue
		}
		seen[ref] = struct{}{}
		merged = append(merged, ref)
	}

	if !ambientPresent {
		return nilIfEmptyStrings(merged), "", nil
	}

	rawElems, ok := parseAmbientContextRefs(ambientRaw)
	if !ok {
		return nilIfEmptyStrings(merged), ignoredAmbientContextDiagnostic, nil
	}

	dropped := false
	for _, elem := range rawElems {
		trimmed := bytes.TrimSpace(elem)
		if len(trimmed) == 0 || trimmed[0] != '"' {
			dropped = true
			continue
		}
		var ref string
		if err := json.Unmarshal(trimmed, &ref); err != nil {
			dropped = true
			continue
		}
		if ValidateContextRef(ref) != nil || redactor.Apply(ref) != ref {
			dropped = true
			continue
		}
		if _, dup := seen[ref]; dup {
			continue
		}
		if len(merged) >= MaxContextRefs {
			dropped = true
			continue
		}
		seen[ref] = struct{}{}
		merged = append(merged, ref)
	}

	diagnostic := ""
	if dropped {
		diagnostic = droppedAmbientContextDiagnostic
	}
	return nilIfEmptyStrings(merged), diagnostic, nil
}

func parseAmbientContextRefs(ambientRaw string) ([]json.RawMessage, bool) {
	if len(ambientRaw) > MaxAmbientContextBytes || !utf8.ValidString(ambientRaw) {
		return nil, false
	}
	raw := []byte(ambientRaw)
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return nil, false
	}
	rawVersion, hasVersion := top["v"]
	if !hasVersion || string(trimJSONSpace(rawVersion)) != "1" {
		return nil, false
	}
	rawRefs, hasRefs := top["refs"]
	if !hasRefs {
		return nil, false
	}
	trimmedRefs := trimJSONSpace(rawRefs)
	if len(trimmedRefs) == 0 || trimmedRefs[0] != '[' {
		return nil, false
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(rawRefs, &elems); err != nil {
		return nil, false
	}
	return elems, true
}

// trimJSONSpace trims only RFC 8259 JSON whitespace (space, tab, LF, CR)
// without stripping Unicode whitespace like \v or U+00A0 that JSON rejects.
func trimJSONSpace(b []byte) []byte {
	return bytes.Trim(b, " \t\r\n")
}

func nilIfEmptyStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return values
}
