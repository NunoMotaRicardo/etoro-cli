package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/NunoMotaRicardo/etoro-cli/internal/auth"
	"github.com/NunoMotaRicardo/etoro-cli/internal/etoro"
)

func side(o map[string]any) string {
	if b, ok := etoro.Bool(o, "isBuy"); ok {
		if b {
			return "buy"
		}
		return "sell"
	}
	return "-"
}

func positionPnL(p map[string]any) any {
	if u := etoro.Obj(p, "unrealizedPnL"); u != nil {
		if v, ok := etoro.Key(u, "pnL", "pnl"); ok {
			return v
		}
	}
	if v, ok := etoro.Key(p, "pnL"); ok {
		return v
	}
	return nil
}

func (a *App) portfolioDoc(cmd *cobra.Command, cl *etoro.Client, env string, withPnl bool) (*Doc, error) {
	cp, raw, err := cl.FetchPortfolio(cmd.Context(), withPnl)
	if err != nil {
		return nil, a.apiErr(err)
	}
	pos, oo, lo, co := etoro.Positions(cp), etoro.OpenOrders(cp), etoro.LimitOrders(cp), etoro.CloseOrders(cp)
	var idl []int64
	for _, l := range [][]map[string]any{pos, oo, lo, co} {
		for _, o := range l {
			id, _ := etoro.Int(o, "instrumentId", "instrumentID")
			idl = append(idl, id)
		}
	}
	names := cl.Names(cmd.Context(), a.symbols(), idl)
	sym := func(o map[string]any) any {
		id, _ := etoro.Int(o, "instrumentId", "instrumentID")
		if s := names[id]; s != "" {
			return s
		}
		return id
	}
	d := &Doc{Raw: [][]byte{raw}}
	d.KV = append(d.KV, KV{"environment", env})
	if v, ok := etoro.Key(cp, "credit"); ok {
		d.KV = append(d.KV, KV{"credit", v})
	}
	if v, ok := etoro.Key(cp, "unrealizedPnL"); ok && isScalar(v) {
		d.KV = append(d.KV, KV{"unrealizedPnL", v})
	}
	d.KV = append(d.KV, KV{"mirrors", len(etoro.Arr(cp, "mirrors"))})
	pt := Table{Name: "positions", Cols: []string{"positionId", "symbol", "side", "units", "amount", "leverage", "openRate", "stopLoss", "takeProfit"}}
	if withPnl {
		pt.Cols = append(pt.Cols, "pnl")
	}
	for _, p := range pos {
		row := []any{field(p, "positionId", "positionID"), sym(p), side(p), field(p, "units"), field(p, "amount"), field(p, "leverage"),
			field(p, "openRate"), field(p, "stopLossRate"), field(p, "takeProfitRate")}
		if withPnl {
			row = append(row, positionPnL(p))
		}
		pt.Rows = append(pt.Rows, row)
	}
	ot := Table{Name: "orders", Cols: []string{"orderId", "kind", "symbol", "side", "amount", "units", "rate", "leverage", "positionId"}}
	add := func(kind string, l []map[string]any) {
		for _, o := range l {
			ot.Rows = append(ot.Rows, []any{field(o, "orderId", "orderID"), kind, sym(o), side(o), field(o, "amount"),
				field(o, "amountInUnits", "units", "unitsToDeduct"), field(o, "rate"), field(o, "leverage"), field(o, "positionId", "positionID")})
		}
	}
	add("open", oo)
	add("limit", lo)
	add("close", co)
	d.Tables = []Table{pt, ot}
	return d, nil
}

func (a *App) cmdPortfolio(pnl bool) *cobra.Command {
	use, short := "portfolio", "Compact positions and pending orders (demo by default)"
	if pnl {
		use, short = "pnl", "Positions with live PnL and total unrealized PnL"
	}
	return &cobra.Command{
		Use: use, Short: short, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, env, err := a.client()
			if err != nil {
				return err
			}
			d, err := a.portfolioDoc(cmd, cl, env, pnl)
			if err != nil {
				return err
			}
			return a.emit(d)
		},
	}
}

