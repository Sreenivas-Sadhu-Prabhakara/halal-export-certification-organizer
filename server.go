package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/halal-export-certification-organizer/internal/halal"
)

const maxBodyBytes = 1 << 20

// Server wires the embedded interface and the JSON API over one Store. All
// same-origin, loopback, no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	host  string // the address it listens on, also accepted as a Host header
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS, listenAddr string) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), host: listenAddr}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.state)
	s.mux.HandleFunc("GET /api/check", s.check)
	s.mux.HandleFunc("GET /api/matrix", s.matrix)
	s.mux.HandleFunc("GET /api/reminders", s.reminders)
	s.mux.HandleFunc("GET /api/reminders.ics", s.remindersICS)
	s.mux.HandleFunc("GET /api/bundle", s.bundle)
	s.mux.HandleFunc("GET /api/bundle.csv", s.bundleCSV)
	s.mux.HandleFunc("PUT /api/settings", s.putSettings)
	s.mux.HandleFunc("PUT /api/product", put(s, func(r *halal.Register, p halal.Product) (any, error) { return r.PutProduct(p) }))
	s.mux.HandleFunc("PUT /api/certifier", put(s, func(r *halal.Register, c halal.Certifier) (any, error) { return r.PutCertifier(c) }))
	s.mux.HandleFunc("PUT /api/certificate", put(s, func(r *halal.Register, c halal.Certificate) (any, error) { return r.PutCertificate(c) }))
	s.mux.HandleFunc("PUT /api/market", s.putMarket)
	s.mux.HandleFunc("POST /api/market/confirm", s.confirmMarket)
	s.mux.HandleFunc("DELETE /api/record", s.remove)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// A page on another site must not reach the register through a renamed host
	// (DNS rebinding) or a plain form post: a write must be JSON, which a
	// cross-site form cannot send without a preflight this server never answers.
	if !s.hostAllowed(r.Host) {
		writeError(w, http.StatusForbidden, fmt.Errorf("host %q is not this tool's address", r.Host))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead &&
		!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, fmt.Errorf("send JSON"))
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) hostAllowed(h string) bool {
	if h == s.host {
		return true
	}
	name, _, err := net.SplitHostPort(h)
	if err != nil {
		name = h
	}
	return name == "127.0.0.1" || name == "localhost" || name == "::1"
}

// ---------- reads ----------

type stateResponse struct {
	Today        halal.Date          `json:"today"`
	DataFile     string              `json:"dataFile"`
	Settings     halal.Settings      `json:"settings"`
	Certifiers   []halal.Certifier   `json:"certifiers"`
	Products     []halal.Product     `json:"products"`
	Certificates []halal.Certificate `json:"certificates"`
	Markets      []halal.Market      `json:"markets"`
	LookAlikes   [][2]string         `json:"lookAlikes"`
	DefaultTiers []int               `json:"defaultTiers"`
	Layout       string              `json:"layout"`
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	out := stateResponse{Today: halal.Today(), DataFile: s.store.Path(), DefaultTiers: halal.DefaultTiers(), Layout: halal.LayoutNote}
	s.store.Read(func(r *halal.Register) {
		out.Settings = r.Settings
		out.Certifiers = append([]halal.Certifier{}, r.Certifiers...)
		out.Products = append([]halal.Product{}, r.Products...)
		out.Certificates = append([]halal.Certificate{}, r.Certificates...)
		out.Markets = append([]halal.Market{}, r.Markets...)
		out.LookAlikes = append([][2]string{}, r.LookAlikes()...)
	})
	writeJSON(w, http.StatusOK, out)
}

// dates reads ship and arrive; ship is required unless optional is set, in
// which case an empty one is today, taken now rather than when the page loaded.
func dates(r *http.Request, shipKey string, optional bool) (halal.Date, halal.Date, error) {
	ship, err := halal.ParseDate(r.URL.Query().Get(shipKey))
	if err != nil {
		return ship, ship, err
	}
	if ship.Zero() {
		if !optional {
			return ship, ship, fmt.Errorf("type the date the shipment leaves")
		}
		ship = halal.Today()
	}
	arrive, err := halal.ParseDate(r.URL.Query().Get("arrive"))
	return ship, arrive, err
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	ship, arrive, err := dates(r, "ship", false)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var v halal.Verdict
	s.store.Read(func(reg *halal.Register) {
		v, err = reg.Evaluate(r.URL.Query().Get("product"), r.URL.Query().Get("market"), ship, arrive)
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) matrix(w http.ResponseWriter, r *http.Request) {
	asOf, _, err := dates(r, "asOf", true)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var rows []halal.Row
	s.store.Read(func(reg *halal.Register) { rows = reg.Matrix(asOf) })
	writeJSON(w, http.StatusOK, map[string]any{"asOf": asOf, "rows": rows})
}

func (s *Server) reminders(w http.ResponseWriter, r *http.Request) {
	asOf, _, err := dates(r, "asOf", true)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var rems []halal.Reminder
	var tiers []int
	s.store.Read(func(reg *halal.Register) { rems, tiers = reg.Reminders(asOf), reg.Settings.Tiers })
	writeJSON(w, http.StatusOK, map[string]any{"asOf": asOf, "tiers": tiers, "reminders": rems})
}

func (s *Server) remindersICS(w http.ResponseWriter, _ *http.Request) {
	today := halal.Today()
	var rems []halal.Reminder
	var tiers []int
	s.store.Read(func(reg *halal.Register) { rems, tiers = reg.Reminders(today), reg.Settings.Tiers })
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="halal-reminders.ics"`)
	_ = halal.WriteICS(w, rems, tiers, today)
}

func (s *Server) assemble(r *http.Request) (halal.Bundle, error) {
	ship, arrive, err := dates(r, "ship", false)
	if err != nil {
		return halal.Bundle{}, err
	}
	var ids []string
	for _, id := range strings.Split(r.URL.Query().Get("products"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	var b halal.Bundle
	s.store.Read(func(reg *halal.Register) { b, err = reg.Assemble(r.URL.Query().Get("market"), ids, ship, arrive) })
	return b, err
}

func (s *Server) bundle(w http.ResponseWriter, r *http.Request) {
	b, err := s.assemble(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

var unsafeName = regexp.MustCompile(`[^a-z0-9]+`)

func (s *Server) bundleCSV(w http.ResponseWriter, r *http.Request) {
	b, err := s.assemble(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The filename carries only the market and the date: no certificate or company identifiers.
	name := "halal-bundle-" + strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(b.Market), "-"), "-") + "-" + b.Ship.String() + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_ = halal.WriteBundleCSV(w, b)
}

// ---------- writes ----------

func put[T any](s *Server, fn func(*halal.Register, T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		if err := decodeBody(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		var saved any
		if err := s.store.Write(func(reg *halal.Register) error {
			var err error
			saved, err = fn(reg, in)
			return err
		}); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, saved)
	}
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in halal.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *halal.Register) error { return reg.PutSettings(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.state(w, r)
}

func (s *Server) putMarket(w http.ResponseWriter, r *http.Request) {
	var in halal.Market
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved halal.Market
	if err := s.store.Write(func(reg *halal.Register) error {
		var err error
		saved, err = reg.PutMarket(r.URL.Query().Get("original"), in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) confirmMarket(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if err := s.store.Write(func(reg *halal.Register) error { return reg.ConfirmMarket(name, halal.Today()) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"confirmed": name})
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := s.store.Write(func(reg *halal.Register) error { return reg.Remove(q.Get("kind"), q.Get("id")) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": q.Get("id")})
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
