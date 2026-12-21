package artifacts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/irootkernel/gaori/internal/model"
	"github.com/irootkernel/gaori/internal/safety"
)

type advisoryLockOutcome uint8

const (
	advisoryLockUnknown advisoryLockOutcome = iota
	advisoryLockAcquired
	advisoryLockContended
	advisoryLockUnsupported
)

type advisoryLocker func(file *os.File, exclusive bool) (advisoryLockOutcome, error)

// RunningMarkerHandle owns the published <command-id>.running.json marker
// descriptor (and, for fixed-path --run-id slots on Unix, the sibling
// .<command-id>.running.lock descriptor).
//
// Call FinishPublished only after status.json publication succeeds; calling
// Close without FinishPublished releases locks while retaining the unlocked
// marker on disk so out-of-process observers classify the slot as abandoned.
type RunningMarkerHandle struct {
	mu            sync.Mutex
	closed        bool
	root          *os.Root
	markerName    string
	markerFile    *os.File
	markerInfo    os.FileInfo
	lockFile      *os.File
	lockSupported bool
}

// SummarizeSlotHandle owns the fixed-path --run-id .<command-id>.running.lock
// descriptor for a summarize invocation. Summarize never writes a running
// marker; FinishPublished removes any stale unlocked marker while still holding
// the slot lock when advisory locking is supported.
type SummarizeSlotHandle struct {
	mu               sync.Mutex
	closed           bool
	root             *os.Root
	markerName       string
	probedMarkerInfo os.FileInfo
	lockFile         *os.File
	lockSupported    bool
}

// PrepareRunningMarker redacts, validates, and marshals a bounded running
// marker payload. It never adds invocation IDs, ETAs, or command argv.
func PrepareRunningMarker(marker model.RunningMarker, redactor safety.Redactor) (model.RunningMarker, []byte, error) {
	if marker.AttemptID == "" {
		return model.RunningMarker{}, nil, model.NewGaoriError(model.ExitCodeArtifactError, "marshal running marker", fmt.Errorf("running marker missing attempt_id"))
	}
	if marker.Mode != model.RunModeConfigured && marker.Mode != model.RunModeAdHoc {
		return model.RunningMarker{}, nil, model.NewGaoriError(model.ExitCodeArtifactError, "marshal running marker", fmt.Errorf("running marker has unsupported mode %q", marker.Mode))
	}
	if marker.StartedAt.IsZero() {
		return model.RunningMarker{}, nil, model.NewGaoriError(model.ExitCodeArtifactError, "marshal running marker", fmt.Errorf("running marker missing started_at"))
	}

	prepared := marker
	prepared.CommandID = redactor.Apply(marker.CommandID)
	tags := make([]string, len(marker.Tags))
	for i, tag := range marker.Tags {
		tags[i] = redactor.Apply(tag)
	}
	slices.Sort(tags)
	prepared.Tags = slices.Compact(tags)
	prepared.StartedAt = marker.StartedAt.UTC()
	if marker.GitDirty != nil {
		dirty := *marker.GitDirty
		prepared.GitDirty = &dirty
	}
	if len(marker.ContextRefs) > 0 {
		prepared.ContextRefs = slices.Clone(marker.ContextRefs)
	} else {
		prepared.ContextRefs = nil
	}

	data, err := json.MarshalIndent(prepared, "", "  ")
	if err != nil {
		return model.RunningMarker{}, nil, model.NewGaoriError(model.ExitCodeArtifactError, "marshal running marker", err)
	}
	written := append(data, '\n')
	if len(written) > safety.MaxRunningMarkerBytes {
		return model.RunningMarker{}, nil, model.NewGaoriError(model.ExitCodeArtifactError, "write running marker", fmt.Errorf("running marker exceeds %d bytes", safety.MaxRunningMarkerBytes))
	}
	return prepared, written, nil
}

