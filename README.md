# JobHunter

Searches job boards every few hours (default 3), asks the Claude CLI to score each posting against your resume,
prepares a tailored resume PDF (+ cover letter / email text when the job needs one) for every match at or above
`minMatch`, and sends you a plain-text email. Nothing is attached to emails.

- Boards: Remotive, Remote OK, Himalayas, We Work Remotely, Arbeitnow, and the monthly Hacker News "Who is hiring"
  thread. LinkedIn, Naukri and Indeed are not used: their terms forbid scraping and they block bots.
- Rules (config.json, editable in the M30 admin panel → Settings → Job hunter): contract jobs dropped; remote jobs
  closed to India dropped; on-site only in Mumbai / Navi Mumbai / Pune / Gujarat; jobs that name an email address to send
  the CV to, and remote-for-India jobs, rank highest.
- The tailored resume may only reorder/reword what is in `data/resume.json`; employers, titles, dates and degrees are
  verified against the master and a resume that changes them is rejected.
- Output: `<JH_OUT>/<date>_<company>_<title>/` with `*_Resume.pdf`, `CoverLetter.txt` (only when needed) and `job.md`.

Commands: `jobhunter daemon` (default), `once`, `demo` (tailor a sample posting), `mailtest`.
Files in `data/` (git-ignored): `resume.json`, `config.json`, `.env` (see `env.example`), `state.json`, `status.json`.
Deploy to the phone: `./deploy.sh`.
