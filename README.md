# Halal Export Certification Organizer

Part of **Open MSME**, free and open-source tools for micro and small businesses in India and the Philippines: https://sreenivas-sadhu-prabhakara.github.io/openmsme/

## What it does

- **Scope and validity per product and market.** Keeps halal certificates (scope, validity, plant, audit dates), certifiers (home accreditation, and which destinations accept them, each with its own end date), products and markets in one local register.
- **Can I ship this?** For one product, one destination and the dates the goods leave and arrive, it lists every point the answer rests on, each with the rule it comes from. The answer is clear, check or gap. "Clear" means your records line up. It never means certified or compliant.
- **Reminders.** Certificate expiry, plant audits, accreditations and recognitions, at your tiers (default 90/60/30 days, this tool's own convention). Missing dates are listed too, and there is an `.ics` file to import into your own calendar. Nothing is sent.
- **Document bundle.** For a shipment it builds an index of each certificate, audit report, accreditation and recognition evidence, plus the extra documents you list per market. Each entry shows its status and where you keep the file. A bundle with a gap is stamped INCOMPLETE, and one with an unconfirmed point DRAFT. You can print it or download it as CSV.

## Who it's for

Food and consumables exporters shipping to Muslim-majority markets (GCC, Malaysia, Indonesia and others) from India or the Philippines.

## The named rules it implements

| Rule | What the tool does with it | Source (read on) |
|---|---|---|
| India Conformity Assessment Scheme (i-CAS) Halal, DGFT Notification 34/2024-25 (1 Oct 2024): 15 countries | Requires an i-CAS certificate from a NABCB-accredited body only for products you mark as specified meat or meat products, to listed countries, from 16 Oct 2024 (date as reported) | https://taxguru.in/dgft/halal-certification-expanded-due-addition-20-export-countries.html (29 Dec 2026); country list from https://www.india-briefing.com/news/icas-halal-certification-india-meat-exports-2026-43989.html (29 Dec 2026) |
| DGFT Notification 59/2025-26 (9 Feb 2026): 20 countries added | Start date 23 Feb 2026 per country, Egypt separate | https://taxguru.in/dgft/halal-certification-expanded-due-addition-20-export-countries.html (29 Dec 2026) |
| DGFT Notification 48/2026-27: Egypt transition | Egypt from 9 Feb 2027 | https://taxguru.in/?p=1100475 (Open MSME law check, 22 Dec 2026) |
| RA 10817, Philippine Halal Export Development and Promotion Act of 2016 | A Philippine exporter's certifier must hold a current Philippine Accreditation Bureau accreditation, checked separately from the destination's acceptance | https://cdn.prod.website-files.com/6835326349a54fd20d51939d/690975b1699bc6eb58dff4da_RA10817.pdf (Open MSME law check, 22 Dec 2026) |
| Indonesia, BPJPH; Government Regulation 40 of 2026 (as reported) | Indonesia never reads clear: always "confirm with your importer". Names BPJPH and shows 18 Oct 2028 (food and drink) as an editable date marked "check again" | https://www.thejakartapost.com/business/2026/10/19/government-extends-some-halal-certification-deadlines-to-2028 · https://globalcertguide.com/indonesia-halal-certification-october-2026-foreign-exporters/ (Open MSME law check, 22 Dec 2026) |
| Reminder tiers 90/60/30 days | This tool's convention, editable | none |

All market rules live in one file, `internal/halal/markets.go`. Every seeded market starts **not confirmed**, and nothing for an unconfirmed market can read clear. Editing a rule in the UI clears its confirmation.

## Install and run

```sh
go build -o halal-export-certification-organizer .
./halal-export-certification-organizer            # http://127.0.0.1:8080/
./halal-export-certification-organizer -addr 127.0.0.1:8137 -data ~/halal.json
go test ./...
```

Go 1.25+, standard library only. It binds to loopback.

## Data and privacy

One JSON file at `-data`, written atomically with mode 0600, so only your user account on this machine (and an administrator) can read it. It holds certificate numbers, certifier names, plant names and file locations. No certificate is uploaded. The tool makes no outbound network call. An empty or cut-off data file, or one that is not this tool's register (`null`, `{}`, another program's JSON), is refused with a message rather than opened as an empty register and saved over. The server answers only loopback host names (or the exact address you bind to), and every write must be sent as JSON, so a page on another website cannot read the register or change it. Bundle CSV filenames carry only the market and the date.

## Scope and accuracy: what it does NOT do

- It does not certify anything or make anyone compliant, and it does not decide eligibility.
- It does not know which products the DGFT notifications specify (there are no ITC(HS) codes in it). You mark each product.
- It does not know which foreign bodies JAKIM, BPJPH, a Gulf authority or a buyer accept. You record each acceptance and its evidence.
- The 35-country list and dates come from secondary reports of the notifications, not the gazette. Check them.
- The bundle is **this tool's own working layout**, not a form prescribed by any authority. Check it against what your buyer, customs and certifier ask for.
- Halal rules for markets other than Indonesia and the i-CAS list are not built in. Add them under Markets.
- Records are editable, not an append-only log: this is a planning register, not a statutory one.
- Market names are picked from one list. A second spelling added by hand (say "UAE" beside "United Arab Emirates") would be a separate market.

MIT licensed.
