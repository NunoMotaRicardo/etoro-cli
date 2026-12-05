package cli

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestOrderLimitV2(t *testing.T) {
	cases := []struct {
		env  string
		args []string
		path string
		want map[string]any
	}{
		{"demo", []string{"order", "limit", "AAPL", "--buy", "--rate", "9.5", "--amount", "100", "--yes"}, "/api/v2/trading/execution/demo/orders",
			map[string]any{"action": "open", "transaction": "buy", "instrumentId": 1001.0, "orderType": "mit", "triggerRate": 9.5, "leverage": 1.0, "amount": 100.0, "orderCurrency": "usd"}},
		{"real", []string{"order", "limit", "AAPL", "--sell", "--rate", "11", "--units", "2", "--leverage", "5", "--sl", "12", "--tp", "8", "--tsl", "--yes"}, "/api/v2/trading/execution/orders",
			map[string]any{"action": "open", "transaction": "sellShort", "instrumentId": 1001.0, "orderType": "mit", "triggerRate": 11.0, "leverage": 5.0, "units": 2.0, "stopLossRate": 12.0, "takeProfitRate": 8.0, "stopLossType": "trailing"}},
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
		if out := h.out.String(); !strings.Contains(out, "accepted") || !strings.Contains(out, "4242") || !strings.Contains(out, s.ids[0]) {
			t.Fatalf("output: %s", out)
		}
	}
	h := newHarness(t, "demo", baseHandler)
	for _, extra := range [][]string{{"--sell"}, {"--buy", "--leverage", "2"}, {"--buy", "--tsl"}} {
		args := append([]string{"order", "limit", "AAPL", "--rate", "9", "--amount", "10", "--yes"}, extra...)
		if c := h.run(args...); c != ExitUsage || len(h.reqs) != 0 || !strings.Contains(h.err.String(), "--sl") {
			t.Errorf("%v: exit %d reqs=%v %s", extra, c, h.reqs, h.err.String())
		}
	}
	s := &sent{}
	h = newHarness(t, "demo", lostOrder(s, 200, status(12, ""), `{"clientPortfolio":{}}`))
	if c := h.run("order", "limit", "AAPL", "--buy", "--rate", "9", "--amount", "10", "--yes"); c != 0 || h.posts != 1 || s.lookups[0] != s.ids[0] || !strings.Contains(h.out.String(), "pending") {
		t.Fatalf("lost limit: exit %d %s %s", c, h.out.String(), h.err.String())
	}
}

// cancelFake answers the DELETE (lost when lost is set) and the status read.
func cancelFake(lost bool, code int, body string, seen *[]string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.Method == "DELETE":
			if lost {
				drop(w)
				return
			}
			fmt.Fprint(w, `{"token":"tk"}`)
		case strings.Contains(r.URL.Path, "orders:lookup"), strings.Contains(r.URL.Path, "/close-orders/"):
			w.WriteHeader(code)
			fmt.Fprint(w, body)
		default:
			baseHandler(w, r)
		}
	}
}

func TestOrderCancelV2(t *testing.T) {
	cases := []struct {
		name string
		lost bool
		code int
		body string
		exit int
		want string
	}{
		{"cancelled", false, 200, status(7, ""), 0, "cancelled"},
		{"cancelled partial", false, 200, status(9, ""), 0, "cancelled"},
		{"in progress", false, 200, status(6, ""), 0, "in progress"},
		{"still pending", false, 200, status(2, ""), 0, "not yet confirmed"},
		{"lookup down", false, 403, `{"error":"no"}`, 0, "not yet confirmed"},
		{"already executed", false, 200, status(3, ""), ExitError, "executed"},
		{"lost cancelled", true, 200, status(7, ""), 0, "cancelled"},
		{"lost in progress", true, 200, status(6, ""), 0, "in progress"},
		{"lost pending", true, 200, status(2, ""), ExitError, "still pending"},
		{"lost executed", true, 200, status(3, ""), ExitError, "executed"},
		{"lost 404", true, 404, `{"title":"Order not found."}`, ExitAmbiguous, "Do NOT resend"},
		{"lost lookup down", true, 403, `{"error":"no"}`, ExitAmbiguous, "Do NOT resend"},
		{"lost unknown", true, 200, status(99, ""), ExitAmbiguous, "Do NOT resend"},
	}
	for _, env := range []string{"demo", "real"} {
		seg := "demo/"
		if env == "real" {
			seg = ""
		}
		for _, kind := range []string{"open", "limit"} {
			for _, tc := range cases {
				var seen []string
				h := newHarness(t, env, cancelFake(tc.lost, tc.code, tc.body, &seen))
				c := h.run("order", "cancel", "55", "--kind", kind, "--yes")
				all := h.out.String() + h.err.String()
				want := []string{"DELETE /api/v2/trading/execution/" + seg + "orders/55", "GET /api/v2/trading/info/" + seg + "orders:lookup?orderId=55"}
				if c != tc.exit || h.posts != 1 || !reflect.DeepEqual(seen, want) || !strings.Contains(all, tc.want) {
					t.Fatalf("%s %s %s: exit %d seen=%v out=%s", env, kind, tc.name, c, seen, all)
				}
			}
		}
	}
}

