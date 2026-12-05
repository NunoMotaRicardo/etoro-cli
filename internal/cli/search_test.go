package cli

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Shape follows eToro's public OpenAPI v1.441.0; all values are fake.
const searchV2JSON = `{"results":[
 {"instrumentId":1001,"displayName":"Apple Inc","type":"Stocks","symbol":"AAPL","exchangeId":4,"multiplier":1,"image":{"url":"x"}},
 {"instrumentId":3003,"displayName":"Apple Hospitality","type":"Stocks","symbol":"APLE","exchangeId":5}]}`

func searchHandler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v2/market-data/instruments/search":
		fmt.Fprint(w, searchV2JSON)
	case "/api/v1/market-data/search":
		fmt.Fprint(w, `{"items":[{"instrumentId":1001,"internalSymbolFull":"AAPL","displayname":"Apple Inc"},{"instrumentId":9,"internalSymbolFull":"AAPL.X","displayname":"other"}]}`)
	default:
		baseHandler(w, r)
	}
}

func header(out string) string {
	return strings.Join(strings.Fields(strings.Split(out, "\n")[0]), " ")
}

func TestSearchFreeTextUsesV2(t *testing.T) {
	h := newHarness(t, "demo", searchHandler)
	if c := h.run("search", "apple", "inc"); c != 0 {
		t.Fatalf("exit %d %s", c, h.err.String())
	}
	if len(h.reqs) != 1 || h.reqs[0] != "GET /api/v2/market-data/instruments/search?query=apple+inc&limit=10" {
		t.Fatalf("requests %v", h.reqs)
	}
	lines := strings.Split(strings.TrimSpace(h.out.String()), "\n")
	if len(lines) != 3 || header(h.out.String()) != "id symbol name type exchangeId" ||
		strings.Join(strings.Fields(lines[1]), " ") != "1001 AAPL Apple Inc Stocks 4" {
		t.Fatalf("output:\n%s", h.out.String())
	}
	// Free-text results never feed the cache that trades resolve from.
	for _, sym := range []string{"AAPL", "APLE"} {
		if in, ok := h.app.symbols().Lookup(sym); ok {
			t.Fatalf("free-text result cached: %+v", in)
		}
	}
}

func TestTradeRefusesAmbiguousSymbol(t *testing.T) {
	h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/market-data/search":
			fmt.Fprint(w, `{"items":[]}`)
		case "/api/v2/market-data/instruments/search":
			fmt.Fprint(w, `{"results":[{"instrumentId":11,"symbol":"DUP","displayName":"One"},{"instrumentId":22,"symbol":"dup","displayName":"Two"}]}`)
		default:
			baseHandler(w, r)
		}
	})
	for _, args := range [][]string{
		{"trade", "open", "DUP", "--buy", "--amount", "100", "--yes"},
		{"order", "limit", "DUP", "--buy", "--rate", "5", "--amount", "100", "--yes"},
	} {
		c := h.run(args...)
		msg := h.err.String()
		if c != ExitError || !strings.Contains(msg, "ambiguous") || !strings.Contains(msg, "11") || !strings.Contains(msg, "22") {
			t.Fatalf("%v: exit %d %s", args, c, msg)
		}
	}
	if h.posts != 0 {
		t.Fatalf("trade sent for an ambiguous symbol: %v", h.reqs)
	}
}

func TestSearchLimit(t *testing.T) {
	h := newHarness(t, "demo", searchHandler)
	if c := h.run("search", "apple", "--limit", "50"); c != 0 || !strings.HasSuffix(h.reqs[0], "&limit=50") {
		t.Fatalf("%d %v %s", c, h.reqs, h.err.String())
	}
	before := len(h.reqs)
	if c := h.run("search", "apple", "--limit", "51"); c != ExitUsage || !strings.Contains(h.err.String(), "50") || len(h.reqs) != before {
		t.Fatalf("%d %v %s", c, h.reqs, h.err.String())
	}
	// The cap belongs to the free-text route only.
	if c := h.run("search", "aapl", "--exact", "--limit", "51"); c != 0 {
		t.Fatalf("%d %s", c, h.err.String())
	}
}

func TestSearchExact(t *testing.T) {
	h := newHarness(t, "demo", searchHandler)
	if c := h.run("search", "aapl", "--exact"); c != 0 {
		t.Fatalf("exit %d %s", c, h.err.String())
	}
	want := "GET /api/v1/market-data/search?fields=instrumentId,internalSymbolFull,displayname&internalSymbolFull=AAPL&pageSize=10"
	if len(h.reqs) != 1 || h.reqs[0] != want {
		t.Fatalf("requests %v", h.reqs)
	}
	out := h.out.String()
	if header(out) != "id symbol name" || !strings.Contains(out, "1001") || strings.Contains(out, "AAPL.X") {
		t.Fatalf("output:\n%s", out)
	}
	if in, ok := h.app.symbols().Lookup("AAPL"); !ok || in.ID != 1001 {
		t.Fatalf("exact result not cached: %+v %v", in, ok)
	}
}

func TestSearchPageFlagRemoved(t *testing.T) {
	h := newHarness(t, "demo", searchHandler)
	if c := h.run("search", "apple", "--page", "2"); c != ExitUsage || len(h.reqs) != 0 {
		t.Fatalf("%d %v %s", c, h.reqs, h.err.String())
	}
}