func (a *App) cmdHistory() *cobra.Command {
	var since string
	var page, size int
	c := &cobra.Command{
		Use:   "history --since YYYY-MM-DD",
		Short: "Closed trade history (the real endpoint needs a real key)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := time.Parse("2006-01-02", since); err != nil {
				return fail(ExitUsage, "--since must be YYYY-MM-DD")
			}
			cl, env, err := a.client()
			if err != nil {
				return err
			}
			path := "/trading/info/trade/history"
			if env == auth.Demo {
				path = "/trading/info/trade/demo/history"
			}
			q := []etoro.KV{{K: "minDate", V: since}, {K: "page", V: strconv.Itoa(page)}, {K: "pageSize", V: strconv.Itoa(size)}}
			v, raw, err := cl.Get(cmd.Context(), path, q...)
			if err != nil {
				if ae, ok := etoro.AsAPIError(err); ok && ae.IsInsufficientPermissions() {
					return fail(ExitError, "%s -- trade history needs a key for this environment: the real history endpoint rejects demo keys (InsufficientPermissions). Use `etoro-cli --real history` with a real key", ae.Error())
				}
				return a.apiErr(err)
			}
			return a.emit(autoDocWith(v, raw))
		},
	}
	c.Flags().StringVar(&since, "since", "", "earliest date, YYYY-MM-DD (required)")
	c.Flags().IntVar(&page, "page", 1, "page number")
	c.Flags().IntVar(&size, "page-size", 50, "rows per page")
	_ = c.MarkFlagRequired("since")
	return c
}

func autoDocWith(v any, raw []byte) *Doc { return autoDoc(v, raw) }

// ---- trading ----

func (a *App) execPath(env, tail string) string {
	if env == auth.Demo {
		return "/trading/execution/demo/" + tail
	}
	return "/trading/execution/" + tail
}

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

type orderFlags struct {
	buy, sell     bool
	amount, units float64
	leverage      int
	sl, tp, rate  float64
	tsl           bool
}

func (o *orderFlags) bind(c *cobra.Command, withRate bool) {
	f := c.Flags()
	f.BoolVar(&o.buy, "buy", false, "open a long position")
	f.BoolVar(&o.sell, "sell", false, "open a short position")
	f.Float64Var(&o.amount, "amount", 0, "cash amount (USD) to invest")
	f.Float64Var(&o.units, "units", 0, "number of units")
	f.IntVar(&o.leverage, "leverage", 1, "leverage (default 1; never inferred)")
	f.Float64Var(&o.sl, "sl", 0, "stop-loss rate (omitted unless given)")
	f.Float64Var(&o.tp, "tp", 0, "take-profit rate (omitted unless given)")
	f.BoolVar(&o.tsl, "tsl", false, "enable trailing stop-loss (with --sl)")
	if withRate {
		f.Float64Var(&o.rate, "rate", 0, "trigger price (better than market: lower for buy, higher for sell)")
	}
}

func (o *orderFlags) validate(cmd *cobra.Command, withRate bool) error {
	if o.buy == o.sell {
		return fail(ExitUsage, "give exactly one of --buy or --sell")
	}
	if (cmd.Flags().Changed("amount")) == (cmd.Flags().Changed("units")) {
		return fail(ExitUsage, "give exactly one of --amount or --units")
	}
	if cmd.Flags().Changed("amount") && o.amount <= 0 || cmd.Flags().Changed("units") && o.units <= 0 {
		return fail(ExitUsage, "--amount/--units must be positive")
	}
	if o.leverage < 1 {
		return fail(ExitUsage, "--leverage must be >= 1")
	}
	if withRate && o.rate <= 0 {
		return fail(ExitUsage, "--rate is required for limit orders")
	}
	return o.requireStop(cmd)
}

// requireStop rejects, before anything is sent, the orders eToro only accepts
// with a stop-loss. A stop-loss is never invented.
func (o *orderFlags) requireStop(cmd *cobra.Command) error {
	hasSL := cmd.Flags().Changed("sl")
	if hasSL && o.sl <= 0 || cmd.Flags().Changed("tp") && o.tp <= 0 {
		return fail(ExitUsage, "--sl/--tp must be positive rates")
	}
	var why []string
	if o.sell {
		why = append(why, "--sell (short)")
	}
	if o.leverage > 1 {
		why = append(why, "--leverage above 1")
	}
	if o.tsl {
		why = append(why, "--tsl")
	}
	if !hasSL && len(why) > 0 {
		return fail(ExitUsage, "%s requires a stop-loss: give --sl <rate> (none is chosen for you)", strings.Join(why, ", "))
	}
	return nil
}

