package main

import (
	"encoding/json"
	"fmt"
	sc "github.com/affan226655-jpg/MSL-Explorer/scan40"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestReadOnly40(t *testing.T) {
	dir := t.TempDir()
	s := &server{dir: dir, network: strings.Repeat("f", 64)}
	x := sc.Snapshot{Network: s.network, Pin: strings.Repeat("a", 64), Root: strings.Repeat("0", 64)}
	for n := 1; n <= 3; n++ {
		b := sc.Block{Height: int64(n), Hash: fmt.Sprintf("%064x", n), Time: time.Now()}
		if n > 1 {
			b.Parent = x.Tip().Hash
		}
		x.Blocks = append(x.Blocks, b)
	}
	x.Blocks[1].Count = 1
	a := "p5" + strings.Repeat("x", 43)
	tx := sc.Tx{Height: 2, Hash: strings.Repeat("b", 64), Payment: strings.Repeat("c", 64), From: a, Amount: "9007199254740993", Result: "confirmed"}
	x.Registry = []sc.Asset{{Contract: "0x" + strings.Repeat("e", 40), Symbol: "EXR"}}
	x.Runtimes = map[string]string{"0x" + strings.Repeat("e", 40): "0x6000"}
	x.Accounts = []sc.Address{{Address: a, Balance: tx.Amount}}
	x.Transactions = []sc.Tx{tx}
	data, _ := json.Marshal(x)
	os.WriteFile(dir+"/index.json", data, 0600)
	os.WriteFile(dir+"/status.json", []byte(`"synced"`), 0600)
	s.refresh()
	if s.current.Load().health != "synced" {
		t.Fatal("refresh")
	}
	os.Remove(dir + "/index.json")
	s.refresh()
	check := func(method, path string, code int, substr string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(method, "/v1/"+path, nil))
		if w.Code != code || !strings.Contains(w.Body.String(), substr) {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	check("GET", "status", 200, `"status":"stale"`)
	check("GET", "blocks?limit=2", 200, `"next_cursor":"2"`)
	check("GET", "blocks?cursor=2", 200, `"Height":1`)
	check("GET", "registry", 200, "EXR")
	check("GET", "registry/0x"+strings.Repeat("e", 40), 200, "EXR")
	check("GET", "blocks/2", 200, tx.Amount)
	check("GET", "search?q=0x"+strings.Repeat("e", 40), 200, "0x6000")
	check("GET", "search?q=0x"+tx.Hash, 200, tx.Payment)
	check("GET", "search?q="+a, 200, tx.Amount)
	check("GET", "search?q="+strings.ToUpper(tx.Payment), 200, tx.Hash)
	check("GET", "transactions/"+tx.Hash, 200, tx.Payment)
	check("GET", "blocks/999", 404, "")
	check("GET", "blocks?limit=101", 400, "")
	check("GET", "search?q=http://example.org", 400, "")
	check("POST", "blocks", 405, "")
	limited := false
	for range 260 {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/v1/status", nil))
		if w.Code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("missing rate limit")
	}
}

// Deliberately remove all storage after loading. Any HTTP transport use fails.
type forbiddenTransport struct{ t *testing.T }

func (f forbiddenTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Fatal("outbound HTTP")
	return nil, sc.Invalid
}
func TestDisconnectedRead40(t *testing.T) {
	path := os.Getenv("SCAN40_TEST_INDEX")
	if path == "" {
		t.Skip("set SCAN40_TEST_INDEX to a generated archive")
	}
	i, e := sc.Read(path)
	if e != nil {
		t.Fatal(e)
	}
	s := &server{dir: t.TempDir(), network: i.Network}
	b, _ := os.ReadFile(path)
	os.WriteFile(s.dir+"/index.json", b, 0600)
	s.refresh()
	os.Remove(s.dir + "/index.json")
	s.refresh()
	prev := http.DefaultTransport
	http.DefaultTransport = forbiddenTransport{t}
	defer func() { http.DefaultTransport = prev }()
	targets := []string{"status", "search?q=10", "transactions/" + i.Transactions[0].Payment, "addresses/" + i.Accounts[0].Address, "blocks/140", "metrics", "validators", "search?q=unknown"}
	start := time.Now()
	for n := 0; n < 10000; n++ {
		r := httptest.NewRequest("GET", "/v1/"+targets[n%len(targets)], nil)
		r.RemoteAddr = fmt.Sprintf("192.0.2.%d:8080", n%100+1)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if n%len(targets) == 7 {
			if w.Code != 404 {
				t.Fatal(w.Code)
			}
		} else if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"stale"`) {
			t.Fatal(n, w.Code)
		}
	}
	t.Log("10000 handler requests with index offline", time.Since(start))
}
