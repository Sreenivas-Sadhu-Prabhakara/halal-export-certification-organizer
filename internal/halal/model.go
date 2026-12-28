package halal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Home is the country the exporter ships from. It decides which home rule
// applies: India's i-CAS Halal for listed meat, or the Philippines' RA 10817.
type Home string

const (
	India       Home = "IN"
	Philippines Home = "PH"
)

// Settings are the exporter's own.
type Settings struct {
	Exporter string `json:"exporter"`
	Home     Home   `json:"home"`
	// Tiers are reminder lead times in days, largest first. Default 90/60/30 is
	// this tool's own convention, not any authority's.
	Tiers []int `json:"tiers"`
}

// DefaultTiers is this tool's convention for reminders before an end date.
func DefaultTiers() []int { return []int{90, 60, 30} }

// Accreditation is the certifier's accreditation at home: by the Philippine
// Accreditation Bureau for a Philippine exporter, or by NABCB under i-CAS
// Halal for an Indian one.
type Accreditation struct {
	Body       string `json:"body"`
	Ref        string `json:"ref"`
	ValidUntil Date   `json:"validUntil"`
	ICAS       bool   `json:"icas"` // accredited under i-CAS Halal
}

// Recognition records that one destination accepts this certifier: a
// JAKIM or BPJPH listing, an importer's written acceptance, and so on.
type Recognition struct {
	Market     string `json:"market"`
	By         string `json:"by"`
	Ref        string `json:"ref"`
	ValidUntil Date   `json:"validUntil"`
}

// Certifier is a halal certification body.
type Certifier struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Accreditation Accreditation `json:"accreditation"`
	Recognitions  []Recognition `json:"recognitions"`
}

// Product is one thing the exporter ships as halal.
type Product struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Meat: one of the "specified meat and meat products" of the DGFT i-CAS
	// notifications. The exporter decides this against the ITC(HS) policy.
	Meat    bool     `json:"meat"`
	Markets []string `json:"markets"` // the destinations it is sold to
}

// Certificate is one halal certificate.
type Certificate struct {
	ID          string   `json:"id"`
	Number      string   `json:"number"`
	CertifierID string   `json:"certifierId"`
	Plant       string   `json:"plant"`
	Products    []string `json:"products"` // product IDs in scope
	// Markets the certificate itself is limited to. Empty means the paper names none.
	Markets      []string `json:"markets"`
	ICAS         bool     `json:"icas"` // issued under i-CAS Halal
	IssuedOn     Date     `json:"issuedOn"`
	ValidUntil   Date     `json:"validUntil"`
	LastAuditOn  Date     `json:"lastAuditOn"`
	NextAuditDue Date     `json:"nextAuditDue"`
	DocRef       string   `json:"docRef"`   // where the certificate is kept; never uploaded
	AuditRef     string   `json:"auditRef"` // where the last audit report is kept
}

// Market is one destination and the rules this tool reads it against. Every
// rule field is the operator's to check; ConfirmedOn is cleared when any of
// them changes, and an unconfirmed market can never read clear.
type Market struct {
	Name       string `json:"name"`
	ICASFrom   Date   `json:"icasFrom"` // zero: not on the i-CAS list in this tool's data
	ICASSource string `json:"icasSource"`
	Authority  string `json:"authority"` // who recognises halal bodies there
	// ImportHalalFrom is the date the destination is reported to require halal
	// on imports, where one is known. Shown, never used to pass or fail.
	ImportHalalFrom   Date     `json:"importHalalFrom"`
	CheckWithImporter bool     `json:"checkWithImporter"`
	Note              string   `json:"note"`
	Docs              []string `json:"docs"` // extra documents the buyer or customs asks for
	ConfirmedOn       Date     `json:"confirmedOn"`
}

// Register is everything in the data file.
type Register struct {
	Settings     Settings      `json:"settings"`
	Certifiers   []Certifier   `json:"certifiers"`
	Products     []Product     `json:"products"`
	Certificates []Certificate `json:"certificates"`
	Markets      []Market      `json:"markets"`
}

// New starts a register with no records and the seeded market rules.
func New() *Register {
	r := &Register{Markets: SeedMarkets()}
	r.Normalise()
	return r
}