// StartRunningMarker atomically publishes <command-id>.running.json inside
// os.Root before raw.log is opened or truncated. When fixedSlot is true
// (--run-id), Unix builds serialize writers via .<command-id>.running.lock plus
// a single non-blocking LOCK_SH|LOCK_NB probe on any existing marker, failing
// closed with artifact exit 3 on contention.
func StartRunningMarker(paths model.ArtifactPaths, fixedSlot bool, marker model.RunningMarker, redactor safety.Redactor) (*RunningMarkerHandle, error) {
	return startRunningMarkerWithLocker(paths, fixedSlot, marker, redactor, advisoryLockingSupported, defaultTryAdvisoryLock, nil)
}

func startRunningMarkerWithLocker(
	paths model.ArtifactPaths,
	fixedSlot bool,
	marker model.RunningMarker,
	redactor safety.Redactor,
	platformLocking bool,
	locker advisoryLocker,
	beforeRename func(tmpPath string) error,
) (*RunningMarkerHandle, error) {
	_, data, err := PrepareRunningMarker(marker, redactor)
	if err != nil {
		return nil, err
	}

	markerName, lockName, err := validateMarkerPathNames(paths, fixedSlot)
	if err != nil {
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "publish running marker", err)
	}
	root, err := safety.OpenRootWithin(paths.BoundaryDir, paths.BaseDir)
	if err != nil {
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "publish running marker", err)
	}

	var lockFile *os.File
	lockSupported := platformLocking
	if fixedSlot {
		lockFile, _, lockSupported, err = acquireFixedSlotLock(root, paths, lockName, markerName, platformLocking, locker)
		if err != nil {
			_ = root.Close()
			return nil, err
		}
	}

	if err := ensureMarkerPathNotSymlink(root, markerName, paths.RunningMarker); err != nil {
		unlockAdvisoryLock(lockFile)
		_ = closeFiles(lockFile, root)
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "publish running marker", err)
	}

	tmpPrefix := "." + strings.TrimSuffix(markerName, ".json") + ".tmp-"
	markerFile, tmpName, err := createTempMarker(root, tmpPrefix, paths.RunningMarker)
	if err != nil {
		unlockAdvisoryLock(lockFile)
		_ = closeFiles(lockFile, root)
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "create running marker", err)
	}

	abortPrePublish := func() {
		_ = root.Remove(tmpName)
		unlockAdvisoryLock(markerFile)
		unlockAdvisoryLock(lockFile)
		_ = closeFiles(markerFile, lockFile, root)
	}

	if lockSupported {
		outcome, lockErr := locker(markerFile, true)
		if lockErr != nil {
			abortPrePublish()
			return nil, model.NewGaoriError(model.ExitCodeArtifactError, "lock running marker", lockErr)
		}
		switch outcome {
		case advisoryLockAcquired:
		case advisoryLockUnsupported:
			lockSupported = false
		case advisoryLockContended:
			abortPrePublish()
			return nil, model.NewGaoriError(model.ExitCodeArtifactError, "lock running marker", fmt.Errorf("temporary running marker %q is unexpectedly locked", tmpName))
		}
	}

	n, writeErr := markerFile.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		abortPrePublish()
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "write running marker", writeErr)
	}

	markerInfo, statErr := markerFile.Stat()
	if statErr != nil {
		abortPrePublish()
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "stat running marker", statErr)
	}

	if !lockSupported {
		// Close before rename when no advisory lock is held so non-Unix
		// platforms (notably Windows) can rename without open-handle sharing
		// conflicts; markerInfo retains the file identity for os.SameFile.
		if closeErr := markerFile.Close(); closeErr != nil {
			markerFile = nil
			abortPrePublish()
			return nil, model.NewGaoriError(model.ExitCodeArtifactError, "close running marker", closeErr)
		}
		markerFile = nil
	}

	if beforeRename != nil {
		if hookErr := beforeRename(filepath.Join(paths.BaseDir, tmpName)); hookErr != nil {
			abortPrePublish()
			return nil, model.NewGaoriError(model.ExitCodeArtifactError, "publish running marker", hookErr)
		}
	}

	if renameErr := root.Rename(tmpName, markerName); renameErr != nil {
		abortPrePublish()
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "publish running marker", renameErr)
	}

	return &RunningMarkerHandle{
		root:          root,
		markerName:    markerName,
		markerFile:    markerFile,
		markerInfo:    markerInfo,
		lockFile:      lockFile,
		lockSupported: lockSupported,
	}, nil
}

