package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MailRec is one mail the hunter sent (or tried to send), kept so a missed email can be read later.
type MailRec struct {
	Time    time.Time `json:"time"`
	Subject string    `json:"subject"`
	Body    string    `json:"body"` // plain text, includes every job's apply URL
	Sent    bool      `json:"sent"` // false = delivery failed or MAIL_* not configured
	Error   string    `json:"error,omitempty"`
}

const (
	mailKeep    = 30 * 24 * time.Hour // validity of the buffer
	mailMaxRecs = 1500                // hard cap so a mail loop can never fill the disk (~a few MB of text)
)

var mailMu sync.Mutex

// logMail appends to data/mails.json and drops entries older than a month (and the oldest ones past the cap):
// a ring buffer by age. The file is rewritten atomically.
func logMail(dir, subject, body string, sendErr error) {
	mailMu.Lock()
	defer mailMu.Unlock()
	path := filepath.Join(dir, "mails.json")
	var recs []MailRec
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &recs)
	}
	r := MailRec{Time: time.Now(), Subject: subject, Body: body, Sent: sendErr == nil && os.Getenv("MAIL_API_KEY") != ""}
	if sendErr != nil {
		r.Error = sendErr.Error()
	}
	recs = prune(append(recs, r), time.Now())
	_ = saveJSON(path, recs)
}

func prune(recs []MailRec, now time.Time) []MailRec {
	keep := recs[:0]
	for _, r := range recs {
		if now.Sub(r.Time) <= mailKeep {
			keep = append(keep, r)
		}
	}
	if len(keep) > mailMaxRecs {
		keep = keep[len(keep)-mailMaxRecs:]
	}
	return keep
}