// Normalise fills nil slices and default tiers, so the UI never sees null.
func (r *Register) Normalise() {
	if len(r.Settings.Tiers) == 0 {
		r.Settings.Tiers = DefaultTiers()
	}
	sort.Sort(sort.Reverse(sort.IntSlice(r.Settings.Tiers)))
	if r.Certifiers == nil {
		r.Certifiers = []Certifier{}
	}
	if r.Products == nil {
		r.Products = []Product{}
	}
	if r.Certificates == nil {
		r.Certificates = []Certificate{}
	}
	if r.Markets == nil {
		r.Markets = []Market{}
	}
	for i := range r.Certifiers {
		if r.Certifiers[i].Recognitions == nil {
			r.Certifiers[i].Recognitions = []Recognition{}
		}
	}
	for i := range r.Products {
		if r.Products[i].Markets == nil {
			r.Products[i].Markets = []string{}
		}
	}
	for i := range r.Certificates {
		if r.Certificates[i].Products == nil {
			r.Certificates[i].Products = []string{}
		}
		if r.Certificates[i].Markets == nil {
			r.Certificates[i].Markets = []string{}
		}
	}
	for i := range r.Markets {
		if r.Markets[i].Docs == nil {
			r.Markets[i].Docs = []string{}
		}
	}
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// ---------- lookups ----------

func (r *Register) Product(id string) (Product, bool) {
	for _, p := range r.Products {
		if p.ID == id {
			return p, true
		}
	}
	return Product{}, false
}

func (r *Register) Certifier(id string) (Certifier, bool) {
	for _, c := range r.Certifiers {
		if c.ID == id {
			return c, true
		}
	}
	return Certifier{}, false
}

// Market finds a destination by name, matched without case, spaces or punctuation.
func (r *Register) Market(name string) (Market, bool) {
	k := Key(name)
	for _, m := range r.Markets {
		if Key(m.Name) == k {
			return m, true
		}
	}
	return Market{}, false
}

// canonicalMarkets maps each name to the register's own spelling, refusing
// one it does not know, so "u.a.e" and "UAE" can never become two markets.
func (r *Register) canonicalMarkets(names []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		m, ok := r.Market(n)
		if !ok {
			return nil, fmt.Errorf("%q is not in the market list: add it under Markets first", n)
		}
		if !seen[Key(m.Name)] {
			seen[Key(m.Name)] = true
			out = append(out, m.Name)
		}
	}
	return out, nil
}

// ---------- writes ----------

// PutSettings validates and stores the exporter's settings.
func (r *Register) PutSettings(s Settings) error {
	if s.Home != India && s.Home != Philippines && s.Home != "" {
		return fmt.Errorf("home country %q is not IN or PH", s.Home)
	}
	if len(s.Tiers) == 0 {
		s.Tiers = DefaultTiers()
	}
	for _, t := range s.Tiers {
		if t < 1 || t > 730 {
			return fmt.Errorf("a reminder of %d days is outside 1 to 730", t)
		}
	}
	s.Exporter = strings.TrimSpace(s.Exporter)
	r.Settings = s
	r.Normalise()
	return nil
}

// PutProduct adds or updates a product. A name that matches another product
// once case, spaces and punctuation are removed is refused.
func (r *Register) PutProduct(p Product) (Product, error) {
	p.Name = strings.TrimSpace(p.Name)
	if Key(p.Name) == "" {
		return p, errors.New("a product needs a name")
	}
	for _, o := range r.Products {
		if o.ID != p.ID && Key(o.Name) == Key(p.Name) {
			return p, fmt.Errorf("%q is already on the list as %q: edit that one instead", p.Name, o.Name)
		}
	}
	markets, err := r.canonicalMarkets(p.Markets)
	if err != nil {
		return p, err
	}
	p.Markets = markets
	return putByID(&r.Products, p, func(x Product) string { return x.ID }, func(x *Product) { x.ID = newID("p") })
}

