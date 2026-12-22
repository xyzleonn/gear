package profile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Migrate kopiert einmalig Profile und Sicherungen aus der Zeit, als das
// Programm noch atk hiess. Der alte Ordner bleibt, wie er ist.
func Migrate() error {
	dir := filepath.Dir(Dir())
	old := filepath.Join(filepath.Dir(dir), "atk")
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, err := os.Stat(old); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	// Erst vollstaendig kopieren, dann umbenennen: Bricht es ab, beginnt der
	// naechste Start von vorn.
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".gear-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.CopyFS(filepath.Join(tmp, "gear"), os.DirFS(old)); err != nil {
		return err
	}
	return os.Rename(filepath.Join(tmp, "gear"), dir)
}
