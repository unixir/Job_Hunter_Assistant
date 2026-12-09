# JobHunter: progress and handoff

> Last updated: 2026-12-09. Runs on the user's Galaxy M30 (Debian chroot, see the M30-Server repo's PROGRESS.md).

## State
- **Deployed and working on the phone.** Daemon `jobhunter` is started by the phone's `m30-start` supervisor; data in `/data/srv/jobhunter`, results in the M30 Drive under `Jobs/`.
- First real search ran on the phone on 2026-12-09: 839 postings fetched, 28 scored by Claude, none at or above the 70% match line yet.
- Claude login: `CLAUDE_CODE_OAUTH_TOKEN` (from `claude setup-token`, Pro subscription, no API billing) in the phone's `data/.env`. **Email is not set up yet** (Brevo is planned): until `MAIL_*` is in `.env`, mails are saved to `mails.json` (30-day buffer) and `outbox/` and shown in the M30 admin panel.
- Admin UI: M30 web app, sidebar **Job Hunter** (`/jobs`): status, settings (frequency, match %, titles, locations, contract filter, pause, Run now), jobs found with apply links, token use, the last 30 days of mails.

## How it works
1. Fetch: Remotive, Remote OK, Himalayas, We Work Remotely, Arbeitnow, HN "Who is hiring" (each board has a minimum gap between fetches; "Run now" ignores it). LinkedIn / Naukri / Indeed are deliberately not used (terms forbid scraping, bots are blocked).
2. Free filters (no tokens): not .NET/React, junior/intern, contract/freelance, remote jobs restricted to countries that exclude India, older than 21 days, already seen.
3. Score with Claude (`haiku`, 8 jobs per call, at most `maxScoredPerRun` per search). Rejects contract and unacceptable locations; email-apply and remote-for-India jobs get a ranking boost.
4. For matches at or above `minMatch`: tailor the resume with Claude (`sonnet`), verify employers/titles/dates/degrees are unchanged, render a PDF, and write a cover letter only when the posting asks for one or names an address to mail. Capped by `maxTailorPerRun`.
5. Mail: new matches (plain text, with apply URLs, no attachments) and a daily summary at 08:00 IST.

## Token use (measured on the phone, 2026-12-09)
- Scoring batch of 8 jobs (haiku): about 11k tokens read, 2.1k written, before the later prompt trims.
- One tailored resume + cover letter (sonnet): about 3.1k read, 2.7k written.
- Per-call and per-day totals are logged (`jobhunter.log`, `usage.json`) and shown in the admin panel.

## Gotchas
- On the phone Android leaks `TMPDIR=/data/local/tmp`, which does not exist in the chroot: never use `os.TempDir()` for the Claude working directory (it failed the first real run). The supervisor now sets `TMPDIR=/tmp`; the bot uses `<data>/work`.
- A failed run (e.g. Claude unavailable) clears the board fetch gaps so the postings are retried.
- Do not commit anything from `data/` (resume, `.env`, state, mails).

## Not built / ideas
- Naukri/LinkedIn alerts via forwarded email; more boards (Adzuna India needs a free key).
- Tailoring that returns only the changed fields (would cut output tokens).
- Headroom (context compression proxy) was considered and rejected: see the reply in the session; it targets tool output, not our small single-shot prompts, and would sit in the path of the OAuth token.
