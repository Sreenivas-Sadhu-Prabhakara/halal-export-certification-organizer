package halal

import (
	"bytes"
	"strings"
	"testing"
)

// fixture: an Indian exporter, one meat product to the UAE, one certificate
// from one certifier accepted in the UAE. Everything lines up unless a test
// breaks it. All names and numbers are made up.
type fx struct {
	r    *Register
	meat Product
	cf   Certifier
	cert Certificate
}

func setup(t *testing.T, home Home) fx {
	t.Helper()
	r := New()
	if err := r.PutSettings(Settings{Exporter: "Test Exports", Home: home}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"United Arab Emirates", "Malaysia", "Indonesia", "Egypt", "Kenya"} {
		if err := r.ConfirmMarket(n, MustDate("2026-12-01")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.PutMarket("", Market{Name: "Japan"}); err != nil {
		t.Fatal(err)
	}
	_ = r.ConfirmMarket("Japan", MustDate("2026-12-01"))
	meat, err := r.PutProduct(Product{Name: "Frozen buffalo meat", Meat: true, Markets: []string{"united arab emirates"}})
	if err != nil {
		t.Fatal(err)
	}
	body := "NABCB"
	if home == Philippines {
		body = "Philippine Accreditation Bureau"
	}
	cf, err := r.PutCertifier(Certifier{Name: "Example Halal Body",
		Accreditation: Accreditation{Body: body, Ref: "acc.pdf", ValidUntil: MustDate("2028-01-31"), ICAS: true},
		Recognitions: []Recognition{
			{Market: "united arab emirates", By: "importer letter", Ref: "uae.pdf", ValidUntil: MustDate("2027-12-31")},
			{Market: "Malaysia", By: "JAKIM listing", Ref: "my.pdf", ValidUntil: MustDate("2027-12-31")},
			{Market: "Indonesia", By: "BPJPH registration", Ref: "id.pdf", ValidUntil: MustDate("2027-12-31")},
			{Market: "Egypt", By: "importer letter", Ref: "eg.pdf", ValidUntil: MustDate("2027-12-31")},
			{Market: "Kenya", By: "importer letter", Ref: "ke.pdf", ValidUntil: MustDate("2027-12-31")},
			{Market: "Japan", By: "importer letter", Ref: "jp.pdf", ValidUntil: MustDate("2027-12-31")},
		}})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := r.PutCertificate(Certificate{Number: "HC-1", CertifierID: cf.ID, Plant: "Plant A",
		Products: []string{meat.ID}, ICAS: true, IssuedOn: MustDate("2026-01-01"), ValidUntil: MustDate("2027-03-31"),
		LastAuditOn: MustDate("2026-06-01"), NextAuditDue: MustDate("2027-06-01"), DocRef: "hc1.pdf", AuditRef: "audit.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	return fx{r, meat, cf, cert}
}

func eval(t *testing.T, f fx, market, ship, arrive string) Verdict {
	t.Helper()
	v, err := f.r.Evaluate(f.meat.ID, market, MustDate(ship), MustDate(arrive))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func has(v Verdict, s Status, fragment string) bool {
	for _, l := range v.Lines {
		if l.Status == s && strings.Contains(l.Says, fragment) {
			return true
		}
	}
	return false
}

func TestEverythingLinesUpReadsClearButNeverCompliant(t *testing.T) {
	f := setup(t, India)
	v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-25")
	if v.Status != Clear {
		t.Fatalf("want clear, got %s: %+v", v.Status, v.Lines)
	}
	if !v.ICAS || strings.Contains(strings.ToLower(v.Headline), "compliant") || !strings.Contains(v.Headline, "not a certification") {
		t.Fatalf("headline %q", v.Headline)
	}
}

// Hazard 1: in scope and valid, but the destination does not accept the certifier.
func TestNoRecognitionForMarketIsAGap(t *testing.T) {
	f := setup(t, India)
	f.cf.Recognitions = f.cf.Recognitions[1:] // drop the UAE
	if _, err := f.r.PutCertifier(f.cf); err != nil {
		t.Fatal(err)
	}
	v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10")
	if v.Status != Gap || !has(v, Gap, "no record that United Arab Emirates accepts") {
		t.Fatalf("got %s %+v", v.Status, v.Lines)
	}
}

func TestRecognitionEndingBeforeArrivalIsAGapAndUndatedIsCheck(t *testing.T) {
	f := setup(t, India)
	f.cf.Recognitions[0].ValidUntil = MustDate("2027-01-20")
	_, _ = f.r.PutCertifier(f.cf)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-25"); v.Status != Gap {
		t.Fatalf("recognition ending in transit read %s", v.Status)
	}
	f.cf.Recognitions[0].ValidUntil = Date{}
	_, _ = f.r.PutCertifier(f.cf)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-25"); v.Status != Check {
		t.Fatalf("undated recognition read %s", v.Status)
	}
}

func TestCertificateLimitedToOtherMarkets(t *testing.T) {
	f := setup(t, India)
	f.cert.Markets = []string{"Malaysia"}
	if _, err := f.r.PutCertificate(f.cert); err != nil {
		t.Fatal(err)
	}
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); !has(v, Gap, "limited to Malaysia") {
		t.Fatalf("%+v", v.Lines)
	}
}

// Hazard 2: i-CAS only for listed meat to a listed country from its start date.
func TestICASScope(t *testing.T) {
	f := setup(t, India)
	jam, _ := f.r.PutProduct(Product{Name: "Mango jam"})
	p := func(name string) Product { pr, _ := f.r.Product(name); return pr }
	m := func(name string) Market { mk, _ := f.r.Market(name); return mk }
	cases := []struct {
		home Home
		prod Product
		mkt  string
		ship string
		want bool
	}{
		{India, p(f.meat.ID), "United Arab Emirates", "2027-01-10", true},
		{India, p(jam.ID), "United Arab Emirates", "2027-01-10", false}, // not meat
		{India, p(f.meat.ID), "Japan", "2027-01-10", false},             // not listed
		{India, p(f.meat.ID), "Kenya", "2026-02-22", false},             // the day before the 20 start
		{India, p(f.meat.ID), "Kenya", "2026-02-23", true},              // start day
		{India, p(f.meat.ID), "Egypt", "2027-02-08", false},             // Egypt's longer transition
		{India, p(f.meat.ID), "Egypt", "2027-02-09", true},              // Egypt starts
		{Philippines, p(f.meat.ID), "United Arab Emirates", "2027-01-10", false},
	}
	for _, c := range cases {
		got, line := ICASApplies(c.home, c.prod, m(c.mkt), MustDate(c.ship))
		if got != c.want {
			t.Errorf("%s %s to %s on %s: got %v (%s)", c.home, c.prod.Name, c.mkt, c.ship, got, line.Says)
		}
	}
	_, line := ICASApplies(India, p(jam.ID), m("Malaysia"), MustDate("2027-01-10"))
	if !strings.Contains(line.Says, "depends on the buyer and the destination") {
		t.Fatalf("non-meat line %q", line.Says)
	}
}

func TestICASRequiredButCertificateOrBodyNotICAS(t *testing.T) {
	f := setup(t, India)
	f.cert.ICAS = false
	_, _ = f.r.PutCertificate(f.cert)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); !has(v, Gap, "not recorded as issued under i-CAS") {
		t.Fatalf("%+v", v.Lines)
	}
	f = setup(t, India)
	f.cf.Accreditation.ICAS = false
	_, _ = f.r.PutCertifier(f.cf)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); !has(v, Gap, "NABCB") {
		t.Fatalf("%+v", v.Lines)
	}
}

