package main

import (
	"html"
	"regexp"
	"strings"
	"time"
)

type Job struct {
	ID, Source, Title, Company, Location, Type, URL, Text string
	Posted                                                time.Time
	Emails                                                []string // addresses the posting asks applicants to write to
}

var (
	tagRe      = regexp.MustCompile(`(?s)<(script|style).*?</(script|style)>|<[^>]+>`)
	brRe       = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/h\d)\s*/?>`)
	spaceRe    = regexp.MustCompile(`[ \t\r\f\v\x{a0}]+`)
	nlSpace    = regexp.MustCompile(` *\n *`)
	blankRe    = regexp.MustCompile(`\n\s*\n+`)
	emailRe    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	applyCtx   = regexp.MustCompile(`(?i)(send|email|e-mail|mail|apply|resume|résumé|\bcv\b|reach|write|forward|submit|contact|drop)`)
	relDotnet  = regexp.MustCompile(`(?i)(\.net\b|dotnet|\bc#|asp\.net|\bblazor\b|entity framework)`)
	relReact   = regexp.MustCompile(`(?i)\breact(\.js|js)?\b`)
	relFull    = regexp.MustCompile(`(?i)full[\s-]?stack`)
	juniorRe   = regexp.MustCompile(`(?i)\b(intern|internship|junior|jr\.?|trainee|fresher|apprentice|graduate)\b`)
	contractRe = regexp.MustCompile(`(?i)\b(contract|contractor|contract-to-hire|c2h|freelance|freelancer|temporary|temp|fixed[\s-]term|part[\s-]time)\b`)
	coverRe    = regexp.MustCompile(`(?i)cover[\s-]?letter`)
)

// plain turns HTML into readable text, capped so a prompt stays small.
func plain(s string, limit int) string {
	s = brRe.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tagRe.ReplaceAllString(s, " "))
	s = html.UnescapeString(s)
	s = spaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(blankRe.ReplaceAllString(nlSpace.ReplaceAllString(s, "\n"), "\n\n"))
	if len(s) > limit {
		s = s[:limit]
	}
	return s
}

// applyEmails finds addresses that sit next to words like "send your resume to": the best leads, since the
// application goes straight to a person. No-reply and obvious non-HR addresses are ignored.
func applyEmails(text string) []string {
	var out []string
	seen := map[string]bool{}
	prevEnd := 0
	for _, loc := range emailRe.FindAllStringIndex(text, -1) {
		e := strings.ToLower(strings.Trim(text[loc[0]:loc[1]], ".,;:)>"))
		// Context = the words in the same sentence before the address ("Please send your CV to ...").
		start := max(prevEnd, loc[0]-120)
		if i := strings.LastIndexAny(text[start:loc[0]], "\n?!"); i >= 0 {
			start += i + 1
		}
		ctx := text[start:loc[0]]
		prevEnd = loc[1]
		if seen[e] || strings.Contains(e, "noreply") || strings.Contains(e, "no-reply") || strings.HasPrefix(e, "unsubscribe") || !applyCtx.MatchString(ctx) {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}

// relevant is the free first filter, so Claude only reads plausible jobs.
func relevant(j Job) (bool, string) {
	head := j.Title + " " + j.Type
	if juniorRe.MatchString(j.Title) {
		return false, "junior/intern title"
	}
	if isContract(j) {
		return false, "contract"
	}
	if wrongRegion(j.Location) {
		return false, "remote job restricted to countries that exclude India"
	}
	all := j.Title + " " + j.Text
	if !(relDotnet.MatchString(all) || (relReact.MatchString(all) && relFull.MatchString(all+head))) {
		return false, "not .NET / React full stack"
	}
	// Only a .NET or full-stack *title* is worth a Claude call; a passing mention in a long description is not.
	if j.Source != "hn" && !(relDotnet.MatchString(j.Title) || relFull.MatchString(j.Title) || relReact.MatchString(j.Title) ||
		strings.Contains(strings.ToLower(j.Title), "software engineer") || strings.Contains(strings.ToLower(j.Title), "developer")) {
		return false, "title is not a developer role"
	}
	return true, ""
}

var (
	regionOnly = regexp.MustCompile(`(?i)(usa only|us only|u\.s\. only|united states|canada|uk only|united kingdom|europe only|eu only|emea|latam|latin america|brazil|australia|new zealand)`)
	regionOpen = regexp.MustCompile(`(?i)(india|worldwide|anywhere|global|asia|apac|any location|international)`)
)

// wrongRegion drops remote jobs whose structured location names only countries that exclude India. Free text
// ("see posting") is left to Claude.
func wrongRegion(loc string) bool { return regionOnly.MatchString(loc) && !regionOpen.MatchString(loc) }

// isContract looks at the structured type and the title. Free text is left to Claude ("smart contract" is not a contract job).
func isContract(j Job) bool {
	return contractRe.MatchString(j.Type) || contractRe.MatchString(j.Title)
}

func wantsCover(text string) bool { return coverRe.MatchString(text) }