// LockSupported reports whether this running marker currently holds an advisory
// lock (false on non-Unix builds or filesystems returning ENOTSUP/ENOLCK).
func (h *RunningMarkerHandle) LockSupported() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lockSupported
}

// FinishPublished conditionally unlinks <command-id>.running.json only if it
// still resolves to this writer's own marker inode (os.SameFile), then closes
// the marker and slot lock descriptors. Call only after status.json publication
// succeeds.
func (h *RunningMarkerHandle) FinishPublished() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true

	var removeErr error
	if h.root != nil && h.markerInfo != nil {
		curInfo, lstatErr := h.root.Lstat(h.markerName)
		if lstatErr == nil {
			if curInfo.Mode()&os.ModeSymlink == 0 && os.SameFile(curInfo, h.markerInfo) {
				if err := h.root.Remove(h.markerName); err != nil && !errors.Is(err, fs.ErrNotExist) {
					removeErr = err
				}
			}
		} else if !errors.Is(lstatErr, fs.ErrNotExist) {
			removeErr = lstatErr
		}
	}

	unlockAdvisoryLock(h.markerFile)
	unlockAdvisoryLock(h.lockFile)
	closeErr := closeFiles(h.markerFile, h.lockFile, h.root)
	h.markerFile = nil
	h.lockFile = nil
	h.root = nil

	if err := errors.Join(removeErr, closeErr); err != nil {
		return model.NewGaoriError(model.ExitCodeArtifactError, "finish running marker", err)
	}
	return nil
}

// Close releases the marker and slot lock descriptors without unlinking
// <command-id>.running.json, leaving an unlocked marker on disk on error paths
// so observers classify the slot as abandoned rather than falling back to an
// earlier status.json.
func (h *RunningMarkerHandle) Close() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true

	unlockAdvisoryLock(h.markerFile)
	unlockAdvisoryLock(h.lockFile)
	err := closeFiles(h.markerFile, h.lockFile, h.root)
	h.markerFile = nil
	h.lockFile = nil
	h.root = nil
	return err
}

// AcquireSummarizeSlot acquires the fixed-path --run-id slot lock and probes
// any existing running marker once with LOCK_SH|LOCK_NB (immediately closed)
// before summarize opens or imports raw.log.
func AcquireSummarizeSlot(paths model.ArtifactPaths) (*SummarizeSlotHandle, error) {
	return acquireSummarizeSlotWithLocker(paths, advisoryLockingSupported, defaultTryAdvisoryLock)
}

func acquireSummarizeSlotWithLocker(paths model.ArtifactPaths, platformLocking bool, locker advisoryLocker) (*SummarizeSlotHandle, error) {
	markerName, lockName, err := validateMarkerPathNames(paths, true)
	if err != nil {
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "acquire summarize slot", err)
	}
	root, err := safety.OpenRootWithin(paths.BoundaryDir, paths.BaseDir)
	if err != nil {
		return nil, model.NewGaoriError(model.ExitCodeArtifactError, "acquire summarize slot", err)
	}
	lockFile, probedMarkerInfo, lockSupported, err := acquireFixedSlotLock(root, paths, lockName, markerName, platformLocking, locker)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return &SummarizeSlotHandle{
		root:             root,
		markerName:       markerName,
		probedMarkerInfo: probedMarkerInfo,
		lockFile:         lockFile,
		lockSupported:    lockSupported,
	}, nil
}

