package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/bir-alphalist-dat-generator-1604/internal/alphalist"
)

// maxBodyBytes caps a request. A payroll CSV of several thousand employees is
// well inside it.
const maxBodyBytes = 16 << 20

// Server is the local web interface and its JSON API, same-origin only.
type Server struct {
	store *Store
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/template", s.handleTemplate)
	s.mux.HandleFunc("POST /api/check", s.handleCheck)
	s.mux.HandleFunc("POST /api/dat", s.handleDAT)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// Request is what the interface posts: the agent and settings as typed, the
// form, and the CSV text.
type Request struct {
	Profile
	Form string `json:"form"`
	CSV  string `json:"csv"`
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":  s.store.Profile(),
		"dataFile": s.store.Path(),
		"columns":  map[string][]string{"1604C": alphalist.Columns[alphalist.Form1604C], "1604E": alphalist.Columns[alphalist.Form1604E]},
		"amounts":  map[string][]string{"1604C": alphalist.EmployeeAmountNames, "1604E": alphalist.PayeeAmountNames},
	})
}

func (s *Server) handleTemplate(w http.ResponseWriter, r *http.Request) {
	form, err := alphalist.ParseForm(r.URL.Query().Get("form"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="alphalist-%s-template.csv"`, strings.ToLower(string(form))))
	fmt.Fprint(w, alphalist.Template(form))
}

// build decodes a request, remembers the agent details and runs the checks.
func (s *Server) build(w http.ResponseWriter, r *http.Request) (*alphalist.Result, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the request: %w", err))
		return nil, false
	}
	result, err := Generate(req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return nil, false
	}
	if err := s.store.Save(req.Profile); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return nil, false
	}
	return result, true
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	result, ok := s.build(w, r)
	if !ok {
		return
	}
	preview := ""
	if result.OK() {
		var b strings.Builder
		if err := alphalist.WriteDAT(&b, result); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		preview = b.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result, "dat": preview})
}

func (s *Server) handleDAT(w http.ResponseWriter, r *http.Request) {
	result, ok := s.build(w, r)
	if !ok {
		return
	}
	var b strings.Builder
	if err := alphalist.WriteDAT(&b, result); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, alphalist.ErrHasErrors) {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=us-ascii")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, result.FileName))
	fmt.Fprint(w, b.String())
}

// Generate turns a request into a checked alphalist. It is shared by the web
// API and the command line.
func Generate(req Request) (*alphalist.Result, error) {
	form, err := alphalist.ParseForm(req.Form)
	if err != nil {
		return nil, err
	}
	params := alphalist.DefaultParams()
	if req.BranchWidth != 0 {
		params.BranchWidth = req.BranchWidth
	}
	if req.DefaultSchedule != 0 {
		params.DefaultSchedule = req.DefaultSchedule
	}
	if strings.TrimSpace(req.Ceiling) != "" {
		c, err := alphalist.ParseAmount(req.Ceiling)
		if err != nil || c <= 0 {
			return nil, fmt.Errorf("13th month ceiling %q is not a positive amount", req.Ceiling)
		}
		params.ThirteenthMonthCeiling = c
	}
	a := req.Agent
	agent := alphalist.Agent{TIN: a.TIN, Branch: a.Branch, RDO: a.RDO, Name: a.Name, Year: a.Year}
	return alphalist.Build(form, agent, params, strings.NewReader(req.CSV))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
