package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/NunoMotaRicardo/etoro-cli/internal/etoro"
)

// This file holds the curated commands added on top of the generic `api` escape
// hatch: account (me, balances), price alerts, notifications, trading info
// (costs, eligibility, aggregate portfolio), investor rankings, and the money,
// sub-account and OAuth-app routes. Request and response shapes follow eToro's
// public OpenAPI v1.471.0 and are tested against fakes only.

// getEnv reads the real path, or the demo twin when the environment is demo.
func (a *App) getEnv(cmd *cobra.Command, real, demo string, q ...etoro.KV) error {
	cl, _, err := a.client()
	if err != nil {
		return err
	}
	path := real
	if cl.Env == "demo" {
		path = demo
	}
	v, raw, err := cl.Get(cmd.Context(), path, q...)
	if err != nil {
		return a.apiErr(err)
	}
	return a.emit(autoDoc(v, raw))
}

// readPost runs a POST that only reads (what-if costs, eligibility): no gate.
func (a *App) readPost(cmd *cobra.Command, real, demo string, body any) error {
	cl, _, err := a.client()
	if err != nil {
		return err
	}
	path := real
	if cl.Env == "demo" {
		path = demo
	}
	b, err := jsonMarshal(body)
	if err != nil {
		return err
	}
	resp, err := cl.Do(cmd.Context(), etoro.Request{Method: "POST", Path: path, Body: b, Kind: etoro.KindRead})
	if err != nil {
		return a.apiErr(err)
	}
	v, _ := etoro.Decode(resp.Body)
	return a.emit(autoDoc(v, resp.Body))
}

func csvKV(k string, vals []string) []etoro.KV {
	if len(vals) == 0 {
		return nil
	}
	return []etoro.KV{{K: k, V: strings.Join(vals, ",")}}
}

func boolKV(k string, on bool) []etoro.KV {
	if !on {
		return nil
	}
	return []etoro.KV{{K: k, V: "true"}}
}

// ---- account ----

func (a *App) cmdMe() *cobra.Command {
	return &cobra.Command{
		Use: "me", Short: "Profile of the account that owns the stored key", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, "/me") },
	}
}

func (a *App) cmdBalances() *cobra.Command {
	var types []string
	var currency string
	var zero, sub bool
	c := &cobra.Command{
		Use: "balances", Short: "Balances by account type (trading, options, cash...)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var q []etoro.KV
			q = append(q, csvKV("accountTypes", types)...)
			if currency != "" {
				q = append(q, etoro.KV{K: "displayCurrency", V: currency})
			}
			q = append(q, boolKV("includeZeroBalances", zero)...)
			q = append(q, boolKV("includeSubAccounts", sub)...)
			return a.get(cmd, "/balances", q...)
		},
	}
	f := c.Flags()
	f.StringSliceVar(&types, "type", nil, "account types to include (comma separated)")
	f.StringVar(&currency, "currency", "", "display currency, e.g. USD")
	f.BoolVar(&zero, "zero", false, "include zero balances")
	f.BoolVar(&sub, "sub-accounts", false, "include sub-accounts")
	return c
}

func (a *App) cmdNotifications() *cobra.Command {
	n := &cobra.Command{
		Use: "notifications", Short: "In-app notifications; subcommand: read (mark all as read)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, "/notifications/messages") },
	}
	n.AddCommand(&cobra.Command{
		Use: "read", Short: "Mark all notifications as read (needs --yes)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, raw, err := a.write(cmd, "PATCH", "/notifications/messages", nil, nil, "mark all notifications as read")
			if err != nil {
				return err
			}
			return a.done("notifications marked as read", raw)
		},
	})
	return n
}

func (a *App) cmdClubs() *cobra.Command {
	return &cobra.Command{
		Use: "clubs", Short: "Club dashboard data", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, "/clubs") },
	}
}

func (a *App) cmdTopAssets() *cobra.Command {
	return &cobra.Command{
		Use: "top-assets <gcid>", Short: "Assets a user engages with most", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := positiveID(args[0], "gcid")
			if err != nil {
				return err
			}
			return a.get(cmd, "/impressions/topassets/user/"+id)
		},
	}
}

// ---- price alerts ----

