package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

func sources() []source {
	return []source{
		{"remotive", 6 * time.Hour, fetchRemotive},
		{"remoteok", 3 * time.Hour, fetchRemoteOK},
		{"himalayas", 3 * time.Hour, fetchHimalayas},
		{"weworkremotely", 3 * time.Hour, fetchWWR},
		{"arbeitnow", 6 * time.Hour, fetchArbeitnow},
		{"hn", 12 * time.Hour, fetchHN},
	}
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
