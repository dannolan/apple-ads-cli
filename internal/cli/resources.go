package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dannolan/apple-ads-cli/internal/appleads"
	"github.com/spf13/cobra"
)

func newACLCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "acl", Short: "Inspect account access and Apple Ads eligibility"}
	cmd.AddCommand(simpleGet(ctx, "list", "/acls", true), simpleGet(ctx, "me", "/me", true))
	var term string
	searchApps := &cobra.Command{
		Use:   "search-apps",
		Short: "Search apps eligible for Apple Ads",
		RunE: func(cmd *cobra.Command, args []string) error {
			q := url.Values{"query": []string{term}}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: "/search/apps", Query: q})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	searchApps.Flags().StringVar(&term, "query", "", "app search query")
	_ = searchApps.MarkFlagRequired("query")
	cmd.AddCommand(searchApps)
	cmd.AddCommand(eligibilityCommand(ctx))
	cmd.AddCommand(simpleGet(ctx, "countries", "/countries-or-regions", false))
	return cmd
}

func eligibilityCommand(ctx *appContext) *cobra.Command {
	var conditions string
	cmd := &cobra.Command{
		Use:   "eligibility <app-id>",
		Short: "Check app advertising eligibility",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			if isV1(client) {
				body := map[string]any{
					"filters":    []appleads.QueryFilter{queryFilter("adamId", "EQUALS", numericID(args[0]))},
					"pagination": map[string]any{"offset": 0, "pageSize": 20},
				}
				resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/eligibilities/apps/query", Body: body})
				if err != nil {
					return err
				}
				return ctx.Print(resp)
			}
			body := map[string]any{}
			if parsed := parseCSV(conditions); len(parsed) > 0 {
				body["conditions"] = parsed
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: fmt.Sprintf("/apps/%s/eligibilities/find", args[0]), Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&conditions, "conditions", "", "optional eligibility conditions, comma separated (v5 only)")
	return cmd
}

func newCampaignsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "campaigns", Short: "Inspect and mutate campaigns"}
	cmd.AddCommand(listCommand(ctx, "list", "/campaigns", "/campaigns/query", nil))
	cmd.AddCommand(idGet(ctx, "get <campaign-id>", "/campaigns/%s", false))
	cmd.AddCommand(campaignStatusCommand(ctx, "pause <campaign-id>", "PAUSED"))
	cmd.AddCommand(campaignStatusCommand(ctx, "enable <campaign-id>", "ENABLED"))
	cmd.AddCommand(deleteCommand(ctx, "delete <campaign-id>", "/campaigns/%s", "/campaigns/%s"))
	cmd.AddCommand(campaignCreate(ctx), campaignUpdate(ctx), campaignRename(ctx), campaignSetBudget(ctx), campaignSetCountries(ctx), campaignAudit(ctx), campaignHealth(ctx), campaignSetup(ctx))
	return cmd
}

func campaignCreate(ctx *appContext) *cobra.Command {
	var name, countries string
	var dailyBudget float64
	var apply bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a campaign; dry-run unless --apply is set",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, _, err := ctx.ActiveApp()
			if err != nil {
				return err
			}
			var body map[string]any
			if ctx.v1Mode() {
				body = v1CampaignCreateBody(name, app.ID, dailyBudget, parseCSV(countries), ctx.DefaultCurrency())
			} else {
				body = map[string]any{
					"name":               name,
					"adamId":             app.ID,
					"dailyBudgetAmount":  money(dailyBudget, app.DefaultCurrency),
					"countriesOrRegions": parseCSV(countries),
					"status":             "ENABLED",
					"adChannelType":      "SEARCH",
					"billingEvent":       "TAPS",
					"supplySources":      []string{"APPSTORE_SEARCH_RESULTS"},
					"budgetAmount":       nil,
				}
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", "/campaigns", body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/campaigns", Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "campaign name")
	cmd.Flags().StringVar(&countries, "countries", "US", "countries, comma separated")
	cmd.Flags().Float64Var(&dailyBudget, "daily-budget", 50, "daily budget amount")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func campaignUpdate(ctx *appContext) *cobra.Command {
	var bodyArg string
	var apply bool
	cmd := &cobra.Command{
		Use:   "update <campaign-id>",
		Short: "Update a campaign with a JSON merge body",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			m, _ := body.(map[string]any)
			payload := campaignUpdatePayload(m)
			if ctx.v1Mode() {
				if m != nil {
					payload = v1CampaignUpdateBody(m)
				} else {
					payload = body
				}
			}
			path := fmt.Sprintf("/campaigns/%s", args[0])
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, payload))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: payload})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&bodyArg, "body", "", "JSON body or @file")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("body")
	return cmd
}

func campaignRename(ctx *appContext) *cobra.Command {
	var name string
	return campaignPatchCommand(ctx, "rename <campaign-id>", "Rename a campaign", func() map[string]any {
		return map[string]any{"name": name}
	}, func(cmd *cobra.Command) {
		cmd.Flags().StringVar(&name, "name", "", "new campaign name")
		_ = cmd.MarkFlagRequired("name")
	})
}

