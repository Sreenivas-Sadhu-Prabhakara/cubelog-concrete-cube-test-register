package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/cubelog-concrete-cube-test-register/internal/cube"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reg-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	return NewServer(store, ui, "127.0.0.1"), path
}

func call(t *testing.T, s *Server, method, path, body string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:20725"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func castDaysAgo(n int) string { return cube.Today().AddDays(-n).String() }

func TestRegisterRecordJudgeThroughTheAPI(t *testing.T) {
	s, path := newTestServer(t)
	loads := map[string][]string{"A": {"680", "700", "720"}, "B": {"650", "660", "670"}, "C": {"600", "610", "620"}, "D": {"700", "720", "740"}}
	for i, id := range []string{"A", "B", "C", "D"} {
		cast := castDaysAgo(40 - i)
		w, out := call(t, s, "POST", "/api/set", `{"id":"`+id+`","batch":"Slab L3","location":"bay `+id+`","standard":"IS456","grade":"M25","cast":"`+cast+`","size":"150"}`, nil)
		if w.Code != 200 {
			t.Fatalf("set %s: %d %v", id, w.Code, out)
		}
		tested := cube.Date(cast).AddDays(28).String()
		b, _ := json.Marshal(map[string]any{"set": id, "age": 28, "tested": tested, "loads": append(loads[id], ""), "by": "lab"})
		if w, out := call(t, s, "POST", "/api/result", string(b), nil); w.Code != 200 {
			t.Fatalf("result %s: %d %v", id, w.Code, out)
		}
	}
	w, out := call(t, s, "GET", "/api/report?batch=slab-l3", "", nil)
	if w.Code != 200 {
		t.Fatalf("report %d %v", w.Code, out)
	}
	v := out["batch"].(map[string]any)["verdict"].(map[string]any)
	if v["status"] != "meets" || v["unconfirmed"] != true || !strings.HasPrefix(v["headline"].(string), "DRAFT") {
		t.Errorf("verdict %v", v)
	}
	// It survives a restart.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(r *cube.Register) {
		if len(r.Entries) != 8 || cube.Verify(r.Entries) != nil {
			t.Errorf("reopened: %d entries", len(r.Entries))
		}
	})
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}
}

func TestBadNumbersAreRefusedWithWhatWasTyped(t *testing.T) {
	s, _ := newTestServer(t)
	call(t, s, "POST", "/api/set", `{"id":"A","batch":"B","location":"x","standard":"IS456","grade":"M25","cast":"`+castDaysAgo(30)+`","size":"150"}`, nil)
	w, out := call(t, s, "POST", "/api/result", `{"set":"A","age":28,"tested":"`+castDaysAgo(2)+`","loads":["700","1,5","700"],"by":"lab"}`, nil)
	if w.Code != 400 || !strings.Contains(out["error"].(string), `"1,5"`) || !strings.Contains(out["error"].(string), "specimen 2") {
		t.Errorf("%d %v", w.Code, out)
	}
	w, out = call(t, s, "POST", "/api/set", `{"id":"Z","batch":"B","location":"x","standard":"IS456","grade":"M25","cast":"`+castDaysAgo(3)+`","size":"15,0"}`, nil)
	if w.Code != 400 {
		t.Errorf("size 15,0 accepted: %v", out)
	}
	w, _ = call(t, s, "POST", "/api/set", `{"id":"Y","batch":"B","location":"x","standard":"ASTM","grade":"25","cast":"`+castDaysAgo(3)+`","size":"150"}`, nil)
	if w.Code != 400 {
		t.Error("an unknown standard was accepted")
	}
	w, _ = call(t, s, "POST", "/api/set", `{"id":"Y","batch":"B","location":"x","standard":"IS456","grade":"25","cast":"`+castDaysAgo(3)+`","size":"150","extra":1}`, nil)
	if w.Code != 400 {
		t.Error("an unknown field was accepted")
	}
}

func TestRulesSaveAndConfirmThroughTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	body := `{"standard":"IS456","groupSize":"4","rolling":false,"sdRound":"0.50","establishedN":"30","variationPct":"15","minSpecimens":"3","minSmall":"3","smallUnder":"0","ageEarly":"0","ageLate":"0",
	 "bands":[{"fromFck":"15.00","meanMargin":"3.00","sdFactor":"0.825","indivMargin":"3.00","indivPct":"0"},{"fromFck":"20.00","meanMargin":"4.00","sdFactor":"0.825","indivMargin":"4.00","indivPct":"0"}],
	 "assumedSD":[{"upToFck":"15.00","sd":"3.50"},{"upToFck":"25.00","sd":"4.00"},{"upToFck":"50.00","sd":"5.00"}],
	 "smallLot":{"meanMargin":"4.00","indivMargin":"2.00"},"confirm":true,"by":"R. Iyer","on":"` + cube.Today().String() + `","reference":"BIS copy with all amendments"}`
	if w, out := call(t, s, "POST", "/api/rules", body, nil); w.Code != 200 {
		t.Fatalf("%d %v", w.Code, out)
	}
	_, st := call(t, s, "GET", "/api/state", "", nil)
	rules := st["rules"].(map[string]any)["IS456"].(map[string]any)["rules"].(map[string]any)
	if rules["confirmed"] == nil || rules["bands"].([]any)[1].(map[string]any)["meanMargin"].(float64) != 400 {
		t.Errorf("%v", rules)
	}
	bad := strings.Replace(body, `"0.825"`, `"0,825"`, 1)
	if w, _ := call(t, s, "POST", "/api/rules", bad, nil); w.Code != 400 {
		t.Error("a decimal comma in the SD factor was accepted")
	}
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	s, _ := newTestServer(t)
	body := `{"id":"A","batch":"B","location":"x","standard":"IS456","grade":"M25","cast":"` + castDaysAgo(3) + `","size":"150"}`
	req := httptest.NewRequest("POST", "http://127.0.0.1:20725/api/set", strings.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a text/plain post got %d", w.Code)
	}
	if w, _ := call(t, s, "POST", "/api/set", body, map[string]string{"Origin": "http://evil.example"}); w.Code != http.StatusForbidden {
		t.Errorf("a foreign origin got %d", w.Code)
	}
	req = httptest.NewRequest("GET", "http://attacker.example:20725/api/state", nil)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("a rebinding host got %d", w.Code)
	}
	if w, _ := call(t, s, "POST", "/api/set", body, map[string]string{"Origin": "http://127.0.0.1:20725"}); w.Code != 200 {
		t.Errorf("the tool's own page was refused: %d", w.Code)
	}
}

func TestServesThePage(t *testing.T) {
	s, _ := newTestServer(t)
	w, _ := call(t, s, "GET", "/", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Concrete cube test register") {
		t.Errorf("index: %d", w.Code)
	}
}
