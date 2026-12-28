package halal

import (
	"errors"
	"fmt"
	"strings"
)

// Status of one line, and of a whole verdict: the worst line wins.
type Status string

const (
	Clear Status = "clear" // the records line up on this point
	Check Status = "check" // not settled: confirm before shipping
	Gap   Status = "gap"   // the records show a problem
	Info  Status = "info"  // context only, does not change the verdict
)

func rank(s Status) int {
	switch s {
	case Gap:
		return 3
	case Check:
		return 2
	case Clear:
		return 1
	}
	return 0
}

// Line is one point a verdict rests on, with the rule it comes from.
type Line struct {
	Status Status `json:"status"`
	Says   string `json:"says"`
	Rule   string `json:"rule"`
	// Sourced is false where the rule is this tool's own convention or a
	// figure the operator has not confirmed.
	Sourced bool `json:"sourced"`
}

// Verdict answers: does the record support shipping this product, as halal,
// to this market, leaving on Ship and arriving on Arrive?
type Verdict struct {
	ProductID   string `json:"productId"`
	Product     string `json:"product"`
	Market      string `json:"market"`
	Ship        Date   `json:"ship"`
	Arrive      Date   `json:"arrive"`
	Status      Status `json:"status"`
	Headline    string `json:"headline"`
	Lines       []Line `json:"lines"`
	Certificate string `json:"certificate"` // ID of the certificate the verdict rests on
	Others      int    `json:"others"`      // other certificates that also list the product
	ICAS        bool   `json:"icas"`        // i-CAS Halal applies to this shipment
}

const ruleRA10817 = "RA 10817 (Philippine Halal Export Development and Promotion Act of 2016): goods exported as halal need certification by a halal body accredited by the Philippine Accreditation Bureau"
const ruleICAS = "India Conformity Assessment Scheme (i-CAS) Halal, DGFT Notifications 34/2024-25, 59/2025-26 and 48/2026-27: specified meat and meat products exported as halal to a listed country need an i-CAS Halal certificate from a NABCB-accredited body"
const ruleOwn = "this tool's own check on your records"

// ICASApplies reports whether i-CAS Halal binds this shipment, with the line
// that explains why or why not.
func ICASApplies(home Home, p Product, m Market, ship Date) (bool, Line) {
	if home == "" {
		return false, Line{Status: Check, Says: "Whether i-CAS Halal applies cannot be told until your home country is set: it binds listed meat exported from India.", Rule: ruleICAS, Sourced: true}
	}
	if home != India {
		return false, Line{Status: Info, Says: "i-CAS Halal is an Indian export rule and does not apply to a shipment from outside India.", Rule: ruleICAS, Sourced: true}
	}
	if !p.Meat {
		return false, Line{Status: Info, Says: "i-CAS Halal covers only specified meat and meat products. For this product, whether halal certification is needed depends on the buyer and the destination country.", Rule: ruleICAS, Sourced: true}
	}
	if m.ICASFrom.Zero() {
		return false, Line{Status: Info, Says: m.Name + " is not on the i-CAS Halal country list in this tool's data. Whether halal certification is needed depends on the buyer and the destination country.", Rule: ruleICAS, Sourced: m.ICASSource != ""}
	}
	if ship.Before(m.ICASFrom) {
		return false, Line{Status: Info, Says: fmt.Sprintf("i-CAS Halal starts for %s on %s; this shipment leaves on %s, before then. The buyer may still ask for halal certification.", m.Name, m.ICASFrom, ship), Rule: m.ICASSource, Sourced: true}
	}
	return true, Line{Status: Info, Says: fmt.Sprintf("i-CAS Halal applies: a specified meat product to %s, which is on the list from %s.", m.Name, m.ICASFrom), Rule: m.ICASSource, Sourced: true}
}

