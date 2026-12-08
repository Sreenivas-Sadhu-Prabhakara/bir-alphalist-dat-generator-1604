package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Profile is what the tool remembers between runs: the withholding agent's
// own details and the settings. Payroll and payee rows are never stored — they
// are read from the CSV each time and forgotten.
type Profile struct {
	Agent           AgentJSON `json:"agent"`
	BranchWidth     int       `json:"branchWidth"`
	DefaultSchedule int       `json:"defaultSchedule"`
	Ceiling         string    `json:"thirteenthMonthCeiling"`
}

// AgentJSON mirrors alphalist.Agent for the data file and the API.
type AgentJSON struct {
	TIN    string `json:"tin"`
	Branch string `json:"branch"`
	RDO    string `json:"rdo"`
	Name   string `json:"name"`
	Year   int    `json:"year"`
}

// Store keeps the profile in one plain JSON file, written atomically: a
// temporary file in the same directory, flushed, then renamed over the old
// one, so a crash leaves the previous good file intact.
type Store struct {
	mu      sync.Mutex
	path    string
	profile Profile
}

// OpenStore loads the data file, or starts from defaults if there is none yet.
// The file is not created until something is saved.
func OpenStore(path string, defaults Profile) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, profile: defaults}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(raw) == 0) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if err := json.Unmarshal(raw, &s.profile); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Profile returns a copy of the remembered profile.
func (s *Store) Profile() Profile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile
}

// Save replaces the profile and writes the file.
func (s *Store) Save(p Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the profile: %w", err)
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
	// The file holds a TIN; readable by its owner only.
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
	s.profile = p
	return nil
}
