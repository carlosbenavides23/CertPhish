package metrics

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func newMetrics() *LogMetrics { return &LogMetrics{metrics: make(CTMetrics), index: make(CTCertIndex)} }
func TestLoadCheckpointValidation(t *testing.T) {
	for _, data := range []string{"", "null", "[]", "{", "{\"log\":null}", "{\"log\":-1}", "{\"log\":1.5}", "{\"log\":18446744073709551616}", "{\"log\":\"1\"}", "{} {}", "{\"https://ct.example/log\":1,\"ct.example/log/\":2}", "{\"ct.example\":1,\"ct.example\":1}"} {
		t.Run(data, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "index.json")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			m := newMetrics()
			m.SetCTIndex("old.example", 9)
			if err := m.LoadCTIndex(path); err == nil {
				t.Fatalf("accepted %q", data)
			}
			unchanged, _ := os.ReadFile(path)
			if string(unchanged) != data || m.GetCTIndex("old.example") != 9 {
				t.Fatal("failure modified old state/file")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "absent.json")
	if err := newMetrics().LoadCTIndex(path); err == nil {
		t.Fatal("missing accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("missing file created")
	}
	if err := newMetrics().LoadCTIndex(t.TempDir()); err == nil {
		t.Fatal("directory accepted")
	}
	for _, data := range []string{"{}", "{\"https://ct.example/log/\":0}"} {
		path := filepath.Join(t.TempDir(), "index.json")
		os.WriteFile(path, []byte(data), 0600)
		m := newMetrics()
		if err := m.LoadCTIndex(path); err != nil {
			t.Fatal(err)
		}
		_, ok := m.LookupCTIndex("unknown.example")
		if ok {
			t.Fatal("invented index")
		}
		if data != "{}" {
			if i, ok := m.LookupCTIndex("ct.example/log"); !ok || i != 0 {
				t.Fatal("valid zero lost")
			}
		}
	}
}
func TestCheckpointRoundTripAndSnapshot(t *testing.T) {
	m := newMetrics()
	m.Init("fixture", "ct.example/log")
	if _, ok := m.LookupCTIndex("ct.example/log"); ok {
		t.Fatal("Init invented zero")
	}
	m.Inc("fixture", "ct.example/log", 42)
	s := m.Snapshot()
	s.Counts["fixture"]["ct.example/log"] = 999
	s.Indexes["ct.example/log"] = 999
	if m.GetCTIndex("ct.example/log") != 42 || m.Get("fixture", "ct.example/log") != 1 {
		t.Fatal("snapshot aliases")
	}
	path := filepath.Join(t.TempDir(), "index.json")
	if err := m.SaveCertIndexes(path); err != nil {
		t.Fatal(err)
	}
	restored := newMetrics()
	if err := restored.LoadCTIndex(path); err != nil {
		t.Fatal(err)
	}
	if restored.GetCTIndex("ct.example/log") != 42 {
		t.Fatal("round trip")
	}
}
func TestSerializedSaves(t *testing.T) {
	m := newMetrics()
	path := filepath.Join(t.TempDir(), "index.json")
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Inc("fixture", "ct.example", uint64(i))
			if err := m.SaveCertIndexes(path); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	restored := newMetrics()
	if err := restored.LoadCTIndex(path); err != nil {
		t.Fatal(err)
	}
	if restored.GetCTIndex("ct.example") != m.GetCTIndex("ct.example") {
		t.Fatal("stale snapshot installed after newest source state")
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".certphish-index-*"))
	if len(files) != 0 {
		t.Fatal("temporary files retained")
	}
}

type faultyFile struct {
	name              string
	closeErr, syncErr error
	short             bool
	bytes.Buffer
}

func (f *faultyFile) Name() string { return f.name }
func (f *faultyFile) Close() error { return f.closeErr }
func (f *faultyFile) Sync() error  { return f.syncErr }
func (f *faultyFile) Write(b []byte) (int, error) {
	if f.short {
		return 0, nil
	}
	return f.Buffer.Write(b)
}
func TestPersistenceFailureStages(t *testing.T) {
	sentinel := errors.New("injected I/O failure")
	for _, stage := range []string{"create", "write", "sync", "close", "rename", "directory"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "index.json")
			os.WriteFile(path, []byte("old"), 0600)
			f := &faultyFile{name: filepath.Join(dir, "temp")}
			ops := defaultFileOps()
			ops.create = func(string) (checkpointFile, error) {
				if stage == "create" {
					return nil, sentinel
				}
				return f, nil
			}
			ops.remove = func(string) error { return nil }
			if stage == "write" {
				f.short = true
			}
			if stage == "sync" {
				f.syncErr = sentinel
			}
			if stage == "close" {
				f.closeErr = sentinel
			}
			ops.rename = func(string, string) error {
				if stage == "rename" {
					return sentinel
				}
				return os.WriteFile(path, f.Bytes(), 0600)
			}
			ops.syncDir = func(string) error {
				if stage == "directory" {
					return sentinel
				}
				return nil
			}
			err := replaceCheckpoint(path, []byte("new"), ops)
			var replacement *ReplacementError
			if !errors.As(err, &replacement) || replacement.Installed != (stage == "directory") {
				t.Fatalf("stage=%s err=%v", stage, err)
			}
			if stage == "write" && !errors.Is(err, io.ErrShortWrite) {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			if stage == "directory" {
				if string(data) != "new" {
					t.Fatal("post-rename outcome missing")
				}
			} else if string(data) != "old" {
				t.Fatal("old file lost before rename")
			}
		})
	}
}
