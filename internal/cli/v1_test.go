package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dannolan/apple-ads-cli/internal/appleads"
)

func v1TestConfig(t *testing.T) string {
	t.Helper()
	configDir := t.TempDir()
	stdout, stderr, code := run(t, "config", "app", "add", "--app-id", "123456", "--name", "My App", "--currency", "AUD", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("config app add failed: %s", stderr)
	}
	_ = stdout
	return configDir
}

func TestV1CampaignCreateDryRunBody(t *testing.T) {
	configDir := v1TestConfig(t)
	stdout, stderr, code := run(t, "campaigns", "create", "--name", "Brand", "--countries", "US,CA", "--api", "v1", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("campaigns create v1 dry-run failed: %s", stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if payload["dry_run"] != true {
		t.Fatalf("expected dry-run payload: %#v", payload)
	}
	body := payload["body"].(map[string]any)
	if body["promotedObjectType"] != "APPSTORE_APP" {
		t.Fatalf("expected promotedObjectType, got %#v", body)
	}
	if body["promotedObjectId"] != "123456" {
		t.Fatalf("expected promotedObjectId from app config, got %#v", body)
	}
	dailyBudget := body["dailyBudget"].(map[string]any)["value"].(map[string]any)
	if dailyBudget["amount"] != "50.00" || dailyBudget["currency"] != "AUD" {
		t.Fatalf("unexpected v1 daily budget: %#v", body)
	}
	targeting := body["targeting"].(map[string]any)
	placements := targeting["supplyPlacement"].(map[string]any)["include"].([]any)
	if len(placements) != 1 || placements[0] != "APPSTORE_SEARCH_RESULTS" {
		t.Fatalf("unexpected v1 supply placement: %#v", body)
	}
	countries := targeting["countryOrRegion"].(map[string]any)["include"].([]any)
	if len(countries) != 2 {
		t.Fatalf("unexpected v1 countries: %#v", body)
	}
	if _, ok := body["adamId"]; ok {
		t.Fatalf("v1 body must not use adamId: %#v", body)
	}
}

func TestV1KeywordAddDryRunUsesBulkCreate(t *testing.T) {
	configDir := v1TestConfig(t)
	stdout, stderr, code := run(t, "keywords", "add", "10", "20", "--text", "photo editor,image filter", "--match", "EXACT", "--bid", "1.75", "--api", "v1", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("keywords add v1 dry-run failed: %s", stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if payload["path"] != "/keywords/bulk-create" {
		t.Fatalf("expected v1 bulk-create path, got %#v", payload)
	}
	items := payload["body"].(map[string]any)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected two bulk items, got %#v", payload["body"])
	}
	first := items[0].(map[string]any)
	if first["correlationId"].(float64) != 0 {
		t.Fatalf("expected correlationId, got %#v", first)
	}
	data := first["data"].(map[string]any)
	if data["adGroupId"].(float64) != 20 {
		t.Fatalf("expected adGroupId in bulk item, got %#v", data)
	}
	bid := data["bid"].(map[string]any)
	if bid["amount"] != "1.75" || bid["currency"] != "AUD" {
		t.Fatalf("unexpected v1 bid: %#v", data)
	}
	if _, ok := data["bidAmount"]; ok {
		t.Fatalf("v1 bulk item must not use bidAmount: %#v", data)
	}
}

func TestV1ReportSpecMapsV5Paths(t *testing.T) {
	tests := []struct {
		path     string
		entity   string
		campaign string
		adgroup  string
	}{
		{"/reports/campaigns", "campaigns", "", ""},
		{"/reports/campaigns/1/keywords", "keywords", "1", ""},
		{"/reports/campaigns/1/adgroups", "adgroups", "1", ""},
		{"/reports/campaigns/1/searchterms", "searchterms", "1", ""},
		{"/reports/campaigns/1/ads", "ads", "1", ""},
		{"/reports/campaigns/1/adgroups/2/keywords", "keywords", "1", "2"},
		{"/reports/campaigns/1/adgroups/2/searchterms", "searchterms", "1", "2"},
	}
	for _, tt := range tests {
		spec := v1ReportSpec(tt.path)
		if spec.Entity != tt.entity || spec.CampaignID != tt.campaign || spec.AdGroupID != tt.adgroup {
			t.Fatalf("v1ReportSpec(%q) = %+v, want entity=%s campaign=%s adgroup=%s", tt.path, spec, tt.entity, tt.campaign, tt.adgroup)
		}
	}
}

func TestV1ReportBodyAddsParentFilters(t *testing.T) {
	spec := v1ReportSpec("/reports/campaigns/1/adgroups/2/keywords")
	body := v1ReportBody(spec, "2026-01-01", "2026-01-02", "DAILY")
	if v1ReportPath(spec) != "/reports/apps/keywords/query" {
		t.Fatalf("unexpected v1 report path: %s", v1ReportPath(spec))
	}
	filters := body["filters"].([]appleads.QueryFilter)
	if len(filters) != 2 {
		t.Fatalf("expected campaignId and adGroupId filters, got %#v", body)
	}
	if filters[0].Field != "campaignId" || filters[1].Field != "adGroupId" {
		t.Fatalf("unexpected filters: %#v", filters)
	}
	timeRange := body["timeRange"].(map[string]any)
	if timeRange["timeZone"] != "ORTZ" || timeRange["granularity"] != "DAILY" {
		t.Fatalf("unexpected timeRange: %#v", timeRange)
	}
}

func TestV1CampaignUpdateBodyConvertsFields(t *testing.T) {
	body := v1CampaignUpdateBody(map[string]any{
		"name":               "ARCHIVED - Discovery",
		"dailyBudgetAmount":  map[string]string{"amount": "20.00", "currency": "AUD"},
		"countriesOrRegions": []string{"US", "AU"},
		"budgetAmount":       map[string]string{"amount": "99.00", "currency": "AUD"},
	})
	if _, ok := body["budgetAmount"]; ok {
		t.Fatalf("lifetime budget must be dropped in v1: %#v", body)
	}
	daily := body["dailyBudget"].(map[string]any)
	if _, ok := daily["value"]; !ok {
		t.Fatalf("expected dailyBudget.value in v1 body: %#v", body)
	}
	if _, ok := body["targeting"].(map[string]any)["countryOrRegion"]; !ok {
		t.Fatalf("expected targeting.countryOrRegion in v1 body: %#v", body)
	}
	if body["name"] != "ARCHIVED - Discovery" {
		t.Fatalf("expected name passthrough: %#v", body)
	}
}

func TestV1TermsRequiresPlatformAPI(t *testing.T) {
	configDir := t.TempDir()
	stdout, stderr, code := run(t, "config", "init",
		"--org-id", "1", "--client-id", "client", "--team-id", "team", "--key-id", "key",
		"--private-key", "/tmp/key.pem", "--api-version", "v5",
		"--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("config init failed: %s", stderr)
	}
	_ = stdout
	_, stderr, code = run(t, "terms", "--config-dir", configDir, "--json")
	if code == 0 {
		t.Fatalf("expected terms to require Platform API v1")
	}
	if !strings.Contains(stderr, "requires the Apple Ads Platform API v1") {
		t.Fatalf("unexpected error: %s", stderr)
	}
}

func TestManifestIncludesV1Commands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"manifest", "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("manifest failed: %s", stderr.String())
	}
	for _, want := range []string{
		"ads terms",
		"ads recommendations keyword query",
		"ads suggestions keywords",
		"ads change-history query",
		"ads ad-accounts list",
		"ads insights impression-share",
		"ads shared-budgets list",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("manifest did not include %s", want)
		}
	}
}

func TestV1ReportRowsFlattensMetadataAndTotals(t *testing.T) {
	resp := map[string]any{
		"result": map[string]any{
			"rows": []any{
				map[string]any{
					"metadata": map[string]any{"campaignId": float64(1), "name": "Brand"},
					"totalMetrics": map[string]any{
						"impressions": float64(100),
						"localSpend":  map[string]any{"amount": float64(5), "currency": "USD"},
					},
				},
			},
		},
	}
	rows := v1ReportRows(resp)
	if len(rows) != 1 {
		t.Fatalf("expected one flattened row, got %#v", rows)
	}
	row := rows[0]
	if row["campaignId"] != float64(1) || row["impressions"] != float64(100) {
		t.Fatalf("unexpected flattened row: %#v", row)
	}
}
