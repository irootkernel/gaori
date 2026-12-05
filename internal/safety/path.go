package safety

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

var artifactIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func ValidateArtifactIdentifier(kind, value string) error {
	if !artifactIdentifierPattern.MatchString(value) {
		return fmt.Errorf("%s %q must match %s", kind, value, artifactIdentifierPattern.String())
	}
	return nil
}

func ValidateExistingPathWithin(rootPath, targetPath string) error {
	_, _, err := resolveWithin(rootPath, targetPath, false)
	return err
}

func MkdirAllWithin(rootPath, targetPath string, perm os.FileMode) (err error) {
	if err := os.MkdirAll(rootPath, perm); err != nil {
		return err
	}
	root, relative, err := openResolvedRoot(rootPath, targetPath, true)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)
	return root.MkdirAll(relative, perm)
}

func MkdirWithin(rootPath, targetPath string, perm os.FileMode) (err error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, true)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)
	return root.Mkdir(relative, perm)
}

func ReadFileWithin(rootPath, targetPath string) (data []byte, err error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, false)
	if err != nil {
		return nil, err
	}
	defer closeWithError(&err, root)
	return root.ReadFile(relative)
}

func WriteFileWithin(rootPath, targetPath string, data []byte, perm os.FileMode) (err error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, true)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)
	return root.WriteFile(relative, data, perm)
}

// WriteFileAtomicWithin writes data to a same-directory hidden temporary file
// named .<base>.tmp-<rand> inside os.Root and atomically renames it onto
// targetPath. It rejects escaping ancestry and symbolic links at the
// destination, and removes the temporary file best-effort on failure.
func WriteFileAtomicWithin(rootPath, targetPath string, data []byte, perm os.FileMode) error {
	return writeFileAtomicWithin(rootPath, targetPath, data, perm, nil)
}

func writeFileAtomicWithin(rootPath, targetPath string, data []byte, perm os.FileMode, beforeRename func(tmpRel string) error) (err error) {
	targetAbs, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	base := filepath.Base(targetAbs)
	if base == "" || base == "." || base == ".." || !filepath.IsLocal(base) {
		return fmt.Errorf("invalid atomic target %q", targetPath)
	}
	root, relativeParent, err := openResolvedRoot(rootPath, filepath.Dir(targetAbs), false)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)

	relativeTarget := filepath.Join(relativeParent, base)
	if info, lstatErr := root.Lstat(relativeTarget); lstatErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("path %q is a symbolic link", targetPath)
		}
	} else if !errors.Is(lstatErr, fs.ErrNotExist) {
		return lstatErr
	}

	var file *os.File
	var tmpRel string
	for range 8 {
		var suffix [8]byte
		if _, randErr := rand.Read(suffix[:]); randErr != nil {
			return randErr
		}
		tmpName := fmt.Sprintf(".%s.tmp-%s", base, hex.EncodeToString(suffix[:]))
		candidate := filepath.Join(relativeParent, tmpName)
		opened, openErr := root.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if openErr != nil {
			if errors.Is(openErr, fs.ErrExist) {
				continue
			}
			return openErr
		}
		file = opened
		tmpRel = candidate
		break
	}
	if file == nil {
		return fmt.Errorf("could not allocate temporary file for %q", targetPath)
	}

	cleanupTmp := func() {
		_ = root.Remove(tmpRel)
	}

	n, writeErr := file.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		cleanupTmp()
		return errors.Join(writeErr, closeErr)
	}
	if beforeRename != nil {
		if hookErr := beforeRename(tmpRel); hookErr != nil {
			cleanupTmp()
			return hookErr
		}
	}
	if renameErr := root.Rename(tmpRel, relativeTarget); renameErr != nil {
		cleanupTmp()
		return renameErr
	}
	return nil
}

func OpenFileWithin(rootPath, targetPath string, flag int, perm os.FileMode) (*os.File, error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, flag&os.O_CREATE != 0)
	if err != nil {
		return nil, err
	}
	file, openErr := root.OpenFile(relative, flag, perm)
	closeErr := root.Close()
	if openErr != nil {
		return nil, errors.Join(openErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(closeErr, file.Close())
	}
	return file, nil
}

