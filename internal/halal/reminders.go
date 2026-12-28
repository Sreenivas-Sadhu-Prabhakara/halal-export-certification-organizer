package halal

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Reminder is one date that has to be acted on before it passes.
type Reminder struct {
	Kind     string `json:"kind"` // certificate-expiry, plant-audit, accreditation, recognition
	What     string `json:"what"`
	Due      Date   `json:"due"`
	DaysLeft int    `json:"daysLeft"`
	// Level: overdue, urgent (inside the last tier), soon (inside an earlier
	// tier), later, or missing (no date recorded, which is not "fine").
	Level string `json:"level"`
	Ref   string `json:"ref"` // record ID, for the UI to link to
}

// Reminders lists every end date and audit date on the register, as of a day.
// A date is valid through the whole of its day: the day itself is 0 days left.
func (r *Register) Reminders(asOf Date) []Reminder {
	tiers := r.Settings.Tiers
	if len(tiers) == 0 {
		tiers = DefaultTiers()
	}
	out := []Reminder{}
	add := func(kind, what, ref string, due Date) {
		rem := Reminder{Kind: kind, What: what, Due: due, Ref: ref}
		if due.Zero() {
			rem.Level = "missing"
		} else {
			rem.DaysLeft = DaysBetween(asOf, due)
			rem.Level = level(rem.DaysLeft, tiers)
		}
		out = append(out, rem)
	}
	for _, c := range r.Certificates {
		cf, _ := r.Certifier(c.CertifierID)
		add("certificate-expiry", "Halal certificate "+c.Number+" ("+cf.Name+") expires", c.ID, c.ValidUntil)
		add("plant-audit", "Plant audit due for certificate "+c.Number+plantSuffix(c.Plant), c.ID, c.NextAuditDue)
	}
	for _, cf := range r.Certifiers {
		if strings.TrimSpace(cf.Accreditation.Body) != "" {
			add("accreditation", cf.Name+"'s accreditation by "+cf.Accreditation.Body+" ends", cf.ID, cf.Accreditation.ValidUntil)
		}
		for _, rec := range cf.Recognitions {
			// the market is part of the ref: two markets ending on one day must not share a calendar UID
			add("recognition", cf.Name+"'s acceptance for "+rec.Market+" ("+rec.By+") ends", cf.ID+"-"+Key(rec.Market), rec.ValidUntil)
		}
	}
	order := map[string]int{"overdue": 0, "missing": 1, "urgent": 2, "soon": 3, "later": 4}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].Level] != order[out[j].Level] {
			return order[out[i].Level] < order[out[j].Level]
		}
		return out[i].Due.Before(out[j].Due)
	})
	return out
}

func plantSuffix(plant string) string {
	if strings.TrimSpace(plant) == "" {
		return ""
	}
	return " at " + plant
}

func level(days int, tiers []int) string {
	smallest := tiers[len(tiers)-1]
	switch {
	case days < 0:
		return "overdue"
	case days <= smallest:
		return "urgent"
	case days <= tiers[0]:
		return "soon"
	}
	return "later"
}

// WriteICS writes the reminders with a date as an iCalendar file the user
// imports into their own calendar: one all-day event on the due date, with an
// alarm at each tier. Nothing is sent anywhere.
func WriteICS(w io.Writer, rems []Reminder, tiers []int, stamp Date) error {
	var b strings.Builder
	line := func(s string) { b.WriteString(fold(s)) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Open MSME//Halal Export Certification Organizer//EN")
	line("CALSCALE:GREGORIAN")
	for _, rem := range rems {
		if rem.Due.Zero() {
			continue
		}
		day := rem.Due.Time().Format("20060102")
		line("BEGIN:VEVENT")
		line(fmt.Sprintf("UID:%s-%s-%s@halal-export-certification-organizer", rem.Kind, rem.Ref, day))
		line("DTSTAMP:" + stamp.Time().Format("20060102") + "T000000Z")
		line("DTSTART;VALUE=DATE:" + day)
		line("DTEND;VALUE=DATE:" + AddDays(rem.Due, 1).Time().Format("20060102"))
		line("SUMMARY:" + escapeICS(rem.What))
		for _, t := range tiers {
			line("BEGIN:VALARM")
			line("ACTION:DISPLAY")
			line(fmt.Sprintf("TRIGGER:-P%dD", t))
			line("DESCRIPTION:" + escapeICS(fmt.Sprintf("%d days left: %s", t, rem.What)))
			line("END:VALARM")
		}
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	_, err := io.WriteString(w, b.String())
	return err
}

func escapeICS(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(s)
}

// fold breaks a content line at 75 octets, as RFC 5545 asks, without
// splitting a UTF-8 character, and ends it with CRLF.
func fold(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		size := len(string(r))
		if n+size > 75 {
			b.WriteString("\r\n ")
			n = 1
		}
		b.WriteRune(r)
		n += size
	}
	b.WriteString("\r\n")
	return b.String()
}