func (a *App) cmdAlerts() *cobra.Command {
	var ids, instruments, symbols []string
	al := &cobra.Command{
		Use: "alerts", Aliases: []string{"price-alerts"},
		Short: "Price alerts; subcommands: create, update, delete",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var q []etoro.KV
			q = append(q, csvKV("alertIds", ids)...)
			q = append(q, csvKV("instrumentIds", instruments)...)
			q = append(q, csvKV("symbols", symbols)...)
			return a.get(cmd, "/price-alerts", q...)
		},
	}
	f := al.Flags()
	f.StringSliceVar(&ids, "id", nil, "only these alert ids")
	f.StringSliceVar(&instruments, "instrument", nil, "only these instrument ids")
	f.StringSliceVar(&symbols, "symbol", nil, "only these symbols")

	create := &cobra.Command{
		Use: "create <SYMBOL> <targetPrice>", Short: "Create a price alert (needs --yes)", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			price, err := positiveFloat(args[1], "targetPrice")
			if err != nil {
				return err
			}
			sym := strings.ToUpper(strings.TrimSpace(args[0]))
			if sym == "" {
				return fail(ExitUsage, "symbol is required")
			}
			_, raw, err := a.write(cmd, "POST", "/price-alerts", nil,
				map[string]any{"symbol": sym, "targetPrice": price}, fmt.Sprintf("create price alert %s at %s", sym, fmtNum(price)))
			if err != nil {
				return err
			}
			return a.done("price alert created", raw)
		},
	}
	update := &cobra.Command{
		Use: "update <alertId> <targetPrice>", Short: "Change an alert's target price (needs --yes)", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := safeID(args[0], "alertId")
			if err != nil {
				return err
			}
			price, err := positiveFloat(args[1], "targetPrice")
			if err != nil {
				return err
			}
			_, raw, err := a.write(cmd, "PATCH", "/price-alerts/"+id, nil,
				map[string]any{"targetPrice": price}, fmt.Sprintf("set price alert %s to %s", id, fmtNum(price)))
			if err != nil {
				return err
			}
			return a.done("price alert updated", raw)
		},
	}
	del := &cobra.Command{
		Use: "delete <alertId>", Short: "Delete a price alert (needs --yes)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := safeID(args[0], "alertId")
			if err != nil {
				return err
			}
			_, raw, err := a.write(cmd, "DELETE", "/price-alerts/"+id, nil, nil, "delete price alert "+id)
			if err != nil {
				return err
			}
			return a.done("price alert deleted", raw)
		},
	}
	al.AddCommand(create, update, del)
	return al
}

func positiveFloat(s, what string) (float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0, fail(ExitUsage, "%s must be a positive number, got %q", what, s)
	}
	return f, nil
}

// ---- trading info ----

func (a *App) cmdAggregate() *cobra.Command {
	var instruments, mirrors []string
	var pnl string
	c := &cobra.Command{
		Use: "aggregate-portfolio", Short: "Portfolio aggregated by instrument and copy relationship (demo by default)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var q []etoro.KV
			q = append(q, csvKV("instrumentIds", instruments)...)
			q = append(q, csvKV("mirrorIds", mirrors)...)
			if pnl != "" {
				q = append(q, etoro.KV{K: "pnlLevel", V: pnl})
			}
			return a.getEnv(cmd, "/trading/info/aggregate-portfolio", "/trading/info/demo/aggregate-portfolio", q...)
		},
	}
	f := c.Flags()
	f.StringSliceVar(&instruments, "instrument", nil, "only these instrument ids")
	f.StringSliceVar(&mirrors, "mirror", nil, "only these copy (mirror) ids")
	f.StringVar(&pnl, "pnl", "", "PnL level: None|Pnl|DailyPnl")
	return c
}

func (a *App) cmdCosts() *cobra.Command {
	var action, tx, settlement, orderType string
	var amount, units, rate float64
	var lev int
	c := &cobra.Command{
		Use: "costs <SYMBOL|id>", Short: "What-if cost breakdown for opening or closing a position (nothing is sent to trade)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := a.client()
			if err != nil {
				return err
			}
			in, err := cl.Resolve(cmd.Context(), a.symbols(), args[0])
			if err != nil {
				return a.apiErr(err)
			}
			if action != "open" && action != "close" {
				return fail(ExitUsage, "--action must be open or close")
			}
			body := map[string]any{"action": action, "transaction": tx, "instrumentId": in.ID}
			if settlement != "" {
				body["settlementType"] = settlement
			}
			if orderType != "" {
				body["orderType"] = orderType
			}
			if amount > 0 {
				body["amount"] = amount
			}
			if units > 0 {
				body["units"] = units
			}
			if rate > 0 {
				body["triggerRate"] = rate
			}
			if lev > 0 {
				body["leverage"] = lev
			}
			return a.readPost(cmd, "/api/v2/trading/info/costs", "/api/v2/trading/info/demo/costs", body)
		},
	}
	f := c.Flags()
	f.StringVar(&action, "action", "open", "open|close")
	f.StringVar(&tx, "transaction", "buy", "buy|sell|sellShort|buyToCover")
	f.StringVar(&settlement, "settlement", "", "cfd|real|realFutures|marginTrade")
	f.StringVar(&orderType, "order-type", "", "mkt|mit|limitIOC")
	f.Float64Var(&amount, "amount", 0, "order amount")
	f.Float64Var(&units, "units", 0, "order units")
	f.Float64Var(&rate, "rate", 0, "trigger rate for mit orders")
	f.IntVar(&lev, "leverage", 0, "leverage")
	return c
}

