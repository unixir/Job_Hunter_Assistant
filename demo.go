package main

import (
	"context"
	"log"
)

// demo runs the resume step on a made-up posting so you can inspect the output without waiting for a real match.
func (a *App) demo(ctx context.Context) error {
	cfg := loadConfig(a.dir)
	master, raw, err := loadResume(a.dir)
	if err != nil {
		return err
	}
	r := &Rec{ID: "demo:1", Source: "demo", Title: "Senior .NET Full Stack Developer", Company: "Example Corp", Location: "Remote, worldwide",
		URL: "https://example.com/jobs/1", Match: 88, Reason: "demo posting", ApplyEmail: "careers@example.com", NeedCover: true, Status: "match",
		Text: `Example Corp is hiring a Senior .NET Full Stack Developer (permanent, remote, open to candidates worldwide).
You will build ASP.NET Core Web APIs with EF Core and PostgreSQL, ship React + TypeScript front ends, write xUnit tests and deploy on Azure with Docker and CI/CD.
Experience with subscription billing / payment webhooks is a plus. 5+ years of C#. Please email your CV and a short cover letter to careers@example.com.`}
	if err := a.prepare(ctx, cfg, master, raw, r); err != nil {
		return err
	}
	log.Printf("demo ready in %s", a.out+"/"+r.Folder)
	return nil
}