// PutCertifier adds or updates a certifier.
func (r *Register) PutCertifier(c Certifier) (Certifier, error) {
	c.Name = strings.TrimSpace(c.Name)
	if Key(c.Name) == "" {
		return c, errors.New("a certifier needs a name")
	}
	for _, o := range r.Certifiers {
		if o.ID != c.ID && Key(o.Name) == Key(c.Name) {
			return c, fmt.Errorf("%q is already on the list as %q", c.Name, o.Name)
		}
	}
	seen := map[string]bool{}
	for i, rec := range c.Recognitions {
		m, ok := r.Market(rec.Market)
		if !ok {
			return c, fmt.Errorf("recognition %d: %q is not in the market list", i+1, rec.Market)
		}
		if seen[Key(m.Name)] {
			return c, fmt.Errorf("%s is recorded twice for this certifier: keep one", m.Name)
		}
		seen[Key(m.Name)] = true
		c.Recognitions[i].Market = m.Name
	}
	if c.Recognitions == nil {
		c.Recognitions = []Recognition{}
	}
	return putByID(&r.Certifiers, c, func(x Certifier) string { return x.ID }, func(x *Certifier) { x.ID = newID("b") })
}

// PutCertificate adds or updates a certificate after checking every reference.
func (r *Register) PutCertificate(c Certificate) (Certificate, error) {
	c.Number = strings.TrimSpace(c.Number)
	if c.Number == "" {
		return c, errors.New("a certificate needs its number")
	}
	if _, ok := r.Certifier(c.CertifierID); !ok {
		return c, errors.New("choose the certifier that issued it (add it under Certifiers first)")
	}
	if len(c.Products) == 0 {
		return c, errors.New("tick at least one product in the certificate's scope")
	}
	seen := map[string]bool{}
	scope := []string{}
	for _, id := range c.Products {
		if _, ok := r.Product(id); !ok {
			return c, fmt.Errorf("product %q is not on the list", id)
		}
		if !seen[id] {
			seen[id] = true
			scope = append(scope, id)
		}
	}
	c.Products = scope
	markets, err := r.canonicalMarkets(c.Markets)
	if err != nil {
		return c, err
	}
	c.Markets = markets
	if c.ValidUntil.Zero() {
		return c, errors.New("type the valid-until date printed on the certificate")
	}
	if !c.IssuedOn.Zero() && c.ValidUntil.Before(c.IssuedOn) {
		return c, fmt.Errorf("valid until %s is before issued on %s", c.ValidUntil, c.IssuedOn)
	}
	if !c.LastAuditOn.Zero() && !c.NextAuditDue.Zero() && c.NextAuditDue.Before(c.LastAuditOn) {
		return c, fmt.Errorf("next audit %s is before the last audit %s", c.NextAuditDue, c.LastAuditOn)
	}
	for _, o := range r.Certificates {
		if o.ID != c.ID && o.CertifierID == c.CertifierID && Key(o.Number) == Key(c.Number) {
			return c, fmt.Errorf("certificate %s from this certifier is already on the register", o.Number)
		}
	}
	return putByID(&r.Certificates, c, func(x Certificate) string { return x.ID }, func(x *Certificate) { x.ID = newID("c") })
}

// PutMarket adds or updates a destination. originalName is the name being
// edited ("" to add). Changing any rule field clears the confirmation.
func (r *Register) PutMarket(originalName string, m Market) (Market, error) {
	m.Name = strings.TrimSpace(m.Name)
	if Key(m.Name) == "" {
		return m, errors.New("a market needs a name")
	}
	docs := []string{}
	for _, d := range m.Docs {
		if d = strings.TrimSpace(d); d != "" {
			docs = append(docs, d)
		}
	}
	m.Docs = docs
	idx := -1
	if originalName != "" {
		for i, o := range r.Markets {
			if Key(o.Name) == Key(originalName) {
				idx = i
			}
		}
		if idx < 0 {
			return m, fmt.Errorf("%q is not in the market list", originalName)
		}
	}
	for i, o := range r.Markets {
		if i != idx && Key(o.Name) == Key(m.Name) {
			return m, fmt.Errorf("%q is already on the list as %q", m.Name, o.Name)
		}
	}
	m.ConfirmedOn = Date{}
	if idx >= 0 {
		old := r.Markets[idx]
		if sameRules(old, m) {
			m.ConfirmedOn = old.ConfirmedOn
		}
		if old.Name != m.Name {
			r.renameMarket(old.Name, m.Name)
		}
		r.Markets[idx] = m
		return m, nil
	}
	r.Markets = append(r.Markets, m)
	return m, nil
}