func campaignSetBudget(ctx *appContext) *cobra.Command {
	var amount float64
	return campaignPatchCommand(ctx, "set-budget <campaign-id>", "Set campaign daily budget", func() map[string]any {
		return map[string]any{"dailyBudgetAmount": money(amount, ctx.DefaultCurrency())}
	}, func(cmd *cobra.Command) {
		cmd.Flags().Float64Var(&amount, "amount", 0, "daily budget amount")
		_ = cmd.MarkFlagRequired("amount")
	})
}

func campaignSetCountries(ctx *appContext) *cobra.Command {
	var countries string
	return campaignPatchCommand(ctx, "set-countries <campaign-id>", "Set campaign countriesOrRegions", func() map[string]any {
		return map[string]any{"countriesOrRegions": parseCSV(countries)}
	}, func(cmd *cobra.Command) {
		cmd.Flags().StringVar(&countries, "countries", "", "countries, comma separated")
		_ = cmd.MarkFlagRequired("countries")
	})
}

func campaignPatchCommand(ctx *appContext, use, short string, body func() map[string]any, configure func(*cobra.Command)) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			payload := campaignUpdatePayload(body())
			if ctx.v1Mode() {
				payload = v1CampaignUpdateBody(body())
			}
			path := fmt.Sprintf("/campaigns/%s", args[0])
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, payload))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: payload})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	if configure != nil {
		configure(cmd)
	}
	return cmd
}

func campaignStatusCommand(ctx *appContext, use, status string) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:  use,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			payload := campaignUpdatePayload(map[string]any{"status": status})
			if ctx.v1Mode() {
				payload = map[string]any{"status": status}
			}
			path := fmt.Sprintf("/campaigns/%s", args[0])
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, payload))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: payload})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func campaignUpdatePayload(body any) any {
	m, ok := body.(map[string]any)
	if !ok {
		return body
	}
	if _, ok := m["campaign"]; ok {
		return m
	}
	out := map[string]any{}
	campaign := map[string]any{}
	for k, v := range m {
		switch k {
		case "clearGeoTargetingOnCountryOrRegionChange":
			out[k] = v
		default:
			campaign[k] = v
		}
	}
	if _, changesCountries := campaign["countriesOrRegions"]; changesCountries {
		if _, hasGeoClearFlag := out["clearGeoTargetingOnCountryOrRegionChange"]; !hasGeoClearFlag {
			out["clearGeoTargetingOnCountryOrRegionChange"] = false
		}
	}
	out["campaign"] = campaign
	return out
}

func campaignAudit(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "audit",
		Short: "Agent-readable audit of the four-campaign structure",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			campaigns, err := client.List("/campaigns", "/campaigns/query", nil)
			if err != nil {
				return err
			}
			expected := []string{"brand", "category", "competitor", "discovery"}
			found := map[string]string{}
			running := map[string]string{}
			findings := []map[string]any{}
			for _, c := range campaigns {
				typ := campaignType(c)
				if typ != "" {
					found[typ] = idString(c["id"])
					if isRunning(c) {
						running[typ] = idString(c["id"])
					}
				}
				name := fmt.Sprint(c["name"])
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "archived") && isRunning(c) {
					findings = append(findings, finding("warning", "archived_campaign_running", "Archived campaign is enabled or serving", idString(c["id"]), map[string]any{"name": name}))
				}
			}
			missing := []string{}
			pausedTypes := []string{}
			for _, e := range expected {
				if found[e] == "" {
					missing = append(missing, e)
					continue
				}
				if running[e] == "" {
					pausedTypes = append(pausedTypes, e)
				}
			}
			ok := len(missing) == 0 && len(pausedTypes) == 0 && len(findings) == 0
			return ctx.Print(map[string]any{
				"ok":                     ok,
				"missing_campaign_types": missing,
				"paused_campaign_types":  pausedTypes,
				"found_campaign_types":   found,
				"running_campaign_types": running,
				"campaign_count":         len(campaigns),
				"findings":               findings,
				"campaigns":              campaigns,
			})
		},
	}
}

