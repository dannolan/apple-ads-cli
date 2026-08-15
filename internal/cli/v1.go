package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dannolan/apple-ads-cli/internal/appleads"
)

// isV1 reports whether the client targets the Apple Ads Platform API v1.
func isV1(client *appleads.Client) bool { return client != nil && client.Version == "v1" }

// v1Only builds the error returned when a command requires the Platform API v1.
func v1Only() error {
	return fmt.Errorf("this command requires the Apple Ads Platform API v1; run ads config api v1")
}

// queryFilter is a small constructor for v1 query filters.
func queryFilter(field, operator string, value any) appleads.QueryFilter {
	return appleads.QueryFilter{Field: field, Operator: operator, Value: value}
}

// numericID coerces a string id to an int64, falling back to 0.
func numericID(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

// v1Money returns a v1 money object {amount, currency}. v5 uses the same
// shape, so money() is reused; this alias keeps call sites readable.
func v1Money(amount float64, currency string) map[string]string {
	return money(amount, currency)
}

// v1CampaignCreateBody builds a Platform API v1 campaign creation payload.
func v1CampaignCreateBody(name string, adamID int64, dailyBudget float64, countries []string, currency string) map[string]any {
	return map[string]any{
		"name":               name,
		"status":             "ENABLED",
		"promotedObjectType": "APPSTORE_APP",
		"promotedObjectId":   strconv.FormatInt(adamID, 10),
		"billingEvent":       "TAPS",
		"bidStrategy": map[string]any{
			"bidStrategyType": "MANUAL_CPT",
			"bidStrategyGoal": "TAP",
		},
		"dailyBudget": map[string]any{"value": v1Money(dailyBudget, currency)},
		"targeting": map[string]any{
			"supplyPlacement": map[string]any{"include": []string{"APPSTORE_SEARCH_RESULTS"}},
			"countryOrRegion": map[string]any{"include": countries},
		},
	}
}

// v1CampaignUpdateBody converts simple v5-style update fields into their v1
// Platform API shape. The v5 {campaign:{...}} wrapper is intentionally absent.
func v1CampaignUpdateBody(body map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range body {
		switch k {
		case "dailyBudgetAmount":
			out["dailyBudget"] = map[string]any{"value": v}
		case "countriesOrRegions":
			out["targeting"] = map[string]any{"countryOrRegion": map[string]any{"include": v}}
		case "budgetAmount":
			// lifetime budgets are deprecated in v1
		default:
			out[k] = v
		}
	}
	return out
}

// v1AdGroupCreateBody builds a Platform API v1 ad group creation payload.
func v1AdGroupCreateBody(name, campaignID string, bid float64, searchMatch bool, currency string) map[string]any {
	body := map[string]any{
		"campaignId":             numericID(campaignID),
		"name":                   name,
		"status":                 "ENABLED",
		"pricingModel":           "CPT",
		"automatedKeywordsOptIn": searchMatch,
		"bidStrategy": map[string]any{
			"bidStrategyType": "MANUAL_CPT",
			"bidStrategyGoal": "TAP",
			"bid":             v1Money(bid, currency),
		},
	}
	return body
}

// v1KeywordBulkCreate wraps v5-style keyword items {text, matchType, bidAmount}
// into the v1 /keywords/bulk-create payload with correlation ids.
func v1KeywordBulkCreate(adGroupID string, items []map[string]any) map[string]any {
	wrapped := []map[string]any{}
	for i, item := range items {
		data := map[string]any{}
		for k, v := range item {
			if k == "bidAmount" {
				data["bid"] = v
			} else {
				data[k] = v
			}
		}
		data["adGroupId"] = numericID(adGroupID)
		wrapped = append(wrapped, map[string]any{"correlationId": i, "data": data})
	}
	return map[string]any{"items": wrapped}
}

// v1KeywordBulkUpdate wraps one or more v5-style keyword update items
// {id, status|bidAmount} into the v1 /keywords/bulk-update payload.
func v1KeywordBulkUpdate(items []map[string]any) map[string]any {
	wrapped := []map[string]any{}
	for i, item := range items {
		data := map[string]any{}
		for k, v := range item {
			if k == "bidAmount" {
				data["bid"] = v
			} else {
				data[k] = v
			}
		}
		wrapped = append(wrapped, map[string]any{"correlationId": i, "data": data})
	}
	return map[string]any{"items": wrapped}
}

// v1KeywordBulkDelete builds the v1 /keywords/bulk-delete payload from ids.
func v1KeywordBulkDelete(ids []int64) map[string]any {
	items := []map[string]any{}
	for i, id := range ids {
		items = append(items, map[string]any{"correlationId": i, "data": map[string]any{"id": id}})
	}
	return map[string]any{"items": items}
}

// v1NegativeBulkCreate builds the v1 /negative-keywords/bulk-create payload.
func v1NegativeBulkCreate(campaignID string, items []map[string]any) map[string]any {
	wrapped := []map[string]any{}
	for i, item := range items {
		data := map[string]any{}
		for k, v := range item {
			data[k] = v
		}
		data["campaignId"] = numericID(campaignID)
		wrapped = append(wrapped, map[string]any{"correlationId": i, "data": data})
	}
	return map[string]any{"items": wrapped}
}

// v1ReportScope describes the v1 report endpoint for an entity scope.
type v1ReportScope struct {
	Entity     string
	CampaignID string
	AdGroupID  string
}

// v1ReportSpec maps a v5 report path to the v1 report endpoint and parent ids.
func v1ReportSpec(v5Path string) v1ReportScope {
	parts := strings.Split(strings.Trim(v5Path, "/"), "/")
	// /reports/campaigns[/{cid}[/adgroups[/{aid}]]][/{entity}]
	tail := parts[2:]
	if len(parts) < 2 || parts[1] != "campaigns" || len(tail) == 0 {
		return v1ReportScope{Entity: "campaigns"}
	}
	campaignID := tail[0]
	if campaignID == "" || !isNumeric(campaignID) {
		return v1ReportScope{Entity: "campaigns"}
	}
	spec := v1ReportScope{CampaignID: campaignID}
	switch {
	case len(tail) == 2 && tail[1] == "adgroups":
		spec.Entity = "adgroups"
	case len(tail) == 2:
		spec.Entity = tail[1]
	case len(tail) == 4 && tail[1] == "adgroups":
		spec.Entity = tail[3]
		spec.AdGroupID = tail[2]
	default:
		spec.Entity = "campaigns"
	}
	switch spec.Entity {
	case "keywords", "searchterms", "ads", "adgroups":
	default:
		spec.Entity = "campaigns"
	}
	return spec
}

func isNumeric(s string) bool {
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

// v1ReportBody builds a Platform API v1 report request body. All report types
// except campaign-level require a campaignId filter.
func v1ReportBody(spec v1ReportScope, start, end string, granularity string) map[string]any {
	if granularity == "" {
		granularity = "DAILY"
	}
	timeZone := "ORTZ"
	if spec.Entity == "searchterms" {
		timeZone = "ORTZ"
	}
	body := map[string]any{
		"timeRange": map[string]any{
			"start":       start,
			"end":         end,
			"timeZone":    timeZone,
			"granularity": granularity,
		},
		"sorting":    []map[string]any{{"field": "localSpend", "order": "DESC"}},
		"pagination": map[string]any{"offset": 0, "pageSize": 1000},
		"options":    map[string]any{"includeRows": []string{"GRAND_TOTAL", "EMPTY_METRICS"}},
	}
	filters := []appleads.QueryFilter{}
	if spec.CampaignID != "" && spec.Entity != "campaigns" {
		filters = append(filters, queryFilter("campaignId", "EQUALS", numericID(spec.CampaignID)))
	}
	if spec.AdGroupID != "" {
		filters = append(filters, queryFilter("adGroupId", "EQUALS", numericID(spec.AdGroupID)))
	}
	if len(filters) > 0 {
		body["filters"] = filters
	}
	return body
}

// v1ReportPath builds the v1 report path for an entity.
func v1ReportPath(spec v1ReportScope) string {
	return fmt.Sprintf("/reports/apps/%s/query", spec.Entity)
}

// v1ReportRows flattens a v1 report response into rows combining metadata and
// totalMetrics, mirroring v5 report row shape for downstream table/plan code.
func v1ReportRows(resp map[string]any) []map[string]any {
	result, _ := resp["result"].(map[string]any)
	if result == nil {
		result = resp
	}
	rows := []map[string]any{}
	rawRows, _ := result["rows"].([]any)
	for _, raw := range rawRows {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		flat := map[string]any{}
		if metadata, ok := row["metadata"].(map[string]any); ok {
			for k, v := range metadata {
				flat[k] = v
			}
		}
		if totals, ok := row["totalMetrics"].(map[string]any); ok {
			for k, v := range totals {
				flat[k] = v
			}
		}
		rows = append(rows, flat)
	}
	return rows
}

// v1ReportBodiesFor builds report bodies for both versions, used by shared
// reporting helpers.
func v1ReportDays(days int) (string, string) {
	end := time.Now()
	start := end.AddDate(0, 0, -days)
	return start.Format("2006-01-02"), end.Format("2006-01-02")
}

// v1InsightPath is the v1 search term popularity endpoint.
const v1SearchTermPopularityPath = "/insights/apps/search-term-popularity/query"

const v1ImpressionSharePath = "/insights/apps/impression-share/query"

const v1ChangeHistoryPath = "/change-history/query"