func TestSeededMarketsHave35ICASCountries(t *testing.T) {
	n := 0
	for _, m := range SeedMarkets() {
		if !m.ICASFrom.Zero() {
			n++
			if m.ICASSource == "" || !m.ConfirmedOn.Zero() {
				t.Errorf("%s: unsourced or pre-confirmed", m.Name)
			}
		}
	}
	if n != 35 {
		t.Fatalf("want 35 i-CAS countries, got %d", n)
	}
}

// Hazard 3: valid today but lapsed at departure or in transit; the expiry day itself is valid.
func TestValidityAtShipAndArrival(t *testing.T) {
	f := setup(t, India)
	if v := eval(t, f, "United Arab Emirates", "2027-03-31", "2027-03-31"); v.Status != Clear {
		t.Fatalf("expiry day itself read %s %+v", v.Status, v.Lines)
	}
	if v := eval(t, f, "United Arab Emirates", "2027-03-20", "2027-04-01"); !has(v, Gap, "in transit") {
		t.Fatalf("expiry in transit not a gap: %+v", v.Lines)
	}
	if v := eval(t, f, "United Arab Emirates", "2027-04-01", "2027-04-01"); !has(v, Gap, "expired on 2027-03-31") {
		t.Fatalf("%+v", v.Lines)
	}
	if v := eval(t, f, "United Arab Emirates", "2025-12-31", "2025-12-31"); !has(v, Gap, "not issued until") {
		t.Fatalf("%+v", v.Lines)
	}
	if _, err := f.r.Evaluate(f.meat.ID, "United Arab Emirates", MustDate("2027-01-10"), MustDate("2027-01-09")); err == nil {
		t.Fatal("arrival before departure accepted")
	}
}

