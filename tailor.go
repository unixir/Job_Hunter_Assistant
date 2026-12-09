package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type Tailored struct {
	Resume       Resume `json:"resume"`
	CoverLetter  string `json:"cover_letter"`
	EmailSubject string `json:"email_subject"`
}

const tailorSystem = `You are an expert resume editor. You tailor a real person's resume to a job posting. You never invent anything. Answer with JSON only.`

func tailorPrompt(master []byte, j Job, needCover bool, toEmail string) string {
	cover := "Set cover_letter to an empty string."
	if needCover {
		cover = "Write cover_letter: 3 short paragraphs, plain text, about 180 words, first person, specific to this company and role, built only from facts in the resume. No placeholders like [Company]; use the real names. Start with 'Dear Hiring Team,' and end with 'Regards,' then the candidate's name."
	}
	if toEmail != "" {
		cover += " The application is sent by email to " + toEmail + ", so cover_letter doubles as the email body (keep it) and email_subject must be a clear subject line such as 'Application: <job title> - <candidate name>'."
	} else {
		cover += " Set email_subject to an empty string."
	}
	return fmt.Sprintf(`MASTER RESUME (JSON, the only source of truth)
%s

JOB
Title: %s
Company: %s
Location: %s
%s

TASK
Return {"resume": <same JSON schema as the master resume>, "cover_letter": "...", "email_subject": "..."}.
Rules for resume:
- Keep every company, role title, location, date and degree exactly as in the master. Do not add employers, projects, certifications or skills that are not in the master. Do not raise years of experience or invent numbers.
- You MAY: rewrite the headline and summary to target this job; reorder skill groups and items so the job's technologies come first; reorder and lightly reword bullets and project descriptions to use the job's terminology where it is TRUE; drop or shorten the least relevant bullets and the least relevant project so it fits two pages. Mention a technology only if the master mentions it.
- The summary stays honest: the candidate has about 3 years of .NET full-stack work inside 8+ years of software development.
%s`, master, j.Title, j.Company, j.Location, clip(j.Text, 5000), cover)
}

func tailor(ctx context.Context, cfg Config, master []byte, j Job, needCover bool, toEmail string) (*Tailored, error) {
	ans, err := ask(ctx, cfg.TailorModel, tailorSystem, tailorPrompt(master, j, needCover, toEmail))
	if err != nil {
		return nil, err
	}
	js, err := extractJSON(ans, "{", "}")
	if err != nil {
		return nil, err
	}
	var t Tailored
	if err := json.Unmarshal([]byte(js), &t); err != nil {
		return nil, fmt.Errorf("bad tailoring JSON: %v", err)
	}
	// Sanity: a broken answer must never become a resume with missing jobs.
	if len(t.Resume.Experience) == 0 || t.Resume.Name == "" {
		return nil, fmt.Errorf("tailored resume is incomplete")
	}
	return &t, nil
}

// checkFacts rejects a tailored resume that changed employers, titles or periods: those must match the master exactly.
func checkFacts(master, got *Resume) error {
	if len(master.Experience) != len(got.Experience) {
		return fmt.Errorf("experience entries changed (%d -> %d)", len(master.Experience), len(got.Experience))
	}
	for i, m := range master.Experience {
		g := got.Experience[i]
		if !strings.EqualFold(m.Company, g.Company) || !strings.EqualFold(m.Role, g.Role) || m.Period != g.Period {
			return fmt.Errorf("experience %q was altered", m.Company)
		}
	}
	if len(got.Education) != len(master.Education) {
		return fmt.Errorf("education changed")
	}
	return nil
}
