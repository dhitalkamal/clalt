package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dhitalkamal/clalt/internal/fslock"
	"github.com/dhitalkamal/clalt/internal/fsutil"
)

// mergeBackupDir is where merge keeps the older of two records with one name:
// <clalt dir>/backups/<folder>/<account id>, next to the plugins backups.
func mergeBackupDir(profileDir, folder string) string {
	return filepath.Join(claltDir(profileDir), "backups", folder, filepath.Base(profileDir))
}

// merge applies a Merge step: everything in the account's real folder moves to
// the shared folder, then the folder becomes a link. claude may still be writing
// to it (a live session updates its record), so the folder is moved aside only
// once it is empty, the link takes its place at once, and whatever arrived in
// that moment is moved after it. done is false when another sync linked it first.
func merge(profileDir string, st Step) (bool, error) {
	if !adoptLayout(profileDir) {
		return false, errors.New("the account is not under a clalt accounts folder, nothing is merged")
	}
	// the shared folder is common to every account, so merges of different
	// accounts must not interleave their compare and move
	l, err := fslock.Acquire(filepath.Join(claltDir(profileDir), "locks", st.Name+"-merge.lock"), adoptLockTimeout)
	if err != nil {
		return false, err
	}
	defer func() { _ = l.Release() }()
	path := filepath.Join(profileDir, st.Name)
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return false, nil
	case !fi.IsDir():
		return false, errors.New("not a folder any more, left alone")
	}
	backups := mergeBackupDir(profileDir, st.Name)
	if err := moveInto(path, st.Source, backups); err != nil {
		return false, err
	}
	aside := path + ".clalt-merge"
	if err := rename(path, aside); err != nil {
		return false, err
	}
	if err := symlink(st.Source, path); err != nil {
		if back := rename(aside, path); back != nil {
			return false, fmt.Errorf("%w (and the folder stays at %s: %v)", err, aside, back)
		}
		return false, err
	}
	if err := moveInto(aside, st.Source, backups); err != nil {
		return true, fmt.Errorf("linked, but what arrived meanwhile stays in %s: %w", aside, err)
	}
	if err := os.Remove(aside); err != nil {
		return true, fmt.Errorf("linked, but %s could not be removed: %w", aside, err)
	}
	return true, nil
}

// moveInto moves every entry of from into to. a name both hold must be a plain
// file in both: the newer copy ends up in to and the older one in backups, so
// nothing is lost. every name is checked before anything moves, so a clash
// leaves both folders as they were.
func moveInto(from, to, backups string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, e := range entries {
		dfi, err := os.Lstat(filepath.Join(to, e.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !e.Type().IsRegular() || !dfi.Mode().IsRegular() {
			return fmt.Errorf("%s is in both folders and is not a plain file in both, left alone", e.Name())
		}
	}
	for _, e := range entries {
		if err := moveOne(filepath.Join(from, e.Name()), filepath.Join(to, e.Name()), backups); err != nil {
			return err
		}
	}
	return nil
}

func moveOne(src, dst, backups string) error {
	dfi, err := os.Lstat(dst)
	if errors.Is(err, fs.ErrNotExist) {
		return rename(src, dst)
	}
	if err != nil {
		return err
	}
	sfi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	older := src
	if sfi.ModTime().After(dfi.ModTime()) {
		older = dst
	}
	data, err := fsutil.ReadFile(older)
	if err != nil {
		return err
	}
	if _, err := backup(backups, filepath.Base(older), data); err != nil {
		return err
	}
	if older == dst {
		// the rename puts the newer copy in place in one step
		return rename(src, dst)
	}
	return os.Remove(src)
}