// body builds a v2 open order: at market, or market-if-touched at --rate when
// limit is set. instrumentId is sent, never symbol, and settlementType is left
// to eToro.
func (o *orderFlags) body(cmd *cobra.Command, in etoro.Instrument, limit bool) (map[string]any, string) {
	b := map[string]any{"action": "open", "transaction": "buy", "instrumentId": in.ID, "orderType": "mkt", "leverage": o.leverage}
	if o.sell {
		b["transaction"] = "sellShort"
	}
	size := ""
	if cmd.Flags().Changed("amount") {
		b["amount"], b["orderCurrency"] = o.amount, "usd"
		size = "amount $" + fmtNum(o.amount)
	} else {
		b["units"] = o.units
		size = "units " + fmtNum(o.units)
	}
	if limit {
		b["orderType"], b["triggerRate"] = "mit", o.rate
		size += " at rate " + fmtNum(o.rate)
	}
	if cmd.Flags().Changed("sl") {
		b["stopLossRate"] = o.sl
		size += " SL " + fmtNum(o.sl)
		if o.tsl {
			b["stopLossType"] = "trailing"
			size += " (trailing)"
		}
	}
	if cmd.Flags().Changed("tp") {
		b["takeProfitRate"] = o.tp
		size += " TP " + fmtNum(o.tp)
	}
	return b, size
}

func label(in etoro.Instrument, ref string) string {
	if in.Symbol != "" {
		return fmt.Sprintf("%s (id %d)", in.Symbol, in.ID)
	}
	return "id " + ref
}

func sideWord(buy bool) string {
	if buy {
		return "BUY"
	}
	return "SELL"
}

// tradeReport renders the result of a v1 close order or close-order cancel.
func (a *App) tradeReport(res etoro.TradeResult, verb string) error {
	check := "`etoro-cli portfolio`"
	switch res.Outcome {
	case etoro.OutcomePlaced:
		id := "(no id in response)"
		if res.ID != "" {
			id = res.ID
		}
		fmt.Fprintf(a.Out, "ok: %s accepted, orderId %s. Verify with %s.\n", verb, id, check)
		if a.fRaw && res.Resp != nil {
			return a.printBody(res.Resp.Body)
		}
		return nil
	case etoro.OutcomeFound:
		shows := res.Detail
		if res.Source == "" {
			shows = fmt.Sprintf("the portfolio shows the %s landed: %s", verb, res.Detail)
		}
		fmt.Fprintf(a.Out, "ok: response was unclear (%s) but %s. Nothing was resent.\n", res.Cause, shows)
		return nil
	case etoro.OutcomeRejected:
		return fail(ExitError, "%s did not go through: %s (the first response was unclear: %s). Nothing was resent; check %s", verb, res.Detail, res.Cause, check)
	case etoro.OutcomeNotFound:
		return fail(ExitError, "%s did not land: response was unclear (%s); %s. It was NOT resent; check %s, and only then ask whether to send it again", verb, res.Cause, res.Detail, check)
	default:
		return fail(ExitAmbiguous, "%s outcome unknown (%s; %s). Do NOT resend. Run %s and look for it before doing anything else", verb, res.Cause, res.Detail, check)
	}
}

// orderReport renders the result of a v2 order.
func (a *App) orderReport(cl *etoro.Client, res etoro.TradeResult, verb string) error {
	check := fmt.Sprintf("`etoro-cli portfolio` and `etoro-cli api GET %s -q referenceId=%s`", cl.LookupPath(), res.Ref)
	switch res.Outcome {
	case etoro.OutcomePlaced:
		fmt.Fprintf(a.Out, "ok: %s accepted (not yet executed): orderId %s, referenceId %s. Verify with `etoro-cli portfolio`.\n", verb, res.ID, res.Ref)
		if a.fRaw && res.Resp != nil {
			return a.printBody(res.Resp.Body)
		}
		return nil
	case etoro.OutcomeFound:
		fmt.Fprintf(a.Out, "ok: response was unclear (%s) but %s (referenceId %s). Nothing was resent.\n", res.Cause, res.Detail, res.Ref)
		return nil
	case etoro.OutcomeRejected:
		return fail(ExitError, "%s was rejected: %s (referenceId %s; the first response was unclear: %s). Nothing was resent", verb, res.Detail, res.Ref, res.Cause)
	case etoro.OutcomeNotFound:
		return fail(ExitError, "%s did not land: response was unclear (%s); %s (referenceId %s). It was NOT resent; check %s, and only then ask whether to send it again as a new order", verb, res.Cause, res.Detail, res.Ref, check)
	default:
		return fail(ExitAmbiguous, "%s outcome unknown (%s; %s; referenceId %s). Do NOT resend. Check %s before doing anything else", verb, res.Cause, res.Detail, res.Ref, check)
	}
}

