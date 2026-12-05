package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Response shapes follow eToro's public OpenAPI v1.441.0; all values are fake.

// unixModes reports whether file permission bits are meaningful: Windows
// reports 0666 for every file, so mode assertions are skipped there.
func unixModes() bool { return runtime.GOOS != "windows" }

const candlesJSON = `{"interval":"OneDay","candles":[{"instrumentId":1001,"candles":[
 {"instrumentID":1001,"fromDate":"2026-11-12T00:00:00Z","open":10.5,"high":11.5,"low":10.25,"close":11.25,"volume":1500},
 {"instrumentID":1001,"fromDate":"2026-11-11T00:00:00Z","open":9.5,"high":10.75,"low":9.25,"close":10.5,"volume":1200}],
 "rangeOpen":9.5,"rangeClose":11.25,"rangeHigh":11.5,"rangeLow":9.25,"volume":2700}]}`

const closingJSON = `[
 {"instrumentId":1,"officialClosingPrice":1.5,"isMarketOpen":true,"closingPrices":{"daily":{"price":1.5,"date":"2026-11-12"},"weekly":{"price":1.4,"date":"2026-11-06"},"monthly":{"price":1.3,"date":"2026-10-30"}}},
 {"instrumentId":1001,"officialClosingPrice":11.25,"isMarketOpen":false,"closingPrices":{"daily":{"price":11.25,"date":"2026-11-12"},"weekly":{"price":10.75,"date":"2026-11-06"},"monthly":{"price":9.125,"date":"2026-10-30"}}},
 {"instrumentId":2002,"officialClosingPrice":77,"isMarketOpen":false,"closingPrices":{"daily":{"price":77,"date":"2026-11-12"},"weekly":{"price":76,"date":"2026-11-06"},"monthly":{"price":75,"date":"2026-10-30"}}}]`

const fakeSecret = "FAKEUSERTOKENSECRET0001"

const agentPortfolioJSON = `{"agentPortfolioId":"ap-1","agentPortfolioName":"MyPort1","agentPortfolioGcid":42,"agentPortfolioVirtualBalance":10000,"mirrorId":7,
 "userTokens":[{"userTokenId":"tok-1","userToken":"` + fakeSecret + `","userTokenName":"t","clientId":"c","ipsWhitelist":[],"scopes":[{"name":"etoro-public:trade.demo:read"}],"expiresAt":"2027-01-01T00:00:00Z"}]}`

const userTokenJSON = `{"userTokenId":"tok-2","userToken":"` + fakeSecret + `","userTokenName":"t2"}`

func createArgs(extra ...string) []string {
	return append([]string{"subportfolios", "create", "--name", "MyPort1", "--amount", "100", "--token-name", "t", "--scope", "demo:read"}, extra...)
}

func tokenArgs(extra ...string) []string {
	return append([]string{"subportfolios", "token", "create", "ap-1", "--token-name", "t2", "--scope", "demo:read"}, extra...)
}

var tokenCommands = map[string]func(...string) []string{"create": createArgs, "token create": tokenArgs}

func noSecret(t *testing.T, h *harness) {
	t.Helper()
	if strings.Contains(h.out.String()+h.err.String(), fakeSecret) {
		t.Fatalf("secret printed:\n%s\n%s", h.out.String(), h.err.String())
	}
}

func TestSubportfolioTokenWrittenToFile(t *testing.T) {
	for name, args := range tokenCommands {
		h := newHarness(t, "real", baseHandler)
		f := filepath.Join(t.TempDir(), "token")
		if c := h.run(args("--yes", "--token-file", f)...); c != 0 {
			t.Fatalf("%s: exit %d %s", name, c, h.err.String())
		}
		b, err := os.ReadFile(f)
		if err != nil || string(b) != fakeSecret+"\n" {
			t.Fatalf("%s: token file %q %v (out %s)", name, b, err, h.out.String())
		}
		if st, _ := os.Stat(f); unixModes() && st.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s: mode %v", name, st.Mode())
		}
		noSecret(t, h)
		if c := h.run(args("--yes", "--show-token")...); c != 0 || !strings.Contains(h.out.String(), fakeSecret) {
			t.Fatalf("%s --show-token: %d %s", name, c, h.out.String())
		}
	}
}

func TestSubportfolioCreateWithoutTokenFailsLoudly(t *testing.T) {
	for _, body := range []string{`{"agentPortfolioId":"ap-1","userTokens":[]}`, `{"agentPortfolioId":"ap-1"}`, `not json`, ``} {
		for name, args := range tokenCommands {
			for _, show := range []bool{false, true} {
				h := newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, body)
				})
				f := filepath.Join(t.TempDir(), "token")
				extra := []string{"--yes", "--token-file", f}
				if show {
					extra = []string{"--yes", "--show-token"}
				}
				c := h.run(args(extra...)...)
				msg := h.err.String()
				if name == "create" && body == "not json" { // unparseable 2xx on a money call is ambiguous
					if c != ExitAmbiguous || !strings.Contains(msg, "MAY exist") || h.posts != 1 {
						t.Fatalf("ambiguous create: exit %d posts=%d %s", c, h.posts, msg)
					}
					continue
				}
				if c != ExitError || !strings.Contains(msg, "WAS created") || !strings.Contains(msg, "do not re-run") {
					t.Fatalf("%s %q show=%v: exit %d out=%s err=%s", name, body, show, c, h.out.String(), msg)
				}
				if strings.Contains(h.out.String(), "ok:") || h.posts != 1 {
					t.Fatalf("%s: out=%s posts=%d", name, h.out.String(), h.posts)
				}
				if _, err := os.Stat(f); !os.IsNotExist(err) {
					t.Fatalf("%s: no token file expected: %v", name, err)
				}
			}
		}
	}
}

