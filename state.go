package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Rec is everything remembered about one job. Rejected and skipped jobs are kept too, so nothing is scored twice.
type Rec struct {
	ID, Source, Title, Company, Location, URL string
	Seen                                      time.Time
	Status                                    string // skipped | rejected | low | match | ready
	Reason                                    string
	Match                                     int
	Priority                                  int
	ApplyEmail                                string
	RemoteIntl                                bool
	NeedCover                                 bool
	Folder                                    string
	Notified                                  bool   // included in a "new matches" email
	Digested                                  bool   // included in the daily digest
	Text, Type                                string // kept only while a match waits for its resume
	Tries                                     int
}

type State struct {
	mu         sync.Mutex
	path       string
	Jobs       map[string]*Rec
	LastFetch  map[string]time.Time
	LastDigest time.Time
	LastAlert  map[string]time.Time // rate limit for error emails
}

func openState(dir string) *State {
	s := &State{path: filepath.Join(dir, "state.json"), Jobs: map[string]*Rec{}, LastFetch: map[string]time.Time{}, LastAlert: map[string]time.Time{}}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, s)
	}
	if s.Jobs == nil {
		s.Jobs = map[string]*Rec{}
	}
	if s.LastFetch == nil {
		s.LastFetch = map[string]time.Time{}
	}
	if s.LastAlert == nil {
		s.LastAlert = map[string]time.Time{}
	}
	return s
}

func (s *State) save() {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().AddDate(0, 0, -120) // forget old ids; postings that old are gone anyway
	for id, r := range s.Jobs {
		if r.Seen.Before(cut) {
			delete(s.Jobs, id)
		}
	}
	_ = saveJSON(s.path, s)
}