// cancelReport renders the result of a v2 cancellation.
func (a *App) cancelReport(cl *etoro.Client, res etoro.TradeResult) error {
	check := fmt.Sprintf("`etoro-cli api GET %s -q orderId=%s`", cl.LookupPath(), res.ID)
	switch res.Outcome {
	case etoro.OutcomePlaced:
		fmt.Fprintf(a.Out, "ok: cancellation request for order %s accepted; %s. Check again with %s.\n", res.ID, res.Detail, check)
		if a.fRaw && res.Resp != nil {
			return a.printBody(res.Resp.Body)
		}
		return nil
	case etoro.OutcomeFound:
		fmt.Fprintf(a.Out, "ok: response was unclear (%s) but %s. Nothing was resent.\n", res.Cause, res.Detail)
		return nil
	case etoro.OutcomeNotFound:
		why := "the request was accepted"
		if res.Cause != "" {
			why = "response was unclear (" + res.Cause + ")"
		}
		return fail(ExitError, "order %s was not cancelled: %s; %s. Nothing was resent; check %s", res.ID, why, res.Detail, check)
	default:
		return fail(ExitAmbiguous, "cancellation of order %s unknown (%s; %s). Do NOT resend. Check %s before doing anything else", res.ID, res.Cause, res.Detail, check)
	}
}

func (a *App) cmdTrade() *cobra.Command {
	t := &cobra.Command{Use: "trade", Short: "Open or close positions (needs --yes)"}
	of := &orderFlags{}
	open := &cobra.Command{
		Use:   "open <SYMBOL|id> --buy|--sell --amount N|--units N",
		Short: "Order a market position (leverage 1 by default; --sell, --leverage >1 and --tsl need --sl)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := of.validate(cmd, false); err != nil {
				return err
			}
			cl, env, err := a.client()
			if err != nil {
				return err
			}
			in, err := cl.Resolve(cmd.Context(), a.symbols(), args[0])
			if err != nil {
				return a.apiErr(err)
			}
			body, size := of.body(cmd, in, false)
			if err := a.gate(env, fmt.Sprintf("%s %s, %s, leverage x%d", sideWord(of.buy), label(in, args[0]), size, of.leverage)); err != nil {
				return err
			}
			var baseline map[string]bool
			if cp, _, err := cl.FetchPortfolio(cmd.Context(), true); err == nil {
				baseline = etoro.PortfolioIDs(cp)
			}
			since := time.Now().UTC().Add(-30 * time.Second).Format("2006-01-02T15:04:05")
			b, _ := jsonMarshal(body)
			res, err := cl.PlaceOrder(cmd.Context(), b, etoro.OpenMatcher(in.ID, of.buy, baseline, since))
			if err != nil {
				return a.apiErr(err)
			}
			return a.orderReport(cl, res, "open order")
		},
	}
	of.bind(open, false)

	var units float64
	closeC := &cobra.Command{
		Use:   "close <positionId> [--units N]",
		Short: "Close a position by id (full, or partially with --units)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			partial := cmd.Flags().Changed("units")
			if partial && units <= 0 {
				return fail(ExitUsage, "--units must be positive")
			}
			pid := args[0]
			if _, err := strconv.ParseInt(pid, 10, 64); err != nil {
				return fail(ExitUsage, "close takes a numeric positionId (see `etoro-cli portfolio`), not a symbol")
			}
			cl, env, err := a.client()
			if err != nil {
				return err
			}
			cp, _, err := cl.FetchPortfolio(cmd.Context(), true)
			if err != nil {
				return a.apiErr(err)
			}
			var pos map[string]any
			for _, p := range etoro.Positions(cp) {
				if etoro.Str(p, "positionId", "positionID") == pid {
					pos = p
				}
			}
			if pos == nil {
				return fail(ExitError, "position %s not found in the %s portfolio", pid, env)
			}
			iid, _ := etoro.Int(pos, "instrumentId", "instrumentID")
			have, _ := etoro.Num(pos, "units")
			names := cl.Names(cmd.Context(), a.symbols(), []int64{iid})
			in := etoro.Instrument{ID: iid, Symbol: names[iid]}
			what := "close ALL of position " + pid
			// eToro's OpenAPI spells the property differently on the two routes.
			idKey := "InstrumentId"
			if env == auth.Demo {
				idKey = "InstrumentID"
			}
			body := map[string]any{idKey: iid, "UnitsToDeduct": nil}
			if partial {
				what = fmt.Sprintf("close %s units of position %s", fmtNum(units), pid)
				body["UnitsToDeduct"] = units
			}
			if err := a.gate(env, fmt.Sprintf("%s (%s, %s, holding %s units)", what, label(in, strconv.FormatInt(iid, 10)), side(pos), fmtNum(have))); err != nil {
				return err
			}
			b, _ := jsonMarshal(body)
			res, err := cl.PlaceClose(cmd.Context(), etoro.Request{Method: "POST", Path: a.execPath(env, "market-close-orders/positions/"+pid), Body: b},
				pid, partial, have, etoro.PortfolioIDs(cp))
			if err != nil {
				return a.apiErr(err)
			}
			return a.tradeReport(res, "close order")
		},
	}
	closeC.Flags().Float64Var(&units, "units", 0, "units to close (default: the whole position)")
	t.AddCommand(open, closeC)
	return t
}