// OpenRootWithin opens an os.Root anchored at targetDir after verifying that
// targetDir stays contained within rootPath without escaping through symlinks.
func OpenRootWithin(rootPath, targetDir string) (*os.Root, error) {
	root, relative, err := openResolvedRoot(rootPath, targetDir, false)
	if err != nil {
		return nil, err
	}
	if relative == "." {
		return root, nil
	}
	targetRoot, openErr := root.OpenRoot(relative)
	closeErr := root.Close()
	if openErr != nil {
		return nil, errors.Join(openErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(closeErr, targetRoot.Close())
	}
	return targetRoot, nil
}

func StatWithin(rootPath, targetPath string) (info os.FileInfo, err error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, false)
	if err != nil {
		return nil, err
	}
	defer closeWithError(&err, root)
	return root.Stat(relative)
}

func ReadDirWithin(rootPath, targetPath string) (entries []os.DirEntry, err error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, false)
	if err != nil {
		return nil, err
	}
	defer closeWithError(&err, root)
	dir, err := root.Open(relative)
	if err != nil {
		return nil, err
	}
	defer closeWithError(&err, dir)
	return dir.ReadDir(-1)
}

// RemoveFileWithin removes the named entry, never a final symlink's target.
func RemoveFileWithin(rootPath, targetPath string) (err error) {
	root, parent, err := openResolvedRoot(rootPath, filepath.Dir(targetPath), false)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)
	return root.Remove(filepath.Join(parent, filepath.Base(targetPath)))
}

func WalkDirWithin(rootPath, targetPath string, fn fs.WalkDirFunc) (err error) {
	root, relative, err := openResolvedRoot(rootPath, targetPath, false)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)
	target, err := root.OpenRoot(relative)
	if err != nil {
		return err
	}
	defer closeWithError(&err, target)
	return fs.WalkDir(target.FS(), ".", fn)
}

func RemoveAllWithin(rootPath, targetPath string) (err error) {
	rootAbs, err := filepath.Abs(rootPath)
	if err != nil {
		return err
	}
	canonicalRoot, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	canonicalParent, err := filepath.EvalSymlinks(filepath.Dir(targetAbs))
	if err != nil {
		return err
	}
	relativeParent, err := filepath.Rel(canonicalRoot, canonicalParent)
	if err != nil {
		return err
	}
	if !filepath.IsLocal(relativeParent) {
		return fmt.Errorf("path %q escapes allowed root %q", targetPath, rootPath)
	}
	relative := filepath.Join(relativeParent, filepath.Base(targetAbs))
	root, err := os.OpenRoot(canonicalRoot)
	if err != nil {
		return err
	}
	defer closeWithError(&err, root)
	info, err := root.Lstat(relative)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("path %q is a symbolic link", targetPath)
	}
	return root.RemoveAll(relative)
}

func closeWithError(result *error, closer io.Closer) {
	*result = errors.Join(*result, closer.Close())
}

func openResolvedRoot(rootPath, targetPath string, allowMissing bool) (*os.Root, string, error) {
	canonicalRoot, relative, err := resolveWithin(rootPath, targetPath, allowMissing)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(canonicalRoot)
	if err != nil {
		return nil, "", err
	}
	return root, relative, nil
}

func resolveWithin(rootPath, targetPath string, allowMissing bool) (string, string, error) {
	rootAbs, err := filepath.Abs(rootPath)
	if err != nil {
		return "", "", err
	}
	canonicalRoot, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", "", err
	}
	targetAbs, err := filepath.Abs(targetPath)
	if err != nil {
		return "", "", err
	}
	canonicalTarget, err := resolveTarget(targetAbs, allowMissing)
	if err != nil {
		return "", "", err
	}
	relative, err := filepath.Rel(canonicalRoot, canonicalTarget)
	if err != nil {
		return "", "", err
	}
	if !filepath.IsLocal(relative) {
		return "", "", fmt.Errorf("path %q escapes allowed root %q", targetPath, rootPath)
	}
	return canonicalRoot, relative, nil
}

func resolveTarget(targetPath string, allowMissing bool) (string, error) {
	if !allowMissing {
		return filepath.EvalSymlinks(targetPath)
	}

	current := targetPath
	var missing []string
	for {
		_, err := os.Lstat(current)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return "", err
			}
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}
