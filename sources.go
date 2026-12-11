package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Only boards with an open, documented feed are used. LinkedIn, Naukri and Indeed forbid scraping and block bots,
// so they are left out on purpose. Each fetcher returns everything it can see; relevance is decided later.
type source struct {
	name  string
	every time.Duration // minimum gap between fetches (a few boards ask for few requests per day)
	fetch func(ctx context.Context) ([]Job, error)
}

var httpc = &http.Client{Timeout: 60 * time.Second}

func get(ctx context.Context, u string, v any, xmlOut bool) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (personal job search bot)")
	res, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s: HTTP %d", u, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 40<<20))
	if err != nil {
		return err
	}
	if xmlOut {
		return xml.Unmarshal(b, v)
	}
	return json.Unmarshal(b, v)
}

const textCap = 6000

// sources lists the boards to search, without the ones turned off in the panel. Adzuna and Jooble search by your
// job titles and need a free API key in data/.env; without one they are left out.
func sources(cfg Config) []source {
	all := []source{
		{"remotive", 6 * time.Hour, fetchRemotive},
		{"remoteok", 3 * time.Hour, fetchRemoteOK},
		{"himalayas", 3 * time.Hour, fetchHimalayas},
		{"weworkremotely", 3 * time.Hour, fetchWWR},
		{"arbeitnow", 6 * time.Hour, fetchArbeitnow},
		{"hn", 12 * time.Hour, fetchHN},
	}
	if os.Getenv("ADZUNA_APP_ID") != "" && os.Getenv("ADZUNA_APP_KEY") != "" {
		all = append(all, source{"adzuna", 6 * time.Hour, func(ctx context.Context) ([]Job, error) { return fetchAdzuna(ctx, cfg.Titles) }})
	}
	if os.Getenv("JOOBLE_KEY") != "" {
		all = append(all, source{"jooble", 12 * time.Hour, func(ctx context.Context) ([]Job, error) { return fetchJooble(ctx, cfg.Titles) }})
	}
	var out []source
	for _, s := range all {
		if !slices.Contains(cfg.SkipSources, s.name) {
			out = append(out, s)
		}
	}
	return out
}

func fetchRemotive(ctx context.Context) ([]Job, error) {
	var r struct {
		Jobs []struct {
			ID          int
			URL, Title  string
			Company     string `json:"company_name"`
			JobType     string `json:"job_type"`
			Location    string `json:"candidate_required_location"`
			Published   string `json:"publication_date"`
			Description string
		}
	}
	if err := get(ctx, "https://remotive.com/api/remote-jobs?category=software-dev", &r, false); err != nil {
		return nil, err
	}
	var out []Job
	for _, j := range r.Jobs {
		t, _ := time.Parse("2006-01-02T15:04:05", j.Published)
		out = append(out, Job{ID: "remotive:" + strconv.Itoa(j.ID), Source: "Remotive", Title: j.Title, Company: j.Company,
			Location: "Remote: " + j.Location, Type: j.JobType, URL: j.URL, Text: plain(j.Description, textCap), Posted: t})
	}
	return out, nil
}

func fetchRemoteOK(ctx context.Context) ([]Job, error) {
	var r []struct {
		ID, Slug, Position, Company, Location, Description, URL, Date string
	}
	if err := get(ctx, "https://remoteok.com/api", &r, false); err != nil {
		return nil, err
	}
	var out []Job
	for _, j := range r {
		if j.Position == "" { // first element is the legal notice
			continue
		}
		t, _ := time.Parse(time.RFC3339, j.Date)
		out = append(out, Job{ID: "remoteok:" + j.ID, Source: "Remote OK", Title: j.Position, Company: j.Company,
			Location: "Remote: " + j.Location, URL: j.URL, Text: plain(j.Description, textCap), Posted: t})
	}
	return out, nil
}

