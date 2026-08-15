package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/dannolan/apple-ads-cli/internal/appleads"
	"github.com/spf13/cobra"
)

// requireV1 builds the client and errors unless it targets the Platform API v1.
func requireV1(ctx *appContext) (*appleads.Client, error) {
	client, err := ctx.Client()
	if err != nil {
		return nil, err
	}
	if !isV1(client) {
		return nil, v1Only()
	}
	return client, nil
}

// newTermsCommand surfaces the v1 Search Term Popularity report.
func newTermsCommand(ctx *appContext) *cobra.Command {
	var country, genre, start, end, granularity string
	var days int
	var limit int
	cmd := &cobra.Command{
		Use:   "terms",
		Short: "Search term popularity by genre and country (Platform API v1)",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			if start == "" || end == "" {
				// Weekly data lags: snap the window to the most recent
				// completed SUN-SAT week so out-of-the-box queries return rows.
				endDate := time.Now()
				for endDate.Weekday() != time.Sunday {
					endDate = endDate.AddDate(0, 0, -1)
				}
				endDate = endDate.AddDate(0, 0, -1)
				startDate := endDate.AddDate(0, 0, -(days - 1))
				start = startDate.Format("2006-01-02")
				end = endDate.Format("2006-01-02")
			}
			body := map[string]any{
				"filters": []appleads.QueryFilter{
					queryFilter("countryOrRegion", "EQUALS", country),
					queryFilter("genre", "EQUALS", genre),
				},
				"timeRange":  map[string]any{"start": start, "end": end, "granularity": granularity},
				"pagination": map[string]any{"offset": 0, "pageSize": limit},
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: v1SearchTermPopularityPath, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.Flags().StringVar(&country, "country", "US", "country or region code")
	cmd.Flags().StringVar(&genre, "genre", "PRODUCTIVITY", "App Store genre")
	cmd.Flags().StringVar(&granularity, "granularity", "WEEKLY_SUN_SAT", "WEEKLY_SUN_SAT or MONTHLY")
	cmd.Flags().IntVar(&days, "days", 7, "lookback days when start/end are omitted")
	cmd.Flags().StringVar(&start, "start", "", "start date YYYY-MM-DD")
	cmd.Flags().StringVar(&end, "end", "", "end date YYYY-MM-DD")
	cmd.Flags().IntVar(&limit, "limit", 100, "max rows")
	return cmd
}

// newRecommendationsCommand surfaces v1 recommendations (query/apply/dismiss).
func newRecommendationsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "recommendations", Short: "Query, apply, or dismiss Platform API v1 recommendations"}
	cmd.AddCommand(
		recommendationGroup(ctx, "keyword", "/recommendations/keywords"),
		recommendationGroup(ctx, "target-cpa", "/recommendations/target-cpas"),
		recommendationGroup(ctx, "budget", "/recommendations/daily-budgets"),
	)
	return cmd
}

func recommendationGroup(ctx *appContext, name, basePath string) *cobra.Command {
	group := &cobra.Command{Use: name, Short: name + " recommendations"}
	var id, bodyArg string
	var apply bool
	flags := func(c *cobra.Command) {
		c.Flags().StringVar(&id, "id", "", "recommendation id")
		c.Flags().StringVar(&bodyArg, "body", "", "JSON body or @file")
	}
	mutate := func(use, path string) *cobra.Command {
		cmd := &cobra.Command{
			Use:   use,
			Short: use + " a " + name + " recommendation",
			RunE: func(cmd *cobra.Command, args []string) error {
				client, err := requireV1(ctx)
				if err != nil {
					return err
				}
				var body any
				if bodyArg != "" {
					body, err = readBody(bodyArg)
					if err != nil {
						return err
					}
				} else if id != "" {
					body = []map[string]any{{"id": id}}
				} else {
					return fmt.Errorf("--id or --body is required for %s", use)
				}
				if !apply {
					return ctx.Print(dryRunPayload("POST", path, body))
				}
				resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
				if err != nil {
					return err
				}
				return ctx.Print(resp)
			},
		}
		flags(cmd)
		cmd.Flags().BoolVar(&apply, "apply", false, "execute mutation")
		return cmd
	}
	query := &cobra.Command{
		Use:   "query",
		Short: "query available " + name + " recommendations",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			if body == nil {
				body = map[string]any{"pagination": map[string]any{"offset": 0, "pageSize": 100}}
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: basePath + "/query", Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	flags(query)
	group.AddCommand(query, mutate("apply", basePath+"/apply"), mutate("dismiss", basePath+"/dismiss"))
	return group
}

// newSuggestionsCommand surfaces v1 suggestions (read-only).
func newSuggestionsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "suggestions", Short: "Platform API v1 advisory suggestions"}
	var bodyArg string
	suggest := func(name, path string) *cobra.Command {
		return &cobra.Command{
			Use:   name,
			Short: "query " + name + " suggestions",
			RunE: func(cmd *cobra.Command, args []string) error {
				client, err := requireV1(ctx)
				if err != nil {
					return err
				}
				body, err := readBody(bodyArg)
				if err != nil {
					return err
				}
				if body == nil {
					body = map[string]any{}
				}
				resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: path, Body: body})
				if err != nil {
					return err
				}
				return ctx.Print(resp)
			},
		}
	}
	subs := []*cobra.Command{
		suggest("keywords", "/suggestions/keywords/query"),
		suggest("phrases", "/suggestions/phrases/query"),
		suggest("categories", "/suggestions/categories/query"),
		suggest("target-cpa", "/suggestions/target-cpas/query"),
	}
	for _, sub := range subs {
		sub.Flags().StringVar(&bodyArg, "body", "", "JSON body or @file")
	}
	cmd.AddCommand(subs...)
	return cmd
}