func TestBestCertificateIsChosen(t *testing.T) {
	f := setup(t, India)
	old := f.cert
	old.ID, old.Number, old.ValidUntil = "", "HC-0", MustDate("2026-06-30")
	if _, err := f.r.PutCertificate(old); err != nil {
		t.Fatal(err)
	}
	v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10")
	if v.Status != Clear || v.Certificate != f.cert.ID || v.Others != 1 {
		t.Fatalf("picked %s (others %d) status %s", v.Certificate, v.Others, v.Status)
	}
}

func TestAuditOverdueIsCheck(t *testing.T) {
	f := setup(t, India)
	f.cert.NextAuditDue = MustDate("2027-01-05")
	_, _ = f.r.PutCertificate(f.cert)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); v.Status != Check || !has(v, Check, "suspended") {
		t.Fatalf("%s %+v", v.Status, v.Lines)
	}
}

// Hazard 4: Indonesia never reads clear, and names BPJPH and the 2028 date.
func TestIndonesiaIsAlwaysCheckWithImporter(t *testing.T) {
	f := setup(t, India)
	f.meat.Meat = false
	_, _ = f.r.PutProduct(f.meat)
	v := eval(t, f, "Indonesia", "2027-01-10", "2027-01-10")
	if v.Status != Check || !has(v, Check, "importer") || !has(v, Check, "BPJPH") || !has(v, Check, "2028-10-18") {
		t.Fatalf("%s %+v", v.Status, v.Lines)
	}
}

// Hazard 5: the same product typed two ways.
func TestProductTypedTwoWays(t *testing.T) {
	f := setup(t, India)
	if _, err := f.r.PutProduct(Product{Name: "frozen-buffalo MEAT."}); err == nil {
		t.Fatal("a duplicate name differing only in case and punctuation was accepted")
	}
	plural, err := f.r.PutProduct(Product{Name: "Frozen buffalo meats", Meat: true})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := f.r.Evaluate(plural.ID, "United Arab Emirates", MustDate("2027-01-10"), Date{})
	if v.Status != Gap || !has(v, Gap, "Frozen buffalo meat (certificate HC-1)") {
		t.Fatalf("look-alike not named: %+v", v.Lines)
	}
	if len(f.r.LookAlikes()) != 1 {
		t.Fatalf("look-alikes %v", f.r.LookAlikes())
	}
	if _, err := f.r.PutProduct(Product{Name: "Ghee", Markets: []string{"Atlantis"}}); err == nil {
		t.Fatal("unknown market accepted")
	}
	if _, err := f.r.PutMarket("", Market{Name: "u.a.e"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.PutMarket("", Market{Name: "U A E"}); err == nil {
		t.Fatal("U A E accepted beside u.a.e")
	}
}

// Hazard 6: an unconfirmed rule never reads clear, and editing a rule unconfirms it.
func TestUnconfirmedMarketIsCheckAndEditUnconfirms(t *testing.T) {
	f := setup(t, India)
	m, _ := f.r.Market("United Arab Emirates")
	m.ICASFrom = MustDate("2024-10-17")
	if _, err := f.r.PutMarket(m.Name, m); err != nil {
		t.Fatal(err)
	}
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); v.Status != Check || !has(v, Check, "not confirmed") {
		t.Fatalf("edited rule still confirmed: %s", v.Status)
	}
	m, _ = f.r.Market("United Arab Emirates")
	if _, err := f.r.PutMarket(m.Name, m); err != nil {
		t.Fatal(err)
	}
	_ = f.r.ConfirmMarket(m.Name, MustDate("2026-12-29"))
	m, _ = f.r.Market(m.Name)
	if _, err := f.r.PutMarket(m.Name, m); err != nil {
		t.Fatal(err)
	}
	if m2, _ := f.r.Market(m.Name); m2.ConfirmedOn.Zero() {
		t.Fatal("saving without a rule change lost the confirmation")
	}
}

func TestHomeNotSetIsCheck(t *testing.T) {
	f := setup(t, India)
	_ = f.r.PutSettings(Settings{})
	v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10")
	if v.Status != Check {
		t.Fatalf("got %s", v.Status)
	}
	// Review: with no home set it said i-CAS "does not apply to a shipment from outside India".
	for _, l := range v.Lines {
		if strings.Contains(l.Says, "outside India") {
			t.Fatalf("home unknown, yet: %s", l.Says)
		}
	}
	if !has(v, Check, "cannot be told until your home country is set") {
		t.Fatalf("%+v", v.Lines)
	}
}

// Review: a certifier accepted in two markets until the same day gave both
// calendar events one UID, so importing the .ics kept only one of them.
func TestICSRecognitionsEndingOnOneDayKeepTheirOwnEvent(t *testing.T) {
	f := setup(t, India) // the fixture's recognitions all end on 2027-12-31
	var buf bytes.Buffer
	if err := WriteICS(&buf, f.r.Reminders(MustDate("2026-12-29")), f.r.Settings.Tiers, MustDate("2026-12-29")); err != nil {
		t.Fatal(err)
	}
	uids := map[string]bool{}
	unfolded := strings.ReplaceAll(buf.String(), "\r\n ", "")
	for _, l := range strings.Split(unfolded, "\r\n") {
		if strings.HasPrefix(l, "UID:") {
			if uids[l] {
				t.Fatalf("two events share %s", l)
			}
			uids[l] = true
		}
	}
	if len(uids) != 2+1+6 { // certificate expiry, plant audit, accreditation, six recognitions
		t.Fatalf("%d events", len(uids))
	}
}

func TestPhilippineExporterNeedsPAB(t *testing.T) {
	f := setup(t, Philippines)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); v.Status != Clear {
		t.Fatalf("%s %+v", v.Status, v.Lines)
	}
	f.cf.Accreditation.Body = ""
	_, _ = f.r.PutCertifier(f.cf)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); !has(v, Gap, "No accreditation body") {
		t.Fatalf("%+v", v.Lines)
	}
	f = setup(t, Philippines)
	f.cf.Accreditation.ValidUntil = MustDate("2027-01-09")
	_, _ = f.r.PutCertifier(f.cf)
	if v := eval(t, f, "United Arab Emirates", "2027-01-10", "2027-01-10"); v.Status != Gap {
		t.Fatalf("expired PAB accreditation read %s", v.Status)
	}
}

