package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// Shapes follow eToro's public OpenAPI v1.441.0; all values are fake.

// sent records the order POSTs and lookups a fake saw.
type sent struct {
	bodies  []map[string]any
	paths   []string
	ids     []string // x-request-id per POST
	lookups []string // referenceId per lookup
	lpath   string
}

func (s *sent) record(r *http.Request) {
	var b map[string]any
	_ = json.NewDecoder(r.Body).Decode(&b)
	s.bodies = append(s.bodies, b)
	s.paths = append(s.paths, r.URL.Path)
	s.ids = append(s.ids, r.Header.Get("x-request-id"))
}

func accepted(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, `{"token":"tk","orderId":4242,"referenceId":%q}`, r.Header.Get("x-request-id"))
}

func TestTradeOpenV2Body(t *testing.T) {
	cases := []struct {
		env  string
		args []string
		path string
		want map[string]any
	}{
		{"demo", []string{"trade", "open", "AAPL", "--buy", "--amount", "100", "--yes"}, "/api/v2/trading/execution/demo/orders",
			map[string]any{"action": "open", "transaction": "buy", "instrumentId": 1001.0, "orderType": "mkt", "leverage": 1.0, "amount": 100.0, "orderCurrency": "usd"}},
		{"real", []string{"trade", "open", "AAPL", "--sell", "--units", "3", "--leverage", "2", "--sl", "12", "--tp", "8", "--tsl", "--yes"}, "/api/v2/trading/execution/orders",
			map[string]any{"action": "open", "transaction": "sellShort", "instrumentId": 1001.0, "orderType": "mkt", "leverage": 2.0, "units": 3.0, "stopLossRate": 12.0, "takeProfitRate": 8.0, "stopLossType": "trailing"}},
		{"demo", []string{"trade", "open", "AAPL", "--buy", "--units", "1", "--sl", "5", "--yes"}, "/api/v2/trading/execution/demo/orders",
			map[string]any{"action": "open", "transaction": "buy", "instrumentId": 1001.0, "orderType": "mkt", "leverage": 1.0, "units": 1.0, "stopLossRate": 5.0}},
	}
	for _, tc := range cases {
		s := &sent{}
		h := newHarness(t, tc.env, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" {
				s.record(r)
				accepted(w, r)
				return
			}
			baseHandler(w, r)
		})
		if c := h.run(tc.args...); c != 0 {
			t.Fatalf("%v: exit %d %s", tc.args, c, h.err.String())
		}
		if len(s.paths) != 1 || s.paths[0] != tc.path || !reflect.DeepEqual(s.bodies[0], tc.want) {
			t.Fatalf("%v: %v %v", tc.args, s.paths, s.bodies)
		}
		out := h.out.String()
		for _, want := range []string{"accepted", "not yet executed", "4242", s.ids[0]} {
			if want == "" || !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in %s", tc.args, want, out)
			}
		}
	}
}

func TestTradeOpenStopLossRequired(t *testing.T) {
	h := newHarness(t, "demo", baseHandler)
	base := []string{"trade", "open", "AAPL", "--amount", "10"}
	for _, extra := range [][]string{
		{"--sell"}, {"--buy", "--leverage", "2"}, {"--buy", "--tsl"},
		{"--sell", "--yes"}, {"--buy", "--sl", "0"}, {"--buy", "--sl", "-1"}, {"--buy", "--tp", "0"},
	} {
		args := append(append([]string{}, base...), extra...)
		if c := h.run(args...); c != ExitUsage || len(h.reqs) != 0 || !strings.Contains(h.err.String(), "--") {
			t.Errorf("%v: exit %d reqs=%v err=%s", extra, c, h.reqs, h.err.String())
		}
	}
	for _, args := range [][]string{{"trade", "open", "AAPL", "--amount", "5"}, {"trade", "open", "AAPL", "--buy"}, {"trade", "open", "AAPL", "--buy", "--amount", "1", "--units", "1"}} {
		if c := h.run(args...); c != ExitUsage {
			t.Errorf("%v: %d", args, c)
		}
	}
}

