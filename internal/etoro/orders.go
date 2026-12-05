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
	st, err := c.lookupOrder(ctx, KV{"referenceId", ref})
	switch {
	case err != nil:
		if fallback == nil {
			res.Detail = "orders:lookup failed: " + err.Error()
			return res
		}
		f := c.reconcile(ctx, cause, fallback)
		f.Ref = ref
		f.Detail = "orders:lookup failed (" + err.Error() + "); portfolio: " + f.Detail
		return f
	case st.Missing:
		return c.missingOrder(ctx, res, fallback)
	}
	res.ID = st.ID
	switch st.Code {
	case 3, 5: // Filled, PartiallyFilled
		res.Outcome, res.Detail = OutcomeFound, fmt.Sprintf("orders:lookup shows order %s executed (%s)", st.ID, st.Name)
	case 1, 2, 11, 12: // Received, Placed, WaitingForMarket, PendingTriggeredRate
		res.Outcome, res.Detail = OutcomeFound, fmt.Sprintf("orders:lookup shows order %s accepted and pending, not executed yet (%s)", st.ID, st.Name)
	case 4, 10: // Rejected, RejectedPartiallyFilled
		res.Outcome, res.Detail = OutcomeRejected, fmt.Sprintf("order %s, %s%s", st.ID, st.Name, st.Error)
		if st.Code == 10 {
			res.Detail += " (partly filled before the rejection: check the portfolio)"
		}
	default:
		res.Detail = "orders:lookup returned an unexpected " + st.Name
	}
	return res
}

// orderStatus is what a status read says about one order.
type orderStatus struct {
	Missing bool // the read worked and knows no such order
	ID      string
	Code    int64
	Name    string // "status 3 Filled"
	Error   string // ", error 604 insufficient funds" or ""
}

func statusText(code, name, errCode, errMsg string) (string, string) {
	e := strings.TrimSpace(errCode + " " + errMsg)
	if e == "0" {
		e = ""
	}
	if e != "" {
		e = ", error " + e
	}
	return strings.TrimSpace("status " + code + " " + name), e
}

