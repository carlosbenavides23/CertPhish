package metrics

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

type checkpointFile interface {
	io.Writer
	Sync() error
	Close() error
	Name() string
}
type fileOps struct {
	create  func(string) (checkpointFile, error)
	rename  func(string, string) error
	remove  func(string) error
	syncDir func(string) error
}

func defaultFileOps() fileOps {
	return fileOps{
		create: func(dir string) (checkpointFile, error) { return os.CreateTemp(dir, ".certphish-index-*") }, rename: os.Rename, remove: os.Remove,
		syncDir: func(dir string) error {
			// Windows does not provide portable directory fsync through os.File.Sync.
			if runtime.GOOS == "windows" {
				return nil
			}
			f, err := os.Open(dir)
			if err != nil {
				return err
			}
			syncErr := f.Sync()
			closeErr := f.Close()
			if syncErr != nil {
				return syncErr
			}
			return closeErr
		},
	}
}

// ReplacementError makes post-rename uncertainty explicit: Installed means the
// old file cannot be promised to remain, even though directory sync failed.
type ReplacementError struct {
	Installed bool
	Err       error
}

func (e *ReplacementError) Error() string {
	return fmt.Sprintf("checkpoint replacement (installed=%t): %v", e.Installed, e.Err)
}
func (e *ReplacementError) Unwrap() error { return e.Err }
func replaceCheckpoint(path string, data []byte, ops fileOps) error {
	dir := filepath.Dir(path)
	f, err := ops.create(dir)
	if err != nil {
		return &ReplacementError{Err: err}
	}
	temp := f.Name()
	closed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
		_ = ops.remove(temp)
	}()
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return &ReplacementError{Err: err}
	}
	if err = f.Sync(); err != nil {
		return &ReplacementError{Err: err}
	}
	err = f.Close()
	closed = true
	if err != nil {
		return &ReplacementError{Err: err}
	}
	if err = ops.rename(temp, path); err != nil {
		return &ReplacementError{Err: err}
	}
	if err = ops.syncDir(dir); err != nil {
		return &ReplacementError{Installed: true, Err: err}
	}
	return nil
}