// newChangeHistoryCommand surfaces the v1 change history audit API.
func newChangeHistoryCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "change-history", Short: "Platform API v1 campaign change audit"}
	var entityType, start, end string
	var bodyArg string
	query := &cobra.Command{
		Use:   "query",
		Short: "query change history summaries",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			if body == nil {
				filters := []appleads.QueryFilter{}
				if entityType != "" {
					filters = append(filters, queryFilter("entityType", "IN", []string{entityType}))
				}
				if start != "" && end != "" {
					filters = append(filters, queryFilter("eventTime", "BETWEEN", []string{start, end}))
				}
				body = map[string]any{
					"filters":    filters,
					"sorting":    []map[string]any{{"field": "eventTime", "order": "DESC"}},
					"pagination": map[string]any{"offset": 0, "pageSize": 50},
				}
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: v1ChangeHistoryPath, Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	query.Flags().StringVar(&entityType, "entity-type", "", "entity type filter, e.g. Campaign")
	query.Flags().StringVar(&start, "start", "", "event start date YYYY-MM-DD")
	query.Flags().StringVar(&end, "end", "", "event end date YYYY-MM-DD")
	query.Flags().StringVar(&bodyArg, "body", "", "JSON body or @file")
	detail := &cobra.Command{
		Use:   "detail <detail-id>",
		Short: "field-level before/after values for a change",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: "/change-history/" + args[0]})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.AddCommand(query, detail)
	return cmd
}

// newAdAccountsCommand surfaces v1 ad account management.
func newAdAccountsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "ad-accounts", Short: "Platform API v1 ad account management"}
	var bodyArg string
	var apply bool
	var resourceType string
	list := &cobra.Command{
		Use:   "list",
		Short: "list ad accounts via the user ACL",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: "/acls"})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	get := idGetV1(ctx, "get <ad-account-id>", "/ad-accounts/%s")
	create := &cobra.Command{
		Use:   "create",
		Short: "create an ad account",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			if !apply {
				return ctx.Print(dryRunPayload("POST", "/ad-accounts", body))
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/ad-accounts", Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	create.Flags().StringVar(&bodyArg, "body", "", "JSON body or @file")
	create.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = create.MarkFlagRequired("body")
	update := &cobra.Command{
		Use:   "update <ad-account-id>",
		Short: "update an ad account",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			body, err := readBody(bodyArg)
			if err != nil {
				return err
			}
			if !apply {
				return ctx.Print(dryRunPayload("PUT", "/ad-accounts/"+args[0], body))
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPut, Path: "/ad-accounts/" + args[0], Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	update.Flags().StringVar(&bodyArg, "body", "", "JSON body or @file")
	update.Flags().BoolVar(&apply, "apply", false, "execute mutation")
	_ = update.MarkFlagRequired("body")
	resources := &cobra.Command{
		Use:   "resources",
		Short: "list advertiser resources eligible for delegation",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			q := url.Values{}
			if resourceType != "" {
				q.Set("resourceType", resourceType)
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: "/advertiser-resources", Query: q})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	resources.Flags().StringVar(&resourceType, "resource-type", "", "CONTENT_PROVIDER or BUSINESS_BRAND")
	cmd.AddCommand(list, get, create, update, resources)
	return cmd
}

func idGetV1(ctx *appContext, use, tmpl string) *cobra.Command {
	return &cobra.Command{
		Use:  use,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodGet, Path: fmt.Sprintf(tmpl, args[0])})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
}

// newInsightsCommand surfaces v1 insights reports.
func newInsightsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "insights", Short: "Platform API v1 insights reports"}
	var start, end string
	var days int
	impressionShare := &cobra.Command{
		Use:   "impression-share <campaign-id>",
		Short: "app impression share report (synchronous in v1)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			if start == "" || end == "" {
				endDate := time.Now()
				startDate := endDate.AddDate(0, 0, -days)
				start = startDate.Format("2006-01-02")
				end = endDate.Format("2006-01-02")
			}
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
		},
	}
	impressionShare.Flags().StringVar(&start, "start", "", "start date YYYY-MM-DD")
	impressionShare.Flags().StringVar(&end, "end", "", "end date YYYY-MM-DD")
	impressionShare.Flags().IntVar(&days, "days", 14, "lookback days when start/end are omitted")
	cmd.AddCommand(impressionShare)
	return cmd
}

// newSharedBudgetsCommand surfaces v1 shared budgets (budget orders).
func newSharedBudgetsCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{Use: "shared-budgets", Short: "Platform API v1 shared budgets (budget orders)"}
	cmd.AddCommand(idGetV1(ctx, "get <budget-id>", "/shared-budgets/%s"))
	list := &cobra.Command{
		Use:   "list",
		Short: "list shared budgets",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := requireV1(ctx)
			if err != nil {
				return err
			}
			body := map[string]any{"pagination": map[string]any{"offset": 0, "pageSize": 100}}
			resp, err := client.Request(appleads.RequestOptions{Method: http.MethodPost, Path: "/shared-budgets/query", Body: body})
			if err != nil {
				return err
			}
			return ctx.Print(resp)
		},
	}
	cmd.AddCommand(list)
	return cmd
}
