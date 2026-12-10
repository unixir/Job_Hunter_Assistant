package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type Verdict struct {
	ID         string `json:"id"`
	Match      int    `json:"match"`
	Reason     string `json:"reason"`
	Contract   bool   `json:"contract"`
	LocationOK bool   `json:"location_ok"`
	RemoteIntl bool   `json:"remote_international"`
	ApplyEmail string `json:"apply_email"`
	WantsCover bool   `json:"wants_cover_letter"`
}

const scoreSystem = `You screen job postings for one candidate. Be strict and honest; answer with JSON only, no prose.`

func scorePrompt(cfg Config, profile string, batch []Job) string {
	var b strings.Builder
	fmt.Fprintf(&b, `CANDIDATE
%s

WHAT THE CANDIDATE WANTS
Titles: %s
Locations in priority order: %s
Remote work that is open to someone living in India (worldwide / Asia / APAC / "anywhere") is the TOP priority. Remote roles restricted to specific countries that exclude India (US only, EU only, UK only, "must be located in ...", US time zones with US work authorization) are NOT acceptable. On-site or hybrid is only acceptable in Mumbai, Navi Mumbai, Pune or Gujarat. A job board's "Remote" label can be wrong: if the description names an office or city to work from (often near the end, e.g. "Location: ... Office Hyderabad"), or says hybrid/on-site, judge by that, and then remote_international is false.
Any contract, freelance, contract-to-hire or fixed-term role must be flagged contract=true (a permanent/full-time job that merely mentions "smart contracts" or "contract management" is NOT a contract job).
The candidate is senior (8+ years in software, about 3 years of .NET full-stack). Primary stack: C#/.NET, ASP.NET Core, React, TypeScript, PostgreSQL/SQL Server, Azure.

TASK
For each job below return one object. match = 0-100 percent fit for this candidate (stack, seniority, domain); give a low match when the main stack is not .NET/React, or when seniority is far off. location_ok = acceptable under the location rules above. remote_international = remote AND open to candidates in India. apply_email = an address the posting tells applicants to email their resume/application to, copied exactly from the posting, else "". wants_cover_letter = the posting explicitly asks for a cover letter or covering note. reason = at most 12 words.
Return exactly: [{"id":"..","match":0,"reason":"..","contract":false,"location_ok":true,"remote_international":false,"apply_email":"","wants_cover_letter":false}, ...]

JOBS
`, profile, strings.Join(cfg.Titles, "; "), strings.Join(cfg.Locations, "; "))
	for _, j := range batch {
		fmt.Fprintf(&b, "\n### id=%s\nTitle: %s\nCompany: %s\nLocation: %s\nType: %s\n%s\n", j.ID, j.Title, j.Company, j.Location, j.Type, brief(j.Text))
	}
	return b.String()
}

// brief keeps the start and the end of a description: office locations and addresses usually come last.
func brief(s string) string {
	if len(s) <= 2200 {
		return s
	}
	return clip(s, 1700) + " … " + s[len(s)-500:]
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// scoreBatch asks Claude about up to ~8 jobs in one call (one call = one chunk of the subscription's usage).
func scoreBatch(ctx context.Context, cfg Config, profile string, batch []Job) (map[string]Verdict, error) {
	ans, err := ask(ctx, cfg.ScoreModel, scoreSystem, scorePrompt(cfg, profile, batch))
	if err != nil {
		return nil, err
	}
	js, err := extractJSON(ans, "[", "]")
	if err != nil {
		return nil, err
	}
	var vs []Verdict
	if err := json.Unmarshal([]byte(js), &vs); err != nil {
		return nil, fmt.Errorf("bad scoring JSON: %v", err)
	}
	byJob := map[string]Job{}
	for _, j := range batch {
		byJob[j.ID] = j
	}
	out := map[string]Verdict{}
	for _, v := range vs {
		j, ok := byJob[v.ID]
		if !ok {
			continue
		}
		v.Match = min(max(v.Match, 0), 100)
		// Trust but verify: an email Claude "found" must literally be in the posting.
		if v.ApplyEmail != "" && !strings.Contains(strings.ToLower(j.Text), strings.ToLower(v.ApplyEmail)) {
			v.ApplyEmail = ""
		}
		if v.ApplyEmail == "" && len(j.Emails) > 0 && j.Source == "HN Who's hiring" {
			v.ApplyEmail = j.Emails[0] // HN posts nearly always mean it
		}
		v.WantsCover = v.WantsCover || wantsCover(j.Text)
		out[v.ID] = v
	}
	return out, nil
}

// priority orders jobs: fit first, then a bonus for the two things the candidate cares about most.
func priority(v Verdict) int {
	p := v.Match
	if v.RemoteIntl {
		p += 20
	}
	if v.ApplyEmail != "" {
		p += 25
	}
	return p
}
