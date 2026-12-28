package halal

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// LayoutNote goes on every bundle, on screen, in print and in the CSV.
const LayoutNote = "This index is this tool's own working layout, not a form prescribed by any authority. " +
	"Check it against what your buyer, the destination's customs and your certifier ask for before you send it."

// Item is one document in the bundle.
type Item struct {
	No       int    `json:"no"`
	Document string `json:"document"`
	For      string `json:"for"`
	Status   Status `json:"status"` // clear, check, gap, or "tick" for a document only you can see
	Ref      string `json:"ref"`    // where you keep it
	Note     string `json:"note"`
}

// Tick marks a document the operator listed and must attach themselves.
const Tick Status = "tick"

// Bundle is the documentation set for one shipment to one market.
type Bundle struct {
	Exporter string    `json:"exporter"`
	Market   string    `json:"market"`
	Ship     Date      `json:"ship"`
	Arrive   Date      `json:"arrive"`
	Verdicts []Verdict `json:"verdicts"`
	Items    []Item    `json:"items"`
	Complete bool      `json:"complete"` // no item is a gap
	Draft    bool      `json:"draft"`    // something is still to confirm
	Stamp    string    `json:"stamp"`
	Layout   string    `json:"layout"`
	Ticks    int       `json:"ticks"`
}

// Assemble builds the bundle for products shipped together to one market.
func (r *Register) Assemble(market string, productIDs []string, ship, arrive Date) (Bundle, error) {
	if len(productIDs) == 0 {
		return Bundle{}, errors.New("choose at least one product in the shipment")
	}
	m, ok := r.Market(market)
	if !ok {
		return Bundle{}, fmt.Errorf("%q is not in this tool's market list", market)
	}
	if arrive.Zero() {
		arrive = ship
	}
	b := Bundle{Exporter: r.Settings.Exporter, Market: m.Name, Ship: ship, Arrive: arrive, Layout: LayoutNote, Verdicts: []Verdict{}, Items: []Item{}}
	add := func(it Item) { it.No = len(b.Items) + 1; b.Items = append(b.Items, it) }

	type use struct {
		cert     Certificate
		products []string
		icas     bool
	}
	var uses []*use
	byCert := map[string]*use{}
	seen := map[string]bool{}
	for _, id := range productIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		v, err := r.Evaluate(id, m.Name, ship, arrive)
		if err != nil {
			return Bundle{}, err
		}
		b.Verdicts = append(b.Verdicts, v)
		if v.Certificate == "" {
			add(Item{Document: "Halal certificate", For: v.Product, Status: Gap, Note: "No certificate on the register lists this product."})
			continue
		}
		u, ok := byCert[v.Certificate]
		if !ok {
			c, _ := r.certByID(v.Certificate)
			u = &use{cert: c}
			byCert[c.ID] = u
			uses = append(uses, u)
		}
		u.products = append(u.products, v.Product)
		u.icas = u.icas || v.ICAS
	}

	certifiers := []string{}
	for _, u := range uses {
		c := u.cert
		cf, _ := r.Certifier(c.CertifierID)
		doc := "Halal certificate " + c.Number + " issued by " + cf.Name
		if c.ICAS {
			doc += " under i-CAS Halal"
		}
		st, note := worst(r.certLines(c, m, ship, arrive, u.icas))
		it := Item{Document: doc, For: strings.Join(u.products, "; "), Status: st, Ref: c.DocRef, Note: note}
		missingRef(&it)
		add(it)

		audit := Item{Document: "Latest plant audit report" + plantSuffix(c.Plant), For: "certificate " + c.Number, Ref: c.AuditRef, Status: Clear}
		if c.LastAuditOn.Zero() {
			audit.Status, audit.Note = Check, "No audit date recorded."
		} else {
			audit.Note = "Audited " + c.LastAuditOn.String() + "."
		}
		missingRef(&audit)
		add(audit)
		if !contains(certifiers, cf.ID) {
			certifiers = append(certifiers, cf.ID)
		}
	}

	for _, id := range certifiers {
		cf, _ := r.Certifier(id)
		acc := cf.Accreditation
		if strings.TrimSpace(acc.Body) != "" {
			it := Item{Document: "Accreditation of " + cf.Name + " by " + acc.Body, For: cf.Name, Ref: acc.Ref, Status: Clear}
			switch {
			case acc.ValidUntil.Zero():
				it.Status, it.Note = Check, "No end date recorded."
			case acc.ValidUntil.Before(ship):
				it.Status, it.Note = Gap, "Ended "+acc.ValidUntil.String()+"."
			default:
				it.Note = "Valid through " + acc.ValidUntil.String() + "."
			}
			missingRef(&it)
			add(it)
		} else if r.Settings.Home == Philippines {
			add(Item{Document: "Accreditation of " + cf.Name + " by the Philippine Accreditation Bureau", For: cf.Name, Status: Gap, Note: "No accreditation recorded (RA 10817)."})
		}
		rec, ok := recognitionFor(cf, m.Name)
		it := Item{Document: "Evidence that " + m.Name + " accepts " + cf.Name, For: cf.Name, Status: Clear}
		switch {
		case !ok:
			it.Status, it.Note = Gap, "No recognition recorded for this market."
		case rec.ValidUntil.Zero():
			it.Document += " (" + rec.By + ")"
			it.Ref, it.Status, it.Note = rec.Ref, Check, "No end date recorded."
		case rec.ValidUntil.Before(arrive):
			it.Document += " (" + rec.By + ")"
			it.Ref, it.Status, it.Note = rec.Ref, Gap, "Ends "+rec.ValidUntil.String()+", before arrival."
		default:
			it.Document += " (" + rec.By + ")"
			it.Ref, it.Note = rec.Ref, "Valid through "+rec.ValidUntil.String()+"."
		}
		if ok {
			missingRef(&it)
		}
		add(it)
	}

	for _, d := range m.Docs {
		add(Item{Document: d, For: m.Name, Status: Tick, Note: "Listed by you for this market. The tool cannot see it: tick it when attached."})
		b.Ticks++
	}

	b.Complete = true
	for _, it := range b.Items {
		if it.Status == Gap {
			b.Complete = false
		}
		if it.Status == Check {
			b.Draft = true
		}
	}
	for _, v := range b.Verdicts {
		if v.Status == Gap {
			b.Complete = false
		}
		if v.Status == Check {
			b.Draft = true
		}
	}
	switch {
	case !b.Complete:
		b.Stamp = "INCOMPLETE: do not send. Fix the gaps first."
	case b.Draft:
		b.Stamp = "DRAFT: confirm every point marked check before sending."
	default:
		b.Stamp = "The index matches your records. Have the certifier and the buyer confirm it."
	}
	if b.Ticks > 0 {
		b.Stamp += fmt.Sprintf(" Attach the %d document%s marked \"you attach\": the tool cannot see %s.", b.Ticks, plural(b.Ticks), map[bool]string{true: "it", false: "them"}[b.Ticks == 1])
	}
	return b, nil
}