func TestSubportfolioUnwritableTokenFileSendsNothing(t *testing.T) {
	for _, f := range []string{filepath.Join(t.TempDir(), "missing", "token"), t.TempDir()} {
		for name, args := range tokenCommands {
			h := newHarness(t, "real", baseHandler)
			if c := h.run(args("--yes", "--token-file", f)...); c != ExitUsage || h.posts != 0 || !strings.Contains(h.err.String(), "nothing was sent") {
				t.Fatalf("%s %s: exit %d posts=%d %s", name, f, c, h.posts, h.err.String())
			}
		}
	}
}

func TestSubportfolioTokenFileProbeLeavesFilesAlone(t *testing.T) {
	h := newHarness(t, "real", baseHandler)
	dir := t.TempDir()
	existing, fresh := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{existing, fresh} {
		if c := h.run(createArgs("--token-file", f)...); c != ExitConfirm || h.posts != 0 {
			t.Fatalf("exit %d %s", c, h.err.String())
		}
	}
	if b, _ := os.ReadFile(existing); string(b) != "keep" {
		t.Fatalf("existing file changed: %q", b)
	}
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Fatal("probe must not leave a file behind")
	}
}

// The path passes the pre-send check and then breaks while the request is in flight.
func TestSubportfolioTokenWriteFailureKeepsSecret(t *testing.T) {
	for _, mode := range []string{"recovery", "show", "lost"} {
		dir := filepath.Join(t.TempDir(), "out")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		h := newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) {
			_ = os.RemoveAll(dir)
			baseHandler(w, r)
		})
		recDir := filepath.Join(t.TempDir(), "config")
		h.app.Paths.ConfigDir = recDir
		if mode != "recovery" { // a plain file where the recovery directory should be
			if err := os.WriteFile(recDir, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		args := createArgs("--yes", "--token-file", filepath.Join(dir, "token"))
		if mode == "show" {
			args = append(args, "--show-token")
		}
		c := h.run(args...)
		msg := h.err.String()
		if c != ExitError || !strings.Contains(msg, "WAS created") || h.posts != 1 {
			t.Fatalf("%s: exit %d posts=%d %s", mode, c, h.posts, msg)
		}
		switch mode {
		case "recovery":
			noSecret(t, h)
			found, _ := filepath.Glob(filepath.Join(recDir, "recovered-token-*"))
			if len(found) != 1 || !strings.Contains(msg, found[0]) {
				t.Fatalf("recovery file %v: %s", found, msg)
			}
			b, _ := os.ReadFile(found[0])
			st, _ := os.Stat(found[0])
			if string(b) != fakeSecret+"\n" || unixModes() && st.Mode().Perm()&0o077 != 0 {
				t.Fatalf("recovery content %q %v", b, st.Mode())
			}
		case "show":
			if !strings.Contains(h.out.String(), fakeSecret) || strings.Contains(msg, fakeSecret) {
				t.Fatalf("show: out=%s err=%s", h.out.String(), msg)
			}
		case "lost":
			noSecret(t, h)
			if !strings.Contains(msg, "secret is lost") || !strings.Contains(msg, "ap-1") || !strings.Contains(msg, "tok-1") {
				t.Fatalf("lost: %s", msg)
			}
		}
	}
}

