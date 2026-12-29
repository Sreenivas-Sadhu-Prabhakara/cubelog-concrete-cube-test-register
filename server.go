package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cubelog-concrete-cube-test-register/internal/cube"
)

const maxBodyBytes = 1 << 20

// Server is the local interface and its JSON API over one Store. Every
// figure arrives as text and is parsed here, by one parser, so the page can
// never send a float the server then trusts.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
	hosts map[string]bool
}

// NewServer builds the router. listenHost is the host the server was told to
// listen on; requests naming any other host are refused (DNS rebinding).
func NewServer(store *Store, ui fs.FS, listenHost string) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now,
		hosts: map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true, listenHost: true}}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/log", s.handleLog)
	s.mux.HandleFunc("POST /api/set", s.handleSet)
	s.mux.HandleFunc("POST /api/correct-set", s.handleSet)
	s.mux.HandleFunc("POST /api/result", s.handleResult)
	s.mux.HandleFunc("POST /api/correct-result", s.handleResult)
	s.mux.HandleFunc("POST /api/void", s.handleVoid)
	s.mux.HandleFunc("POST /api/rules", s.handleRules)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	host := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		host = h
	}
	if !s.hosts[strings.Trim(host, "[]")] {
		writeError(w, http.StatusForbidden, fmt.Errorf("host %q is not this tool's address", r.Host))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// A page on another site cannot send JSON here without a preflight
		// this server never answers, and cannot fake the Origin header.
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send application/json"))
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host && o != "https://"+r.Host {
			writeError(w, http.StatusForbidden, fmt.Errorf("origin %q is not this tool", o))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

type stateResponse struct {
	Today    cube.Date                         `json:"today"`
	DataFile string                            `json:"dataFile"`
	Chain    cube.Chain                        `json:"chain"`
	Problem  string                            `json:"problem,omitempty"`
	Rules    map[cube.Standard]cube.RulesState `json:"rules"`
	Defaults map[cube.Standard]cube.Rules      `json:"defaults"`
	Sets     []cube.SetView                    `json:"sets"`
	Board    []cube.BoardRow                   `json:"board"`
	Batches  []cube.Batch                      `json:"batches"`
	Series   []cube.Series                     `json:"series"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := cube.Today()
	out := stateResponse{Today: today, DataFile: s.store.Path(), Rules: map[cube.Standard]cube.RulesState{},
		Defaults: map[cube.Standard]cube.Rules{cube.IS456: cube.DefaultRules(cube.IS456), cube.ACI318: cube.DefaultRules(cube.ACI318)},
		Sets:     []cube.SetView{}, Board: []cube.BoardRow{}, Batches: []cube.Batch{}, Series: []cube.Series{}}
	s.store.Read(func(reg *cube.Register) {
		out.Chain = cube.ChainOf(reg)
		st, err := reg.Replay()
		if err != nil {
			out.Problem = err.Error()
			return
		}
		for _, std := range []cube.Standard{cube.IS456, cube.ACI318} {
			out.Rules[std] = st.RulesFor(std)
		}
		sets := st.SortedSets()
		for i := len(sets) - 1; i >= 0; i-- { // newest casting first
			out.Sets = append(out.Sets, st.View(sets[i], today))
		}
		out.Board = st.Board(today)
		out.Batches = st.Batches(today)
		out.Series = st.AllSeries(today)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	key := cube.Key(r.URL.Query().Get("batch"))
	today := cube.Today()
	var rep cube.Report
	var err error
	s.store.Read(func(reg *cube.Register) {
		st, e := reg.Replay()
		if e != nil {
			err = e
			return
		}
		b, ok := st.Judge(key, today)
		if !ok {
			err = fmt.Errorf("no batch %q is in the register", r.URL.Query().Get("batch"))
			return
		}
		rep = cube.NewReport(b, cube.ChainOf(reg), today, s.now())
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleLog(w http.ResponseWriter, r *http.Request) {
	var out struct {
		Chain   cube.Chain   `json:"chain"`
		Entries []cube.Entry `json:"entries"`
	}
	s.store.Read(func(reg *cube.Register) {
		out.Chain = cube.ChainOf(reg)
		out.Entries = append([]cube.Entry{}, reg.Entries...)
	})
	writeJSON(w, http.StatusOK, out)
}

type setRequest struct {
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
	ID         string `json:"id"`
	Batch      string `json:"batch"`
	Location   string `json:"location"`
	Standard   string `json:"standard"`
	Grade      string `json:"grade"`
	Mix        string `json:"mix"`
	Cast       string `json:"cast"`
	Size       string `json:"size"`
	Note       string `json:"note"`
}

func (s *Server) handleSet(w http.ResponseWriter, r *http.Request) {
	var in setRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	std, err := cube.ParseStandard(in.Standard)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	grade, err := cube.ParseGrade(in.Grade, std)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cast, err := cube.ParseDate(in.Cast, "casting date")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	size, err := cube.ParseScaled(in.Size, 0, "specimen size (mm)")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	shape := "cube"
	if std == cube.ACI318 {
		shape = "cylinder"
	}
	set := cube.Set{ID: in.ID, Batch: in.Batch, Location: in.Location, Standard: std, Grade: grade, Mix: in.Mix,
		Cast: cast, Shape: shape, Size: int(size), Note: in.Note}
	e := cube.Entry{Kind: cube.KindSet, Set: &set}
	if strings.HasSuffix(r.URL.Path, "correct-set") {
		e.Kind, e.Supersedes, e.Reason = cube.KindCorrectSet, in.Supersedes, in.Reason
	}
	s.append(w, e)
}

type resultRequest struct {
	Supersedes int      `json:"supersedes"`
	Reason     string   `json:"reason"`
	Set        string   `json:"set"`
	Age        int      `json:"age"`
	Tested     string   `json:"tested"`
	Loads      []string `json:"loads"`
	By         string   `json:"by"`
	Note       string   `json:"note"`
}

func (s *Server) handleResult(w http.ResponseWriter, r *http.Request) {
	var in resultRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tested, err := cube.ParseDate(in.Tested, "test date")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var loads []int64
	for i, raw := range in.Loads {
		if strings.TrimSpace(raw) == "" {
			continue // a blank box is a specimen not crushed, not a zero
		}
		n, err := cube.ParseLoadKN(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("specimen %d: %w", i+1, err))
			return
		}
		loads = append(loads, n)
	}
	res := cube.Result{Set: in.Set, Age: in.Age, Tested: tested, Loads: loads, By: in.By, Note: in.Note}
	e := cube.Entry{Kind: cube.KindResult, Result: &res}
	if strings.HasSuffix(r.URL.Path, "correct-result") {
		e.Kind, e.Supersedes, e.Reason = cube.KindCorrectResult, in.Supersedes, in.Reason
	}
	s.append(w, e)
}

func (s *Server) handleVoid(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Set    string `json:"set"`
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.append(w, cube.Entry{Kind: cube.KindVoid, VoidSet: in.Set, Reason: in.Reason})
}

type bandForm struct {
	FromFck     string `json:"fromFck"`
	MeanMargin  string `json:"meanMargin"`
	SDFactor    string `json:"sdFactor"`
	IndivMargin string `json:"indivMargin"`
	IndivPct    string `json:"indivPct"`
}

type sdForm struct {
	UpToFck string `json:"upToFck"`
	SD      string `json:"sd"`
}

type rulesRequest struct {
	Standard     string     `json:"standard"`
	GroupSize    string     `json:"groupSize"`
	Rolling      bool       `json:"rolling"`
	Bands        []bandForm `json:"bands"`
	SDRound      string     `json:"sdRound"`
	EstablishedN string     `json:"establishedN"`
	AssumedSD    []sdForm   `json:"assumedSD"`
	VariationPct string     `json:"variationPct"`
	MinSpecimens string     `json:"minSpecimens"`
	MinSmall     string     `json:"minSmall"`
	SmallUnder   string     `json:"smallUnder"`
	AgeEarly     string     `json:"ageEarly"`
	AgeLate      string     `json:"ageLate"`
	SmallLot     *struct {
		MeanMargin  string `json:"meanMargin"`
		IndivMargin string `json:"indivMargin"`
	} `json:"smallLot"`
	Confirm   bool   `json:"confirm"`
	By        string `json:"by"`
	On        string `json:"on"`
	Reference string `json:"reference"`
}

// figures parses a run of named text fields, stopping at the first bad one.
type figures struct{ err error }

func (f *figures) scaled(raw string, dec int, what string) int64 {
	if f.err != nil {
		return 0
	}
	v, err := cube.ParseScaled(raw, dec, what)
	f.err = err
	return v
}

func (f *figures) whole(raw, what string) int { return int(f.scaled(raw, 0, what)) }

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	var in rulesRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	std, err := cube.ParseStandard(in.Standard)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	f := &figures{}
	rules := cube.Rules{Standard: std, Rolling: in.Rolling,
		GroupSize: f.whole(in.GroupSize, "group size"), SDRound: f.scaled(in.SDRound, 2, "SD rounding step"),
		EstablishedN: f.whole(in.EstablishedN, "results for an established SD"), VariationPct: f.scaled(in.VariationPct, 0, "specimen variation %"),
		MinSpecimens: f.whole(in.MinSpecimens, "minimum specimens"), MinSmall: f.whole(in.MinSmall, "minimum specimens, small size"),
		SmallUnder: f.whole(in.SmallUnder, "small size under (mm)"), AgeEarly: f.whole(in.AgeEarly, "days early"), AgeLate: f.whole(in.AgeLate, "days late"),
		Bands: []cube.Band{}, AssumedSD: []cube.SDStep{}}
	for i, b := range in.Bands {
		n := fmt.Sprintf("band %d ", i+1)
		rules.Bands = append(rules.Bands, cube.Band{FromFck: f.scaled(b.FromFck, 2, n+"from grade"), MeanMargin: f.scaled(b.MeanMargin, 2, n+"mean margin"),
			SDFactor: f.scaled(b.SDFactor, 3, n+"SD factor"), IndivMargin: f.scaled(b.IndivMargin, 2, n+"individual margin"), IndivPct: f.scaled(b.IndivPct, 0, n+"individual %")})
	}
	for i, a := range in.AssumedSD {
		n := fmt.Sprintf("assumed SD row %d ", i+1)
		rules.AssumedSD = append(rules.AssumedSD, cube.SDStep{UpToFck: f.scaled(a.UpToFck, 2, n+"up to grade"), SD: f.scaled(a.SD, 2, n+"SD")})
	}
	if in.SmallLot != nil {
		rules.SmallLot = &cube.SmallLot{MeanMargin: f.scaled(in.SmallLot.MeanMargin, 2, "small-lot mean margin"), IndivMargin: f.scaled(in.SmallLot.IndivMargin, 2, "small-lot individual margin")}
	}
	if in.Confirm {
		on, err := cube.ParseDate(in.On, "confirmation date")
		if err != nil && f.err == nil {
			f.err = err
		}
		rules.Confirmed = &cube.Confirmation{By: strings.TrimSpace(in.By), On: on, Reference: strings.TrimSpace(in.Reference)}
	}
	if f.err != nil {
		writeError(w, http.StatusBadRequest, f.err)
		return
	}
	s.append(w, cube.Entry{Kind: cube.KindRules, Rules: &rules})
}

func (s *Server) append(w http.ResponseWriter, e cube.Entry) {
	saved, err := s.store.Append(e, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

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
