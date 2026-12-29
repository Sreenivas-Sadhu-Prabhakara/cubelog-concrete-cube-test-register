package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cubelog-concrete-cube-test-register/internal/cube"
)

// Store keeps the cube register in memory and on disk in one JSON file.
//
// Writes go to a temporary file in the same directory and are then renamed
// over the old one, so a crash or a full disk leaves the previous good file
// intact. Memory changes only after the file is saved.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *cube.Register
}

// OpenStore loads the data file, or starts an empty register if there is
// none. It refuses an empty, cut-off or foreign file instead of opening it as
// a new register, which would hide the loss.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: cube.New()}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new register", absolute)
	}
	loaded := &cube.Register{}
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (it may be cut off): %w; put your backup copy in its place", absolute, err)
	}
	if loaded.Format != cube.FileFormat || loaded.Entries == nil {
		return nil, fmt.Errorf("the data file %s is not a cube register (format %q): point -data at the right file, or restore your backup", absolute, loaded.Format)
	}
	// A broken chain still opens, so the damage can be seen and the report
	// says so; Append refuses to add to it. Entries that do not replay are a
	// different matter, broken chain or not: nothing derived from them could
	// be trusted, and every screen would read as an empty register.
	if _, err := loaded.Replay(); err != nil {
		msg := fmt.Sprintf("the data file %s holds an entry that does not replay: %v", absolute, err)
		if b := cube.Verify(loaded.Entries); b != nil {
			msg += fmt.Sprintf("; its hash chain also breaks at entry %d, so the file was changed after it was written", b.Seq)
		}
		return nil, errors.New(msg + "; put your backup copy in its place")
	}
	s.register = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn under a read lock. fn must not keep or change the register.
func (s *Store) Read(fn func(r *cube.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Append adds one entry: it is validated and chained on a copy, the copy is
// saved, and only then does it become the register.
func (s *Store) Append(e cube.Entry, now time.Time) (cube.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := &cube.Register{Format: s.register.Format, Entries: append([]cube.Entry{}, s.register.Entries...)}
	saved, err := next.Append(e, now)
	if err != nil {
		return cube.Entry{}, err
	}
	if err := s.save(next); err != nil {
		return cube.Entry{}, err
	}
	s.register = next
	return saved, nil
}

func (s *Store) save(register *cube.Register) error {
	raw, err := json.MarshalIndent(register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
