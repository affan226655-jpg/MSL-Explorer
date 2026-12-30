// Standalone materialized read replica. No RPC, SQL, wallet or node dependencies.
package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	sc "github.com/affan226655-jpg/MSL-Explorer/scan40"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed index.html scan.js scan.css
var web embed.FS

type M = map[string]any
type view struct {
	*sc.Index
	health string
	file   os.FileInfo
}
type server struct {
	current      atomic.Pointer[view]
	dir, network string
	mu           sync.Mutex
	second       int64
	rates        map[string]int
	streams      chan struct{}
}

func (s *server) refresh() {
	old := s.current.Load()
	path := s.dir + "/index.json"
	fi, e := os.Stat(path)
	var v view
	if old != nil {
		v = *old
	}
	if e == nil && (old == nil || !os.SameFile(fi, old.file)) {
		var i *sc.Index
		i, e = sc.Read(path)
		if e == nil {
			if i.Network != s.network || old != nil && !i.Extends(old.Snapshot) {
				e = sc.Invalid
			} else {
				v.Index = i
				v.file = fi
			}
		}
	}
	if v.Index == nil {
		return
	}
	v.health = "stale"
	if e != nil {
		if e == sc.Invalid {
			v.health = "disputed"
		}
	} else if v.Archive {
		v.health = "archive"
	} else {
		p := s.dir + "/status.json"
		f, err := os.Stat(p)
		b, _ := os.ReadFile(p)
		if string(b) == `"disputed"` {
			v.health = "disputed"
		} else if err == nil && time.Since(f.ModTime()) < 15*time.Second && string(b) == `"synced"` && time.Since(v.Tip().Time) < 90*time.Second && time.Until(v.Tip().Time) < 5*time.Second {
			v.health = "synced"
		}
	}
	s.current.Store(&v)
}
func (v *view) meta() M {
	b := v.Tip()
	var chainID any
	if v.Network == "891403c3ba9438ab0b930019b60e2cc6fe152c1a2bba8d6839348611801d2ad5" {
		chainID = 91938236
	}
	return M{"chain_id": chainID, "network": v.Network, "pin": v.Pin, "indexed_height": b.Height, "finalized_height": b.Height, "hash": b.Hash, "state_root": v.Root, "as_of": b.Time, "status": v.health, "archive": v.Archive, "next_cursor": nil}
}
func metrics(v *view) M {
	last := len(v.Blocks) - 1
	start := max(0, last-100)
	sec := v.Tip().Time.Sub(v.Blocks[start].Time).Seconds()
	counts := []int{}
	n := 0
	for _, b := range v.Blocks[start+1:] {
		counts = append(counts, b.Count)
		n += b.Count
	}
	m := M{"counts": counts, "window_seconds": sec, "validators": len(v.Validators), "transactions": len(v.Transactions), "accounts": len(v.Accounts), "supply_raw": v.Supply}
	if sec > 0 && last > start {
		m["tps"] = float64(n) / sec
		m["interval"] = sec / float64(last-start)
	}
	return m
}
func page[T any](m M, a []T, offset, limit int) []T {
	end := max(0, len(a)-offset)
	start := max(0, end-limit)
	out := make([]T, 0, end-start)
	for n := end - 1; n >= start; n-- {
		out = append(out, a[n])
	}
	if start > 0 {
		m["next_cursor"] = strconv.Itoa(len(a) - start)
	}
	return out
}

var key = regexp.MustCompile("^[a-zA-Z0-9_-]{1,96}$")