func TestCandlesFlattensNestedShape(t *testing.T) {
	h := newHarness(t, "real", baseHandler)
	if c := h.run("candles", "AAPL"); c != 0 {
		t.Fatalf("exit %d %s", c, h.err.String())
	}
	lines := strings.Split(strings.TrimSpace(h.out.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[1], "2026-11-12") || !strings.Contains(lines[1], "11.25") || !strings.Contains(lines[2], "1200") {
		t.Fatalf("%q", lines)
	}
	if c := h.run("candles", "AAPL", "--json", "--limit", "1", "--fields", "date,close"); c != 0 {
		t.Fatal(h.err.String())
	}
	if got := strings.TrimSpace(h.out.String()); got != `[{"close":11.25,"date":"2026-11-12T00:00:00Z"}]` {
		t.Fatalf("json: %s", got)
	}
	if c := h.run("candles", "AAPL", "--raw"); c != 0 || strings.TrimSpace(h.out.String()) != candlesJSON {
		t.Fatalf("raw: %s", h.out.String())
	}
	empty := newHarness(t, "real", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"interval":"OneDay","candles":[{"instrumentId":1001,"candles":[]}]}`)
	})
	if c := empty.run("candles", "1001", "--json"); c != 0 || strings.TrimSpace(empty.out.String()) != "[]" {
		t.Fatalf("empty: %d %s", c, empty.out.String())
	}
}

func TestClosingPricesFiltersLocally(t *testing.T) {
	h := newHarness(t, "real", baseHandler)
	if c := h.run("closing-prices", "AAPL"); c != 0 {
		t.Fatalf("exit %d %s", c, h.err.String())
	}
	var calls []string
	for _, r := range h.reqs {
		if strings.Contains(r, "closing-price") {
			calls = append(calls, r)
		}
	}
	if len(calls) != 1 || calls[0] != "GET /api/v1/market-data/instruments/history/closing-price" {
		t.Fatalf("want one request without parameters: %q", calls)
	}
	lines := strings.Split(strings.TrimSpace(h.out.String()), "\n")
	if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != "id symbol daily dailyDate weekly weeklyDate monthly monthlyDate" ||
		strings.Join(strings.Fields(lines[1]), " ") != "1001 AAPL 11.25 2026-11-12 10.75 2026-11-06 9.125 2026-10-30" {
		t.Fatalf("%q", lines)
	}

	// Requested order, duplicates collapsed, a missing id reported on stderr.
	if c := h.run("closing-prices", "2002", "AAPL", "999", "1001", "--json"); c != 0 {
		t.Fatalf("exit %d %s", c, h.err.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(h.out.Bytes(), &rows); err != nil || len(rows) != 2 || rows[0]["id"] != float64(2002) || rows[1]["id"] != float64(1001) {
		t.Fatalf("%v %s", err, h.out.String())
	}
	if !strings.Contains(h.err.String(), "no closing price returned for id 999") {
		t.Fatalf("missing id not reported: %s", h.err.String())
	}
	if c := h.run("closing-prices", "2002", "AAPL", "--limit", "1", "--fields", "id,daily", "--json"); c != 0 || strings.TrimSpace(h.out.String()) != `[{"daily":77,"id":2002}]` {
		t.Fatalf("limit/fields: %s", h.out.String())
	}
	if c := h.run("closing-prices", "AAPL", "--raw"); c != 0 || strings.TrimSpace(h.out.String()) != closingJSON {
		t.Fatalf("raw: %d %s", c, h.out.String())
	}
	if c := h.run("closing-prices", "999", "--json"); c != ExitError || h.out.Len() != 0 || !strings.Contains(h.err.String(), "999") {
		t.Fatalf("none found: %d out=%s err=%s", c, h.out.String(), h.err.String())
	}
}

func TestSubportfolioTokenFileForcedTo0600(t *testing.T) {
	for name, args := range tokenCommands {
		h := newHarness(t, "real", baseHandler)
		f := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(f, []byte("old contents that are longer than the token\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(f, 0o644); err != nil {
			t.Fatal(err)
		}
		if c := h.run(args("--yes", "--token-file", f)...); c != 0 {
			t.Fatalf("%s: exit %d %s", name, c, h.err.String())
		}
		st, _ := os.Stat(f)
		b, _ := os.ReadFile(f)
		if unixModes() && st.Mode().Perm() != 0o600 || string(b) != fakeSecret+"\n" {
			t.Fatalf("%s: mode %v content %q", name, st.Mode().Perm(), b)
		}
	}
}

func TestSubportfolioUnsafeIDsRejectedBeforeAnyRequest(t *testing.T) {
	bad := []string{"", "a/b", "a?b", "a#b", "a%2Fb", `a\b`, "a b", "a\tb", "a\nb", "..", ".", "a..b", "../x"}
	cmds := map[string]func(string) []string{
		"delete": func(id string) []string { return []string{"subportfolios", "delete", id, "--yes"} },
		"token create": func(id string) []string {
			return []string{"subportfolios", "token", "create", id, "--token-name", "t", "--scope", "demo:read", "--show-token", "--yes"}
		},
		"token delete (portfolio id)": func(id string) []string {
			return []string{"subportfolios", "token", "delete", id, "tok-1", "--yes"}
		},
		"token delete (token id)": func(id string) []string {
			return []string{"subportfolios", "token", "delete", "ap-1", id, "--yes"}
		},
	}
	for name, mk := range cmds {
		for _, id := range bad {
			h := newHarness(t, "real", baseHandler)
			if c := h.run(mk(id)...); c != ExitUsage || len(h.reqs) != 0 {
				t.Errorf("%s %q: exit %d reqs=%v err=%s", name, id, c, h.reqs, h.err.String())
			}
		}
	}
	// Real id formats (UUID, number) pass and are sent as one path segment.
	for _, id := range []string{"0b1c2d3e-aaaa-4bbb-8ccc-123456789abc", "12345"} {
		h := newHarness(t, "real", baseHandler)
		if c := h.run("subportfolios", "delete", id, "--yes"); c != 0 || len(h.reqs) != 1 || h.reqs[0] != "DELETE /api/v1/agent-portfolios/"+id {
			t.Errorf("%s: exit %d %v %s", id, c, h.reqs, h.err.String())
		}
	}
}
