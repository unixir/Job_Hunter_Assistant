package main

import (
	"log"
	"path/filepath"
	"sync"
	"time"

	"encoding/json"
	"os"
)

// Usage is what one Claude call consumed, as reported by the CLI.
type Usage struct {
	Model      string `json:"-"`
	Input      int    `json:"input_tokens"`
	CacheWrite int    `json:"cache_creation_input_tokens"`
	CacheRead  int    `json:"cache_read_input_tokens"`
	Output     int    `json:"output_tokens"`
}

// DayUsage is the per-day total kept in data/usage.json (last 60 days), shown in the admin panel.
type DayUsage struct {
	Calls       int `json:"calls"`
	Input       int `json:"input"` // fresh input + cache writes + cache reads: everything the model read
	Output      int `json:"output"`
	SonnetCalls int `json:"sonnetCalls"`
}

var usageMu sync.Mutex

func recordUsage(dir string, u Usage) {
	total := u.Input + u.CacheWrite + u.CacheRead
	log.Printf("claude %s: read %d tokens (fresh %d, cache %d), wrote %d", u.Model, total, u.Input, u.CacheWrite+u.CacheRead, u.Output)
	usageMu.Lock()
	defer usageMu.Unlock()
	path := filepath.Join(dir, "usage.json")
	days := map[string]DayUsage{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &days)
	}
	k := time.Now().In(ist).Format("2006-01-02")
	d := days[k]
	d.Calls++
	d.Input += total
	d.Output += u.Output
	if u.Model == "sonnet" || u.Model == "opus" {
		d.SonnetCalls++
	}
	days[k] = d
	cut := time.Now().AddDate(0, 0, -60).In(ist).Format("2006-01-02")
	for day := range days {
		if day < cut {
			delete(days, day)
		}
	}
	_ = saveJSON(path, days)
}