func sameRules(a, b Market) bool {
	return a.ICASFrom == b.ICASFrom && a.ICASSource == b.ICASSource && a.Authority == b.Authority &&
		a.ImportHalalFrom == b.ImportHalalFrom && a.CheckWithImporter == b.CheckWithImporter &&
		a.Note == b.Note && strings.Join(a.Docs, "\n") == strings.Join(b.Docs, "\n")
}

func (r *Register) renameMarket(from, to string) {
	swap := func(list []string) {
		for i := range list {
			if list[i] == from {
				list[i] = to
			}
		}
	}
	for i := range r.Products {
		swap(r.Products[i].Markets)
	}
	for i := range r.Certificates {
		swap(r.Certificates[i].Markets)
	}
	for i := range r.Certifiers {
		for j := range r.Certifiers[i].Recognitions {
			if r.Certifiers[i].Recognitions[j].Market == from {
				r.Certifiers[i].Recognitions[j].Market = to
			}
		}
	}
}

// ConfirmMarket records that the operator has checked this market's rules today.
func (r *Register) ConfirmMarket(name string, on Date) error {
	for i, m := range r.Markets {
		if Key(m.Name) == Key(name) {
			r.Markets[i].ConfirmedOn = on
			return nil
		}
	}
	return fmt.Errorf("%q is not in the market list", name)
}

// Remove deletes one record. A record that others still point at is refused,
// naming who points at it, so nothing is left dangling silently.
func (r *Register) Remove(kind, id string) error {
	switch kind {
	case "product":
		var users []string
		for _, c := range r.Certificates {
			for _, p := range c.Products {
				if p == id {
					users = append(users, c.Number)
				}
			}
		}
		if len(users) > 0 {
			return fmt.Errorf("still in the scope of certificate %s: take it out of those first", strings.Join(users, ", "))
		}
		return removeByID(&r.Products, id, func(x Product) string { return x.ID })
	case "certifier":
		var users []string
		for _, c := range r.Certificates {
			if c.CertifierID == id {
				users = append(users, c.Number)
			}
		}
		if len(users) > 0 {
			return fmt.Errorf("certificate %s still names this certifier: remove or change those first", strings.Join(users, ", "))
		}
		return removeByID(&r.Certifiers, id, func(x Certifier) string { return x.ID })
	case "certificate":
		return removeByID(&r.Certificates, id, func(x Certificate) string { return x.ID })
	case "market":
		m, ok := r.Market(id)
		if !ok {
			return fmt.Errorf("%q is not in the market list", id)
		}
		var users []string
		for _, p := range r.Products {
			for _, n := range p.Markets {
				if n == m.Name {
					users = append(users, "product "+p.Name)
				}
			}
		}
		for _, c := range r.Certificates {
			for _, n := range c.Markets {
				if n == m.Name {
					users = append(users, "certificate "+c.Number)
				}
			}
		}
		for _, c := range r.Certifiers {
			for _, rec := range c.Recognitions {
				if rec.Market == m.Name {
					users = append(users, "certifier "+c.Name)
				}
			}
		}
		if len(users) > 0 {
			return fmt.Errorf("%s is still used by %s", m.Name, strings.Join(users, ", "))
		}
		return removeByID(&r.Markets, m.Name, func(x Market) string { return x.Name })
	}
	return fmt.Errorf("%q is not a kind of record", kind)
}

// putByID adds item under a new ID when it has none, else replaces the record with its ID.
func putByID[T any](list *[]T, item T, id func(T) string, assign func(*T)) (T, error) {
	if id(item) == "" {
		assign(&item)
		*list = append(*list, item)
		return item, nil
	}
	for i := range *list {
		if id((*list)[i]) == id(item) {
			(*list)[i] = item
			return item, nil
		}
	}
	return item, fmt.Errorf("record %q is not on the register", id(item))
}

func removeByID[T any](list *[]T, target string, id func(T) string) error {
	for i := range *list {
		if id((*list)[i]) == target {
			*list = append((*list)[:i], (*list)[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("record %q is not on the register", target)
}