func campaignSetup(ctx *appContext) *cobra.Command {
	var prefix, countries string
	var dailyBudget float64
	var apply bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Plan or create Brand/Category/Competitor/Discovery campaigns",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, _, err := ctx.ActiveApp()
			if err != nil {
				return err
			}
			types := []string{"Brand", "Category", "Competitor", "Discovery"}
			plans := []map[string]any{}
			for _, typ := range types {
				var plan map[string]any
				if ctx.v1Mode() {
					plan = v1CampaignCreateBody(strings.TrimSpace(prefix+" "+typ), app.ID, dailyBudget, parseCSV(countries), ctx.DefaultCurrency())
				} else {
					plan = map[string]any{
						"name":               strings.TrimSpace(prefix + " " + typ),
						"adamId":             app.ID,
						"dailyBudgetAmount":  money(dailyBudget, app.DefaultCurrency),
						"countriesOrRegions": parseCSV(countries),
						"status":             "ENABLED",
						"adChannelType":      "SEARCH",
						"billingEvent":       "TAPS",
						"supplySources":      []string{"APPSTORE_SEARCH_RESULTS"},
					}
				}
				plans = append(plans, plan)
			}
			if !apply {
				return ctx.Print(map[string]any{"dry_run": true, "campaigns": plans, "hint": "Re-run with --apply to create these campaigns."})
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			created := []map[string]any{}
			for _, body := range plans {
				resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/campaigns", Body: body})
				if err != nil {
					return err
				}
				created = append(created, resp)
			}
			return ctx.Print(map[string]any{"ok": true, "created": created})
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "campaign name prefix, usually app name")
	cmd.Flags().StringVar(&countries, "countries", "US", "countries, comma separated")
	cmd.Flags().Float64Var(&dailyBudget, "daily-budget", 50, "daily budget per campaign")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func newAdGroupsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "adgroups", Short: "Manage campaign ad groups"}
	cmd.AddCommand(listCommand(ctx, "list <campaign-id>", "/campaigns/%s/adgroups", "/adgroups/query", func(args []string) []appleads.QueryFilter {
		return []appleads.QueryFilter{queryFilter("campaignId", "EQUALS", numericID(args[0]))}
	}))
	cmd.AddCommand(adGroupCreate(ctx))
	cmd.AddCommand(adGroupSetBid(ctx))
	cmd.AddCommand(statusCommand(ctx, "pause <campaign-id> <adgroup-id>", "/campaigns/%s/adgroups/%s", "/adgroups/%s", "PAUSED"))
	cmd.AddCommand(statusCommand(ctx, "enable <campaign-id> <adgroup-id>", "/campaigns/%s/adgroups/%s", "/adgroups/%s", "ENABLED"))
	cmd.AddCommand(deleteCommand(ctx, "delete <campaign-id> <adgroup-id>", "/campaigns/%s/adgroups/%s", "/adgroups/%s"))
	return cmd
}

