package halal

// This file is the one place the tool's market rules are seeded. Every value
// is the operator's to check: a seeded market starts unconfirmed, and an
// unconfirmed market can never read clear.

const (
	srcICAS15 = "DGFT Notification 34/2024-25 of 1 October 2024 (original 15 countries; in force 16 October 2024 as reported). " +
		"Country list as reported at https://www.india-briefing.com/news/icas-halal-certification-india-meat-exports-2026-43989.html " +
		"(read 29 December 2026). Check against the gazette."
	srcICAS20 = "DGFT Notification 59/2025-26 of 9 February 2026 (20 countries added, in force two weeks later, 23 February 2026). " +
		"https://taxguru.in/dgft/halal-certification-expanded-due-addition-20-export-countries.html (read 29 December 2026). Check against the gazette."
	srcEgypt = "DGFT Notification 59/2025-26 of 9 February 2026, Egypt transition extended to 9 February 2027 by Notification 48/2026-27. " +
		"https://taxguru.in/?p=1100475 (read 22 December 2026). Check against the gazette."
	noteIndonesia = "Indonesia's Government Regulation 40 of 2026 (14 October 2026) is reported to move the mandatory halal start for imported food and drink " +
		"to 18 October 2028, and for supplements, cosmetics, chemical and some consumer goods to 17 October 2028; sources differ by a day and the regulation " +
		"itself was not seen. Until then buyers may still ask for halal. A foreign maker needs a BPJPH certificate or one from a halal body BPJPH recognises, " +
		"registered in Indonesia. Check again, and confirm with your importer before every shipment. " +
		"Sources: https://www.thejakartapost.com/business/2026/10/19/government-extends-some-halal-certification-deadlines-to-2028 · " +
		"https://globalcertguide.com/indonesia-halal-certification-october-2026-foreign-exporters/"
)

// SeedMarkets is the starting market list: the 35 countries on India's
// i-CAS Halal list with their start dates, and Indonesia's reported date.
func SeedMarkets() []Market {
	icas15 := MustDate("2024-10-16")
	icas20 := MustDate("2026-02-23")
	var out []Market
	for _, n := range []string{"Bahrain", "Iran", "Iraq", "Jordan", "Kuwait", "Oman", "Qatar", "Saudi Arabia",
		"United Arab Emirates", "Indonesia", "Malaysia", "Philippines", "Singapore", "Bangladesh", "Turkey"} {
		out = append(out, Market{Name: n, ICASFrom: icas15, ICASSource: srcICAS15})
	}
	for _, n := range []string{"Lebanon", "Syria", "Yemen", "Azerbaijan", "Kazakhstan", "Kyrgyzstan", "Tajikistan",
		"Turkmenistan", "Uzbekistan", "Algeria", "Kenya", "Libya", "Mauritius", "Morocco", "Senegal", "Seychelles",
		"Tunisia", "Brunei", "Maldives"} {
		out = append(out, Market{Name: n, ICASFrom: icas20, ICASSource: srcICAS20})
	}
	out = append(out, Market{Name: "Egypt", ICASFrom: MustDate("2027-02-09"), ICASSource: srcEgypt})
	for i := range out {
		if out[i].Name == "Indonesia" {
			out[i].Authority = "BPJPH (Halal Product Assurance Organizing Agency)"
			out[i].ImportHalalFrom = MustDate("2028-10-18")
			out[i].CheckWithImporter = true
			out[i].Note = noteIndonesia
		}
		out[i].Docs = []string{}
	}
	return out
}
