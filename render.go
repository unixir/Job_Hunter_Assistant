package main

import (
	"strings"

	"github.com/go-pdf/fpdf"
)

// renderPDF lays the resume out as a clean single-column, ATS-friendly A4 document (real text, no images or tables).
func renderPDF(r *Resume, path string) error {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetMargins(16, 14, 16)
	p.SetAutoPageBreak(true, 14)
	p.AddPage()
	tr := p.UnicodeTranslatorFromDescriptor("") // core fonts are cp1252
	w := 210.0 - 32

	text := func(style string, size float64, align string, s string) {
		p.SetFont("Helvetica", style, size)
		p.MultiCell(w, size*0.45, tr(s), "", align, false)
	}
	heading := func(s string) {
		p.Ln(2.5)
		p.SetTextColor(15, 110, 90)
		p.SetFont("Helvetica", "B", 11)
		p.CellFormat(w, 5.5, tr(strings.ToUpper(s)), "B", 1, "L", false, 0, "")
		p.SetTextColor(30, 30, 30)
		p.Ln(1.5)
	}
	p.SetTextColor(30, 30, 30)
	text("B", 20, "C", r.Name)
	if r.Headline != "" {
		text("B", 10, "C", r.Headline)
	}
	text("", 9, "C", strings.Join(r.Contact, " | "))
	text("", 9, "C", strings.Join(r.Links, " | "))

	if r.Summary != "" {
		heading("Professional Summary")
		text("", 9.5, "L", r.Summary)
	}
	if len(r.Skills) > 0 {
		heading("Technical Skills")
		for _, s := range r.Skills {
			p.SetFont("Helvetica", "B", 9.5)
			label := tr(s.Label + ": ")
			p.Write(4.4, label)
			p.SetFont("Helvetica", "", 9.5)
			p.Write(4.4, tr(s.Items))
			p.Ln(5.2)
		}
	}
	if len(r.Experience) > 0 {
		heading("Professional Experience")
		for _, e := range r.Experience {
			p.SetFont("Helvetica", "B", 10)
			p.Write(4.8, tr(e.Company))
			p.SetFont("Helvetica", "", 9)
			p.SetTextColor(90, 100, 115)
			p.Write(4.8, tr(" | "+strings.Join(nonEmpty(e.Role, e.Location, e.Period), " | ")))
			p.SetTextColor(30, 30, 30)
			p.Ln(5.5)
			for _, b := range e.Bullets {
				p.SetX(19)
				p.SetFont("Helvetica", "", 9.5)
				p.MultiCell(w-3, 4.4, tr("- "+b), "", "L", false)
			}
			p.Ln(1.5)
		}
	}
	if len(r.Projects) > 0 {
		heading("Selected Full-Stack Projects")
		for _, pr := range r.Projects {
			p.SetFont("Helvetica", "B", 10)
			p.Write(4.8, tr(pr.Name))
			p.SetFont("Helvetica", "", 9)
			p.SetTextColor(90, 100, 115)
			p.Write(4.8, tr(" | "+pr.Tech))
			p.SetTextColor(30, 30, 30)
			p.Ln(5.5)
			text("", 9.5, "L", pr.Description)
			if pr.Links != "" {
				text("", 9, "L", pr.Links)
			}
			p.Ln(1.5)
		}
	}
	if len(r.Education) > 0 {
		heading("Education")
		for _, e := range r.Education {
			p.SetFont("Helvetica", "B", 10)
			p.Write(4.8, tr(e.Degree))
			p.SetFont("Helvetica", "", 9.5)
			p.Write(4.8, tr(" | "+strings.Join(nonEmpty(e.School, e.Period), " | ")))
			p.Ln(5.5)
		}
	}
	return p.OutputFileAndClose(path)
}

func nonEmpty(s ...string) []string {
	var o []string
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			o = append(o, x)
		}
	}
	return o
}