func adGroupCreate(ctx *appContext) *cobra.Command {
	var name string
	var bid float64
	var searchMatch bool
	var apply bool
	cmd := &cobra.Command{
		Use:   "create <campaign-id>",
		Short: "Create an ad group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var path string
			var body map[string]any
			if ctx.v1Mode() {
				path = "/adgroups"
				body = v1AdGroupCreateBody(name, args[0], bid, searchMatch, ctx.DefaultCurrency())
			} else {
				path = fmt.Sprintf("/campaigns/%s/adgroups", args[0])
				body = map[string]any{
					"name":                   name,
					"status":                 "ENABLED",
					"pricingModel":           "CPC",
					"startTime":              appleTimestamp(time.Now().UTC()),
					"defaultBidAmount":       money(bid, ctx.DefaultCurrency()),
					"automatedKeywordsOptIn": searchMatch,
				}
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "ad group name")
	cmd.Flags().Float64Var(&bid, "bid", 1.50, "default bid")
	cmd.Flags().BoolVar(&searchMatch, "search-match", false, "enable Search Match")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func adGroupSetBid(ctx *appContext) *cobra.Command {
	var bid float64
	var apply bool
	cmd := &cobra.Command{
		Use:   "set-bid <campaign-id> <adgroup-id>",
		Short: "Set ad group default bid",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			var path string
			var body map[string]any
			if ctx.v1Mode() {
				path = fmt.Sprintf("/adgroups/%s", args[1])
				body = map[string]any{"bidStrategy": map[string]any{"bid": money(bid, ctx.DefaultCurrency())}}
			} else {
				path = fmt.Sprintf("/campaigns/%s/adgroups/%s", args[0], args[1])
				body = map[string]any{"defaultBidAmount": money(bid, ctx.DefaultCurrency())}
			}
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().Float64Var(&bid, "bid", 0, "new default bid")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("bid")
	return cmd
}

func newKeywordsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "keywords", Short: "Manage targeting and negative keywords"}
	cmd.AddCommand(listCommand(ctx, "list <campaign-id> <adgroup-id>", "/campaigns/%s/adgroups/%s/targetingkeywords", "/keywords/query", func(args []string) []appleads.QueryFilter {
		return []appleads.QueryFilter{queryFilter("adGroupId", "EQUALS", numericID(args[1]))}
	}))
	cmd.AddCommand(keywordAdd(ctx))
	cmd.AddCommand(keywordNegativeAdd(ctx))
	cmd.AddCommand(keywordFind(ctx))
	cmd.AddCommand(keywordUpdateBid(ctx))
	cmd.AddCommand(keywordSetBid(ctx))
	cmd.AddCommand(keywordStatusCommand(ctx, "pause <campaign-id> <adgroup-id> <keyword-id>", "PAUSED"))
	cmd.AddCommand(keywordStatusCommand(ctx, "enable <campaign-id> <adgroup-id> <keyword-id>", "ACTIVE"))
	cmd.AddCommand(keywordDelete(ctx))
	cmd.AddCommand(listCommand(ctx, "list-negatives <campaign-id>", "/campaigns/%s/negativekeywords", "/negative-keywords/query", func(args []string) []appleads.QueryFilter {
		return []appleads.QueryFilter{queryFilter("campaignId", "EQUALS", numericID(args[0]))}
	}))
	cmd.AddCommand(campaignNegativeDelete(ctx))
	return cmd
}

func keywordAdd(ctx *appContext) *cobra.Command {
	var texts, matchType string
	var bid float64
	var apply, skipExisting bool
	cmd := &cobra.Command{
		Use:   "add <campaign-id> <adgroup-id>",
		Short: "Add targeting keywords in bulk",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			items := []map[string]any{}
			for _, text := range parseCSV(texts) {
				items = append(items, map[string]any{"text": text, "matchType": strings.ToUpper(matchType), "bidAmount": money(bid, ctx.DefaultCurrency())})
			}
			skipped := []map[string]any{}
			if skipExisting {
				client, err := ctx.Client()
				if err != nil {
					return err
				}
				existing, err := client.List(
					fmt.Sprintf("/campaigns/%s/adgroups/%s/targetingkeywords", args[0], args[1]),
					"/keywords/query",
					[]appleads.QueryFilter{queryFilter("adGroupId", "EQUALS", numericID(args[1]))},
				)
				if err != nil {
					return err
				}
				items, skipped = filterExistingKeywords(items, existing)
			}
			var path string
			var body any
			if ctx.v1Mode() {
				path = "/keywords/bulk-create"
				body = v1KeywordBulkCreate(args[1], items)
			} else {
				path = fmt.Sprintf("/campaigns/%s/adgroups/%s/targetingkeywords/bulk", args[0], args[1])
				body = items
			}
			if !apply {
				payload := dryRunPayload("POST", path, body)
				if skipExisting {
					payload["skipped_existing"] = skipped
					payload["planned_count"] = len(items)
				}
				return ctx.Print(payload)
			}
			if len(items) == 0 {
				return ctx.Print(map[string]any{"ok": true, "created": 0, "skipped_existing": skipped, "note": "no new keywords to add"})
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&texts, "text", "", "comma separated keyword texts")
	cmd.Flags().StringVar(&matchType, "match", "EXACT", "EXACT or BROAD")
	cmd.Flags().Float64Var(&bid, "bid", 1.50, "keyword bid")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	cmd.Flags().BoolVar(&skipExisting, "skip-existing", false, "fetch ad group keywords and skip duplicate text/matchType pairs")
	_ = cmd.MarkFlagRequired("text")
	return cmd
}

func keywordNegativeAdd(ctx *appContext) *cobra.Command {
	var texts, matchType string
	var apply bool
	cmd := &cobra.Command{
		Use:   "add-negatives <campaign-id>",
		Short: "Add campaign negative keywords in bulk",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			items := []map[string]any{}
			for _, text := range parseCSV(texts) {
				items = append(items, map[string]any{"text": text, "matchType": strings.ToUpper(matchType)})
			}
			var path string
			var body any
			if ctx.v1Mode() {
				path = "/negative-keywords/bulk-create"
				body = v1NegativeBulkCreate(args[0], items)
			} else {
				path = fmt.Sprintf("/campaigns/%s/negativekeywords/bulk", args[0])
				body = items
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&texts, "text", "", "comma separated negative keyword texts")
	cmd.Flags().StringVar(&matchType, "match", "EXACT", "EXACT or BROAD")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("text")
	return cmd
}

func keywordFind(ctx *appContext) *cobra.Command {
	var text string
	cmd := &cobra.Command{
		Use:   "find",
		Short: "Find targeting keywords across campaigns and ad groups",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			camps, err := client.List("/campaigns", "/campaigns/query", nil)
			if err != nil {
				return err
			}
			matches := []map[string]any{}
			for _, camp := range camps {
				cid := idString(camp["id"])
				adgroups, err := client.List(fmt.Sprintf("/campaigns/%s/adgroups", cid), "/adgroups/query", []appleads.QueryFilter{queryFilter("campaignId", "EQUALS", numericID(cid))})
				if err != nil {
					return err
				}
				for _, ag := range adgroups {
					aid := idString(ag["id"])
					kws, err := client.List(fmt.Sprintf("/campaigns/%s/adgroups/%s/targetingkeywords", cid, aid), "/keywords/query", []appleads.QueryFilter{queryFilter("adGroupId", "EQUALS", numericID(aid))})
					if err != nil {
						return err
					}
					for _, kw := range kws {
						if strings.Contains(strings.ToLower(fmt.Sprint(kw["text"])), strings.ToLower(text)) {
							kw["campaignId"] = cid
							kw["adGroupId"] = aid
							matches = append(matches, kw)
						}
					}
				}
			}
			return ctx.Print(map[string]any{"matches": matches, "count": len(matches)})
		},
	}
	cmd.Flags().StringVar(&text, "text", "", "case-insensitive text filter")
	_ = cmd.MarkFlagRequired("text")
	return cmd
}

func keywordUpdateBid(ctx *appContext) *cobra.Command {
	return keywordBidCommand(ctx, "update-bid <campaign-id> <adgroup-id> <keyword-id>", "Update one keyword bid")
}

func keywordSetBid(ctx *appContext) *cobra.Command {
	return keywordBidCommand(ctx, "set-bid <campaign-id> <adgroup-id> <keyword-id>", "Set one keyword bid")
}

func keywordBidCommand(ctx *appContext, use, short string) *cobra.Command {
	var bid float64
	var apply bool
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			keywordID, err := strconv.ParseInt(args[2], 10, 64)
			if err != nil {
				return fmt.Errorf("keyword-id must be numeric: %w", err)
			}
			items := []map[string]any{{"id": keywordID, "bidAmount": money(bid, ctx.DefaultCurrency())}}
			var path string
			var body any
			if ctx.v1Mode() {
				path = "/keywords/bulk-update"
				body = v1KeywordBulkUpdate(items)
			} else {
				path = fmt.Sprintf("/campaigns/%s/adgroups/%s/targetingkeywords/bulk", args[0], args[1])
				body = items
			}
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().Float64Var(&bid, "bid", 0, "new bid amount")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("bid")
	return cmd
}

func keywordStatusCommand(ctx *appContext, use, status string) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:  use,
		Args: cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			keywordID, err := strconv.ParseInt(args[2], 10, 64)
			if err != nil {
				return fmt.Errorf("keyword-id must be numeric: %w", err)
			}
			items := []map[string]any{{"id": keywordID, "status": status}}
			var path string
			var body any
			if ctx.v1Mode() {
				path = "/keywords/bulk-update"
				body = v1KeywordBulkUpdate(items)
			} else {
				path = fmt.Sprintf("/campaigns/%s/adgroups/%s/targetingkeywords/bulk", args[0], args[1])
				body = items
			}
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func keywordDelete(ctx *appContext) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:   "delete <campaign-id> <adgroup-id> <keyword-id>",
		Short: "Delete one targeting keyword",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			keywordID, err := strconv.ParseInt(args[2], 10, 64)
			if err != nil {
				return fmt.Errorf("keyword-id must be numeric: %w", err)
			}
			var path string
			var body any
			if ctx.v1Mode() {
				path = "/keywords/bulk-delete"
				body = v1KeywordBulkDelete([]int64{keywordID})
				if !apply {
					return ctx.Print(dryRunPayload("POST", path, body))
				}
				client, err := ctx.Client()
				if err != nil {
					return err
				}
				resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
				if err != nil {
					return err
				}
				return ctx.Print(resp)
			}
			path = fmt.Sprintf("/campaigns/%s/adgroups/%s/targetingkeywords/%s", args[0], args[1], args[2])
			if !apply {
				return ctx.Print(dryRunPayload("DELETE", path, nil))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodDelete, Path: path})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func campaignNegativeDelete(ctx *appContext) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:   "delete-negative <campaign-id> <negative-keyword-id>",
		Short: "Delete one campaign negative keyword",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			keywordID, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil {
				return fmt.Errorf("negative-keyword-id must be numeric: %w", err)
			}
			var path string
			var body any
			if ctx.v1Mode() {
				path = "/negative-keywords/bulk-delete"
				body = v1KeywordBulkDelete([]int64{keywordID})
			} else {
				path = fmt.Sprintf("/campaigns/%s/negativekeywords/delete/bulk", args[0])
				body = []int64{keywordID}
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func newReportsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "reports", Short: "Generate Apple Ads reports"}
	cmd.AddCommand(reportCommand(ctx, "summary", "/reports/campaigns"))
	cmd.AddCommand(reportCommand(ctx, "keywords", "/reports/campaigns/%s/keywords"))
	cmd.AddCommand(reportCommand(ctx, "adgroups", "/reports/campaigns/%s/adgroups"))
	cmd.AddCommand(reportCommand(ctx, "search-terms", "/reports/campaigns/%s/searchterms"))
	cmd.AddCommand(reportCommand(ctx, "ads", "/reports/campaigns/%s/ads"))
	cmd.AddCommand(impressionShareReport(ctx))
	cmd.AddCommand(reportCommand(ctx, "adgroup-keywords", "/reports/campaigns/%s/adgroups/%s/keywords"))
	cmd.AddCommand(reportCommand(ctx, "adgroup-search-terms", "/reports/campaigns/%s/adgroups/%s/searchterms"))
	cmd.AddCommand(reportCommand(ctx, "bid-recommendations", "/reports/campaigns/%s/adgroups/%s/keywords"))
	cmd.AddCommand(reportDiagnose(ctx))
	cmd.AddCommand(customReport(ctx), simpleGet(ctx, "custom-list", "/custom-reports", false), idGet(ctx, "custom-get <report-id>", "/custom-reports/%s", false))
	return cmd
}

