# API Endpoint Audit

This file records endpoint checks that matter for wrapped commands.

Checked against Apple Developer Documentation on 2026-05-21:

- Keyword reports: `POST /api/v5/reports/campaigns/{campaignId}/keywords`
- Keyword reports within an ad group: `POST /api/v5/reports/campaigns/{campaignId}/adgroups/{adgroupId}/keywords`
- Targeting keyword updates: `PUT /api/v5/campaigns/{campaignId}/adgroups/{adgroupId}/targetingkeywords/bulk`
- Search term reports: `POST /api/v5/reports/campaigns/{campaignId}/searchterms`
- Search term reports within an ad group: `POST /api/v5/reports/campaigns/{campaignId}/adgroups/{adgroupId}/searchterms`
- Campaign negative keyword deletes: `POST /api/v5/campaigns/{campaignId}/negativekeywords/delete/bulk`
- Product pages: `GET /api/v5/apps/{adamId}/product-pages`
- App eligibility: `POST /api/v5/apps/{adamId}/eligibilities/find`
- Bid recommendations: surfaced in keyword report row `insights.bidRecommendation`; API v5 does not expose a separate `GET /targetingkeywords/recommendations` endpoint.
- Impression share: async custom report flow through `POST /api/v5/custom-reports`; dry-run by default to avoid spending daily report quota.

The CLI also exposes `ads api` for endpoints not yet wrapped.

## Apple Ads Platform API v1

Checked against the Apple Ads Platform API Preview Release Notes (July 2026) and developer.apple.com:

- Campaign Management API v5 sunsets January 26, 2027. Platform API v1 base URL is `https://api.ads.apple.com/v1`.
- Context header: `X-AP-Context: adAccountId={id}` (was `orgId`).
- Response envelope: `result` (was `data`); pagination `offset`/`pageSize`/`totalCount`.
- Lists/queries: `POST /{entity}/query` with `filters`/`sorting` (ASC/DESC); `/find` selectors and `GET all` are removed.
- Flattened hierarchy: keywords are `POST /v1/keywords/query` with `adGroupId` in the body (not nested under campaigns/adgroups).
- Bulk ops: `POST /v1/keywords/bulk-create|bulk-update|bulk-delete` and `/negative-keywords/bulk-*` with `correlationId` + `allowPartialSuccess`.
- Money is `{"amount","currency"}`; bids live under `bidStrategy.bid`; `dailyBudget` is required; lifetime `budgetAmount` is deprecated; keyword status enum `ACTIVE` -> `ENABLED`.
- Reports: one endpoint per type under `POST /v1/reports/apps/{entity}/query`; all except campaign-level require a `campaignId` filter; response rows carry `metadata` + `totalMetrics`.
- Impression share: single synchronous `POST /v1/insights/apps/impression-share/query` (was async `/custom-reports`), supports `FIRST_SLOT` and `ALL_SLOTS`.
- New: account management (`/v1/ad-accounts`, `/v1/advertiser-resources`), recommendations (`/v1/recommendations/{keywords,target-cpas,daily-budgets}/{query,apply,dismiss}`), suggestions (`/v1/suggestions/{keywords,phrases,categories,target-cpas}/query`), search term popularity (`/v1/insights/apps/search-term-popularity/query`), change history (`/v1/change-history/query`), assets (`/v1/assets/query`).
- Budget orders become shared budgets: `POST /v1/shared-budgets`.
- Deprecations: Creative Sets, lifetime budgets, ad group `cpaCap`.

## Follow-Up Audit Targets

- Ad creation/update payload shapes for custom product pages.
- Custom report body examples and limits (v5).
- Additional custom report filters and quotas.