func fetchHimalayas(ctx context.Context) ([]Job, error) {
	var out []Job
	for _, q := range []string{".net", "dotnet", "react full stack", "c# developer"} {
		var r struct {
			Jobs []struct {
				Title, CompanyName, EmploymentType, Description, ApplicationLink, GUID string
				LocationRestrictions                                                   []string
				PubDate                                                                int64
			}
		}
		if err := get(ctx, "https://himalayas.app/jobs/api/search?sort=recent&q="+url.QueryEscape(q), &r, false); err != nil {
			return out, err
		}
		for _, j := range r.Jobs {
			loc := "Remote: worldwide"
			if len(j.LocationRestrictions) > 0 {
				loc = "Remote, restricted to: " + strings.Join(j.LocationRestrictions, ", ")
			}
			link := j.ApplicationLink
			if link == "" {
				link = j.GUID
			}
			out = append(out, Job{ID: "himalayas:" + j.GUID, Source: "Himalayas", Title: j.Title, Company: j.CompanyName, Location: loc,
				Type: j.EmploymentType, URL: link, Text: plain(j.Description, textCap), Posted: time.Unix(j.PubDate, 0)})
		}
	}
	return out, nil
}

func fetchWWR(ctx context.Context) ([]Job, error) {
	var out []Job
	for _, cat := range []string{"remote-full-stack-programming-jobs", "remote-back-end-programming-jobs"} {
		var r struct {
			Items []struct {
				Title, Region, Country, Type, Description, Link, GUID, PubDate string
			} `xml:"channel>item"`
		}
		if err := get(ctx, "https://weworkremotely.com/categories/"+cat+".rss", &r, true); err != nil {
			return out, err
		}
		for _, j := range r.Items {
			company, title, _ := strings.Cut(j.Title, ": ")
			if title == "" {
				company, title = "", j.Title
			}
			t, _ := time.Parse(time.RFC1123Z, j.PubDate)
			out = append(out, Job{ID: "wwr:" + j.GUID, Source: "We Work Remotely", Title: title, Company: company,
				Location: "Remote: " + strings.TrimSpace(j.Region+" "+j.Country), Type: j.Type, URL: j.Link, Text: plain(j.Description, textCap), Posted: t})
		}
	}
	return out, nil
}

func fetchArbeitnow(ctx context.Context) ([]Job, error) {
	var r struct {
		Data []struct {
			Slug, Title, Description, URL, Location string
			Company                                 string `json:"company_name"`
			Remote                                  bool
			JobTypes                                []string `json:"job_types"`
			Created                                 int64    `json:"created_at"`
		}
	}
	if err := get(ctx, "https://www.arbeitnow.com/api/job-board-api", &r, false); err != nil {
		return nil, err
	}
	var out []Job
	for _, j := range r.Data {
		if !j.Remote {
			continue
		}
		out = append(out, Job{ID: "arbeitnow:" + j.Slug, Source: "Arbeitnow", Title: j.Title, Company: j.Company, Location: "Remote: " + j.Location,
			Type: strings.Join(j.JobTypes, ", "), URL: j.URL, Text: plain(j.Description, textCap), Posted: time.Unix(j.Created, 0)})
	}
	return out, nil
}

// fetchHN reads the newest "Ask HN: Who is hiring?" thread: many posts say "email your CV to ...", the best leads.
func fetchHN(ctx context.Context) ([]Job, error) {
	var s struct{ Hits []struct{ ObjectID string } }
	if err := get(ctx, "https://hn.algolia.com/api/v1/search_by_date?query="+url.QueryEscape("Ask HN: Who is hiring")+"&tags=story,author_whoishiring&hitsPerPage=3", &s, false); err != nil {
		return nil, err
	}
	var out []Job
	for _, h := range s.Hits[:min(1, len(s.Hits))] {
		var c struct {
			Hits []struct {
				Text    string `json:"comment_text"`
				ID      string `json:"objectID"`
				Created int64  `json:"created_at_i"`
			}
		}
		if err := get(ctx, "https://hn.algolia.com/api/v1/search_by_date?tags=comment,story_"+h.ObjectID+"&hitsPerPage=1000", &c, false); err != nil {
			return out, err
		}
		for _, x := range c.Hits {
			text := plain(x.Text, textCap)
			first, _, _ := strings.Cut(text, "\n")
			low := strings.ToLower(first)
			if len(first) < 10 || !strings.Contains(low, "|") { // replies and chatter have no "Company | Role | Place" header
				continue
			}
			company, _, _ := strings.Cut(first, "|")
			out = append(out, Job{ID: "hn:" + x.ID, Source: "HN Who's hiring", Title: first[:min(len(first), 160)], Company: strings.TrimSpace(company),
				Location: "see posting", URL: "https://news.ycombinator.com/item?id=" + x.ID, Text: text, Posted: time.Unix(x.Created, 0)})
		}
	}
	return out, nil
}

