// Command jobhunter searches job boards every few hours, scores postings against a resume with the Claude CLI,
// prepares a tailored resume (and cover letter when needed) for good matches and emails a plain-text summary.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	dir := env("JH_DIR", "data")
	a := &App{dir: dir, out: env("JH_OUT", filepath.Join(dir, "out"))}
	_ = os.MkdirAll(a.out, 0o755)
	loadEnv(dir)
	a.st = openState(dir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "daemon"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "once": // one search now, then exit (testing)
		s, err := a.runOnce(ctx, true)
		a.st.save()
		log.Printf("done: %s (err: %v)", s, err)
	case "demo": // tailor a built-in sample posting: shows exactly what a "ready" folder looks like
		if err := a.demo(ctx); err != nil {
			log.Fatal(err)
		}
	case "mailtest":
		if err := sendMail(dir, "Job hunter: test", "If you can read this, email alerts work."); err != nil {
			log.Fatal(err)
		}
		log.Print("sent (or written to outbox/ if MAIL_* is not set)")
	case "daemon":
		daemon(ctx, a)
	default:
		log.Fatalf("usage: jobhunter [daemon|once|demo|mailtest]")
	}
}

// daemon wakes every 30 s and re-reads config.json, so a new frequency (or Pause, or "Run now") applies at once.
func daemon(ctx context.Context, a *App) {
	statusPath := filepath.Join(a.dir, "status.json")
	var s Status
	if b, err := os.ReadFile(filepath.Join(a.dir, "status.json")); err == nil {
		_ = jsonUnmarshal(b, &s)
	}
	s.Running = false
	log.Printf("jobhunter daemon started (data %s, out %s)", a.dir, a.out)
	for ctx.Err() == nil {
		loadEnv(a.dir)
		cfg := loadConfig(a.dir)
		s.Interval = cfg.IntervalHours
		s.NextRun = s.LastRun.Add(time.Duration(cfg.IntervalHours) * time.Hour)
		trigger := filepath.Join(a.dir, "run-now")
		_, tErr := os.Stat(trigger)
		due := !cfg.Paused && !time.Now().Before(s.NextRun)
		if (tErr == nil || due) && os.Getenv("CLAUDE_CODE_OAUTH_TOKEN") == "" {
			// Without the token every Claude call would fail; wait quietly and say why in the admin panel.
			s.LastError = "Claude login missing: put CLAUDE_CODE_OAUTH_TOKEN=... in data/.env (create it with `claude setup-token` on the PC)"
			tErr, due = os.ErrNotExist, false
		}
		if tErr == nil || due {
			_ = os.Remove(trigger)
			s.Running = true
			_ = saveJSON(statusPath, s)
			sum, err := a.runOnce(ctx, tErr == nil) // "Run now" ignores the per-board fetch gap
			a.st.save()
			s.Running, s.LastRun, s.LastSummary, s.LastError = false, time.Now(), sum, ""
			if err != nil {
				s.LastError = err.Error()
			}
			s.NextRun = s.LastRun.Add(time.Duration(cfg.IntervalHours) * time.Hour)
			log.Printf("run finished: %s (err: %v)", sum, err)
		}
		_ = saveJSON(statusPath, s)
		select {
		case <-ctx.Done():
		case <-time.After(30 * time.Second):
		}
	}
}
