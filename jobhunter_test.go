package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestApplyEmails(t *testing.T) {
	text := "Acme | Senior .NET Dev | Remote\nPlease send your CV to jobs@acme.io or via the form. Questions? press@acme.io\nDo not reply to noreply@acme.io to apply"
	got := applyEmails(text)
	if len(got) != 1 || got[0] != "jobs@acme.io" {
		t.Fatalf("got %v (a press address without apply wording and no-reply must be ignored)", got)
	}
	if len(applyEmails("random text with a@b.com far from anything relevant "+strings.Repeat("x", 300))) != 0 {
		t.Fatal("email with no apply context was accepted")
	}
}

func TestRelevantAndContract(t *testing.T) {
	cases := []struct {
		j    Job
		want bool
	}{
		{Job{Title: "Senior .NET Developer", Text: "C# and Azure"}, true},
		{Job{Title: "Full Stack Engineer", Text: "React, TypeScript and Node"}, true},
		{Job{Title: "Senior Python Developer", Text: "Django"}, false},
		{Job{Title: "Junior .NET Developer", Text: "C#"}, false},
		{Job{Title: "Senior .NET Developer", Type: "Contract", Text: "C#"}, false},
		{Job{Title: "Senior .NET Developer (Freelance)", Text: "C#"}, false},
		{Job{Title: "Senior .NET Developer", Type: "full_time", Text: "smart contract experience a plus, C#"}, true},
		{Job{Title: "Sales Manager", Text: "we use .NET internally"}, false},
		{Job{Source: "hn", Title: "Foo | Backend | Remote", Text: "We use C# and ASP.NET Core"}, true},
	}
	for _, c := range cases {
		if got, why := relevant(c.j); got != c.want {
			t.Errorf("%+v: got %v (%s) want %v", c.j, got, why, c.want)
		}
	}
}

func TestPlainAndExtract(t *testing.T) {
	if got := plain("<p>Hello&nbsp;<b>world</b></p><script>x()</script><p>Bye</p>", 100); got != "Hello world\nBye" {
		t.Errorf("plain = %q", got)
	}
	js, err := extractJSON("Sure!\n```json\n[{\"id\":\"a\"}]\n```", "[", "]")
	if err != nil || js != `[{"id":"a"}]` {
		t.Errorf("extract = %q %v", js, err)
	}
}

func TestCheckFactsAndRender(t *testing.T) {
	m, _, err := loadResume("data")
	if err != nil {
		t.Skip("no data/resume.json")
	}
	same := *m
	if err := checkFacts(m, &same); err != nil {
		t.Fatal(err)
	}
	bad := *m
	bad.Experience = append([]Exp(nil), m.Experience...)
	bad.Experience[0].Role = "CTO"
	if checkFacts(m, &bad) == nil {
		t.Fatal("altered job title was accepted")
	}
	short := *m
	short.Experience = m.Experience[:2]
	if checkFacts(m, &short) == nil {
		t.Fatal("dropped job was accepted")
	}
	p := filepath.Join(t.TempDir(), "r.pdf")
	if err := renderPDF(m, p); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(p); err != nil || st.Size() < 3000 {
		t.Fatalf("pdf missing or tiny: %v", err)
	}
}

func TestPriorityAndMailOutbox(t *testing.T) {
	if priority(Verdict{Match: 75, ApplyEmail: "a@b.co"}) <= priority(Verdict{Match: 90}) {
		t.Fatal("an email-apply job at 75% should outrank a plain 90% one")
	}
	dir := t.TempDir()
	os.Unsetenv("MAIL_PROVIDER")
	if err := sendMail(dir, "s", "b"); err != nil {
		t.Fatal(err)
	}
	if fs, _ := os.ReadDir(filepath.Join(dir, "outbox")); len(fs) != 1 {
		t.Fatal("unsent mail must land in outbox/")
	}
}