func impressionShareReport(ctx *appContext) *cobra.Command {
	var days int
	var start, end string
	var apply bool
	cmd := &cobra.Command{
		Use:   "impression-share <campaign-id>",
		Short: "App impression share report",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			if start == "" || end == "" {
				endDate := time.Now()
				startDate := endDate.AddDate(0, 0, -days)
				start = startDate.Format("2006-01-02")
				end = endDate.Format("2006-01-02")
			}
			if isV1(client) {
				body := map[string]any{
					"filters":    []appleads.QueryFilter{queryFilter("campaignId", "EQUALS", numericID(args[0]))},
					"timeRange":  map[string]any{"start": start, "end": end, "timeZone": "ORTZ", "granularity": "DAILY"},
					"pagination": map[string]any{"offset": 0, "pageSize": 100},
				}
				resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: v1ImpressionSharePath, Body: body})
				if err != nil {
					return err
				}
				return ctx.Print(resp)
			}
			campaignResp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: fmt.Sprintf("/campaigns/%s", args[0])})
			if err != nil {
				return err
			}
			campaign := resourceMap(campaignResp)
			body := buildImpressionShareBody(args[0], campaign, start, end)
			if !apply {
				return ctx.Print(dryRunPayload("POST", "/custom-reports", body))
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/custom-reports", Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().IntVar(&days, "days", 14, "lookback days when start/end are omitted")
	cmd.Flags().StringVar(&start, "start", "", "start date YYYY-MM-DD")
	cmd.Flags().StringVar(&end, "end", "", "end date YYYY-MM-DD")
	cmd.Flags().BoolVar(&apply, "apply", false, "create the async custom report (v5 only)")
	return cmd
}