// lostOrder drops the order POST and answers lookups with status and body.
func lostOrder(s *sent, status int, body, portfolio string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			s.record(r)
			drop(w)
		case strings.HasSuffix(r.URL.Path, "/orders:lookup"):
			s.lookups = append(s.lookups, r.URL.Query().Get("referenceId"))
			s.lpath = r.URL.Path
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		case strings.HasSuffix(r.URL.Path, "/pnl"):
			if portfolio == "" {
				w.WriteHeader(500)
				fmt.Fprint(w, `{"error":"down"}`)
				return
			}
			if len(s.ids) == 0 { // baseline before the POST
				fmt.Fprint(w, `{"clientPortfolio":{"positions":[]}}`)
				return
			}
			fmt.Fprint(w, portfolio)
		default:
			baseHandler(w, r)
		}
	}
}

func status(id int, extra string) string {
	return fmt.Sprintf(`{"orderId":77,"status":{"id":%d,"name":"N%d"%s}}`, id, id, extra)
}

func TestTradeOpenReconcilesByReferenceID(t *testing.T) {
	rejected := `,"errorCode":604,"errorMessage":"insufficient funds"`
	cases := []struct {
		name   string
		code   int
		body   string
		exit   int
		wanted []string
	}{
		{"filled", 200, status(3, ""), 0, []string{"executed", "77"}},
		{"partially filled", 200, status(5, ""), 0, []string{"executed"}},
		{"received", 200, status(1, ""), 0, []string{"pending", "not executed yet"}},
		{"placed", 200, status(2, ""), 0, []string{"pending"}},
		{"waiting", 200, status(11, ""), 0, []string{"pending"}},
		{"trigger", 200, status(12, ""), 0, []string{"pending"}},
		{"rejected", 200, status(4, rejected), ExitError, []string{"rejected", "604", "insufficient funds"}},
		{"rejected partial", 200, status(10, rejected), ExitError, []string{"rejected", "insufficient funds"}},
		{"404", 404, `{"title":"Order not found"}`, ExitAmbiguous, []string{"Do NOT resend", "knows no such order"}},
		{"empty", 200, ``, ExitAmbiguous, []string{"Do NOT resend"}},
		{"empty object", 200, `{}`, ExitAmbiguous, []string{"Do NOT resend"}},
		{"canceled", 200, status(7, ""), ExitAmbiguous, []string{"Do NOT resend"}},
		{"unknown id", 200, status(99, ""), ExitAmbiguous, []string{"Do NOT resend"}},
		{"no status", 200, `{"orderId":77}`, ExitAmbiguous, []string{"Do NOT resend"}},
	}
	for _, env := range []string{"demo", "real"} {
		lpath := "/api/v2/trading/info/demo/orders:lookup"
		if env == "real" {
			lpath = "/api/v2/trading/info/orders:lookup"
		}
		for _, tc := range cases {
			s := &sent{}
			h := newHarness(t, env, lostOrder(s, tc.code, tc.body, `{"clientPortfolio":{"positions":[]}}`))
			c := h.run("trade", "open", "AAPL", "--buy", "--amount", "10", "--yes")
			all := h.out.String() + h.err.String()
			if c != tc.exit || h.posts != 1 || s.lpath != lpath || len(s.lookups) != 1 || s.lookups[0] != s.ids[0] || s.ids[0] == "" {
				t.Fatalf("%s %s: exit %d posts=%d lookup=%s %v ids=%v %s", env, tc.name, c, h.posts, s.lpath, s.lookups, s.ids, all)
			}
			for _, w := range append(tc.wanted, s.ids[0]) {
				if !strings.Contains(all, w) {
					t.Errorf("%s %s: missing %q in %s", env, tc.name, w, all)
				}
			}
		}
	}
}

