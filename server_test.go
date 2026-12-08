package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/bir-alphalist-dat-generator-1604/internal/alphalist"
)

func testServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path, defaultProfile())
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<title>ok</title>")}}
	return NewServer(store, ui), path
}

func post(t *testing.T, s *Server, path string, req Request) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(req)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
	return rec
}

func goodRequest() Request {
	return Request{
		Profile: Profile{Agent: AgentJSON{TIN: "111-222-333", Branch: "0", RDO: "050", Name: "Sari Sari Ventures Inc", Year: 2025}},
		Form:    "1604-E",
		CSV:     alphalist.Template(alphalist.Form1604E),
	}
}

func TestCheckAndDownload(t *testing.T) {
	s, dataPath := testServer(t)
	rec := post(t, s, "/api/check", goodRequest())
	if rec.Code != http.StatusOK {
		t.Fatalf("check: %d %s", rec.Code, rec.Body)
	}
	var got struct {
		Result alphalist.Result `json:"result"`
		DAT    string           `json:"dat"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result.Errors != 0 || !strings.HasPrefix(got.DAT, "H1604E,111222333,0000,12/31/2025,050,") {
		t.Errorf("check result %+v dat %q", got.Result.Issues, got.DAT)
	}
	saved, err := os.ReadFile(dataPath)
	if err != nil || !strings.Contains(string(saved), "111-222-333") || strings.Contains(string(saved), "ACME") {
		t.Errorf("profile should hold the agent and never the rows: %s %v", saved, err)
	}

	rec = post(t, s, "/api/dat", goodRequest())
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), "111222333000012312025"+"1604E.DAT") {
		t.Fatalf("dat: %d %v", rec.Code, rec.Header())
	}
	if !strings.HasSuffix(rec.Body.String(), "\r\n") || strings.Count(rec.Body.String(), "\r\n") != 3 {
		t.Errorf("dat body %q", rec.Body)
	}
}

func TestDATRefusedWithErrors(t *testing.T) {
	s, _ := testServer(t)
	req := goodRequest()
	req.Agent.TIN = "12"
	if rec := post(t, s, "/api/dat", req); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("dat with a bad TIN: %d", rec.Code)
	}
	req = goodRequest()
	req.Form = "2316"
	if rec := post(t, s, "/api/check", req); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad form: %d", rec.Code)
	}
	req = goodRequest()
	req.Ceiling = "-5"
	if rec := post(t, s, "/api/check", req); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad ceiling: %d", rec.Code)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/check", strings.NewReader("{")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", rec.Code)
	}
}

func TestTemplateAndState(t *testing.T) {
	s, _ := testServer(t)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/template?form=1604C", nil))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "schedule,tin,branch,last_name") {
		t.Errorf("template: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"thirteenthMonthCeiling":"90000.00"`) {
		t.Errorf("state: %d %s", rec.Code, rec.Body)
	}
}

func TestGenerateCommand(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "payroll.csv")
	if err := os.WriteFile(in, []byte(alphalist.Template(alphalist.Form1604C)), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	code, err := generate([]string{"-form", "1604C", "-csv", in, "-out", dir, "-tin", "111222333", "-rdo", "50", "-name", "Sari Sari", "-year", "2025"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("generate: %d %v\n%s", code, err, out.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, "111222333000012312025"+"1604C.DAT"))
	if err != nil || !strings.HasPrefix(string(raw), "H1604C,") {
		t.Errorf("file: %q %v", raw, err)
	}
	out.Reset()
	code, _ = generate([]string{"-form", "1604C", "-csv", in, "-out", dir, "-tin", "1", "-name", "X", "-year", "2025"}, &out)
	if code != 1 || !strings.Contains(out.String(), "no file written") {
		t.Errorf("bad TIN: %d %s", code, out.String())
	}
}
