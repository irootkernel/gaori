package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/gaori/internal/model"
)

func listingPaths(t *testing.T, repo, scope, id, stem string) model.ArtifactPaths {
	t.Helper()
	dir := filepath.Join(repo, ".gaori", "runs", scope, id)
	if scope == "scoped" {
		dir = filepath.Join(dir, "artifacts", "test")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return pathsForBase(repo, dir, stem)
}

func writeListingOnlyStatus(t *testing.T, repo string, paths model.ArtifactPaths, display, attempt string, updated time.Time) {
	t.Helper()
	status := model.Status{CommandID: display, AttemptID: attempt, Status: model.RunStatusPassed,
		Tags: []string{"go", "unit"}, ExtractorStatus: model.ExtractorStatusPrecise,
		SummaryPath: Rel(repo, paths.SummaryJSON), UpdatedAt: updated}
	if err := WriteStatusJSON(paths, status); err != nil {
		t.Fatal(err)
	}
}

func TestListRunsScopesAndLiveness(t *testing.T) {
	t.Parallel()
	t.Run("layouts and selectors", func(t *testing.T) {
		repo := t.TempDir()
		stamp, _ := parseStandaloneRunTime(observationStamp)
		standalone := listingPaths(t, repo, "standalone", observationStamp, "unit")
		writeListingOnlyStatus(t, repo, standalone, "unit", "standalone-attempt", stamp)
		markerOnly := listingPaths(t, repo, "standalone", "20261206T010202", "unit")
		writeObservationMarker(t, markerOnly.RunningMarker, "earlier-attempt")
		_ = listingPaths(t, repo, "standalone", "unknown", "unit")
		for index, id := range []string{"slot", "second"} {
			paths := listingPaths(t, repo, "scoped", id, "unit")
			writeListingOnlyStatus(t, repo, paths, "unit", id, stamp.Add(time.Duration(index)*time.Hour))
		}
		_ = listingPaths(t, repo, "scoped", "invalid.id", "unit")
		if err := os.MkdirAll(filepath.Join(repo, ".gaori/runs/scoped/incomplete/artifacts"), 0o755); err != nil {
			t.Fatal(err)
		}
		custom := pathsForBase(repo, filepath.Join(repo, "custom", observationStamp), "unit")
		if err := os.MkdirAll(custom.BaseDir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeListingOnlyStatus(t, repo, custom, "unit", "external", stamp)
		clean, err := CleanStandalone(repo, stamp.Add(time.Hour), true)
		if err != nil || clean.SelectedRuns != 1 || clean.SkippedRuns != 2 {
			t.Fatalf("cleanup parity before top-level symlink: %+v, %v", clean, err)
		}
		if err := os.Symlink(standalone.BaseDir, filepath.Join(repo, ".gaori/runs/standalone/latest")); err != nil {
			t.Fatal(err)
		}
		flat, err := ListRuns(repo, ListSelectors{})
		if err != nil || len(flat.Runs) != 1 || flat.SkippedRuns != 3 || flat.Runs[0].NativeID != observationStamp {
			t.Fatalf("standalone: %+v, %v", flat, err)
		}
		if _, err := CleanStandalone(repo, stamp.Add(time.Hour), true); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("expected cleanup to reject top-level standalone symlink, got %v", err)
		}
		all, scoped := ListScopeAll, ListScopeScoped
		combined, err := ListRuns(repo, ListSelectors{Scope: &all})
		if err != nil || len(combined.Runs) != 3 || combined.SkippedRuns != 5 ||
			combined.Runs[0].NativeID != observationStamp || combined.Runs[1].NativeID != "scoped.second.unit" || combined.Runs[2].NativeID != "scoped.slot.unit" {
			t.Fatalf("all: %+v, %v", combined, err)
		}
		writeObservationBytes(t, filepath.Join(repo, ".gaori/runs/scoped/second/artifacts/test/unit.status.json"), []byte("broken"))
		id := "slot"
		selected, err := ListRuns(repo, ListSelectors{Scope: &all, RunID: &id, Tags: []string{"unit", "go"}, Status: model.RunStatusPassed})
		if err != nil || len(selected.Runs) != 2 || selected.Runs[1].NativeID != "scoped.slot.unit" {
			t.Fatalf("selected: %+v, %v", selected, err)
		}
		for _, invalid := range []ListSelectors{{RunID: &id}, {Scope: &scoped, RunID: new(string)}, {Scope: new(ListScope)}, {Tags: []string{"invalid tag"}}, {Status: "running"}} {
			if _, err := ListRuns(repo, invalid); !errors.Is(err, ObservationInvalidArguments) {
				t.Errorf("invalid selectors %+v: %v", invalid, err)
			}
		}
		if _, err := ListRuns(repo, ListSelectors{Scope: &scoped}); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("malformed sibling: %v", err)
		}
	})
	t.Run("attempt precedence and bounded retry", func(t *testing.T) {
		repo, _, paths := observationFixture(t, true)
		stamp, _ := parseStandaloneRunTime(observationStamp)
		writeListingOnlyStatus(t, repo, paths, "unit", "old", stamp)
		// A summary directory cannot be read as a regular summary artifact.
		if err := os.Mkdir(paths.SummaryJSON, 0o755); err != nil {
			t.Fatal(err)
		}
		writeObservationMarker(t, paths.RunningMarker, "new")
		scope := ListScopeScoped
		selectors := ListSelectors{Scope: &scope, IncludeRunning: true, Tags: []string{"unit"}}
		for _, tc := range []struct {
			lock advisoryLockOutcome
			want string
		}{{advisoryLockAcquired, "abandoned"}, {advisoryLockContended, "running"}, {advisoryLockUnsupported, "unknown"}} {
			locker := func(_ *os.File, exclusive bool) (advisoryLockOutcome, error) {
				if exclusive {
					t.Fatal("list probed with an exclusive lock")
				}
				return tc.lock, nil
			}
			got, err := listRunsWithLocker(repo, selectors, locker)
			if err != nil || len(got.Runs) != 1 || got.Runs[0].Terminal != nil || got.Runs[0].Liveness != tc.want || got.Runs[0].AttemptID != "new" {
				t.Fatalf("%s: %+v %v", tc.want, got, err)
			}
			filter := selectors
			filter.Status = model.RunStatusPassed
			got, err = listRunsWithLocker(repo, filter, locker)
			if err != nil || len(got.Runs) != 0 || got.SkippedRuns != 0 {
				t.Fatalf("status filter: %+v %v", got, err)
			}
		}
		writeListingOnlyStatus(t, repo, paths, "unit", "new", stamp)
		got, err := ListRuns(repo, selectors)
		if err != nil || len(got.Runs) != 1 || got.Runs[0].Terminal == nil || got.Runs[0].Liveness != "" {
			t.Fatalf("published: %+v %v", got, err)
		}
		for _, changes := range []int{1, 2} {
			calls := 0
			got, err := listRunsWithLocker(repo, selectors, func(_ *os.File, _ bool) (advisoryLockOutcome, error) {
				calls++
				if calls <= changes {
					replacement := paths.RunningMarker + ".replacement"
					writeObservationMarker(t, replacement, "replacement")
					if err := os.Rename(replacement, paths.RunningMarker); err != nil {
						t.Fatal(err)
					}
				}
				return advisoryLockContended, nil
			})
			if calls != 2 || changes == 1 && (err != nil || len(got.Runs) != 1 || got.Runs[0].AttemptID != "replacement") ||
				changes == 2 && (!errors.Is(err, errObservationChanged) || !errors.Is(err, ObservationIntegrityError) ||
					model.ExitCodeFor(err) != int(model.ExitCodeArtifactError)) {
				t.Fatalf("%d changes, %d probes: %+v %v", changes, calls, got, err)
			}
		}
	})
	t.Run("status schema", func(t *testing.T) {
		repo, _, paths := observationFixture(t, true)
		scope := ListScopeScoped
		status, summary := observationPair(repo, paths)
		for _, schema := range []string{"", model.StatusSchemaV1, "gaori-status.v2"} {
			status.Schema = schema
			writeObservationPair(t, paths, status, summary)
			got, err := ListRuns(repo, ListSelectors{Scope: &scope})
			if schema == "gaori-status.v2" {
				if !errors.Is(err, ObservationIntegrityError) || model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
					t.Fatalf("schema=%q: expected integrity error, got %v", schema, err)
				}
			} else if err != nil || len(got.Runs) != 1 {
				t.Fatalf("schema=%q: got %+v, %v", schema, got, err)
			}
		}
	})
	t.Run("scoped symlink confinement", func(t *testing.T) {
		repo, _, paths := observationFixture(t, true)
		scope := ListScopeScoped
		other := t.TempDir()
		if err := os.Symlink(other, paths.StatusJSON); err != nil {
			t.Fatal(err)
		}
		if _, err := ListRuns(repo, ListSelectors{Scope: &scope}); model.ExitCodeFor(err) != int(model.ExitCodeArtifactError) {
			t.Fatalf("scoped status symlink: %v", err)
		}
	})
}

