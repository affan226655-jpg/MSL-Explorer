package main

import (
	"encoding/json"
	"fmt"
	sc "github.com/affan226655-jpg/MSL-Explorer/scan40"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// Export only small signed historical projections, never a live network.
func offline(path, dest string) error {
	i, e := sc.Read(path)
	if e != nil {
		return e
	}
	if !i.Archive || len(i.Blocks) > 500 || len(i.Accounts) > 500 || len(i.Transactions) > 500 {
		return sc.Invalid
	}
	v := &view{Index: i, health: "archive"}
	data := map[string]M{}
	add := func(k string) {
		for path := k; ; {
			r, _ := http.NewRequest("GET", "/v1/"+path, nil)
			m, status := query(v, r)
			if status != 200 {
				break
			}
			data[path] = m
			if m["next_cursor"] == nil {
				break
			}
			sep := "?"
			if strings.Contains(k, "?") {
				sep = "&"
			}
			path = k + sep + "cursor=" + fmt.Sprint(m["next_cursor"])
		}
	}
	for _, k := range []string{"status", "blocks", "transactions", "validators", "tokens/MSL", "search?q=MSL", "addresses"} {
		add(k)
	}
	for _, b := range i.Blocks {
		h := strconv.FormatInt(b.Height, 10)
		add("blocks/" + h)
		add("search?q=" + h)
		add("search?q=" + b.Hash)
	}
	for _, a := range i.Accounts {
		add("addresses/" + a.Address)
		add("search?q=" + a.Address)
	}
	for _, t := range i.Transactions {
		add("transactions/" + t.Hash)
		add("search?q=" + t.Hash)
		if t.Payment != "" {
			add("search?q=" + t.Payment)
		}
	}
	for _, a := range i.Validators {
		add("validators/" + a.ID)
		add("search?q=" + a.ID)
	}
	raw, e := json.Marshal(data)
	if e != nil {
		return e
	}
	get := func(k string) string { b, _ := web.ReadFile(k); return string(b) }
	page := strings.Replace(get("index.html"), `<link rel="stylesheet" href="scan.css">`, "<style>"+get("scan.css")+"</style>", 1)
	page = strings.Replace(page, `<script src="scan.js"></script>`, "<script>window.MSL_ARCHIVE="+string(raw)+"</script><script>"+get("scan.js")+"</script>", 1)
	f, e := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.WriteString(page)
	if e != nil {
		f.Close()
		return e
	}
	return f.Close()
}
