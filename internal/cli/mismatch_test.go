package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRecommendationsCountCapped(t *testing.T) {
	h := newHarness(t, "demo", baseHandler)
	if c := h.run("recommendations", "101"); c != ExitUsage || len(h.reqs) != 0 || !strings.Contains(h.err.String(), "100") {
		t.Fatalf("101: exit %d reqs=%v %s", c, h.reqs, h.err.String())
	}
	if c := h.run("recommendations", "100"); c != 0 || len(h.reqs) != 1 || !strings.HasSuffix(h.reqs[0], "/market-recommendations/100") {
		t.Fatalf("100: exit %d reqs=%v %s", c, h.reqs, h.err.String())
	}
}

// The OpenAPI spells the property InstrumentID on the demo close route and
// InstrumentId on the real one.
func TestClosePositionBodyInstrumentID(t *testing.T) {
	for env, key := range map[string]string{"demo": "InstrumentID", "real": "InstrumentId"} {
		var body map[string]any
		h := newHarness(t, env, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" {
				_ = json.NewDecoder(r.Body).Decode(&body)
			}
			baseHandler(w, r)
		})
		if c := h.run("trade", "close", "777", "--yes"); c != 0 {
			t.Fatalf("%s: exit %d %s", env, c, h.err.String())
		}
		if v, ok := body["UnitsToDeduct"]; body[key] != 1001.0 || len(body) != 2 || !ok || v != nil {
			t.Fatalf("%s: body %v", env, body)
		}
	}
}

func TestConnectWizardStepsFollowAuthGuide(t *testing.T) {
	h := connectHarness(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(portfolioJSON)) }, "PUBLICKEYPUBLICKEY12345", "USERKEYUSERKEYUSERKEY99")
	opened := ""
	h.app.OpenURL = func(u string) { opened = u }
	if c := h.run("connect", "--env", "real"); c != 0 {
		t.Fatalf("exit %d\n%s", c, h.err.String())
	}
	log := h.err.String()
	for _, want := range []string{"Log in to eToro", "Settings > Trading", "API Key Management", "Create New Key", "Demo or Real", "one environment per key",
		"Read or Write", "IP whitelist", "expir", "SMS", "Copy the User Key", "application key", "Never paste keys into a chat",
		"https://api-portal.etoro.com/core/getting-started/authentication"} {
		if !strings.Contains(log, want) {
			t.Errorf("wizard output missing %q in:\n%s", want, log)
		}
	}
	if opened != "https://www.etoro.com" {
		t.Errorf("opened %q", opened)
	}
}
