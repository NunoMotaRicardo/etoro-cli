package etoro

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
)

func (c *Client) demoSeg() string {
	if c.Env == "demo" {
		return "demo/"
	}
	return ""
}

// OrdersPath is the v2 order endpoint of the client environment.
func (c *Client) OrdersPath() string { return "/api/v2/trading/execution/" + c.demoSeg() + "orders" }

// LookupPath is the v2 order lookup endpoint of the client environment.
func (c *Client) LookupPath() string { return "/api/v2/trading/info/" + c.demoSeg() + "orders:lookup" }

// PlaceOrder sends a v2 order once under its own request id, which eToro echoes
// as referenceId. A 2xx means accepted, not executed. An unclear answer is
// settled by looking the referenceId up; fallback (may be nil) reads the
// portfolio only when the lookup itself fails.
func (c *Client) PlaceOrder(ctx context.Context, body []byte, fallback Matcher) (TradeResult, error) {
	r := Request{Method: http.MethodPost, Path: c.OrdersPath(), Body: body, Kind: KindTrade, RequestID: NewRequestID()}
	resp, err := c.Do(ctx, r)
	if err != nil {
		if amb, ok := err.(*AmbiguousError); ok {
			return c.reconcileOrder(ctx, amb.Cause, r.RequestID, fallback), nil
		}
		return TradeResult{}, err
	}
	v, derr := Decode(resp.Body)
	m, _ := v.(map[string]any)
	id := Str(m, "orderId")
	if derr != nil || id == "" {
		return c.reconcileOrder(ctx, "2xx answer without an orderId", r.RequestID, fallback), nil
	}
	ref := Str(m, "referenceId")
	if ref == "" {
		ref = r.RequestID
	}
	return TradeResult{Outcome: OutcomePlaced, Resp: resp, ID: id, Ref: ref}, nil
}

// missingOrder handles a lookup that knows no such order. eToro may not have
// indexed a just-sent order yet, so this never proves it did not land: only a
// portfolio match settles it, anything else stays unknown.
func (c *Client) missingOrder(ctx context.Context, res TradeResult, fallback Matcher) TradeResult {
	res.Detail = "orders:lookup knows no such order (it may not be indexed yet)"
	if fallback == nil {
		return res
	}
	f := c.reconcile(ctx, res.Cause, fallback)
	if f.Outcome != OutcomeFound {
		res.Detail += "; portfolio: " + f.Detail
		return res
	}
	f.Ref = res.Ref
	f.Detail = "orders:lookup knows no such order; portfolio: " + f.Detail
	return f
}

func (c *Client) reconcileOrder(ctx context.Context, cause, ref string, fallback Matcher) TradeResult {
	res := TradeResult{Outcome: OutcomeUnknown, Cause: cause, Ref: ref}
	c.Sleep(c.ReconcileWait)
	v, raw, err := c.Get(ctx, c.LookupPath(), KV{"referenceId", ref})
	switch ae, isAPI := AsAPIError(err); {
	case isAPI && ae.Status == http.StatusNotFound, err != nil && raw != nil && len(bytes.TrimSpace(raw)) == 0:
		return c.missingOrder(ctx, res, fallback)
	case err != nil:
		if fallback == nil {
			res.Detail = "orders:lookup failed: " + err.Error()
			return res
		}
		f := c.reconcile(ctx, cause, fallback)
		f.Ref = ref
		f.Detail = "orders:lookup failed (" + err.Error() + "); portfolio: " + f.Detail
		return f
	}
	if emptyJSON(v) {
		return c.missingOrder(ctx, res, fallback)
	}
	m, _ := v.(map[string]any)
	res.ID = Str(m, "orderId")
	st := Obj(m, "status")
	code, _ := Int(st, "id")
	name := strings.TrimSpace(fmt.Sprintf("status %s %s", Str(st, "id"), Str(st, "name")))
	switch code {
	case 3, 5: // Filled, PartiallyFilled
		res.Outcome, res.Detail = OutcomeFound, fmt.Sprintf("orders:lookup shows order %s executed (%s)", res.ID, name)
	case 1, 2, 11, 12: // Received, Placed, WaitingForMarket, PendingTriggeredRate
		res.Outcome, res.Detail = OutcomeFound, fmt.Sprintf("orders:lookup shows order %s accepted and pending, not executed yet (%s)", res.ID, name)
	case 4, 10: // Rejected, RejectedPartiallyFilled
		res.Outcome, res.Detail = OutcomeRejected, strings.TrimSpace(fmt.Sprintf("order %s, %s, error %s %s", res.ID, name, Str(st, "errorCode"), Str(st, "errorMessage")))
		if code == 10 {
			res.Detail += " (partly filled before the rejection)"
		}
	default:
		res.Detail = "orders:lookup returned an unexpected " + name
	}
	return res
}

// emptyJSON is true for null, {} and [].
func emptyJSON(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(t) == 0
	case []any:
		return len(t) == 0
	}
	return false
}
