package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/halal-export-certification-organizer/internal/halal"
)

func TestEmptyOrCutOffDataFileIsRefused(t *testing.T) {
	for name, body := range map[string]string{"empty": "", "cut off": `{"settings":{"home":"IN"},"products":[{"id":"p-1","na`} {
		path := filepath.Join(t.TempDir(), "data.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Fatalf("%s data file opened as a register", name)
		}
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(r *halal.Register) { n = r.Settings.Exporter }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(r *halal.Register) error { r.Settings.Exporter = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory", name())
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory", name())
	}
}

func call(t *testing.T, h http.Handler, method, url, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1"+url, strings.NewReader(body))
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAPIRoundTripAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	h := NewServer(store, ui, "127.0.0.1:0")

	if rec := call(t, h, "PUT", "/api/settings", `{"exporter":"T","home":"IN","tiers":[30,90,60]}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := call(t, h, "PUT", "/api/product", `{"name":"Mutton","meat":true,"markets":["Oman"],"sneaky":1}`); rec.Code != 400 {
		t.Fatal("unknown field accepted")
	}
	rec := call(t, h, "PUT", "/api/product", `{"name":"Mutton","meat":true,"markets":["oman"]}`)
	var p halal.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.ID == "" || p.Markets[0] != "Oman" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := call(t, h, "GET", "/api/check?product="+p.ID+"&market=Oman", ""); rec.Code != 400 {
		t.Fatal("check without a ship date answered")
	}
	rec = call(t, h, "GET", "/api/check?product="+p.ID+"&market=Oman&ship=2027-01-10", "")
	var v halal.Verdict
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if v.Status != halal.Gap {
		t.Fatalf("no certificate read %s", v.Status)
	}
	rec = call(t, h, "GET", "/api/bundle.csv?market=Oman&products="+p.ID+"&ship=2027-01-10", "")
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "halal-bundle-oman-2027-01-10.csv") || !strings.Contains(rec.Body.String(), "INCOMPLETE") {
		t.Fatalf("%s\n%s", cd, rec.Body.String())
	}
	if rec := call(t, h, "GET", "/api/reminders.ics", ""); !strings.Contains(rec.Body.String(), "BEGIN:VCALENDAR") {
		t.Fatal("ics")
	}
	if rec := call(t, h, "POST", "/api/market/confirm?name=Oman", ""); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := call(t, h, "DELETE", "/api/record?kind=market&id=Oman", ""); rec.Code != 400 {
		t.Fatal("market in use deleted")
	}

	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *halal.Register) {
		m, _ := r.Market("Oman")
		if len(r.Products) != 1 || r.Settings.Tiers[0] != 90 || m.ConfirmedOn.Zero() || len(r.Markets) != 35 {
			t.Fatalf("after restart: %+v", r.Settings)
		}
	})
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}
}

// Review: "null", "{}" or another tool's JSON opened as a new register, and
// the first save then wrote over the other program's file.
func TestForeignJSONFileIsRefusedAndLeftAlone(t *testing.T) {
	for name, body := range map[string]string{
		"null":         "null",
		"empty object": "{}",
		"array":        "[]",
		"other tool":   `{"format":"peza-boi-incentive-tracker-v1","certificates":[],"sales":[{"seq":1}]}`,
		"bad home":     `{"settings":{"home":"XX"},"certifiers":[],"products":[],"certificates":[],"markets":[]}`,
	} {
		path := filepath.Join(t.TempDir(), "data.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s file opened as a register", name)
		}
		if raw, _ := os.ReadFile(path); string(raw) != body {
			t.Errorf("%s file was changed", name)
		}
	}
}

// Review: a cross-site form post could tick "I have checked these rules" for
// a market, and a renamed host could read the whole register.
func TestCrossSiteWritesAndForeignHostsRefused(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	h := NewServer(store, ui, "127.0.0.1:20465")
	req := httptest.NewRequest("POST", "http://127.0.0.1:20465/api/market/confirm?name=Oman", strings.NewReader("x=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("form post answered %d", rec.Code)
	}
	store.Read(func(r *halal.Register) {
		if m, _ := r.Market("Oman"); !m.ConfirmedOn.Zero() {
			t.Fatal("a form post confirmed a market")
		}
	})
	req = httptest.NewRequest("GET", "http://evil.example:20465/api/state", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign host answered %d", rec.Code)
	}
}

// Review: after a certificate was corrected, the earlier "Your records line
// up" verdict stayed on the ship tab until the check was run again.
func TestUIClearsAnswersWhenRecordsChange(t *testing.T) {
	js, _ := webFiles.ReadFile("web/assets/app.js")
	if !strings.Contains(string(js), `clear(byId("s-answer")); clear(byId("b-body"));`) {
		t.Error("load() leaves the previous verdict and bundle on screen")
	}
}
