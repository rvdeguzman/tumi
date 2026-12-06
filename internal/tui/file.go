package tui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ScratchPath is the default document: $TUMI_FILE, else <user config dir>/tumi/scratch.tumi.
func ScratchPath() (string, error) {
	if p := os.Getenv("TUMI_FILE"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tumi", "scratch.tumi"), nil
}

// loadDoc reads path without its final newline. exists is false when the file is missing.
func loadDoc(path string) (text string, exists bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	text = strings.TrimSuffix(string(b), "\n")
	return strings.TrimSuffix(text, "\r"), true, nil
}

// saveDoc writes text plus a final newline to path atomically (temp file + rename), creating
// parent directories and keeping the mode of an existing file. A symlink at path is followed,
// so the file it points to is replaced and the link survives.
func saveDoc(path, text string) error {
	path, err := resolveLinks(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.WriteString(text + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, mode)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// resolveLinks returns path with symlinks resolved. A missing file resolves through its
// directory, and a dangling link to its target, so both are created where the link points.
func resolveLinks(path string) (string, error) {
	for range 255 {
		real, err := filepath.EvalSymlinks(path)
		if err == nil {
			return real, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		target, err := os.Readlink(path)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.EINVAL) {
			return path, nil // a new file, or a parent directory is still to be created
		}
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return "", &fs.PathError{Op: "save", Path: path, Err: syscall.ELOOP}
}