// adzunaAPI and joobleAPI are vars so tests can point them at a fake server.
var adzunaAPI, joobleAPI = "https://api.adzuna.com/v1/api/jobs/in/search/1", "https://jooble.org/api/"

// queries turns the job titles into short search phrases ("Senior Full Stack Developer (.NET + React)" →
// "Senior Full Stack Developer"); at most 3, to stay inside the free API limits.
func queries(titles []string) []string {
	var out []string
	for _, t := range titles {
		t, _, _ = strings.Cut(t, "(")
		if t = strings.TrimSpace(t); t != "" && len(out) < 3 {
			out = append(out, t)
		}
	}
	return out
}

func fetchAdzuna(ctx context.Context, titles []string) ([]Job, error) {
	var out []Job
	for _, q := range queries(titles) {
		var r struct {
			Results []struct {
				ID, Title, Description, Created string
				URL                             string `json:"redirect_url"`
				ContractType                    string `json:"contract_type"`
				Company                         struct {
					DisplayName string `json:"display_name"`
				}
				Location struct {
					DisplayName string `json:"display_name"`
				}
			}
		}
		u := adzunaAPI + "?" + url.Values{"app_id": {os.Getenv("ADZUNA_APP_ID")}, "app_key": {os.Getenv("ADZUNA_APP_KEY")},
			"what": {q}, "results_per_page": {"50"}, "max_days_old": {"7"}, "sort_by": {"date"}, "content-type": {"application/json"}}.Encode()
		if err := get(ctx, u, &r, false); err != nil {
			return out, errors.New(strings.ReplaceAll(err.Error(), os.Getenv("ADZUNA_APP_KEY"), "KEY")) // keep the key out of logs
		}
		for _, j := range r.Results {
			t, _ := time.Parse(time.RFC3339, j.Created)
			out = append(out, Job{ID: "adzuna:" + j.ID, Source: "Adzuna", Title: plain(j.Title, 200), Company: j.Company.DisplayName,
				Location: j.Location.DisplayName, Type: j.ContractType, URL: j.URL, Text: plain(j.Description, textCap), Posted: t})
		}
	}
	return out, nil
}

func fetchJooble(ctx context.Context, titles []string) ([]Job, error) {
	var out []Job
	for _, q := range queries(titles) {
		body, _ := json.Marshal(map[string]string{"keywords": q, "location": "India"})
		req, _ := http.NewRequestWithContext(ctx, "POST", joobleAPI+os.Getenv("JOOBLE_KEY"), strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		res, err := httpc.Do(req)
		if err != nil {
			return out, errors.New("jooble: request failed") // the error text contains the URL, which holds the key
		}
		var r struct {
			Jobs []struct {
				ID                                                     json.Number
				Title, Location, Snippet, Type, Link, Company, Updated string
			}
		}
		err = json.NewDecoder(io.LimitReader(res.Body, 20<<20)).Decode(&r)
		res.Body.Close()
		if res.StatusCode != 200 {
			return out, fmt.Errorf("jooble: HTTP %d", res.StatusCode)
		}
		if err != nil {
			return out, fmt.Errorf("jooble: %v", err)
		}
		for _, j := range r.Jobs {
			t, _ := time.Parse("2006-01-02T15:04:05", j.Updated[:min(19, len(j.Updated))])
			out = append(out, Job{ID: "jooble:" + j.ID.String(), Source: "Jooble", Title: plain(j.Title, 200), Company: j.Company,
				Location: j.Location, Type: j.Type, URL: j.Link, Text: plain(j.Snippet, textCap), Posted: t})
		}
	}
	return out, nil
}