func query(v *view, r *http.Request) (M, int) {
	q := r.URL.Query()
	offset, limit := 0, 20
	for k, a := range q {
		if len(a) != 1 || !key.MatchString(a[0]) {
			return nil, 400
		}
		switch k {
		case "q":
		case "limit", "cursor":
			n, e := strconv.Atoi(a[0])
			if e != nil || n < 0 || n > 1000000000 {
				return nil, 400
			}
			if k == "limit" {
				if n < 1 || n > 100 {
					return nil, 400
				}
				limit = n
			} else {
				offset = n
			}
		default:
			return nil, 400
		}
	}
	m := v.meta()
	kind, id, has := strings.Cut(strings.TrimPrefix(r.URL.Path, "/v1/"), "/")
	if has && !key.MatchString(id) {
		return nil, 400
	}
	if kind == "search" && !has {
		id = q.Get("q")
		if len(id) == 66 && strings.EqualFold(id[:2], "0x") {
			id = id[2:]
		}
		if id == "" {
			return nil, 400
		}
		switch {
		case v.Runtimes[strings.ToLower(id)] != "":
			kind = "contracts"
		case v.BlocksByID[strings.ToLower(id)].Height > 0:
			kind = "blocks"
		case v.ByHash[strings.ToLower(id)].Height > 0:
			kind = "transactions"
		case strings.EqualFold(id, "MSL"):
			kind = "tokens"
		case len(id) == 40:
			kind = "validators"
		default:
			kind = "addresses"
		}
	}
	m["kind"] = kind
	switch kind {
	case "contracts":
		code := v.Runtimes[strings.ToLower(id)]
		if code == "" {
			return nil, 404
		}
		m["data"] = M{"Contract": id, "Runtime": code}
	case "status", "metrics":
		if id != "" {
			return nil, 404
		}
		m["data"] = metrics(v)
	case "blocks":
		if id == "" {
			m["data"] = page(m, v.Blocks, offset, limit)
			break
		}
		b, ok := v.BlocksByID[strings.ToLower(id)]
		if !ok {
			return nil, 404
		}
		m["data"] = b
		if b.Height == v.Tip().Height {
			m["post_state_root"] = v.Root
		} else {
			m["post_state_root"] = v.Blocks[b.Height].PreviousStateRoot
		}
		m["transactions"] = page(m, v.ByBlock[b.Height], offset, limit)
	case "transactions":
		if id == "" {
			m["data"] = page(m, v.Transactions, offset, limit)
			break
		}
		t, ok := v.ByHash[strings.ToLower(id)]
		if !ok {
			return nil, 404
		}
		m["data"] = t
		m["block_hash"] = v.Blocks[t.Height-1].Hash
	case "addresses":
		if id == "" {
			m["data"] = page(m, v.Accounts, offset, limit)
			break
		}
		a, ok := v.Account[id]
		if !ok {
			return nil, 404
		}
		m["data"] = a
		m["transactions"] = page(m, v.ByAddress[id], offset, limit)
	case "validators":
		if id == "" {
			m["data"] = page(m, v.Validators, offset, limit)
			break
		}
		for _, a := range v.Validators {
			if a.ID == strings.ToLower(id) {
				m["data"] = a
				return m, 200
			}
		}
		return nil, 404
	case "registry":
		if id == "" {
			m["data"] = page(m, v.Registry, offset, limit)
			break
		}
		for _, asset := range v.Registry {
			if strings.EqualFold(asset.Contract, id) {
				m["data"] = asset
				return m, 200
			}
		}
		return nil, 404
	case "tokens":
		if !strings.EqualFold(id, "msl") {
			return nil, 404
		}
		m["data"] = M{"symbol": "MSL", "decimals": 8, "supply_raw": v.Supply, "price": nil}
		m["accounts"] = page(m, v.Accounts, offset, limit)
	default:
		return nil, 404
	}
	return m, 200
}
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		w.WriteHeader(429)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	ctl := http.NewResponseController(w)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	last := r.Header.Get("Last-Event-ID")
	for n := 0; n < 150; n++ {
		v := s.current.Load()
		id := fmt.Sprint(v.Tip().Height, "-", v.health)
		if last != id || n%5 == 0 {
			ctl.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if last != id {
				b, _ := json.Marshal(v.meta())
				fmt.Fprintf(w, "id: %s\nevent: block.finalized\ndata: %s\n\n", id, b)
				last = id
			} else {
				fmt.Fprint(w, ": heartbeat\n\n")
			}
			if ctl.Flush() != nil {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	if len(r.RequestURI) > 512 || r.ContentLength != 0 || r.URL.RawPath != "" {
		w.WriteHeader(400)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	s.mu.Lock()
	now := time.Now().Unix()
	if now != s.second {
		s.second = now
		s.rates = map[string]int{}
	}
	if len(s.rates) >= 8192 || s.rates[ip] >= 120 {
		s.mu.Unlock()
		w.WriteHeader(429)
		return
	}
	s.rates[ip]++
	s.mu.Unlock()
	switch r.URL.Path {
	case "/", "/scan.css", "/scan.js":
		http.FileServerFS(web).ServeHTTP(w, r)
		return
	}
	h.Set("Content-Type", "application/json")
	h.Set("Access-Control-Allow-Origin", "*")
	v := s.current.Load()
	if v == nil {
		w.WriteHeader(503)
		fmt.Fprint(w, `{"error":"Index unavailable"}`)
		return
	}
	if r.URL.Path == "/v1/events" && r.Method == "GET" {
		s.events(w, r)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/v1/") {
		w.WriteHeader(404)
		return
	}
	m, code := query(v, r)
	if code != 200 {
		m = M{"error": http.StatusText(code)}
	} else {
		h.Set("Cache-Control", "public, max-age=2")
	}
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(m)
}
func main() {
	if len(os.Args) == 4 && os.Args[1] == "export" {
		if err := offline(os.Args[2], os.Args[3]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) != 4 {
		log.Fatal("scan40 DIRECTORY NETWORK_HASH LISTEN_ADDRESS")
	}
	s := &server{dir: os.Args[1], network: os.Args[2], streams: make(chan struct{}, 256)}
	s.refresh()
	go func() {
		for range time.Tick(time.Second) {
			s.refresh()
		}
	}()
	srv := http.Server{Addr: os.Args[3], Handler: s, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(srv.ListenAndServe())
}
