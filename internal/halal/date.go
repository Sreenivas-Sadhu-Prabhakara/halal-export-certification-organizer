package halal

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no clock and no zone: every date here is one
// printed on a certificate ("valid until 31 December 2027").
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// ISO is the only format read or written, which is what <input type="date"> sends.
const ISO = "2006-01-02"

// NewDate normalises as it builds (2026-02-30 becomes 2 March).
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date { return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()} }

// Time is midnight UTC of the day, the engine for date arithmetic only.
func (d Date) Time() time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }

// Zero reports a date that was never recorded, which is a state of its own.
func (d Date) Zero() bool { return d == Date{} }

func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format(ISO)
}

// Before and After compare calendar days.
func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }
func (d Date) After(o Date) bool  { return d.Time().After(o.Time()) }

// ParseDate reads YYYY-MM-DD and refuses a day that is not in its month. An
// empty string is the zero date: "not recorded" is a legitimate form answer.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil || t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date in YYYY-MM-DD form", raw)
	}
	return fromTime(t), nil
}

// MustDate is for literals in this repository, where a bad one is a bug.
func MustDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// Today is the day on this machine, taken at the moment it is asked for.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// DaysBetween counts whole days from a to b, negative when b is earlier.
func DaysBetween(a, b Date) int { return int(b.Time().Sub(a.Time()).Hours() / 24) }

// AddDays moves a date by whole days.
func AddDays(d Date, days int) Date { return fromTime(d.Time().AddDate(0, 0, days)) }
