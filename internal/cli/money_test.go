package cli

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// drop closes the connection without answering: the outcome is unknown.
func drop(w http.ResponseWriter) {
	c, _, _ := w.(http.Hijacker).Hijack()
	c.Close()
}

func TestMoneyMovingPostsNeedReal(t *testing.T) {
	routes := []string{
		"/money/transfers",
		"/api/v1/money/transfers",
		"/sub-accounts/etoro-trading/money-transfers",
		"/agent-portfolios",
		"/api/v2/agent-portfolios",
	}
	for _, p := range routes {
		h := newHarness(t, "demo", baseHandler)
		c := h.run("api", "POST", p, "--body", `{"a":1}`, "--yes")
		if c != ExitUsage || !strings.Contains(h.err.String(), "needs --real") || len(h.reqs) != 0 {
			t.Errorf("demo %s: exit %d reqs=%v err=%s", p, c, h.reqs, h.err.String())
		}
		r := newHarness(t, "real", baseHandler)
		if c := r.run("api", "POST", p, "--body", `{"a":1}`); c != ExitConfirm || len(r.reqs) != 0 {
			t.Errorf("real %s without --yes: exit %d reqs=%v", p, c, r.reqs)
		}
		if c := r.run("api", "POST", p, "--body", `{"a":1}`, "--yes"); c != 0 || len(r.reqs) != 1 {
			t.Errorf("real %s: exit %d reqs=%v err=%s", p, c, r.reqs, r.err.String())
		}
	}
	// Reads of the same resources stay environment independent.
	for _, p := range []string{"/money/transfers/abc", "/money/transfer-limits", "/money/transfers:lookup", "/agent-portfolios", "/api/v2/agent-portfolios/user-tokens/scopes"} {
		h := newHarness(t, "demo", baseHandler)
		if c := h.run("api", "GET", p); c != 0 || len(h.reqs) != 1 {
			t.Errorf("demo GET %s: exit %d reqs=%v err=%s", p, c, h.reqs, h.err.String())
		}
	}
}

func TestMoneyAndPositionCallsAreAtMostOnce(t *testing.T) {
	calls := [][]string{
		{"api", "POST", "/money/transfers", "--body", `{"a":1}`, "--yes"},
		{"api", "POST", "/sub-accounts/etoro-trading/money-transfers", "--body", `{"a":1}`, "--yes"},
		{"api", "PATCH", "/api/v2/trading/positions/777", "--body", `{"a":1}`, "--yes"},
	}
	for _, args := range calls {
		h := newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) { drop(w) })
		if c := h.run(args...); c != ExitAmbiguous || h.posts != 1 || !strings.Contains(h.err.String(), "do not resend") {
			t.Errorf("%v: exit %d posts=%d err=%s", args, c, h.posts, h.err.String())
		}
		// Only 429 is retried.
		n := 0
		h = newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) {
			if n++; n == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, `{}`)
				return
			}
			fmt.Fprint(w, `{"ok":true}`)
		})
		if c := h.run(args...); c != 0 || h.posts != 2 {
			t.Errorf("%v 429: exit %d posts=%d err=%s", args, c, h.posts, h.err.String())
		}
		h = newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `oops`)
		})
		if c := h.run(args...); c != ExitAmbiguous || h.posts != 1 {
			t.Errorf("%v 503: exit %d posts=%d", args, c, h.posts)
		}
	}
}

func TestPositionPatchEnvironments(t *testing.T) {
	h := newHarness(t, "demo", baseHandler)
	if c := h.run("api", "PATCH", "/api/v2/trading/demo/positions/777", "--body", `{"a":1}`, "--yes"); c != 0 || len(h.reqs) != 1 {
		t.Fatalf("demo PATCH: exit %d %v %s", c, h.reqs, h.err.String())
	}
	h = newHarness(t, "demo", baseHandler)
	if c := h.run("api", "PATCH", "/api/v2/trading/positions/777", "--body", `{"a":1}`, "--yes"); c != ExitUsage || len(h.reqs) != 0 {
		t.Fatalf("real PATCH under demo: exit %d %v", c, h.reqs)
	}
}

func TestSubportfolioCreateIsRealOnlyAndAtMostOnce(t *testing.T) {
	f := filepath.Join(t.TempDir(), "token")
	h := newHarness(t, "demo", baseHandler)
	if c := h.run(createArgs("--yes", "--token-file", f)...); c != ExitUsage || !strings.Contains(h.err.String(), "--real") || len(h.reqs) != 0 {
		t.Fatalf("demo: exit %d reqs=%v err=%s", c, h.reqs, h.err.String())
	}
	if c := h.run(createArgs("--token-file", f)...); c != ExitUsage || len(h.reqs) != 0 {
		t.Fatalf("demo without --yes must still say --real, not ask: exit %d", c)
	}
	h = newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) { drop(w) })
	c := h.run(createArgs("--yes", "--token-file", f)...)
	msg := h.err.String()
	if c != ExitAmbiguous || h.posts != 1 || len(h.reqs) != 1 || !strings.Contains(msg, "MAY exist") || !strings.Contains(msg, "etoro-cli subportfolios") || !strings.Contains(msg, "re-run") {
		t.Fatalf("ambiguous: exit %d reqs=%v err=%s", c, h.reqs, msg)
	}
	// A lost response never writes a token file.
	n := 0
	h = newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) {
		if n++; n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		baseHandler(w, r)
	})
	if c := h.run(createArgs("--yes", "--token-file", f)...); c != 0 || h.posts != 2 {
		t.Fatalf("429 then ok: exit %d posts=%d %s", c, h.posts, h.err.String())
	}
}