func reportCommand(ctx *appContext, use, pathTemplate string) *cobra.Command {
	var days int
	var start, end string
	cmd := &cobra.Command{
		Use:   use + optionalArgs(pathTemplate),
		Short: "Run " + use + " report",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			path, err := fillPath(pathTemplate, args)
			if err != nil {
				return err
			}
			if start == "" || end == "" {
				endDate := time.Now()
				startDate := endDate.AddDate(0, 0, -days)
				start = startDate.Format("2006-01-02")
				end = endDate.Format("2006-01-02")
			}
			var body any
			if isV1(client) {
				spec := v1ReportSpec(path)
				path = v1ReportPath(spec)
				body = v1ReportBody(spec, start, end, "DAILY")
			} else {
				body = buildReportBody(start, end, path)
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().IntVar(&days, "days", 7, "lookback days when start/end are omitted")
	cmd.Flags().StringVar(&start, "start", "", "start date YYYY-MM-DD")
	cmd.Flags().StringVar(&end, "end", "", "end date YYYY-MM-DD")
	return cmd
}

func buildReportBody(start, end, path string) map[string]any {
	timeZone := "UTC"
	returnRecordsWithNoMetrics := true
	if strings.Contains(path, "searchterms") {
		timeZone = "ORTZ"
		returnRecordsWithNoMetrics = false
	}
	return map[string]any{
		"startTime": start,
		"endTime":   end,
		"selector": map[string]any{
			"orderBy":    []map[string]any{{"field": "localSpend", "sortOrder": "DESCENDING"}},
			"pagination": map[string]any{"offset": 0, "limit": 1000},
		},
		"timeZone":                   timeZone,
		"returnRowTotals":            true,
		"returnGrandTotals":          true,
		"returnRecordsWithNoMetrics": returnRecordsWithNoMetrics,
	}
}

func buildImpressionShareBody(campaignID string, campaign map[string]any, start, end string) map[string]any {
	name := fmt.Sprintf("impression_share_%s_%s", campaignID, end)
	if len(name) > 50 {
		name = name[:50]
	}
	conditions := []map[string]any{}
	if adamID, ok := int64Value(campaign["adamId"]); ok {
		conditions = append(conditions, map[string]any{"field": "adamId", "operator": "IN", "values": []int64{adamID}})
	}
	if countries := stringSlice(campaign["countriesOrRegions"]); len(countries) > 0 {
		conditions = append(conditions, map[string]any{"field": "countryOrRegion", "operator": "IN", "values": countries})
	}
	return map[string]any{
		"name":        name,
		"startTime":   start,
		"endTime":     end,
		"granularity": "DAILY",
		"selector":    map[string]any{"conditions": conditions},
	}
}

func int64Value(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	case string:
		parsed, err := strconv.ParseInt(v, 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func stringSlice(value any) []string {
	switch v := value.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			text := strings.TrimSpace(fmt.Sprint(item))
			if text != "" {
				out = append(out, text)
			}
		}
		return out
	default:
		return nil
	}
}

func customReport(ctx *appContext) *cobra.Command {
	var bodyArg string
	var apply bool
	cmd := &cobra.Command{
		Use:   "custom",
		Short: "Create an async custom report from JSON (v5 only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", "/custom-reports", body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/custom-reports", Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&bodyArg, "body", "", "custom report JSON body or @file")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("body")
	return cmd
}

func newBudgetCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "budget", Short: "Inspect and create budget orders"}
	cmd.AddCommand(listCommand(ctx, "list", "/budgetorders", "/shared-budgets/query", nil), budgetGet(ctx), budgetStatus(ctx), budgetCreate(ctx))
	return cmd
}

func budgetGet(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:  "get <budget-order-id>",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			path := "/budgetorders/" + args[0]
			if isV1(client) {
				path = "/shared-budgets/" + args[0]
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: path})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
}

func budgetStatus(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Summarize campaign budget health",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			campaigns, err := client.List("/campaigns", "/campaigns/query", nil)
			if err != nil {
				return err
			}
			return ctx.Print(map[string]any{"campaigns": campaigns, "note": "Agents should inspect dailyBudgetAmount and localSpend from reports before increasing budgets."})
		},
	}
}

