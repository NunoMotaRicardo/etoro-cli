package etoro

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Instrument is a resolved instrument.
type Instrument struct {
	ID     int64     `json:"id"`
	Symbol string    `json:"symbol,omitempty"`
	Name   string    `json:"name,omitempty"`
	At     time.Time `json:"at"`
}

// SymbolCache is a small on-disk symbol to instrument cache.
type SymbolCache struct {
	Path string
	TTL  time.Duration
	mu   sync.Mutex
	data map[string]Instrument // key: upper-case symbol
	load bool
}

// NewSymbolCache creates a cache stored at path (empty path = memory only).
func NewSymbolCache(path string) *SymbolCache {
	return &SymbolCache{Path: path, TTL: 30 * 24 * time.Hour}
}

func (s *SymbolCache) ensure() {
	if s.load {
		return
	}
	s.load = true
	s.data = map[string]Instrument{}
	if s.Path == "" {
		return
	}
	if b, err := os.ReadFile(s.Path); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
}

func (s *SymbolCache) flush() {
	if s.Path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return
	}
	if b, err := json.Marshal(s.data); err == nil {
		_ = os.WriteFile(s.Path, b, 0o600)
	}
}

// Lookup returns a fresh cached instrument by symbol.
func (s *SymbolCache) Lookup(sym string) (Instrument, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure()
	in, ok := s.data[strings.ToUpper(sym)]
	if !ok || time.Since(in.At) > s.TTL {
		return Instrument{}, false
	}
	return in, true
}

// ByID returns a cached instrument by id.
func (s *SymbolCache) ByID(id int64) (Instrument, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure()
	for _, in := range s.data {
		if in.ID == id && in.Symbol != "" {
			return in, true
		}
	}
	return Instrument{}, false
}

// Put stores instruments.
func (s *SymbolCache) Put(ins ...Instrument) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure()
	for _, in := range ins {
		if in.Symbol == "" || in.ID == 0 {
			continue
		}
		if in.At.IsZero() {
			in.At = time.Now()
		}
		s.data[strings.ToUpper(in.Symbol)] = in
	}
	s.flush()
}

// InstrumentFrom reads an instrument from any of the provider's instrument shapes.
func InstrumentFrom(o map[string]any) Instrument {
	id, _ := Int(o, "instrumentId", "instrumentID", "id")
	return Instrument{
		ID:     id,
		Symbol: Str(o, "internalSymbolFull", "symbolFull", "symbol"),
		Name:   Str(o, "displayname", "instrumentDisplayName", "displayName", "name"),
		At:     time.Now(),
	}
}

const (
	// ExactSearchPath filters by exact symbol (internalSymbolFull). It has no free-text filter.
	ExactSearchPath = "/market-data/search"
	// TextSearchPath is the free-text instrument search; it takes only query and limit.
	TextSearchPath = "/api/v2/market-data/instruments/search"
	// TextSearchMaxLimit is the largest limit TextSearchPath accepts.
	TextSearchMaxLimit = 50
)

// ExactSearchQuery looks one symbol up on ExactSearchPath.
func ExactSearchQuery(symbol string) []KV {
	return []KV{{"fields", "instrumentId,internalSymbolFull,displayname"}, {"internalSymbolFull", strings.ToUpper(symbol)}}
}

// TextSearchQuery searches TextSearchPath.
func TextSearchQuery(text string, limit int) []KV {
	return []KV{{"query", text}, {"limit", strconv.Itoa(limit)}}
}

// Resolve turns a symbol or numeric id into an instrument. Numeric input is
// returned as-is (no network). Symbols hit the cache first, then the exact
// lookup, then free-text search; either way only an exact symbol match counts.
// Trades resolve through here, so a free-text match must be the only
// instrument with that symbol, and nothing else from free text is cached.
func (c *Client) Resolve(ctx context.Context, cache *SymbolCache, ref string) (Instrument, error) {
	ref = strings.TrimSpace(ref)
	if n, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if in, ok := cache.ByID(n); ok {
			return in, nil
		}
		return Instrument{ID: n}, nil
	}
	if ref == "" {
		return Instrument{}, fmt.Errorf("empty symbol")
	}
	if in, ok := cache.Lookup(ref); ok {
		return in, nil
	}
	exact, err := c.instruments(ctx, ExactSearchPath, ExactSearchQuery(ref))
	if err != nil {
		return Instrument{}, err
	}
	for i, in := range exact {
		if strings.EqualFold(in.Symbol, ref) {
			cache.Put(exact[:i+1]...)
			return in, nil
		}
	}
	cache.Put(exact...)
	// The provider's maximum, so that as few duplicates as possible stay unseen.
	found, err := c.instruments(ctx, TextSearchPath, TextSearchQuery(ref, TextSearchMaxLimit))
	if err != nil {
		return Instrument{}, err
	}
	var matches []Instrument
	ids := map[int64]bool{}
	for _, in := range found {
		if strings.EqualFold(in.Symbol, ref) && !ids[in.ID] {
			ids[in.ID] = true
			matches = append(matches, in)
		}
	}
	if len(matches) == 1 {
		cache.Put(matches[0])
		return matches[0], nil
	}
	if len(matches) > 1 {
		list := make([]string, len(matches))
		for i, in := range matches {
			list[i] = strconv.FormatInt(in.ID, 10)
			if in.Name != "" {
				list[i] += " (" + in.Name + ")"
			}
		}
		return Instrument{}, fmt.Errorf("symbol %q is ambiguous: instrument ids %s; pass the numeric id", ref, strings.Join(list, ", "))
	}
	hint := ""
	if seen := append(exact, found...); len(seen) > 0 {
		var names []string
		for i, in := range seen {
			if i == 5 {
				break
			}
			names = append(names, in.Symbol)
		}
		hint = "; did you mean " + strings.Join(names, ", ") + "?"
	}
	return Instrument{}, fmt.Errorf("symbol %q not found%s (try `etoro-cli search %s`)", ref, hint, ref)
}

// instruments reads the instruments (those with an id) from a search route.
func (c *Client) instruments(ctx context.Context, path string, q []KV) ([]Instrument, error) {
	v, _, err := c.Get(ctx, path, q...)
	if err != nil {
		return nil, err
	}
	var out []Instrument
	for _, o := range FindArray(v) {
		if in := InstrumentFrom(o); in.ID != 0 {
			out = append(out, in)
		}
	}
	return out, nil
}

// Names returns id -> symbol for the ids, using the cache then /market-data/instruments.
// Failures are ignored: callers fall back to showing ids.
func (c *Client) Names(ctx context.Context, cache *SymbolCache, ids []int64) map[int64]string {
	out := map[int64]string{}
	var missing []int64
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] || id == 0 {
			continue
		}
		seen[id] = true
		if in, ok := cache.ByID(id); ok {
			out[id] = in.Symbol
		} else {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return out
	}
	bodies, _, err := c.GetIDs(ctx, "/market-data/instruments", "instrumentIds", missing, nil, 100)
	if err != nil {
		return out
	}
	var found []Instrument
	for _, b := range bodies {
		for _, o := range FindArray(b) {
			in := InstrumentFrom(o)
			if in.ID != 0 && in.Symbol != "" {
				found = append(found, in)
				out[in.ID] = in.Symbol
			}
		}
	}
	cache.Put(found...)
	return out
}
