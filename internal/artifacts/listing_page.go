package artifacts

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/irootkernel/gaori/internal/safety"
)

const (
	DefaultListPageLimit = 20
	MaxListPageLimit     = 50
	listCursorPrefix     = "v1."
)

type listSortKey struct {
	Scope    ListScope          `json:"scope"`
	SortTime time.Time          `json:"sort_time"`
	RunKey   string             `json:"run_key"`
	Command  listCommandSortKey `json:"command_id"`
}

type listCommandSortKey struct {
	Display    string `json:"display"`
	StemSHA256 string `json:"stem_sha256"`
}

func compareListSortKey(a, b listSortKey) int {
	if a.Scope != b.Scope {
		if a.Scope == ListScopeStandalone {
			return -1
		}
		return 1
	}
	if order := b.SortTime.Compare(a.SortTime); order != 0 {
		return order
	}
	if order := cmp.Compare(b.RunKey, a.RunKey); order != 0 {
		return order
	}
	if order := cmp.Compare(a.Command.Display, b.Command.Display); order != 0 {
		return order
	}
	return cmp.Compare(a.Command.StemSHA256, b.Command.StemSHA256)
}

type ListPage struct {
	Runs        []ObservedListing
	SkippedRuns int
	NextCursor  *string
}

// ValidateListPage validates a page request before any run artifacts are read.
func ValidateListPage(selectors ListSelectors, limit *int, cursor *string) error {
	snapshot, _, err := newListSnapshot(selectors)
	if err != nil {
		return err
	}
	_, err = snapshot.Page(limit, cursor)
	return err
}

// Page continues after the cursor key even if its original row is gone or has
// moved. Scoped reruns can therefore move across an existing page boundary.
func (snapshot ListSnapshot) Page(limit *int, cursor *string) (ListPage, error) {
	count := DefaultListPageLimit
	if limit != nil {
		count = *limit
		if count < 1 || count > MaxListPageLimit {
			return ListPage{}, fmt.Errorf("%w: page limit must be between 1 and %d", ObservationInvalidArguments, MaxListPageLimit)
		}
	}
	start := 0
	if cursor != nil {
		key, err := decodeListCursor(*cursor, snapshot.selectorDigest, snapshot.scope, snapshot.runID)
		if err != nil {
			return ListPage{}, err
		}
		start = sort.Search(len(snapshot.Runs), func(i int) bool {
			return compareListSortKey(snapshot.Runs[i].key, key) > 0
		})
	}
	end := min(start+count, len(snapshot.Runs))
	page := ListPage{Runs: snapshot.Runs[start:end], SkippedRuns: snapshot.SkippedRuns}
	if page.Runs == nil {
		page.Runs = []ObservedListing{}
	}
	if end < len(snapshot.Runs) {
		token, err := encodeListCursor(snapshot.selectorDigest, snapshot.Runs[end-1].key)
		if err != nil {
			return ListPage{}, err
		}
		page.NextCursor = &token
	}
	return page, nil
}

type listCursorPayload struct {
	SelectorsSHA256 string      `json:"selectors_sha256"`
	LastKey         listSortKey `json:"last_key"`
}

type listCursor struct {
	listCursorPayload
	Checksum string `json:"checksum"`
}

var (
	listCursorPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:+-]*$`)
	listDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	listCursorBase64  = base64.RawURLEncoding.Strict()
)

func encodeListCursor(selectorDigest string, key listSortKey) (string, error) {
	payload := listCursorPayload{SelectorsSHA256: selectorDigest, LastKey: key}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(listCursor{listCursorPayload: payload, Checksum: SHA256(encoded)})
	if err != nil {
		return "", err
	}
	return listCursorPrefix + listCursorBase64.EncodeToString(data), nil
}

func decodeListCursor(token, selectorDigest string, scope ListScope, runID string) (listSortKey, error) {
	encoded, ok := strings.CutPrefix(token, listCursorPrefix)
	if !ok || !listCursorPattern.MatchString(token) {
		return listSortKey{}, ObservationCursorInvalid
	}
	data, err := listCursorBase64.DecodeString(encoded)
	if err != nil {
		return listSortKey{}, ObservationCursorInvalid
	}
	var cursor listCursor
	if err := json.Unmarshal(data, &cursor); err != nil || cursor.SelectorsSHA256 != selectorDigest ||
		!listDigestPattern.MatchString(selectorDigest) || !cursor.LastKey.validFor(scope, runID) {
		return listSortKey{}, ObservationCursorInvalid
	}
	// Re-encoding verifies both the checksum and the unique wire representation.
	canonical, err := encodeListCursor(selectorDigest, cursor.LastKey)
	if err != nil || canonical != token {
		return listSortKey{}, ObservationCursorInvalid
	}
	return cursor.LastKey, nil
}

func (key listSortKey) validFor(scope ListScope, runID string) bool {
	if (scope != ListScopeAll && key.Scope != scope) || !listDigestPattern.MatchString(key.Command.StemSHA256) || key.SortTime.Location() != time.UTC {
		return false
	}
	switch key.Scope {
	case ListScopeStandalone:
		stamp, ok := parseStandaloneRunTime(key.RunKey)
		return ok && stamp.Equal(key.SortTime)
	case ListScopeScoped:
		return (runID == "" || key.RunKey == runID) && safety.ValidateArtifactIdentifier("run id", key.RunKey) == nil
	default:
		return false
	}
}

// ObservationRevision hashes the exact JSON bytes used by an I4 observation.
func ObservationRevision(dataJSON, pageJSON []byte) string {
	if len(pageJSON) == 0 {
		return SHA256(dataJSON)
	}
	return SHA256(bytes.Join([][]byte{dataJSON, pageJSON}, []byte{'\n'}))
}