// FinishPublished unlinks the probed stale unlocked <command-id>.running.json
// only if it still resolves to the same inode (os.SameFile) while still holding
// .<command-id>.running.lock after summarize successfully publishes status.json.
// When advisory locking is unsupported or no stale marker existed at acquisition,
// it skips the unlink so an unprobed or foreign marker is never deleted.
func (h *SummarizeSlotHandle) FinishPublished() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true

	var removeErr error
	if h.lockSupported && h.root != nil && h.probedMarkerInfo != nil {
		curInfo, lstatErr := h.root.Lstat(h.markerName)
		if lstatErr == nil {
			if curInfo.Mode()&os.ModeSymlink == 0 && os.SameFile(curInfo, h.probedMarkerInfo) {
				if err := h.root.Remove(h.markerName); err != nil && !errors.Is(err, fs.ErrNotExist) {
					removeErr = err
				}
			}
		} else if !errors.Is(lstatErr, fs.ErrNotExist) {
			removeErr = lstatErr
		}
	}

	unlockAdvisoryLock(h.lockFile)
	closeErr := closeFiles(h.lockFile, h.root)
	h.lockFile = nil
	h.root = nil

	if err := errors.Join(removeErr, closeErr); err != nil {
		return model.NewGaoriError(model.ExitCodeArtifactError, "finish summarize slot", err)
	}
	return nil
}

// Close releases the slot lock without removing any existing running marker.
func (h *SummarizeSlotHandle) Close() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true

	unlockAdvisoryLock(h.lockFile)
	err := closeFiles(h.lockFile, h.root)
	h.lockFile = nil
	h.root = nil
	return err
}

func acquireFixedSlotLock(
	root *os.Root,
	paths model.ArtifactPaths,
	lockName, markerName string,
	platformLocking bool,
	locker advisoryLocker,
) (*os.File, os.FileInfo, bool, error) {
	if !platformLocking {
		return nil, nil, false, nil
	}

	if info, lstatErr := root.Lstat(lockName); lstatErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", fmt.Errorf("path %q is a symbolic link", paths.RunningLock))
		}
		if !info.Mode().IsRegular() {
			return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", fmt.Errorf("path %q is not a regular file", paths.RunningLock))
		}
	} else if !errors.Is(lstatErr, fs.ErrNotExist) {
		return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", lstatErr)
	}

	lockFile, err := root.OpenFile(lockName, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", err)
	}
	if info, statErr := lockFile.Stat(); statErr != nil || !info.Mode().IsRegular() {
		if statErr == nil {
			statErr = fmt.Errorf("path %q is not a regular file", paths.RunningLock)
		}
		_ = lockFile.Close()
		return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", statErr)
	}

	outcome, err := locker(lockFile, true)
	if err != nil {
		_ = lockFile.Close()
		return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", err)
	}
	switch outcome {
	case advisoryLockContended:
		_ = lockFile.Close()
		return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "acquire running slot lock", fmt.Errorf("running slot %q is already locked by an active invocation", paths.RunningMarker))
	case advisoryLockUnsupported:
		_ = lockFile.Close()
		return nil, nil, false, nil
	case advisoryLockAcquired:
	}

	// Single non-blocking LOCK_SH|LOCK_NB probe on any existing marker
	// (immediately closed; no retry or timeout). Compatible with concurrent
	// reader LOCK_SH probes and incompatible with a live writer's LOCK_EX.
	var probedMarkerInfo os.FileInfo
	info, lstatErr := root.Lstat(markerName)
	if lstatErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			unlockAdvisoryLock(lockFile)
			_ = lockFile.Close()
			return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "probe running marker", fmt.Errorf("path %q is a symbolic link", paths.RunningMarker))
		}
		if !info.Mode().IsRegular() {
			unlockAdvisoryLock(lockFile)
			_ = lockFile.Close()
			return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "probe running marker", fmt.Errorf("path %q is not a regular file", paths.RunningMarker))
		}
		probeFile, openErr := root.OpenFile(markerName, os.O_RDONLY, 0)
		if openErr != nil {
			if !errors.Is(openErr, fs.ErrNotExist) {
				unlockAdvisoryLock(lockFile)
				_ = lockFile.Close()
				return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "probe running marker", openErr)
			}
			return lockFile, nil, true, nil
		}
		probeStat, probeStatErr := probeFile.Stat()
		probeOutcome, probeErr := locker(probeFile, false)
		if probeOutcome == advisoryLockAcquired {
			unlockAdvisoryLock(probeFile)
		}
		closeErr := probeFile.Close()
		if probeStatErr != nil || probeErr != nil || closeErr != nil {
			unlockAdvisoryLock(lockFile)
			_ = lockFile.Close()
			return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "probe running marker", errors.Join(probeStatErr, probeErr, closeErr))
		}
		switch probeOutcome {
		case advisoryLockContended:
			unlockAdvisoryLock(lockFile)
			_ = lockFile.Close()
			return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "probe running marker", fmt.Errorf("running marker %q is held by an active invocation", paths.RunningMarker))
		case advisoryLockUnsupported:
			unlockAdvisoryLock(lockFile)
			_ = lockFile.Close()
			return nil, nil, false, nil
		case advisoryLockAcquired:
			probedMarkerInfo = probeStat
		}
	} else if !errors.Is(lstatErr, fs.ErrNotExist) {
		unlockAdvisoryLock(lockFile)
		_ = lockFile.Close()
		return nil, nil, false, model.NewGaoriError(model.ExitCodeArtifactError, "probe running marker", lstatErr)
	}

	return lockFile, probedMarkerInfo, true, nil
}