func budgetCreate(ctx *appContext) *cobra.Command {
	var name, start, end string
	var amount float64
	var apply bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a budget order",
		RunE: func(cmd *cobra.Command, args []string) error {
			var path string
			var body map[string]any
			if ctx.v1Mode() {
				adAccountID := int64(0)
				if client, err := ctx.Client(); err == nil {
					adAccountID = client.Creds.AdAccountID
					if adAccountID == 0 {
						adAccountID = client.Creds.OrgID
					}
				}
				path = "/shared-budgets"
				body = map[string]any{
					"name":         name,
					"startTime":    start,
					"endTime":      end,
					"value":        money(amount, ctx.DefaultCurrency()),
					"adAccountIds": []int64{adAccountID},
				}
			} else {
				path = "/budgetorders"
				body = map[string]any{"name": name, "budgetAmount": money(amount, ctx.DefaultCurrency()), "startTime": start, "endTime": end}
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "budget order name")
	cmd.Flags().Float64Var(&amount, "amount", 0, "budget amount")
	cmd.Flags().StringVar(&start, "start", "", "start date YYYY-MM-DD")
	cmd.Flags().StringVar(&end, "end", "", "end date YYYY-MM-DD")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("amount")
	_ = cmd.MarkFlagRequired("start")
	return cmd
}

func newGeoCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "geo", Short: "Search and set geo targeting"}
	cmd.AddCommand(geoSearch(ctx), idGet(ctx, "show <campaign-id>", "/campaigns/%s", false), geoSet(ctx))
	return cmd
}

func geoSearch(ctx *appContext) *cobra.Command {
	var term string
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Search geo locations",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: "/search/geo", Query: url.Values{"query": []string{term}}})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&term, "query", "", "geo query")
	_ = cmd.MarkFlagRequired("query")
	return cmd
}

func geoSet(ctx *appContext) *cobra.Command {
	var countries string
	var apply bool
	cmd := &cobra.Command{
		Use:   "set <campaign-id>",
		Short: "Set campaign countriesOrRegions",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			payload := campaignUpdatePayload(map[string]any{"countriesOrRegions": parseCSV(countries)})
			if ctx.v1Mode() {
				payload = v1CampaignUpdateBody(map[string]any{"countriesOrRegions": parseCSV(countries)})
			}
			path := fmt.Sprintf("/campaigns/%s", args[0])
			if !apply {
				return ctx.Print(dryRunPayload("PUT", path, payload))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: payload})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&countries, "countries", "", "countries, comma separated")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("countries")
	return cmd
}

func newAdsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "ads", Short: "Manage ad variations and creative assets"}
	cmd.AddCommand(listCommand(ctx, "list <campaign-id> <adgroup-id>", "/campaigns/%s/adgroups/%s/ads", "/ads/query", func(args []string) []appleads.QueryFilter {
		return []appleads.QueryFilter{queryFilter("adGroupId", "EQUALS", numericID(args[1]))}
	}))
	cmd.AddCommand(adCreate(ctx))
	cmd.AddCommand(deleteCommand(ctx, "delete <campaign-id> <adgroup-id> <ad-id>", "/campaigns/%s/adgroups/%s/ads/%s", "/ads/%s"))
	cmd.AddCommand(listCommand(ctx, "creatives", "/creatives", "/creatives/query", nil))
	cmd.AddCommand(idGet(ctx, "creative <creative-id>", "/creatives/%s", false))
	cmd.AddCommand(appProductPages(ctx))
	cmd.AddCommand(rejections(ctx))
	return cmd
}

func adCreate(ctx *appContext) *cobra.Command {
	var bodyArg string
	var apply bool
	cmd := &cobra.Command{
		Use:   "create <campaign-id> <adgroup-id>",
		Short: "Create an ad from JSON",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			path := fmt.Sprintf("/campaigns/%s/adgroups/%s/ads", args[0], args[1])
			if ctx.v1Mode() {
				path = "/ads"
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", path, body))
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&bodyArg, "body", "", "ad JSON body or @file")
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = cmd.MarkFlagRequired("body")
	return cmd
}

func appProductPages(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "product-pages",
		Short: "List product pages for the active app",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, _, err := ctx.ActiveApp()
			if err != nil {
				return err
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			if isV1(client) {
				items, err := client.Query("/product-pages/query", nil, nil)
				if err != nil {
					return err
				}
				return ctx.Print(map[string]any{"data": items, "count": len(items), "app_id": app.ID})
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: fmt.Sprintf("/apps/%d/product-pages", app.ID)})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
}

func rejections(ctx *appContext) *cobra.Command {
	var bodyArg string
	cmd := &cobra.Command{
		Use:   "rejections",
		Short: "Find ad creative rejection reasons",
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			path := "/product-page-reasons/find"
			if isV1(client) {
				path = "/rejection-reasons/apps/query"
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&bodyArg, "body", "{}", "JSON body or @file")
	return cmd
}

func newOptimizeCommand(ctx *appContext) *cobra.Command {
	var apply bool
	var days int
	cmd := &cobra.Command{
		Use:   "optimize",
		Short: "Generate an agent-readable optimization plan",
		RunE: func(cmd *cobra.Command, args []string) error {
			if apply {
				return fmt.Errorf("optimize is intentionally plan-only in the Go agent CLI; execute individual keyword mutations after reviewing the plan")
			}
			app, _, err := ctx.ActiveApp()
			if err != nil {
				return err
			}
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			plan, err := buildOptimizePlan(client, app.DefaultCPAGoal, days)
			if err != nil {
				return err
			}
			return ctx.Print(plan)
		},
	}
	cmd.Flags().IntVar(&days, "days", 14, "lookback window for the optimization workflow")
	cmd.Flags().BoolVar(&apply, "apply", false, "reserved; optimize is plan-only")
	return cmd
}

func simpleGet(ctx *appContext, use, path string, noOrg bool) *cobra.Command {
	return &cobra.Command{Use: use, RunE: func(cmd *cobra.Command, args []string) error {
		client, err := ctx.Client()
		if err != nil {
			return err
		}
		resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: path, SkipOrgContext: noOrg})
		if err != nil {
			return err
		}
		return ctx.Print(resp)
	}}
}

