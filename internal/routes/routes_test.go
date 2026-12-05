package routes

import (
	"reflect"
	"testing"
)

func TestEmbeddedSnapshot(t *testing.T) {
	s, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Routes) < 100 || s.APIVersion == "" || s.FetchedAt == "" {
		t.Fatalf("snapshot looks wrong: %d routes %q", len(s.Routes), s.APIVersion)
	}
	r, ok := s.Match("POST", "/trading/execution/demo/market-close-orders/positions/42")
	if !ok || !r.Mutating {
		t.Fatalf("close route should match and be mutating: %+v", r)
	}
	if r, ok := s.Match("POST", "/api/v2/trading/info/costs"); !ok || !r.ReadOnlyPost || r.Mutating {
		t.Fatalf("what-if costs is a read-only POST: %+v", r)
	}
	if got := s.Search("rename watchlist", false); len(got) != 1 {
		t.Fatalf("search: %v", got)
	}
}

func TestParseFormatsAndDiff(t *testing.T) {
	mcp := `{"apiVersion":"v1","routes":{"a":"GET /api/v1/x - Get x","b":"[DEPRECATED] POST /api/v1/y/{id} - Old y"},"mutatingRouteIds":["b"],"deprecatedRouteIds":["b"]}`
	s, err := Parse([]byte(mcp))
	if err != nil || len(s.Routes) != 2 || !s.Routes[1].Deprecated && !s.Routes[0].Deprecated {
		t.Fatalf("%+v %v", s, err)
	}
	oa := `{"info":{"version":"2"},"paths":{"/x":{"get":{"summary":"Get x"}},"/z":{"delete":{"summary":"Del z"}}}}`
	o, err := Parse([]byte(oa))
	if err != nil || o.APIVersion != "2" || len(o.Routes) != 2 {
		t.Fatalf("%+v %v", o, err)
	}
	d := Compare(s, o)
	if len(d.Added) != 1 || len(d.Removed) != 1 {
		t.Fatalf("%+v", d)
	}
	if s.Hash() == o.Hash() {
		t.Fatal("hash should differ")
	}
}

// These POSTs skip the write gate in `etoro-cli api`. A snapshot refresh must
// neither lose nor gain one without this list being edited on purpose.
func TestEmbeddedReadOnlyPostsAndFlags(t *testing.T) {
	s, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var ro []string
	for _, r := range s.Routes {
		if r.ReadOnlyPost {
			if r.Method != "POST" || r.Mutating {
				t.Fatalf("bad read-only flag: %+v", r)
			}
			ro = append(ro, r.Path)
		}
	}
	want := []string{
		"/api/v1/trading/info/aggregate-portfolio",
		"/api/v1/trading/info/demo/aggregate-portfolio",
		"/api/v2/trading/copy/demo/eligibility",
		"/api/v2/trading/copy/eligibility",
		"/api/v2/trading/info/costs",
		"/api/v2/trading/info/demo/costs",
		"/api/v2/trading/info/demo/eligibility",
		"/api/v2/trading/info/eligibility",
		"/api/v2/watchlists",
	}
	if !reflect.DeepEqual(ro, want) {
		t.Fatalf("read-only POSTs: %v", ro)
	}
	if r, ok := s.Match("POST", "/trading/execution/market-open-orders/by-amount"); !ok || !r.Deprecated || !r.Mutating {
		t.Fatalf("v1 open should be deprecated and mutating: %+v", r)
	}
	if r, ok := s.Match("POST", "/api/v2/trading/execution/orders"); !ok || r.Deprecated || r.Unlisted || !r.Mutating {
		t.Fatalf("v2 orders: %+v", r)
	}
	if r, ok := s.Match("GET", "/keydata/x"); !ok || !r.Unlisted || r.Mutating {
		t.Fatalf("keydata should be unlisted: %+v", r)
	}
}

func TestRefreshFromOpenAPI(t *testing.T) {
	prev := Snapshot{Routes: []Route{
		{Method: "POST", Path: "/api/v1/q", ReadOnlyPost: true},
		{Method: "GET", Path: "/api/v1/gone"},
		{Method: "GET", Path: "/api/v1/back", Unlisted: true, Deprecated: true},
	}}
	main, err := Parse([]byte(`{"info":{"version":"v2"},"paths":{"/api/v1/q":{"post":{},"delete":{}},"/api/v1/new":{"post":{"x-read-only":true}},"/api/v1/back":{"get":{}}}}`))
	if err != nil || !main.IsOpenAPI() {
		t.Fatalf("%+v %v", main, err)
	}
	dep, err := Parse([]byte(`{"paths":{"/api/v1/old":{"post":{}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	n := Refresh(prev, main.WithDeprecated(dep))
	got := map[string]Route{}
	for _, r := range n.Routes {
		got[key(r)] = r
	}
	if len(got) != 6 || n.APIVersion != "v2" {
		t.Fatalf("%+v", n)
	}
	if r := got["POST /q"]; !r.ReadOnlyPost || r.Mutating {
		t.Fatalf("flag lost: %+v", r)
	}
	for _, k := range []string{"DELETE /q", "POST /new", "POST /old"} {
		if r := got[k]; r.ReadOnlyPost || !r.Mutating {
			t.Fatalf("%s must stay a write: %+v", k, r)
		}
	}
	if !got["POST /old"].Deprecated || got["GET /back"].Deprecated || got["GET /back"].Unlisted || !got["GET /gone"].Unlisted {
		t.Fatalf("%+v", got)
	}
}
