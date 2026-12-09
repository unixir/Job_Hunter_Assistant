package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Resume struct {
	Name       string   `json:"name"`
	Headline   string   `json:"headline"`
	Contact    []string `json:"contact"`
	Links      []string `json:"links"`
	Summary    string   `json:"summary"`
	Skills     []Skill  `json:"skills"`
	Experience []Exp    `json:"experience"`
	Projects   []Proj   `json:"projects"`
	Education  []Edu    `json:"education"`
}
type Skill struct{ Label, Items string }
type Exp struct {
	Company, Role, Location, Period string
	Bullets                         []string
}
type Proj struct{ Name, Tech, Description, Links string }
type Edu struct{ Degree, School, Period string }

func loadResume(dir string) (*Resume, []byte, error) {
	b, err := os.ReadFile(filepath.Join(dir, "resume.json"))
	if err != nil {
		return nil, nil, err
	}
	var r Resume
	return &r, b, json.Unmarshal(b, &r)
}

// profile is the short candidate description used when scoring (much cheaper than the whole resume per job).
func (r *Resume) profile() string {
	var sk []string
	for _, s := range r.Skills {
		sk = append(sk, s.Label+": "+s.Items)
	}
	var ex []string
	for _, e := range r.Experience {
		ex = append(ex, fmt.Sprintf("%s, %s (%s)", e.Role, e.Company, e.Period))
	}
	return r.Headline + "\nBased in " + strings.Join(r.Contact[:min(1, len(r.Contact))], "") + "\n" + r.Summary + "\n" + strings.Join(sk, "\n") + "\nRoles: " + strings.Join(ex, "; ")
}