// listCommand builds a list command whose v5 and v1 paths may differ. The
// filters builder receives the command args so parent ids can be injected for
// v1 /query requests.
func listCommand(ctx *appContext, use, v5Path, v1Path string, filters func([]string) []appleads.QueryFilter) *cobra.Command {
	return &cobra.Command{
		Use:  use,
		Args: cobra.ExactArgs(countArgs(use)),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ctx.Client()
			if err != nil {
				return err
			}
			var items []map[string]any
			if isV1(client) {
				var f []appleads.QueryFilter
				if filters != nil {
					f = filters(args)
				}
				items, err = client.Query(v1Path, f, nil)
			} else {
				items, err = client.Paginate(v5Path, nil)
			}
			if err != nil {
				return err
			}
			return ctx.Print(map[string]any{"data": items, "count": len(items)})
		},
	}
}

func countArgs(use string) int {
	count := 0
	for _, r := range use {
		if r == '<' {
			continue
		}
		if r == '>' {
			count++
		}
	}
	return count
}

func idGet(ctx *appContext, use, tmpl string, noOrg bool) *cobra.Command {
	return &cobra.Command{Use: use, Args: cobra.ExactArgs(strings.Count(tmpl, "%s")), RunE: func(cmd *cobra.Command, args []string) error {
		path := fmt.Sprintf(tmpl, anyArgs(args)...)
		client, err := ctx.Client()
		if err != nil {
			return err
		}
		resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: path, SkipOrgContext: noOrg})
		if err != nil {
			return err
		}
		return ctx.Print(resp)
	}}
}

func statusCommand(ctx *appContext, use, v5Tmpl, v1Tmpl, status string) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{Use: use, Args: cobra.ExactArgs(countArgs(use)), RunE: func(cmd *cobra.Command, args []string) error {
		path := fmt.Sprintf(v5Tmpl, anyArgs(args)...)
		if ctx.v1Mode() {
			path = fmt.Sprintf(v1Tmpl, anyArgs(args)...)
		}
		body := map[string]any{"status": status}
		if !apply {
			return ctx.Print(dryRunPayload("PUT", path, body))
		}
		client, err := ctx.Client()
		if err != nil {
			return err
		}
		resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: path, Body: body})
		if err != nil {
			return err
		}
		return ctx.Print(resp)
	}}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func deleteCommand(ctx *appContext, use, v5Tmpl, v1Tmpl string) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{Use: use, Args: cobra.ExactArgs(countArgs(use)), RunE: func(cmd *cobra.Command, args []string) error {
		path := fmt.Sprintf(v5Tmpl, anyArgs(args)...)
		if ctx.v1Mode() {
			path = fmt.Sprintf(v1Tmpl, anyArgs(args)...)
		}
		if !apply {
			return ctx.Print(dryRunPayload("DELETE", path, nil))
		}
		client, err := ctx.Client()
		if err != nil {
			return err
		}
		resp, err := client.Request(appleads.RequestOptions{Method: http.MethodDelete, Path: path})
		if err != nil {
			return err
		}
		return ctx.Print(resp)
	}}
	cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	return cmd
}

func fillPath(tmpl string, args []string) (string, error) {
	want := strings.Count(tmpl, "%s")
	if len(args) != want {
		return "", fmt.Errorf("expected %d path args, got %d", want, len(args))
	}
	return fmt.Sprintf(tmpl, anyArgs(args)...), nil
}

func optionalArgs(tmpl string) string {
	switch strings.Count(tmpl, "%s") {
	case 1:
		return " <campaign-id>"
	case 2:
		return " <campaign-id> <adgroup-id>"
	default:
		return ""
	}
}

func anyArgs(args []string) []any {
	out := make([]any, len(args))
	for i := range args {
		out[i] = args[i]
	}
	return out
}

func money(amount float64, currency string) map[string]string {
	currency = strings.TrimSpace(strings.ToUpper(currency))
	if currency == "" {
		currency = "USD"
	}
	return map[string]string{"amount": strconv.FormatFloat(amount, 'f', 2, 64), "currency": currency}
}

func appleTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000")
}

func idString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	default:
		return fmt.Sprint(x)
	}
}