func TestRemoveRefusesWhatIsStillUsed(t *testing.T) {
	f := setup(t, India)
	if err := f.r.Remove("product", f.meat.ID); err == nil || !strings.Contains(err.Error(), "HC-1") {
		t.Fatalf("got %v", err)
	}
	if err := f.r.Remove("certifier", f.cf.ID); err == nil {
		t.Fatal("certifier in use removed")
	}
	if err := f.r.Remove("market", "Malaysia"); err == nil {
		t.Fatal("market in use removed")
	}
	if err := f.r.Remove("certificate", f.cert.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.r.Remove("product", f.meat.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMarketRenameFollowsReferences(t *testing.T) {
	f := setup(t, India)
	m, _ := f.r.Market("Kenya")
	m.Name = "Republic of Kenya"
	if _, err := f.r.PutMarket("Kenya", m); err != nil {
		t.Fatal(err)
	}
	cf, _ := f.r.Certifier(f.cf.ID)
	if _, ok := recognitionFor(cf, "Republic of Kenya"); !ok {
		t.Fatal("recognition lost on rename")
	}
}

func TestCertificateValidation(t *testing.T) {
	f := setup(t, India)
	bad := []Certificate{
		{Number: "", CertifierID: f.cf.ID, Products: []string{f.meat.ID}, ValidUntil: MustDate("2027-01-01")},
		{Number: "X", CertifierID: "nope", Products: []string{f.meat.ID}, ValidUntil: MustDate("2027-01-01")},
		{Number: "X", CertifierID: f.cf.ID, ValidUntil: MustDate("2027-01-01")},
		{Number: "X", CertifierID: f.cf.ID, Products: []string{f.meat.ID}},
		{Number: "X", CertifierID: f.cf.ID, Products: []string{f.meat.ID}, IssuedOn: MustDate("2027-02-01"), ValidUntil: MustDate("2027-01-01")},
		{Number: "hc 1", CertifierID: f.cf.ID, Products: []string{f.meat.ID}, ValidUntil: MustDate("2027-01-01")},
	}
	for i, c := range bad {
		if _, err := f.r.PutCertificate(c); err == nil {
			t.Errorf("bad certificate %d accepted", i)
		}
	}
}

func TestMatrix(t *testing.T) {
	f := setup(t, India)
	rows := f.r.Matrix(MustDate("2027-01-10"))
	if len(rows) != 1 || len(rows[0].Cells) != 1 || rows[0].Cells[0].Market != "United Arab Emirates" || rows[0].Cells[0].Status != Clear {
		t.Fatalf("%+v", rows)
	}
}

func TestRemindersLevelsAndMissing(t *testing.T) {
	f := setup(t, India)
	f.cert.NextAuditDue = Date{}
	_, _ = f.r.PutCertificate(f.cert)
	rems := f.r.Reminders(MustDate("2027-03-01")) // cert ends 2027-03-31: 30 days, the last tier
	got := map[string]Reminder{}
	for _, r := range rems {
		got[r.Kind+":"+r.Ref] = r
	}
	if r := got["certificate-expiry:"+f.cert.ID]; r.DaysLeft != 30 || r.Level != "urgent" {
		t.Fatalf("%+v", r)
	}
	if r := got["plant-audit:"+f.cert.ID]; r.Level != "missing" {
		t.Fatalf("missing audit date read %+v", r)
	}
	if rems[0].Level != "missing" {
		t.Fatalf("missing date not near the top: %+v", rems[0])
	}
	for _, c := range []struct {
		days int
		want string
	}{{-1, "overdue"}, {0, "urgent"}, {30, "urgent"}, {31, "soon"}, {90, "soon"}, {91, "later"}} {
		if l := level(c.days, DefaultTiers()); l != c.want {
			t.Errorf("%d days: %s, want %s", c.days, l, c.want)
		}
	}
}

func TestICS(t *testing.T) {
	var buf bytes.Buffer
	rems := []Reminder{
		{Kind: "certificate-expiry", What: "Halal certificate HC-1 (Body, Inc; Ltd) expires and this summary is long enough to need folding at seventy-five octets", Due: MustDate("2027-03-31"), Ref: "c-1"},
		{Kind: "plant-audit", What: "no date", Ref: "c-1"},
	}
	if err := WriteICS(&buf, rems, []int{90, 30}, MustDate("2026-12-29")); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "DTSTART;VALUE=DATE:20270331\r\n", "DTEND;VALUE=DATE:20270401\r\n", "TRIGGER:-P90D\r\n", "TRIGGER:-P30D\r\n", `Body\, Inc\; Ltd`, "END:VCALENDAR\r\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "BEGIN:VEVENT") != 1 {
		t.Fatal("an undated reminder became an event")
	}
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Fatalf("unfolded line %q", l)
		}
	}
}

