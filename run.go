package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type App struct {
	dir, out string // data dir; where each job's resume folder goes (inside the M30 Drive on the phone)
	st       *State
}

var ist = time.FixedZone("IST", 19800) // +05:30; the phone's tzdata may be missing

var slugRe = regexp.MustCompile(`[^A-Za-z0-9]+`)

func slug(s string, n int) string {
	s = strings.Trim(slugRe.ReplaceAllString(s, "_"), "_")
	if len(s) > n {
		s = s[:n]
	}
	return s
}

func (a *App) alert(subject, body string) {
	key := subject
	if t := a.st.LastAlert[key]; time.Since(t) < 12*time.Hour {
		return // one error mail per 12 h, not one per run
	}
	a.st.LastAlert[key] = time.Now()
	if err := sendMail(a.dir, subject, body); err != nil {
		log.Printf("mail: %v", err)
	}
}

// runOnce is one full search: fetch, filter, score, prepare resumes, email.
func (a *App) runOnce(ctx context.Context, force bool) (summary string, err error) {
	cfg := loadConfig(a.dir)
	master, raw, err := loadResume(a.dir)
	if err != nil {
		return "", fmt.Errorf("resume.json: %w", err)
	}
	st := a.st

	// 1. Fetch from every board that is due.
	var all []Job
	var fetchErrs []string
	for _, s := range sources(cfg) {
		if !force && time.Since(st.LastFetch[s.name]) < s.every-time.Minute {
			continue
		}
		js, err := s.fetch(ctx)
		if err != nil {
			fetchErrs = append(fetchErrs, s.name+": "+err.Error())
			log.Printf("source %s: %v", s.name, err)
		} else {
			st.LastFetch[s.name] = time.Now()
		}
		all = append(all, js...)
		log.Printf("source %s: %d postings", s.name, len(js))
	}

	// 2. Free filters. Everything decided here is remembered, so it is never looked at again.
	var cands []Job
	skipped := 0
	for _, j := range all {
		if _, seen := st.Jobs[j.ID]; seen {
			continue
		}
		if !j.Posted.IsZero() && time.Since(j.Posted) > 21*24*time.Hour {
			continue
		}
		j.Emails = applyEmails(j.Text)
		rec := &Rec{ID: j.ID, Source: j.Source, Title: j.Title, Company: j.Company, Location: j.Location, URL: j.URL, Seen: time.Now()}
		if ok, why := relevant(j); !ok {
			rec.Status, rec.Reason = "skipped", why
			st.Jobs[j.ID] = rec
			skipped++
			continue
		}
		cands = append(cands, j)
	}
	// Best leads first: .NET in the title, then jobs naming an email address, then newest. Whatever is over the
	// cap waits for the next run (it is not recorded as seen).
	rank := func(j Job) int {
		r := 0
		if relDotnet.MatchString(j.Title) {
			r += 2
		}
		if len(j.Emails) > 0 {
			r++
		}
		return r
	}
	sort.SliceStable(cands, func(i, k int) bool {
		if ri, rk := rank(cands[i]), rank(cands[k]); ri != rk {
			return ri > rk
		}
		return cands[i].Posted.After(cands[k].Posted)
	})
	if len(cands) > cfg.MaxScoredPerRun {
		cands = cands[:cfg.MaxScoredPerRun]
	}

	// 3. Score with Claude, 8 jobs per call.
	var runErr error
	scored := 0
	for i := 0; i < len(cands); i += 8 {
		batch := cands[i:min(i+8, len(cands))]
		vs, err := scoreBatch(ctx, cfg, master.profile(), batch)
		if err != nil {
			runErr = err // those jobs stay unseen and are retried next run
			break
		}
		for _, j := range batch {
			v, ok := vs[j.ID]
			if !ok {
				continue // Claude skipped it: try again next time
			}
			rec := &Rec{ID: j.ID, Source: j.Source, Title: j.Title, Company: j.Company, Location: j.Location, URL: j.URL, Seen: time.Now(),
				Match: v.Match, Reason: v.Reason, ApplyEmail: v.ApplyEmail, RemoteIntl: v.RemoteIntl, NeedCover: v.WantsCover || v.ApplyEmail != "",
				Priority: priority(v)}
			switch {
			case v.Contract && cfg.ExcludeContract:
				rec.Status, rec.Reason = "rejected", "contract: "+v.Reason
			case !v.LocationOK:
				rec.Status, rec.Reason = "rejected", "location: "+v.Reason
			case v.Match < cfg.MinMatch:
				rec.Status = "low"
			default:
				rec.Status, rec.Text, rec.Type = "match", j.Text, j.Type
			}
			st.Jobs[j.ID] = rec
			scored++
		}
		st.save()
	}

	// 4. Prepare resume (+ cover letter) for matches, best first, capped per run to protect the subscription's usage.
	var pending []*Rec
	for _, r := range st.Jobs {
		if r.Status == "match" && r.Tries < 3 {
			pending = append(pending, r)
		}
	}
	sort.Slice(pending, func(i, k int) bool { return pending[i].Priority > pending[k].Priority })
	made := 0
	for _, r := range pending {
		if made >= cfg.MaxTailorPerRun || runErr != nil {
			break
		}
		if err := a.prepare(ctx, cfg, master, raw, r); err != nil {
			r.Tries++
			r.Reason = "resume not generated: " + err.Error()
			log.Printf("tailor %s: %v", r.ID, err)
			if strings.HasPrefix(err.Error(), "claude:") {
				runErr = err
			}
			continue
		}
		made++
	}
	st.save()

	// A failed run (e.g. Claude unavailable) must not use up the boards' fetch gap: those postings were never judged.
	if runErr != nil {
		st.LastFetch = map[string]time.Time{}
	}

	// 5. Emails.
	a.mailNew()
	a.mailDigest(cfg)
	if runErr != nil {
		a.alert("Job hunter: Claude problem", "The job search could not use Claude:\n\n"+runErr.Error()+
			"\n\nIf this says the token is invalid or expired, run `claude setup-token` on the PC and put the new token in the phone's data/.env (CLAUDE_CODE_OAUTH_TOKEN).\nIf it says a usage limit was reached, it fixes itself when the limit resets.")
	}
	if len(fetchErrs) > 0 && len(fetchErrs) == len(sources(cfg)) {
		a.alert("Job hunter: no job board reachable", strings.Join(fetchErrs, "\n"))
	}
	summary = fmt.Sprintf("%d postings fetched, %d skipped by filters, %d scored, %d resumes prepared", len(all), skipped, scored, made)
	return summary, runErr
}