func (a *App) cmdEligibility() *cobra.Command {
	return &cobra.Command{
		Use: "eligibility <SYMBOL|id>...", Short: "Trading permissions, limits and leverage for several instruments", Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := a.client()
			if err != nil {
				return err
			}
			ins, err := a.resolveAll(cmd, cl, args)
			if err != nil {
				return err
			}
			return a.readPost(cmd, "/api/v2/trading/info/eligibility", "/api/v2/trading/info/demo/eligibility",
				map[string]any{"instrumentIds": ids(ins)})
		},
	}
}

// ---- investors ----

func (a *App) cmdRankings() *cobra.Command {
	var period, sort, country string
	var page, size, aum int
	var popular bool
	r := &cobra.Command{
		Use: "rankings --period P", Short: "Investor rankings; subcommands: presets, tags, summary",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if period == "" {
				return fail(ExitUsage, "--period is required (a rolling window as listed in the API reference)")
			}
			q := []etoro.KV{{K: "period", V: period}}
			if sort != "" {
				q = append(q, etoro.KV{K: "sort", V: sort})
			}
			if country != "" {
				q = append(q, etoro.KV{K: "country", V: country})
			}
			if page > 0 {
				q = append(q, etoro.KV{K: "page", V: strconv.Itoa(page)})
			}
			if size == 0 && a.fLimit > 0 {
				size = a.fLimit
			}
			if size > 0 {
				q = append(q, etoro.KV{K: "pageSize", V: strconv.Itoa(size)})
			}
			if aum > 0 {
				q = append(q, etoro.KV{K: "aumTier", V: strconv.Itoa(aum)})
			}
			q = append(q, boolKV("popularInvestor", popular)...)
			return a.get(cmd, "/api/v2/portfolios/rankings", q...)
		},
	}
	f := r.Flags()
	f.StringVar(&period, "period", "", "rolling time window")
	f.StringVar(&sort, "sort", "", "camelCase field, prefix - for descending (e.g. -copiers)")
	f.StringVar(&country, "country", "", "country filter")
	f.IntVar(&page, "page", 0, "page number")
	f.IntVar(&size, "page-size", 0, "page size")
	f.IntVar(&aum, "aum-tier", 0, "AUM tier")
	f.BoolVar(&popular, "popular", false, "popular investors only")
	r.AddCommand(&cobra.Command{
		Use: "presets", Short: "Ready-made rankings", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.get(cmd, "/api/v2/portfolios/rankings/presets")
		},
	})
	var tagType string
	tags := &cobra.Command{
		Use: "tags", Short: "Available ranking tags (--type industries|sectors)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var q []etoro.KV
			if tagType != "" {
				if tagType != "industries" && tagType != "sectors" {
					return fail(ExitUsage, "--type must be industries or sectors")
				}
				q = append(q, etoro.KV{K: "type", V: tagType})
			}
			return a.get(cmd, "/api/v2/portfolios/rankings/tags", q...)
		},
	}
	tags.Flags().StringVar(&tagType, "type", "", "industries|sectors")
	r.AddCommand(tags, &cobra.Command{
		Use: "summary", Short: "Ranking universe aggregated by sector or industry", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.get(cmd, "/api/v2/portfolios/rankings/summary")
		},
	})
	return r
}

func (a *App) cmdPortfolioSearch() *cobra.Command {
	var typ string
	c := &cobra.Command{
		Use: "portfolio-search <text>", Short: "Search trader portfolios or Smart Portfolios", Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if typ != "trader" && typ != "smart-portfolio" {
				return fail(ExitUsage, "--type must be trader or smart-portfolio")
			}
			q := []etoro.KV{{K: "type", V: typ}, {K: "query", V: strings.Join(args, " ")}}
			if a.fLimit > 0 {
				q = append(q, etoro.KV{K: "limit", V: strconv.Itoa(a.fLimit)})
			}
			return a.get(cmd, "/portfolios/search", q...)
		},
	}
	c.Flags().StringVar(&typ, "type", "trader", "trader|smart-portfolio")
	return c
}

// ---- money ----