// Evaluate gives the verdict for one product, market and pair of dates.
func (r *Register) Evaluate(productID, marketName string, ship, arrive Date) (Verdict, error) {
	p, ok := r.Product(productID)
	if !ok {
		return Verdict{}, errors.New("that product is not on the list")
	}
	m, ok := r.Market(marketName)
	if !ok {
		return Verdict{}, fmt.Errorf("%q is not in this tool's market list: add it under Markets", marketName)
	}
	if ship.Zero() {
		return Verdict{}, errors.New("type the date the shipment leaves")
	}
	if arrive.Zero() {
		arrive = ship
	}
	if arrive.Before(ship) {
		return Verdict{}, fmt.Errorf("arrival %s is before departure %s", arrive, ship)
	}
	v := Verdict{ProductID: p.ID, Product: p.Name, Market: m.Name, Ship: ship, Arrive: arrive}
	add := func(l Line) { v.Lines = append(v.Lines, l) }

	if r.Settings.Home == "" {
		add(Line{Status: Check, Says: "Your home country is not set (Data & settings). The i-CAS and RA 10817 lines depend on it.", Rule: ruleOwn})
	}
	if m.ConfirmedOn.Zero() {
		add(Line{Status: Check, Says: "You have not confirmed this tool's rules for " + m.Name + " (Markets tab). Until you do, nothing for this market reads clear.", Rule: ruleOwn})
	}
	icas, icasLine := ICASApplies(r.Settings.Home, p, m, ship)
	v.ICAS = icas
	add(icasLine)
	if r.Settings.Home == Philippines {
		add(Line{Status: Info, Says: "Exporting from the Philippines as halal: the certifier must be accredited by the Philippine Accreditation Bureau, and accepted separately by " + m.Name + ".", Rule: ruleRA10817, Sourced: true})
	}

	// Choose the certificate with the fewest problems, then the latest end date.
	var best []Line
	bestScore := -1
	for _, c := range r.Certificates {
		if !contains(c.Products, p.ID) {
			continue
		}
		lines := r.certLines(c, m, ship, arrive, icas)
		score := 0 // one gap outweighs any number of points to check
		for _, l := range lines {
			switch l.Status {
			case Gap:
				score += 1000
			case Check:
				score++
			}
		}
		if v.Certificate != "" {
			v.Others++
		}
		cur, _ := r.certByID(v.Certificate)
		if bestScore < 0 || score < bestScore || (score == bestScore && c.ValidUntil.After(cur.ValidUntil)) {
			best, bestScore, v.Certificate = lines, score, c.ID
		}
	}
	if v.Certificate == "" {
		says := "No certificate on the register lists " + p.Name + " in its scope."
		if alike := r.lookAlikesInScope(p); len(alike) > 0 {
			says += " Certificates do list " + strings.Join(alike, ", ") + ": if that is the same product typed another way, add this product to the certificate's scope."
		}
		add(Line{Status: Gap, Says: says, Rule: ruleOwn})
	}
	v.Lines = append(v.Lines, best...)

	if m.CheckWithImporter {
		says := "Confirm with your importer before shipping."
		if m.Authority != "" {
			says += " Halal for imports here is run by " + m.Authority + "."
		}
		if !m.ImportHalalFrom.Zero() {
			says += " Mandatory halal for imports is reported from " + m.ImportHalalFrom.String() + " (check again)."
		}
		add(Line{Status: Check, Says: says, Rule: m.Note})
	}

	for _, l := range v.Lines {
		if rank(l.Status) > rank(v.Status) {
			v.Status = l.Status
		}
	}
	if v.Status == Info || v.Status == "" {
		v.Status = Clear
	}
	v.Headline = headline(v)
	return v, nil
}