func (a *App) cmdOrder() *cobra.Command {
	o := &cobra.Command{Use: "order", Short: "Limit (market-if-touched) orders and cancellations (needs --yes)"}
	of := &orderFlags{}
	limit := &cobra.Command{
		Use:   "limit <SYMBOL|id> --buy|--sell --rate R --amount N|--units N",
		Short: "Order that triggers at --rate (market-if-touched; --sell, --leverage >1 and --tsl need --sl)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := of.validate(cmd, true); err != nil {
				return err
			}
			cl, env, err := a.client()
			if err != nil {
				return err
			}
			in, err := cl.Resolve(cmd.Context(), a.symbols(), args[0])
			if err != nil {
				return a.apiErr(err)
			}
			body, size := of.body(cmd, in, true)
			if err := a.gate(env, fmt.Sprintf("LIMIT %s %s, %s, leverage x%d", sideWord(of.buy), label(in, args[0]), size, of.leverage)); err != nil {
				return err
			}
			var baseline map[string]bool
			if cp, _, err := cl.FetchPortfolio(cmd.Context(), true); err == nil {
				baseline = etoro.PortfolioIDs(cp)
			}
			b, _ := jsonMarshal(body)
			res, err := cl.PlaceOrder(cmd.Context(), b, etoro.OpenMatcher(in.ID, of.buy, baseline, ""))
			if err != nil {
				return a.apiErr(err)
			}
			return a.orderReport(cl, res, "limit order")
		},
	}
	of.bind(limit, true)

	var kind string
	cancel := &cobra.Command{
		Use:   "cancel <orderId> --kind open|close|limit",
		Short: "Cancel a pending order",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if kind != "open" && kind != "close" && kind != "limit" {
				return fail(ExitUsage, "--kind must be open, close or limit")
			}
			if _, err := strconv.ParseInt(args[0], 10, 64); err != nil {
				return fail(ExitUsage, "orderId must be numeric")
			}
			cl, env, err := a.client()
			if err != nil {
				return err
			}
			if err := a.gate(env, fmt.Sprintf("cancel %s order %s", kind, args[0])); err != nil {
				return err
			}
			if kind == "close" {
				res, err := cl.CancelCloseOrder(cmd.Context(), a.execPath(env, "market-close-orders/"+args[0]), args[0])
				if err != nil {
					return a.apiErr(err)
				}
				return a.tradeReport(res, "cancellation")
			}
			res, err := cl.CancelOrder(cmd.Context(), args[0])
			if err != nil {
				return a.apiErr(err)
			}
			return a.cancelReport(cl, res)
		},
	}
	cancel.Flags().StringVar(&kind, "kind", "", "open, close or limit (required)")
	_ = cancel.MarkFlagRequired("kind")
	o.AddCommand(limit, cancel)
	return o
}

func jsonMarshal(v any) ([]byte, error) {
	var sb strings.Builder
	enc := newEnc(&sb)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimSpace(sb.String())), nil
}