func TestBundle(t *testing.T) {
	f := setup(t, India)
	jam, _ := f.r.PutProduct(Product{Name: "Mango jam"})
	m, _ := f.r.Market("United Arab Emirates")
	m.Docs = []string{"Health certificate", " "}
	_, _ = f.r.PutMarket(m.Name, m)
	_ = f.r.ConfirmMarket(m.Name, MustDate("2026-12-29"))

	b, err := f.r.Assemble("United Arab Emirates", []string{f.meat.ID}, MustDate("2027-01-10"), MustDate("2027-01-20"))
	if err != nil {
		t.Fatal(err)
	}
	if !b.Complete || b.Draft || b.Ticks != 1 || len(b.Items) != 5 {
		t.Fatalf("complete %v draft %v ticks %d items %+v", b.Complete, b.Draft, b.Ticks, b.Items)
	}
	b, _ = f.r.Assemble("United Arab Emirates", []string{f.meat.ID, jam.ID, jam.ID}, MustDate("2027-01-10"), MustDate("2027-01-20"))
	if b.Complete || !strings.HasPrefix(b.Stamp, "INCOMPLETE") || len(b.Verdicts) != 2 {
		t.Fatalf("a product with no certificate left the bundle %q", b.Stamp)
	}
	f.cert.DocRef = ""
	_, _ = f.r.PutCertificate(f.cert)
	b, _ = f.r.Assemble("United Arab Emirates", []string{f.meat.ID}, MustDate("2027-01-10"), MustDate("2027-01-20"))
	if !b.Draft || !strings.HasPrefix(b.Stamp, "DRAFT") {
		t.Fatalf("a certificate with no file location read %q", b.Stamp)
	}
	if _, err := f.r.Assemble("United Arab Emirates", nil, MustDate("2027-01-10"), Date{}); err == nil {
		t.Fatal("empty shipment accepted")
	}
	var buf bytes.Buffer
	if err := WriteBundleCSV(&buf, b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "own working layout") {
		t.Fatal("CSV lacks the layout note")
	}
}

func TestCSVFormulaGuard(t *testing.T) {
	if cellSafe("=HYPERLINK(1)") != "'=HYPERLINK(1)" || cellSafe("HC-1") != "HC-1" {
		t.Fatal("formula guard")
	}
}

func TestParseDate(t *testing.T) {
	for _, bad := range []string{"2027-02-29", "31/12/2027", "2027-13-01"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if d, _ := ParseDate("2028-02-29"); d.String() != "2028-02-29" {
		t.Fatal("leap day")
	}
}
