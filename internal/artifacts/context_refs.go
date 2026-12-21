package artifacts

import "github.com/irootkernel/gaori/internal/safety"

// SelfRunRef encodes Gaori's own I5 correlation ref (`aq:gaori:run:<native-id>`)
// for a standalone or scoped native ID. It omits the ref and returns ("", false)
// when nativeID is empty, exceeds §7.1's 187-byte native-ID limit (R1-27/R4-18),
// or does not satisfy context-ref grammar. Caller-selected --output-dir runs have
// no native ID and therefore never emit a self run ref (D4).
func SelfRunRef(nativeID string) (string, bool) {
	if nativeID == "" || len(nativeID) > safety.MaxContextRefNativeIDBytes {
		return "", false
	}
	ref := "aq:gaori:run:" + nativeID
	if err := safety.ValidateContextRef(ref); err != nil {
		return "", false
	}
	return ref, true
}