// readStatus reads a status resource; a 404 or an empty body is Missing.
func (c *Client) readStatus(ctx context.Context, path string, q ...KV) (map[string]any, bool, error) {
	v, raw, err := c.Get(ctx, path, q...)
	if ae, ok := AsAPIError(err); ok && ae.Status == http.StatusNotFound {
		return nil, true, nil
	}
	if err != nil && raw != nil && len(bytes.TrimSpace(raw)) == 0 {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	m, _ := v.(map[string]any)
	return m, emptyJSON(v), nil
}

// lookupOrder reads a v2 order by orderId or referenceId.
func (c *Client) lookupOrder(ctx context.Context, by KV) (orderStatus, error) {
	m, missing, err := c.readStatus(ctx, c.LookupPath(), by)
	if err != nil || missing {
		return orderStatus{Missing: missing}, err
	}
	s := Obj(m, "status")
	st := orderStatus{ID: Str(m, "orderId")}
	st.Code, _ = Int(s, "id")
	st.Name, st.Error = statusText(Str(s, "id"), Str(s, "name"), Str(s, "errorCode"), Str(s, "errorMessage"))
	return st, nil
}

// CloseOrderPath is the v1 status resource of a close order.
func (c *Client) CloseOrderPath(id string) string {
	env := "real"
	if c.Env == "demo" {
		env = "demo"
	}
	return "/trading/info/" + env + "/close-orders/" + id
}

// closeOrder reads a close order; its statusID uses the same values as v2 orders.
func (c *Client) closeOrder(ctx context.Context, id string) (orderStatus, error) {
	m, missing, err := c.readStatus(ctx, c.CloseOrderPath(id))
	if err != nil || missing {
		return orderStatus{Missing: missing}, err
	}
	st := orderStatus{ID: id}
	st.Code, _ = Int(m, "statusID")
	st.Name, st.Error = statusText(Str(m, "statusID"), "", Str(m, "errorCode"), Str(m, "errorMessage"))
	return st, nil
}

// cancelState judges a cancellation by the status of its target order.
// ok means the cancel took effect or is in progress; known is false for
// statuses that say nothing either way.
func cancelState(st orderStatus) (ok, known bool, detail string) {
	switch st.Code {
	case 7, 9:
		return true, true, fmt.Sprintf("order %s is cancelled (%s)", st.ID, st.Name)
	case 6:
		return true, true, fmt.Sprintf("cancellation of order %s is in progress (%s)", st.ID, st.Name)
	case 3:
		return false, true, fmt.Sprintf("order %s was already executed (%s)", st.ID, st.Name)
	case 1, 2, 5, 11, 12:
		return false, true, fmt.Sprintf("order %s is still pending (%s)", st.ID, st.Name)
	case 4, 8, 10:
		return false, true, fmt.Sprintf("order %s can no longer execute, but not because it was cancelled (%s%s)", st.ID, st.Name, st.Error)
	}
	return false, false, fmt.Sprintf("order %s has an unexpected %s", st.ID, st.Name)
}

// CancelOrder cancels a pending open or limit order through v2. The DELETE is
// sent once. A 2xx only means the request was accepted, so the order is looked
// up once: Outcome is OutcomePlaced (accepted; Detail says what the lookup
// shows) or OutcomeNotFound if the order had already executed. An unclear
// answer is settled by the lookup alone.
func (c *Client) CancelOrder(ctx context.Context, id string) (TradeResult, error) {
	res, err := c.PlaceTrade(ctx, Request{Method: http.MethodDelete, Path: c.OrdersPath() + "/" + id}, nil)
	if err != nil {
		return res, err
	}
	lost := res.Outcome != OutcomePlaced
	if lost {
		c.Sleep(c.ReconcileWait)
	}
	res.ID = id
	st, lerr := c.lookupOrder(ctx, KV{"orderId", id})
	st.ID = id
	ok, known, detail := false, false, ""
	switch {
	case lerr != nil:
		detail = "orders:lookup failed: " + lerr.Error()
	case st.Missing:
		detail = "orders:lookup knows no such order"
	default:
		ok, known, detail = cancelState(st)
		detail = "orders:lookup shows " + detail
	}
	res.Detail = detail
	switch {
	case !lost && st.Code == 3:
		res.Outcome = OutcomeNotFound
	case !lost && !ok:
		res.Detail = "not yet confirmed: " + detail
	case !lost:
	case ok:
		res.Outcome = OutcomeFound
	case known:
		res.Outcome = OutcomeNotFound
	}
	return res, nil
}

// CancelCloseOrder cancels a pending close order (v1, sent once). An unclear
// answer is settled by reading that close order, never by guessing.
func (c *Client) CancelCloseOrder(ctx context.Context, path, id string) (TradeResult, error) {
	res, err := c.PlaceTrade(ctx, Request{Method: http.MethodDelete, Path: path}, nil)
	if err != nil || res.Outcome == OutcomePlaced {
		res.ID = id
		return res, err
	}
	c.Sleep(c.ReconcileWait)
	res.ID, res.Source = id, "close-orders"
	st, serr := c.closeOrder(ctx, id)
	switch {
	case serr != nil:
		res.Detail = "close-orders read failed: " + serr.Error()
	case st.Missing:
		res.Detail = "close-orders knows no such order"
	default:
		ok, known, detail := cancelState(st)
		res.Detail = "close-orders shows " + detail
		if ok {
			res.Outcome = OutcomeFound
		} else if known {
			res.Outcome = OutcomeNotFound
		}
	}
	return res, nil
}

// PlaceClose sends a close-position order once. An unclear answer is checked
// against the portfolio; if that reveals a new close order for the position,
// its own status (close-orders/{id}) decides. baseline holds the ids that
// existed before the request.
func (c *Client) PlaceClose(ctx context.Context, r Request, positionID string, partial bool, units float64, baseline map[string]bool) (TradeResult, error) {
	res, err := c.PlaceTrade(ctx, r, nil)
	if err != nil {
		return res, err
	}
	if res.Outcome == OutcomePlaced {
		v, _ := Decode(res.Resp.Body)
		m, _ := v.(map[string]any)
		res.ID = Str(Obj(m, "orderForClose"), "orderID", "orderId")
		return res, nil
	}
	var closeID string
	match := CloseMatcher(positionID, partial, units)
	res = c.reconcile(ctx, res.Cause, func(cp map[string]any) (bool, string) {
		// Close orders that were already pending say nothing about this request.
		var fresh []any
		for _, o := range CloseOrders(cp) {
			id := Str(o, "orderId", "orderID")
			if baseline["o:"+id] {
				continue
			}
			fresh = append(fresh, o)
			if Str(o, "positionId", "positionID") == positionID {
				closeID = id
			}
		}
		only := map[string]any{"positions": cp["positions"], "ordersForClose": fresh}
		return match(only)
	})
	if closeID == "" {
		return res, nil
	}
	st, serr := c.closeOrder(ctx, closeID)
	if serr != nil || st.Missing {
		return res, nil
	}
	res.ID, res.Source = closeID, "close-orders"
	switch st.Code {
	case 3, 5:
		res.Outcome, res.Detail = OutcomeFound, fmt.Sprintf("close-orders shows close order %s executed (%s)", closeID, st.Name)
	case 1, 2, 11:
		res.Outcome, res.Detail = OutcomeFound, fmt.Sprintf("close-orders shows close order %s pending, not executed yet (%s)", closeID, st.Name)
	case 4, 8, 10:
		res.Outcome, res.Detail = OutcomeRejected, fmt.Sprintf("close order %s, %s%s", closeID, st.Name, st.Error)
	case 6, 7, 9:
		res.Outcome, res.Detail = OutcomeRejected, fmt.Sprintf("close order %s was cancelled (%s)", closeID, st.Name)
	default:
		res.Outcome, res.Detail = OutcomeUnknown, fmt.Sprintf("close order %s has an unexpected %s", closeID, st.Name)
	}
	return res, nil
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
