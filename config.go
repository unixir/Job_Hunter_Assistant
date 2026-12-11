package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config is data/config.json. The M30 admin panel edits it; it is re-read every 30 s, so changes apply live.
type Config struct {
	IntervalHours   int      `json:"intervalHours"` // how often to search
	MinMatch        int      `json:"minMatch"`      // % at which a resume (and cover letter) is prepared
	Paused          bool     `json:"paused"`
	Titles          []string `json:"titles"`
	Locations       []string `json:"locations"` // first one is the top priority
	ExcludeContract bool     `json:"excludeContract"`
	ScoreModel      string   `json:"scoreModel"`
	TailorModel     string   `json:"tailorModel"`
	MaxScoredPerRun int      `json:"maxScoredPerRun"` // caps Claude usage per search
	MaxTailorPerRun int      `json:"maxTailorPerRun"`
	DigestHourIST   int      `json:"digestHourIST"` // daily summary email, -1 = off
	SkipSources     []string `json:"skipSources"`   // job boards turned off in the M30 panel
}

func defaultConfig() Config {
	return Config{
		IntervalHours: 3, MinMatch: 70, ExcludeContract: true,
		Titles:     []string{"Senior .NET Developer", "Senior Full Stack Developer (.NET + React)"},
		Locations:  []string{"Remote, open to candidates in India / worldwide (TOP PRIORITY)", "Mumbai", "Navi Mumbai", "Pune", "Gujarat"},
		ScoreModel: "haiku", TailorModel: "sonnet", MaxScoredPerRun: 40, MaxTailorPerRun: 6, DigestHourIST: 8,
	}
}

func loadConfig(dir string) Config {
	c := defaultConfig()
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	c.IntervalHours = min(max(c.IntervalHours, 1), 48)
	c.MinMatch = min(max(c.MinMatch, 1), 100)
	if c.MaxScoredPerRun < 1 {
		c.MaxScoredPerRun = 40
	}
	if c.MaxTailorPerRun < 1 {
		c.MaxTailorPerRun = 6
	}
	return c
}

func saveJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// loadEnv reads KEY=VALUE lines from data/.env into the process, so a changed token applies without a restart.
func loadEnv(dir string) {
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if k, v, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") {
			_ = os.Setenv(strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
}

// Status is data/status.json, shown in the admin panel.
type Status struct {
	Running     bool      `json:"running"`
	LastRun     time.Time `json:"lastRun"`
	NextRun     time.Time `json:"nextRun"`
	LastSummary string    `json:"lastSummary"`
	LastError   string    `json:"lastError"`
	Interval    int       `json:"intervalHours"`
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