func TestOrderCancelCloseStaysV1(t *testing.T) {
	st := func(id int) string { return fmt.Sprintf(`{"orderID":55,"statusID":%d}`, id) }
	cases := []struct {
		code int
		body string
		exit int
		want string
	}{
		{200, st(7), 0, "cancelled"},
		{200, st(9), 0, "cancelled"},
		{200, st(6), 0, "in progress"},
		{200, st(1), ExitError, "still pending"},
		{200, st(11), ExitError, "still pending"},
		{200, st(3), ExitError, "executed"},
		{200, st(8), ExitError, "can no longer execute"},
		{404, `{"title":"Close order not found."}`, ExitAmbiguous, "Do NOT resend"},
		{200, `{}`, ExitAmbiguous, "Do NOT resend"},
	}
	for env, seg := range map[string][2]string{"demo": {"demo/", "demo"}, "real": {"", "real"}} {
		del := "DELETE /api/v1/trading/execution/" + seg[0] + "market-close-orders/55"
		for _, tc := range cases {
			var seen []string
			h := newHarness(t, env, cancelFake(true, tc.code, tc.body, &seen))
			c := h.run("order", "cancel", "55", "--kind", "close", "--yes")
			all := h.out.String() + h.err.String()
			want := []string{del, "GET /api/v1/trading/info/" + seg[1] + "/close-orders/55"}
			if c != tc.exit || h.posts != 1 || !reflect.DeepEqual(seen, want) || !strings.Contains(all, tc.want) {
				t.Fatalf("%s %d %s: exit %d seen=%v out=%s", env, tc.code, tc.body, c, seen, all)
			}
		}
		var seen []string
		h := newHarness(t, env, cancelFake(false, 200, "", &seen))
		if c := h.run("order", "cancel", "55", "--kind", "close", "--yes"); c != 0 || !reflect.DeepEqual(seen, []string{del}) || !strings.Contains(h.out.String(), "accepted") {
			t.Fatalf("%s accepted: %d %v %s", env, c, seen, h.out.String())
		}
	}
}

func TestTradeCloseShowsOrderID(t *testing.T) {
	h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			fmt.Fprint(w, `{"orderForClose":{"positionID":777,"instrumentID":1001,"orderID":13904638,"statusID":1},"token":"tk"}`)
			return
		}
		baseHandler(w, r)
	})
	if c := h.run("trade", "close", "777", "--yes"); c != 0 || !strings.Contains(h.out.String(), "orderId 13904638") || !strings.Contains(h.out.String(), "accepted") {
		t.Fatalf("%d %s %s", c, h.out.String(), h.err.String())
	}
}

func TestTradeCloseLostPrefersCloseOrder(t *testing.T) {
	open := `{"positionID":777,"instrumentID":1001,"isBuy":true,"units":2}`
	pf := func(orders string) string {
		return `{"clientPortfolio":{"positions":[` + open + `],"ordersForClose":[` + orders + `]}}`
	}
	pending := `{"orderID":88,"positionID":777}`
	st := func(id int) string {
		return fmt.Sprintf(`{"orderID":88,"statusID":%d,"errorCode":9,"errorMessage":"market closed"}`, id)
	}
	cases := []struct {
		name          string
		before, after string
		code          int
		body          string
		exit          int
		want          string
		reads         int // close-orders reads
	}{
		{"pending", pf(""), pf(pending), 200, st(1), 0, "close order 88", 1},
		{"filled", pf(""), pf(pending), 200, st(3), 0, "executed", 1},
		{"rejected", pf(""), pf(pending), 200, st(4), ExitError, "market closed", 1},
		{"cancelled", pf(""), pf(pending), 200, st(7), ExitError, "cancelled", 1},
		{"status read fails", pf(""), pf(pending), 403, `{"error":"no"}`, 0, "close order pending", 1},
		{"position gone", pf(""), `{"clientPortfolio":{"positions":[]}}`, 200, "", 0, "no longer open", 0},
		{"only an older close order", pf(pending), pf(pending), 200, st(1), ExitError, "did not land", 0},
	}
	for _, tc := range cases {
		posted, reads := false, 0
		h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == "POST":
				posted = true
				drop(w)
			case strings.HasSuffix(r.URL.Path, "/demo/close-orders/88"):
				reads++
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			case strings.HasSuffix(r.URL.Path, "/pnl"):
				if posted {
					fmt.Fprint(w, tc.after)
				} else {
					fmt.Fprint(w, tc.before)
				}
			default:
				baseHandler(w, r)
			}
		})
		c := h.run("trade", "close", "777", "--yes")
		all := h.out.String() + h.err.String()
		if c != tc.exit || h.posts != 1 || reads != tc.reads || !strings.Contains(all, tc.want) {
			t.Errorf("%s: exit %d reads=%d %s", tc.name, c, reads, all)
		}
	}
}
