package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