func TestListSnapshotPaginationAndRevision(t *testing.T) {
	t.Parallel()
	t.Run("standalone pages and redaction", func(t *testing.T) {
		repo := t.TempDir()
		stamp, _ := parseStandaloneRunTime(observationStamp)
		for i := 1; i <= MaxListPageLimit+1; i++ {
			id := fmt.Sprintf("20261206T010203-%03d", i)
			paths := listingPaths(t, repo, "standalone", id, "unit")
			writeListingOnlyStatus(t, repo, paths, "unit", id, stamp.Add(time.Duration(i)*time.Second))
		}
		id := "20261206T010203-052"
		secret := listingPaths(t, repo, "standalone", id, "sensitive-a")
		collision := listingPaths(t, repo, "standalone", id, "sensitive-b")
		writeListingOnlyStatus(t, repo, secret, "unit", "a", stamp)
		marker := model.RunningMarker{CommandID: "unit", Tags: []string{"unit", "go"}, AttemptID: "b", Mode: model.RunModeConfigured, TimeoutSec: 10, StartedAt: stamp.Add(time.Hour)}
		data, err := json.Marshal(marker)
		if err != nil {
			t.Fatal(err)
		}
		writeObservationBytes(t, collision.RunningMarker, data)
		selectors := ListSelectors{IncludeRunning: true, Tags: []string{"unit", "go", "go"}}
		get := func() ListSnapshot {
			t.Helper()
			snapshot, err := ListRuns(repo, selectors)
			if err != nil {
				t.Fatal(err)
			}
			return snapshot
		}
		before := get()
		writeListingOnlyStatus(t, repo, collision, "unit", "b", stamp.Add(2*time.Hour))
		after := get()
		if len(after.Runs) != 53 || len(before.Runs) != len(after.Runs) || after.Runs[2].NativeID != "20261206T010203-051" {
			t.Fatalf("unexpected inventory: %d → %d", len(before.Runs), len(after.Runs))
		}
		for i := range before.Runs {
			if before.Runs[i].key != after.Runs[i].key {
				t.Fatalf("completion shifted index %d", i)
			}
		}
		one := 1
		first, err := after.Page(&one, nil)
		if err != nil || first.NextCursor == nil {
			t.Fatalf("first page: %+v, %v", first, err)
		}
		token := *first.NextCursor
		decoded, err := listCursorBase64.DecodeString(strings.TrimPrefix(token, listCursorPrefix))
		if err != nil || strings.Contains(string(decoded), "sensitive-") || !strings.Contains(string(decoded), "stem_sha256") {
			t.Fatalf("cursor payload: %s, %v", decoded, err)
		}
		var visited []listSortKey
		for cursor := (*string)(nil); ; {
			page, err := after.Page(nil, cursor)
			if err != nil || cursor == nil && len(page.Runs) != DefaultListPageLimit {
				t.Fatalf("page: %+v, %v", page, err)
			}
			for _, row := range page.Runs {
				visited = append(visited, row.key)
			}
			if page.NextCursor == nil {
				break
			}
			cursor = page.NextCursor
		}
		if len(visited) != len(after.Runs) || !slices.IsSortedFunc(visited, compareListSortKey) || len(slices.Compact(visited)) != len(after.Runs) {
			t.Fatal("paging lost or repeated keys")
		}
		maxLimit := MaxListPageLimit
		if page, err := after.Page(&maxLimit, nil); err != nil || len(page.Runs) != MaxListPageLimit {
			t.Fatalf("maximum limit: %d, %v", len(page.Runs), err)
		}
		for _, invalid := range []int{0, -1, MaxListPageLimit + 1} {
			if _, err := after.Page(&invalid, nil); !errors.Is(err, ObservationInvalidArguments) {
				t.Errorf("invalid limit %d: %v", invalid, err)
			}
		}
		tampered := listCursorPrefix + listCursorBase64.EncodeToString([]byte(strings.Replace(string(decoded), `"display":"unit"`, `"display":"other"`, 1)))
		for _, invalid := range []string{"", "v1.bad=", "v1.bad+", "v2." + strings.TrimPrefix(token, listCursorPrefix), tampered} {
			if _, err := after.Page(nil, &invalid); !errors.Is(err, ObservationCursorInvalid) {
				t.Errorf("invalid cursor %q: %v", invalid, err)
			}
		}
		selectors.Tags = []string{"go", "unit"}
		if _, err := get().Page(nil, &token); err != nil {
			t.Fatalf("canonical selectors: %v", err)
		}
		selectors.Tags = []string{"unit"}
		if _, err := get().Page(nil, &token); !errors.Is(err, ObservationCursorInvalid) {
			t.Fatalf("selector mismatch: %v", err)
		}
	})
	t.Run("scoped movement and revision framing", func(t *testing.T) {
		repo := t.TempDir()
		stamp, _ := parseStandaloneRunTime(observationStamp)
		scope := ListScopeScoped
		firstPaths := listingPaths(t, repo, "scoped", "first", "unit")
		secondPaths := listingPaths(t, repo, "scoped", "second", "unit")
		writeListingOnlyStatus(t, repo, firstPaths, "unit", "old", stamp.Add(time.Hour))
		writeListingOnlyStatus(t, repo, secondPaths, "unit", "second", stamp)
		get := func() ListSnapshot {
			t.Helper()
			snapshot, err := ListRuns(repo, ListSelectors{Scope: &scope})
			if err != nil {
				t.Fatal(err)
			}
			return snapshot
		}
		one := 1
		before := get()
		first, err := before.Page(&one, nil)
		if err != nil || first.NextCursor == nil || first.Runs[0].NativeID != "scoped.first.unit" {
			t.Fatalf("first page: %+v %v", first, err)
		}
		if _, err := decodeListCursor(*first.NextCursor, before.selectorDigest, scope, "second"); !errors.Is(err, ObservationCursorInvalid) {
			t.Fatalf("cursor outside selected run ID: %v", err)
		}
		if _, err := decodeListCursor(*first.NextCursor, before.selectorDigest, ListScopeStandalone, ""); !errors.Is(err, ObservationCursorInvalid) {
			t.Fatalf("cursor outside selected scope: %v", err)
		}
		writeListingOnlyStatus(t, repo, firstPaths, "unit", "new", stamp.Add(-time.Hour))
		next, err := get().Page(nil, first.NextCursor)
		if err != nil || len(next.Runs) != 2 || next.Runs[1].AttemptID != "new" || next.NextCursor != nil {
			t.Fatalf("scoped run crossed the page boundary: %+v %v", next, err)
		}
		data := []byte(`{"runs":[{"attempt_id":"new"}],"skipped_runs":0}`)
		page := []byte(`{"next_cursor":null}`)
		want := SHA256([]byte(string(data) + "\n" + string(page)))
		if got := ObservationRevision(data, page); got != want || got == ObservationRevision(data, nil) ||
			got == ObservationRevision([]byte(`{"runs":[],"skipped_runs":0}`), page) ||
			got == ObservationRevision(data, []byte(`{"next_cursor":"next"}`)) {
			t.Fatalf("revision framing or sensitivity: %q want %q", got, want)
		}
	})
}