func headline(v Verdict) string {
	n := 0
	for _, l := range v.Lines {
		if l.Status == v.Status {
			n++
		}
	}
	switch v.Status {
	case Gap:
		return fmt.Sprintf("Gap: %d problem%s in your records for %s to %s", n, plural(n), v.Product, v.Market)
	case Check:
		return fmt.Sprintf("Not settled: %d point%s to confirm for %s to %s", n, plural(n), v.Product, v.Market)
	}
	return fmt.Sprintf("Your records line up for %s to %s. This is not a certification: the certifier and the buyer have the last word.", v.Product, v.Market)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (r *Register) certByID(id string) (Certificate, bool) {
	for _, c := range r.Certificates {
		if c.ID == id {
			return c, true
		}
	}
	return Certificate{}, false
}

// certLines are the checks on one certificate for one shipment.
func (r *Register) certLines(c Certificate, m Market, ship, arrive Date, icas bool) []Line {
	var out []Line
	add := func(s Status, rule string, sourced bool, format string, args ...any) {
		out = append(out, Line{Status: s, Says: fmt.Sprintf(format, args...), Rule: rule, Sourced: sourced})
	}
	cf, _ := r.Certifier(c.CertifierID)
	name := "Certificate " + c.Number

	switch {
	case !c.IssuedOn.Zero() && ship.Before(c.IssuedOn):
		add(Gap, ruleOwn, false, "%s is not issued until %s, after the shipment leaves on %s.", name, c.IssuedOn, ship)
	case c.ValidUntil.Before(ship):
		add(Gap, ruleOwn, false, "%s expired on %s, before the shipment leaves on %s.", name, c.ValidUntil, ship)
	case c.ValidUntil.Before(arrive):
		add(Gap, ruleOwn, false, "%s expires on %s, while the goods are in transit (arriving %s).", name, c.ValidUntil, arrive)
	default:
		add(Clear, ruleOwn, false, "%s from %s is valid through %s, covering departure and arrival.", name, cf.Name, c.ValidUntil)
	}
	if len(c.Markets) > 0 && !contains(c.Markets, m.Name) {
		add(Gap, ruleOwn, false, "%s is limited to %s and does not name %s.", name, strings.Join(c.Markets, ", "), m.Name)
	}

	switch {
	case c.NextAuditDue.Zero():
		add(Check, ruleOwn, false, "No next plant audit date is recorded for certificate %s: ask the certifier when it is due.", c.Number)
	case c.NextAuditDue.Before(ship):
		add(Check, ruleOwn, false, "The plant audit for certificate %s was due on %s, before the shipment. Confirm with %s that the certificate has not been suspended.", c.Number, c.NextAuditDue, cf.Name)
	}

	rec, ok := recognitionFor(cf, m.Name)
	switch {
	case !ok:
		add(Gap, ruleOwn, false, "There is no record that %s accepts %s. Add the recognition (for example a listing by the destination's halal authority, or the importer's written acceptance) under Certifiers.", m.Name, cf.Name)
	case rec.ValidUntil.Zero():
		add(Check, ruleOwn, false, "%s's acceptance by %s (%s) has no end date recorded: confirm it is current.", cf.Name, m.Name, rec.By)
	case rec.ValidUntil.Before(arrive):
		add(Gap, ruleOwn, false, "%s's acceptance by %s (%s) ends on %s, before the goods arrive on %s.", cf.Name, m.Name, rec.By, rec.ValidUntil, arrive)
	default:
		add(Clear, ruleOwn, false, "%s is recorded as accepted for %s (%s) through %s.", cf.Name, m.Name, rec.By, rec.ValidUntil)
	}

	acc := cf.Accreditation
	accLine := func(rule string) {
		switch {
		case strings.TrimSpace(acc.Body) == "":
			add(Gap, rule, true, "No accreditation body is recorded for %s.", cf.Name)
		case acc.ValidUntil.Zero():
			add(Check, rule, true, "%s's accreditation by %s has no end date recorded: confirm it is current.", cf.Name, acc.Body)
		case acc.ValidUntil.Before(ship):
			add(Gap, rule, true, "%s's accreditation by %s ended on %s, before the shipment.", cf.Name, acc.Body, acc.ValidUntil)
		default:
			add(Clear, rule, true, "%s is recorded as accredited by %s through %s.", cf.Name, acc.Body, acc.ValidUntil)
		}
	}
	if r.Settings.Home == Philippines {
		accLine(ruleRA10817)
	}
	if icas {
		if !c.ICAS {
			add(Gap, ruleICAS, true, "%s is not recorded as issued under i-CAS Halal, which this shipment needs.", name)
		}
		if !acc.ICAS {
			add(Gap, ruleICAS, true, "%s is not recorded as accredited by NABCB under i-CAS Halal.", cf.Name)
		} else {
			accLine(ruleICAS)
		}
	}
	return out
}

func recognitionFor(c Certifier, market string) (Recognition, bool) {
	for _, rec := range c.Recognitions {
		if Key(rec.Market) == Key(market) {
			return rec, true
		}
	}
	return Recognition{}, false
}

// lookAlikesInScope names products in some certificate's scope whose names
// look like p's: the same product typed two ways leaves p uncovered.
func (r *Register) lookAlikesInScope(p Product) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range r.Certificates {
		for _, id := range c.Products {
			o, ok := r.Product(id)
			if ok && !seen[o.ID] && LookAlike(o.Name, p.Name) {
				seen[o.ID] = true
				out = append(out, o.Name+" (certificate "+c.Number+")")
			}
		}
	}
	return out
}

// LookAlikes lists every pair of product names that look like one another.
func (r *Register) LookAlikes() [][2]string {
	var out [][2]string
	for i, a := range r.Products {
		for _, b := range r.Products[i+1:] {
			if LookAlike(a.Name, b.Name) {
				out = append(out, [2]string{a.Name, b.Name})
			}
		}
	}
	return out
}

// Cell is one product and market in the scope matrix.
type Cell struct {
	Market   string `json:"market"`
	Status   Status `json:"status"`
	Headline string `json:"headline"`
}

// Row is one product's markets.
type Row struct {
	ProductID string `json:"productId"`
	Product   string `json:"product"`
	Cells     []Cell `json:"cells"`
}

// Matrix evaluates every product against each market it is sold to, as of a day.
func (r *Register) Matrix(asOf Date) []Row {
	rows := []Row{}
	for _, p := range r.Products {
		row := Row{ProductID: p.ID, Product: p.Name, Cells: []Cell{}}
		for _, name := range p.Markets {
			v, err := r.Evaluate(p.ID, name, asOf, asOf)
			if err != nil {
				row.Cells = append(row.Cells, Cell{Market: name, Status: Gap, Headline: err.Error()})
				continue
			}
			row.Cells = append(row.Cells, Cell{Market: v.Market, Status: v.Status, Headline: v.Headline})
		}
		rows = append(rows, row)
	}
	return rows
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