func TestTradeOpenLookupFailureFallsBackToPortfolio(t *testing.T) {
	landed := `{"clientPortfolio":{"positions":[{"positionID":9,"instrumentID":1001,"isBuy":true}]}}`
	args := []string{"trade", "open", "AAPL", "--buy", "--amount", "10", "--yes"}
	h := newHarness(t, "demo", lostOrder(&sent{}, 403, `{"error":"no"}`, landed))
	if c := h.run(args...); c != 0 || !strings.Contains(h.out.String(), "position 9") || h.posts != 1 {
		t.Fatalf("found: exit %d out=%s err=%s", c, h.out.String(), h.err.String())
	}
	h = newHarness(t, "demo", lostOrder(&sent{}, 403, `{"error":"no"}`, `{"clientPortfolio":{"positions":[]}}`))
	if c := h.run(args...); c != ExitError || !strings.Contains(h.err.String(), "did not land") || h.posts != 1 {
		t.Fatalf("not found: exit %d %s", c, h.err.String())
	}
	h = newHarness(t, "demo", lostOrder(&sent{}, 500, `{"error":"down"}`, ""))
	if c := h.run(args...); c != ExitAmbiguous || !strings.Contains(h.err.String(), "Do NOT resend") || h.posts != 1 {
		t.Fatalf("unknown: exit %d %s", c, h.err.String())
	}
}

func TestTradeOpenMissingLookupChecksPortfolio(t *testing.T) {
	landed := `{"clientPortfolio":{"positions":[{"positionID":9,"instrumentID":1001,"isBuy":true,"openDateTime":"2999-01-01T00:00:00"}]}}`
	// The portfolio is read before the order (baseline) too, so serve the position only afterwards.
	s := &sent{}
	base, after := lostOrder(s, 404, `{}`, `{"clientPortfolio":{"positions":[]}}`), lostOrder(s, 404, `{}`, landed)
	reads := 0
	h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pnl") {
			if reads++; reads > 1 {
				after(w, r)
				return
			}
		}
		base(w, r)
	})
	if c := h.run("trade", "open", "AAPL", "--buy", "--amount", "10", "--yes"); c != 0 || !strings.Contains(h.out.String(), "position 9") || h.posts != 1 {
		t.Fatalf("exit %d out=%s err=%s", c, h.out.String(), h.err.String())
	}
}

func TestTradeOpenUnclearAnswersUseLookup(t *testing.T) {
	for name, answer := range map[string]func(http.ResponseWriter){
		"html":       func(w http.ResponseWriter) { fmt.Fprint(w, "<html>") },
		"empty":      func(http.ResponseWriter) {},
		"no orderId": func(w http.ResponseWriter) { fmt.Fprint(w, `{"token":"t"}`) },
		"502":        func(w http.ResponseWriter) { w.WriteHeader(502) },
		"503":        func(w http.ResponseWriter) { w.WriteHeader(503) },
		"504":        func(w http.ResponseWriter) { w.WriteHeader(504) },
	} {
		h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == "POST":
				answer(w)
			case strings.HasSuffix(r.URL.Path, "/orders:lookup"):
				fmt.Fprint(w, status(3, ""))
			default:
				baseHandler(w, r)
			}
		})
		if c := h.run("trade", "open", "AAPL", "--buy", "--amount", "10", "--yes"); c != 0 || h.posts != 1 || !strings.Contains(h.out.String(), "executed") {
			t.Errorf("%s: exit %d posts=%d %s %s", name, c, h.posts, h.out.String(), h.err.String())
		}
	}
}

func TestTradeOpen429KeepsRequestID(t *testing.T) {
	s := &sent{}
	h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			s.record(r)
			if len(s.ids) == 1 {
				w.WriteHeader(429)
				return
			}
			accepted(w, r)
			return
		}
		baseHandler(w, r)
	})
	if c := h.run("trade", "open", "AAPL", "--buy", "--amount", "10", "--yes"); c != 0 || len(s.ids) != 2 || s.ids[0] != s.ids[1] || s.ids[0] == "" {
		t.Fatalf("exit %d ids=%v %s", c, s.ids, h.err.String())
	}
}
