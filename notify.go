package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// sendMail sends a plain-text email through a transactional-email HTTP API (no attachments, on purpose).
// Choose the service with MAIL_PROVIDER = resend | brevo | sendgrid and give MAIL_API_KEY, MAIL_FROM, MAIL_TO.
// Until those are set, messages are written to data/outbox/ so nothing is lost.
func sendMail(dir, subject, body string) error {
	err := deliver(dir, subject, body)
	logMail(dir, subject, body, err) // every mail is kept for 30 days, delivered or not
	return err
}

func deliver(dir, subject, body string) error {
	prov, key, from, to := os.Getenv("MAIL_PROVIDER"), os.Getenv("MAIL_API_KEY"), os.Getenv("MAIL_FROM"), os.Getenv("MAIL_TO")
	if prov == "" || key == "" || from == "" || to == "" {
		out := filepath.Join(dir, "outbox")
		_ = os.MkdirAll(out, 0o755)
		name := filepath.Join(out, time.Now().Format("20060102-150405")+".txt")
		return os.WriteFile(name, []byte("Subject: "+subject+"\n\n"+body), 0o600)
	}
	var url string
	var payload any
	hdr := map[string]string{"Content-Type": "application/json"}
	switch prov {
	case "resend":
		url, hdr["Authorization"] = "https://api.resend.com/emails", "Bearer "+key
		payload = map[string]any{"from": from, "to": []string{to}, "subject": subject, "text": body}
	case "brevo":
		url, hdr["api-key"] = "https://api.brevo.com/v3/smtp/email", key
		payload = map[string]any{"sender": map[string]string{"email": from, "name": "Job Hunter"}, "to": []map[string]string{{"email": to}}, "subject": subject, "textContent": body}
	case "sendgrid":
		url, hdr["Authorization"] = "https://api.sendgrid.com/v3/mail/send", "Bearer "+key
		payload = map[string]any{"personalizations": []any{map[string]any{"to": []map[string]string{{"email": to}}}}, "from": map[string]string{"email": from},
			"subject": subject, "content": []map[string]string{{"type": "text/plain", "value": body}}}
	default:
		return fmt.Errorf("unknown MAIL_PROVIDER %q (use resend, brevo or sendgrid)", prov)
	}
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("%s: HTTP %d %s", prov, res.StatusCode, msg)
	}
	return nil
}