func (a *App) cmdMoney() *cobra.Command {
	m := &cobra.Command{
		Use: "money", Short: "Internal transfers: balance, eligibility, limits, fees, show, lookup, transfer (real money)",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	var st, sid, dt, did string
	bal := &cobra.Command{
		Use: "balance", Short: "How much can be moved between two accounts", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if st == "" || sid == "" || dt == "" || did == "" {
				return fail(ExitUsage, "--from-type, --from-id, --to-type and --to-id are required")
			}
			return a.get(cmd, "/money/transferable-balance",
				etoro.KV{K: "sourceAccountType", V: st}, etoro.KV{K: "sourceAccountId", V: sid},
				etoro.KV{K: "destinationAccountType", V: dt}, etoro.KV{K: "destinationAccountId", V: did})
		},
	}
	accountFlags(bal, &st, &sid, &dt, &did)
	simple := func(use, short, path string) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, path) }}
	}
	show := &cobra.Command{
		Use: "show <transferId>", Short: "Status of one transfer", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := positiveID(args[0], "transferId")
			if err != nil {
				return err
			}
			return a.get(cmd, "/money/transfers/"+id)
		},
	}
	lookup := &cobra.Command{
		Use: "lookup <requestReferenceId>", Short: "Find a transfer by the reference id it was sent with", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.get(cmd, "/money/transfers:lookup", etoro.KV{K: "requestReferenceId", V: args[0]})
		},
	}

	var amount float64
	var currency, ref string
	var ft, fid, tt, tid string
	transfer := &cobra.Command{
		Use: "transfer --from-type T --from-id I --to-type T --to-id I --amount N --currency C", Short: "Move REAL money between your own accounts (needs --real and --yes)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if ft == "" || fid == "" || tt == "" || tid == "" || currency == "" || amount <= 0 {
				return fail(ExitUsage, "--from-type, --from-id, --to-type, --to-id, --currency and a positive --amount are required")
			}
			if ref == "" {
				ref = etoro.NewRequestID()
			}
			body := map[string]any{
				"requestReferenceId": ref,
				"sourceAccount":      map[string]any{"accountType": ft, "accountId": fid},
				"destinationAccount": map[string]any{"accountType": tt, "accountId": tid},
				"amount":             amount, "currency": strings.ToUpper(currency),
			}
			_, raw, err := a.writeOnce(cmd, "POST", "/money/transfers", body,
				fmt.Sprintf("transfer %s %s of REAL money from %s %s to %s %s (reference %s)", fmtNum(amount), strings.ToUpper(currency), ft, fid, tt, tid, ref),
				"the transfer MAY have happened: run `etoro-cli money lookup "+ref+"` to find out")
			if err != nil {
				return err
			}
			return a.done("transfer sent (reference "+ref+")", raw)
		},
	}
	accountFlags(transfer, &ft, &fid, &tt, &tid)
	f := transfer.Flags()
	f.Float64Var(&amount, "amount", 0, "amount to move")
	f.StringVar(&currency, "currency", "", "currency code, e.g. USD")
	f.StringVar(&ref, "reference", "", "request reference id (default: a fresh one; use it with `money lookup`)")

	m.AddCommand(bal,
		simple("eligibility", "Which account pairs may transfer", "/money/transfer-eligibility"),
		simple("limits", "Transfer limits that apply", "/money/transfer-limits"),
		simple("fees", "Transfer fee configurations", "/money/transfer-fee-configurations"),
		show, lookup, transfer)
	return m
}

func accountFlags(c *cobra.Command, st, sid, dt, did *string) {
	f := c.Flags()
	f.StringVar(st, "from-type", "", "source account type: trading|options|cash|moneyFarm")
	f.StringVar(sid, "from-id", "", "source account id")
	f.StringVar(dt, "to-type", "", "destination account type")
	f.StringVar(did, "to-id", "", "destination account id")
}

// ---- sub-accounts and OAuth applications (reads) ----

func (a *App) cmdSubAccounts() *cobra.Command {
	s := &cobra.Command{
		Use: "sub-accounts", Short: "Sub-accounts under your login; subcommands: tokens, token-scopes", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, "/sub-accounts/me/accounts") },
	}
	s.AddCommand(
		&cobra.Command{Use: "tokens", Short: "API tokens issued to sub-accounts", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				return a.get(cmd, "/sub-accounts/etoro-trading/user-tokens")
			}},
		&cobra.Command{Use: "token-scopes", Short: "Scopes you can grant to a sub-account token", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				return a.get(cmd, "/sub-accounts/etoro-trading/user-tokens/scopes")
			}},
	)
	return s
}

func (a *App) cmdSSO() *cobra.Command {
	s := &cobra.Command{
		Use: "sso", Short: "Your registered OAuth applications; subcommand: scopes", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, "/sso/applications") },
	}
	s.AddCommand(&cobra.Command{Use: "scopes", Short: "Scopes an application can request", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.get(cmd, "/sso/scopes") }})
	return s
}