func TestMailRingBuffer(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MAIL_PROVIDER", "")
	// An old entry is already on disk; a new mail must push it out, but keep the recent one.
	old := []MailRec{{Time: time.Now().Add(-31 * 24 * time.Hour), Subject: "old"}, {Time: time.Now().Add(-29 * 24 * time.Hour), Subject: "recent"}}
	_ = saveJSON(filepath.Join(dir, "mails.json"), old)
	if err := sendMail(dir, "new", "1. Senior .NET - Acme\n   https://example.com/apply"); err != nil {
		t.Fatal(err)
	}
	var got []MailRec
	b, _ := os.ReadFile(filepath.Join(dir, "mails.json"))
	_ = json.Unmarshal(b, &got)
	if len(got) != 2 || got[0].Subject != "recent" || got[1].Subject != "new" || !strings.Contains(got[1].Body, "https://example.com/apply") || got[1].Sent {
		t.Fatalf("buffer = %+v", got)
	}
	big := make([]MailRec, mailMaxRecs+50)
	for i := range big {
		big[i] = MailRec{Time: time.Now(), Subject: strconv.Itoa(i)}
	}
	if p := prune(big, time.Now()); len(p) != mailMaxRecs || p[0].Subject != "50" {
		t.Fatalf("cap: kept %d, first %s", len(p), p[0].Subject)
	}
}

// A broken TMPDIR (as on the phone) must not stop Claude from starting.
func TestAskIgnoresBrokenTmpdir(t *testing.T) {
	t.Setenv("JH_DIR", t.TempDir())
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "does-not-exist"))
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	t.Setenv("TEMP", os.Getenv("TMPDIR"))
	t.Setenv("CLAUDE_BIN", "definitely-not-installed")
	_, err := ask(context.Background(), "haiku", "s", "p")
	if err == nil || strings.Contains(err.Error(), "chdir") {
		t.Fatalf("want a 'not found' error from running the binary, got %v", err)
	}
}

func TestBriefKeepsTheEnd(t *testing.T) {
	s := strings.Repeat("x", 5000) + " Location: APAC Home Office Hyderabad IN"
	if b := brief(s); !strings.Contains(b, "Hyderabad") || len(b) > 2300 {
		t.Fatalf("brief lost the location or is too long (%d)", len(b))
	}
	if brief("short") != "short" {
		t.Fatal("short text changed")
	}
}

func TestAdzunaJooble(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.URL.Query().Get("what"))
		if r.Method == "POST" {
			fmt.Fprint(w, `{"jobs":[{"id":-123456789012,"title":"Senior <b>.NET</b> Developer","location":"Pune","snippet":"C# and React","type":"Full-time","link":"https://jooble.org/x","company":"Acme","updated":"2026-12-10T08:00:00.0000000"}]}`)
			return
		}
		fmt.Fprint(w, `{"results":[{"id":"42","title":"Full Stack Developer","description":"ASP.NET Core","created":"2026-12-10T08:00:00Z","redirect_url":"https://adzuna.in/x","company":{"display_name":"Beta"},"location":{"display_name":"Mumbai"}}]}`)
	}))
	defer srv.Close()
	adzunaAPI, joobleAPI = srv.URL+"/adzuna", srv.URL+"/jooble/"
	t.Setenv("ADZUNA_APP_ID", "id")
	t.Setenv("ADZUNA_APP_KEY", "secret")
	t.Setenv("JOOBLE_KEY", "jk")
	titles := []string{"Senior Full Stack Developer (.NET + React)", " ", "A", "B", "C"}
	a, err := fetchAdzuna(context.Background(), titles)
	if err != nil || len(a) != 3 || a[0].ID != "adzuna:42" || a[0].Company != "Beta" || a[0].Posted.IsZero() {
		t.Fatalf("adzuna %v %+v", err, a)
	}
	j, err := fetchJooble(context.Background(), titles[:1])
	if err != nil || len(j) != 1 || j[0].ID != "jooble:-123456789012" || j[0].Title != "Senior .NET Developer" || j[0].Posted.IsZero() {
		t.Fatalf("jooble %v %+v", err, j)
	}
	if asked[0] != "GET /adzuna Senior Full Stack Developer" || asked[3] != "POST /jooble/jk " {
		t.Fatalf("requests %q", asked)
	}
	if ok, why := relevant(a[0]); !ok {
		t.Fatalf("adzuna job filtered: %s", why)
	}
	n := len(sources(Config{SkipSources: []string{"jooble"}}))
	t.Setenv("ADZUNA_APP_KEY", "")
	if m := len(sources(Config{})); n != 7 || m != 7 { // 6 boards + adzuna (jooble off); then jooble on, adzuna without key
		t.Fatalf("sources %d %d", n, m)
	}
}
