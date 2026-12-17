package cli

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestExtraReadsHitTheRightRoutes(t *testing.T) {
	cases := []struct {
		env  string
		args []string
		want string
	}{
		{"demo", []string{"me"}, "GET /api/v1/me"},
		{"demo", []string{"balances", "--type", "trading,cash", "--currency", "USD", "--zero", "--sub-accounts"}, "GET /api/v1/balances?accountTypes=trading,cash&displayCurrency=USD&includeZeroBalances=true&includeSubAccounts=true"},
		{"demo", []string{"alerts", "--symbol", "AAPL"}, "GET /api/v1/price-alerts?symbols=AAPL"},
		{"demo", []string{"aggregate-portfolio", "--pnl", "Pnl"}, "GET /api/v1/trading/info/demo/aggregate-portfolio?pnlLevel=Pnl"},
		{"real", []string{"aggregate-portfolio"}, "GET /api/v1/trading/info/aggregate-portfolio"},
		{"demo", []string{"rankings", "--period", "OneYear", "--sort", "-copiers"}, "GET /api/v2/portfolios/rankings?period=OneYear&sort=-copiers"},
		{"demo", []string{"rankings", "tags", "--type", "sectors"}, "GET /api/v2/portfolios/rankings/tags?type=sectors"},
		{"demo", []string{"portfolio-search", "growth", "--type", "smart-portfolio"}, "GET /api/v1/portfolios/search?type=smart-portfolio&query=growth"},
		{"demo", []string{"money", "limits"}, "GET /api/v1/money/transfer-limits"},
		{"demo", []string{"money", "show", "12"}, "GET /api/v1/money/transfers/12"},
		{"demo", []string{"money", "balance", "--from-type", "trading", "--from-id", "a", "--to-type", "cash", "--to-id", "b"}, "sourceAccountType=trading&sourceAccountId=a&destinationAccountType=cash&destinationAccountId=b"},
		{"demo", []string{"sub-accounts"}, "GET /api/v1/sub-accounts/me/accounts"},
		{"demo", []string{"sub-accounts", "tokens"}, "GET /api/v1/sub-accounts/etoro-trading/user-tokens"},
		{"demo", []string{"sso", "scopes"}, "GET /api/v1/sso/scopes"},
		{"demo", []string{"top-assets", "55"}, "GET /api/v1/impressions/topassets/user/55"},
	}
	for _, c := range cases {
		h := newHarness(t, c.env, baseHandler)
		if code := h.run(c.args...); code != 0 || len(h.reqs) != 1 || !strings.Contains(h.reqs[0], c.want) {
			t.Errorf("%v: exit %d reqs=%v err=%s", c.args, code, h.reqs, h.err.String())
		}
	}
}

func TestExtraUsageErrorsSendNothing(t *testing.T) {
	for _, args := range [][]string{
		{"rankings"},
		{"portfolio-search", "x", "--type", "bogus"},
		{"alerts", "create", "AAPL", "-5", "--yes"},
		{"alerts", "delete", "a/b", "--yes"},
		{"money", "balance"},
		{"money", "transfer", "--yes"},
		{"top-assets", "x"},
	} {
		h := newHarness(t, "real", baseHandler)
		if code := h.run(args...); code != ExitUsage || len(h.reqs) != 0 {
			t.Errorf("%v: exit %d reqs=%v", args, code, h.reqs)
		}
	}
}

func TestExtraWritesNeedYes(t *testing.T) {
	for _, args := range [][]string{
		{"alerts", "create", "AAPL", "150"},
		{"alerts", "update", "9", "151"},
		{"alerts", "delete", "9"},
		{"notifications", "read"},
	} {
		h := newHarness(t, "demo", baseHandler)
		if code := h.run(args...); code != ExitConfirm || len(h.reqs) != 0 {
			t.Errorf("%v: exit %d reqs=%v", args, code, h.reqs)
		}
		if code := h.run(append(args, "--yes")...); code != 0 || len(h.reqs) != 1 {
			t.Errorf("%v --yes: exit %d reqs=%v err=%s", args, code, h.reqs, h.err.String())
		}
	}
}

func TestPriceAlertCreateBody(t *testing.T) {
	var body string
	h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Write([]byte(`{}`))
	})
	if code := h.run("alerts", "create", "aapl", "150.5", "--yes"); code != 0 {
		t.Fatalf("exit %d %s", code, h.err.String())
	}
	if !strings.Contains(body, `"symbol":"AAPL"`) || !strings.Contains(body, `"targetPrice":150.5`) {
		t.Errorf("body %s", body)
	}
}

func TestCostsAndEligibilityAreUngatedReads(t *testing.T) {
	var path, body string
	h := newHarness(t, "demo", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/costs") || strings.HasSuffix(r.URL.Path, "/eligibility") {
			b, _ := io.ReadAll(r.Body)
			path, body = r.URL.Path, string(b)
			w.Write([]byte(`{}`))
			return
		}
		baseHandler(w, r)
	})
	if code := h.run("costs", "AAPL", "--amount", "100", "--leverage", "2"); code != 0 {
		t.Fatalf("exit %d %s", code, h.err.String())
	}
	if path != "/api/v2/trading/info/demo/costs" || !strings.Contains(body, `"instrumentId":1001`) || !strings.Contains(body, `"action":"open"`) || !strings.Contains(body, `"leverage":2`) {
		t.Errorf("costs: %s %s", path, body)
	}
	if code := h.run("eligibility", "AAPL"); code != 0 || path != "/api/v2/trading/info/demo/eligibility" || !strings.Contains(body, `"instrumentIds":[1001]`) {
		t.Errorf("eligibility: exit %d %s %s", code, path, body)
	}
	r := newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) { path = r.URL.Path; baseHandler(w, r) })
	r.run("costs", "AAPL")
	if path != "/api/v2/trading/info/costs" {
		t.Errorf("real costs path %s", path)
	}
}

func TestMoneyTransferRealOnlyAndAtMostOnce(t *testing.T) {
	args := []string{"money", "transfer", "--from-type", "trading", "--from-id", "1", "--to-type", "cash", "--to-id", "2", "--amount", "10", "--currency", "usd", "--reference", "ref-1"}
	d := newHarness(t, "demo", baseHandler)
	if c := d.run(append(args, "--yes")...); c != ExitUsage || !strings.Contains(d.err.String(), "needs --real") || len(d.reqs) != 0 {
		t.Errorf("demo: exit %d reqs=%v err=%s", c, d.reqs, d.err.String())
	}
	r := newHarness(t, "real", baseHandler)
	if c := r.run(args...); c != ExitConfirm || len(r.reqs) != 0 {
		t.Errorf("no --yes: exit %d reqs=%v", c, r.reqs)
	}
	if c := r.run(append(args, "--yes")...); c != 0 || len(r.reqs) != 1 {
		t.Errorf("real: exit %d reqs=%v err=%s", c, r.reqs, r.err.String())
	}
	lost := newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) { drop(w) })
	if c := lost.run(append(args, "--yes")...); c != ExitAmbiguous || lost.posts != 1 || !strings.Contains(lost.err.String(), "money lookup ref-1") {
		t.Errorf("lost: exit %d posts=%d err=%s", c, lost.posts, lost.err.String())
	}
}