// prepare writes data: <out>/<date>_<company>_<title>/{resume pdf, cover letter, job.md}.
func (a *App) prepare(ctx context.Context, cfg Config, master *Resume, raw []byte, r *Rec) error {
	j := Job{ID: r.ID, Source: r.Source, Title: r.Title, Company: r.Company, Location: r.Location, Type: r.Type, URL: r.URL, Text: r.Text}
	t, err := tailor(ctx, cfg, raw, j, r.NeedCover, r.ApplyEmail)
	if err == nil {
		err = checkFacts(master, &t.Resume)
	}
	if err != nil {
		return err
	}
	folder := fmt.Sprintf("%s_%s_%s", time.Now().In(ist).Format("2006-01-02"), slug(r.Company, 25), slug(r.Title, 45))
	dir := filepath.Join(a.out, folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	pdf := slug(master.Name, 40) + "_Resume.pdf"
	if err := renderPDF(&t.Resume, filepath.Join(dir, pdf)); err != nil {
		return err
	}
	files := []string{pdf}
	if strings.TrimSpace(t.CoverLetter) != "" {
		_ = os.WriteFile(filepath.Join(dir, "CoverLetter.txt"), []byte(t.CoverLetter+"\n"), 0o644)
		files = append(files, "CoverLetter.txt")
	}
	how := "Apply on the posting page: " + r.URL
	if r.ApplyEmail != "" {
		how = fmt.Sprintf("EMAIL APPLICATION: send the resume PDF to %s\nSubject: %s\nBody: paste CoverLetter.txt\n(posting: %s)", r.ApplyEmail, t.EmailSubject, r.URL)
	}
	md := fmt.Sprintf("# %s at %s\n\nMatch: %d%%\nWhy: %s\nLocation: %s\nFound on: %s\n\n%s\n\nFiles: %s\n", r.Title, r.Company, r.Match, r.Reason, r.Location, r.Source, how, strings.Join(files, ", "))
	_ = os.WriteFile(filepath.Join(dir, "job.md"), []byte(md), 0o644)
	r.Status, r.Folder, r.Text = "ready", folder, ""
	return nil
}

func (r *Rec) line() string {
	how := "apply on site"
	if r.ApplyEmail != "" {
		how = "EMAIL " + r.ApplyEmail
	}
	tags := ""
	if r.RemoteIntl {
		tags = " [remote, open to India]"
	}
	s := fmt.Sprintf("%d%%  %s - %s%s\n    %s | %s\n    %s", r.Match, r.Title, r.Company, tags, r.Location, how, r.URL)
	switch {
	case r.Folder != "":
		s += "\n    ready: Drive > Jobs > " + r.Folder
	case r.Status == "match":
		s += "\n    (resume pending: " + r.Reason + ")"
	}
	return s
}

func (a *App) sorted(pred func(*Rec) bool) []*Rec {
	var o []*Rec
	for _, r := range a.st.Jobs {
		if pred(r) {
			o = append(o, r)
		}
	}
	sort.Slice(o, func(i, k int) bool { return o[i].Priority > o[k].Priority })
	return o
}

// mailNew sends one text email for matches not yet announced.
func (a *App) mailNew() {
	recs := a.sorted(func(r *Rec) bool {
		return !r.Notified && (r.Status == "ready" || (r.Status == "match" && r.Tries >= 3))
	})
	if len(recs) == 0 {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d new job(s) at or above your match level. Best first (email-apply and remote-for-India jobs get a boost):\n\n", len(recs))
	for i, r := range recs {
		fmt.Fprintf(&b, "%d. %s\n\n", i+1, r.line())
	}
	b.WriteString("Resumes and cover letters are waiting in your M30 Drive > Jobs. Nothing is attached to this email.\n")
	if err := sendMail(a.dir, fmt.Sprintf("Job hunter: %d new match(es), top %d%%", len(recs), recs[0].Match), b.String()); err != nil {
		log.Printf("mail: %v", err)
		return
	}
	for _, r := range recs {
		r.Notified = true
	}
	a.st.save()
}

// mailDigest sends the daily summary once, at the configured hour (IST).
func (a *App) mailDigest(cfg Config) {
	now := time.Now().In(ist)
	if cfg.DigestHourIST < 0 || now.Hour() < cfg.DigestHourIST || a.st.LastDigest.In(ist).YearDay() == now.YearDay() && a.st.LastDigest.Year() == now.Year() {
		return
	}
	recs := a.sorted(func(r *Rec) bool {
		return !r.Digested && r.Status != "skipped" && r.Match >= 50 && r.Status != "rejected"
	})
	var counts [3]int
	for _, r := range a.st.Jobs {
		if time.Since(r.Seen) < 24*time.Hour {
			switch r.Status {
			case "skipped":
				counts[0]++
			case "rejected":
				counts[1]++
			default:
				counts[2]++
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Last 24 hours: %d scored by Claude, %d rejected (contract or location), %d dropped by the free filters.\n\n", counts[2], counts[1], counts[0])
	if len(recs) == 0 {
		b.WriteString("No jobs at 50% or above in this period.\n")
	}
	for i, r := range recs[:min(15, len(recs))] {
		fmt.Fprintf(&b, "%d. %s\n\n", i+1, r.line())
	}
	if err := sendMail(a.dir, "Job hunter: daily summary", b.String()); err != nil {
		log.Printf("mail: %v", err)
		return
	}
	for _, r := range recs {
		r.Digested = true
	}
	a.st.LastDigest = time.Now()
	a.st.save()
}