func missingRef(it *Item) {
	if strings.TrimSpace(it.Ref) != "" {
		return
	}
	if it.Status == Clear {
		it.Status = Check
	}
	it.Note = strings.TrimSpace(it.Note + " Where the file is kept is not recorded.")
}

func worst(lines []Line) (Status, string) {
	st := Clear
	var notes []string
	for _, l := range lines {
		if rank(l.Status) > rank(st) {
			st = l.Status
		}
	}
	for _, l := range lines {
		if l.Status == st && st != Clear {
			notes = append(notes, l.Says)
		}
	}
	return st, strings.Join(notes, " ")
}

// WriteBundleCSV writes the bundle index as a spreadsheet.
func WriteBundleCSV(w io.Writer, b Bundle) error {
	cw := csv.NewWriter(w)
	rows := [][]string{
		{"Halal documentation bundle", b.Market, "leaves " + b.Ship.String(), "arrives " + b.Arrive.String(), b.Exporter},
		{b.Stamp},
		{b.Layout},
		{},
		{"No", "Document", "For", "Status", "Where it is kept", "Note"},
	}
	for _, it := range b.Items {
		rows = append(rows, []string{fmt.Sprint(it.No), it.Document, it.For, string(it.Status), it.Ref, it.Note})
	}
	for _, row := range rows {
		for i := range row {
			row[i] = cellSafe(row[i])
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// cellSafe stops a typed value that starts like a formula running as one in a spreadsheet.
func cellSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