func validateMarkerPathNames(paths model.ArtifactPaths, requireLock bool) (string, string, error) {
	if paths.BaseDir == "" || paths.RunningMarker == "" {
		return "", "", fmt.Errorf("artifact paths missing running marker path")
	}
	if filepath.Clean(filepath.Dir(paths.RunningMarker)) != filepath.Clean(paths.BaseDir) {
		return "", "", fmt.Errorf("running marker %q must stay inside %q", paths.RunningMarker, paths.BaseDir)
	}
	markerName := filepath.Base(paths.RunningMarker)
	if markerName == "" || markerName == "." || markerName == ".." || !filepath.IsLocal(markerName) {
		return "", "", fmt.Errorf("invalid running marker name %q", paths.RunningMarker)
	}

	var lockName string
	if requireLock {
		if paths.RunningLock == "" {
			return "", "", fmt.Errorf("artifact paths missing running lock path")
		}
		if filepath.Clean(filepath.Dir(paths.RunningLock)) != filepath.Clean(paths.BaseDir) {
			return "", "", fmt.Errorf("running lock %q must stay inside %q", paths.RunningLock, paths.BaseDir)
		}
		lockName = filepath.Base(paths.RunningLock)
		if lockName == "" || lockName == "." || lockName == ".." || !filepath.IsLocal(lockName) {
			return "", "", fmt.Errorf("invalid running lock name %q", paths.RunningLock)
		}
	}
	return markerName, lockName, nil
}

func ensureMarkerPathNotSymlink(root *os.Root, markerName, fullPath string) error {
	info, err := root.Lstat(markerName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("path %q is a symbolic link", fullPath)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("path %q is not a regular file", fullPath)
	}
	return nil
}

func createTempMarker(root *os.Root, tmpPrefix, fullPath string) (*os.File, string, error) {
	for range 8 {
		var suffix [8]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return nil, "", err
		}
		candidate := tmpPrefix + hex.EncodeToString(suffix[:])
		file, err := root.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
		if err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return nil, "", err
		}
		return file, candidate, nil
	}
	return nil, "", fmt.Errorf("could not allocate temporary running marker for %q", fullPath)
}

func closeFiles(closers ...io.Closer) error {
	var err error
	for _, closer := range closers {
		if closer == nil {
			continue
		}
		// Guard against typed-nil *os.File / *os.Root passed as io.Closer.
		switch v := closer.(type) {
		case *os.File:
			if v == nil {
				continue
			}
		case *os.Root:
			if v == nil {
				continue
			}
		}
		err = errors.Join(err, closer.Close())
	}
	return err
}
