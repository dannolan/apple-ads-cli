---
name: apple-ads-cli
description: Use when managing Apple Ads through the `ads` CLI, including campaign inspection, keyword changes, reports, budgets, geo targeting, raw Apple Ads API calls, or agent-safe Apple Ads optimization workflows.
---

# Apple Ads CLI

Use `ads` for Apple Ads account work. It is agent-first: inspect state, produce dry-run mutations, execute only with `--apply`, then verify.

## Rules

- Prefer `--json` on every command.
- Never mutate on the first pass. Run the same command without `--apply` and inspect the dry-run payload first.
- Use `--apply` only when the requested change is explicit or the user approved the dry-run plan.
- Use configured app context with `--app <slug>` when more than one app exists.
- Use `ads context list --json` first to check which account context is active; switch with `ads context use <name>` or scope one command with `--context <name>`.
- Do not increase budgets, pause campaigns, delete entities, or add broad-match keywords unless the user asked for that exact class of change.
- If a typed command is missing, use `ads api`, still dry-run first for non-GET methods.

## API Version

The CLI targets both the Campaign Management API v5 (default) and the new Apple Ads Platform API v1. Check which one the context uses before reporting or mutating:

```bash
ads config show --json     # reports api_version and ad_account_id
```

Switch a context to the Platform API v1 (v5 sunsets January 26, 2027):

```bash
ads config api v1 --json
ads config ad-account <id> --json
```

Or override one command with `--api v1`. On v1 all wrapped commands use the Platform API shapes automatically, and v1-only features are available (terms, recommendations, suggestions, change history, ad accounts, shared budgets, insights). On v1, remember: money is `{"amount","currency"}`, bids live under `bidStrategy.bid`, and list/report responses use the `result` envelope with `/{entity}/query` POST endpoints.

## First Inspection

```bash
ads config show --json
ads config test --json
ads smoke --json
ads acl me --json
ads campaigns list --json
ads campaigns audit --json
ads campaigns health --days 3 --json
ads account snapshot --days 7 --json
```

If credentials or app config are missing:

```bash
ads config init --org-id <org> --client-id <client> --team-id <team> --key-id <key> --private-key <pem>
ads config app add --app-id <adam-id> --name "<app name>" --countries US --currency USD --bid 1.50 --cpa-goal 5.00
```

### Contexts

Each account is a named context with its own credentials and apps. Inspect before acting:

```bash
ads context list --json          # which contexts exist and which is active
ads context current --json       # active context name
ads config show --json           # also reports active_context and the resolved context
```

Create and configure a new account context, then switch back:

```bash
ads context create work
ads config init --org-id <org> --client-id <client> --team-id <team> --key-id <key> --private-key <pem>
ads config app add --app-id <adam-id> --name "<app name>" --countries US --currency USD --bid 1.50 --cpa-goal 5.00
ads context use default
```

`--context <name>` scopes one command to another context without switching the active context:
`ads campaigns list --context work --json`. After any command, verify the active context before mutating with `ads context current --json`.

## Reporting Workflow

Use reports before changing keywords or budgets.

```bash
ads reports summary --days 7 --json
ads reports adgroups <campaign-id> --days 7 --json
ads reports keywords <campaign-id> --days 14 --json
ads reports search-terms <campaign-id> --days 14 --json
ads reports adgroup-keywords <campaign-id> <adgroup-id> --days 14 --json
ads reports adgroup-search-terms <campaign-id> <adgroup-id> --days 14 --json
ads reports bid-recommendations <campaign-id> <adgroup-id> --json
ads reports impression-share <campaign-id> --days 14 --json
ads reports diagnose <campaign-id> --days 7 --json
```

Use `--table` only for human scanning. Keep `--json` for agent decisions and parsing.

For larger/custom reporting, create an explicit JSON body and dry-run first:

```bash
ads reports impression-share <campaign-id> --days 14 --json
ads reports impression-share <campaign-id> --days 14 --apply --json
ads reports custom --body @custom-report.json --json
ads reports custom --body @custom-report.json --apply --json
ads reports custom-list --json
ads reports custom-get <report-id> --json
```

## Mutation Pattern

Every mutation follows this two-step pattern:

```bash
ads keywords add <campaign-id> <adgroup-id> --text "term one,term two" --match EXACT --bid 1.50 --skip-existing --json
ads keywords add <campaign-id> <adgroup-id> --text "term one,term two" --match EXACT --bid 1.50 --skip-existing --apply --json
ads campaigns set-budget <campaign-id> --amount 20 --json
ads campaigns set-countries <campaign-id> --countries AU,US --json
ads campaigns rename <campaign-id> --name "ARCHIVED - Discovery" --json
ads adgroups set-bid <campaign-id> <adgroup-id> --bid 2.00 --json
ads keywords set-bid <campaign-id> <adgroup-id> <keyword-id> --bid 2.00 --json
```

Verify after execution:

```bash
ads keywords list <campaign-id> <adgroup-id> --json
ads reports summary --days 1 --json
```

## Keyword Operations

Add exact keywords:

```bash
ads keywords add <campaign-id> <adgroup-id> --text "brand,my app" --match EXACT --bid 1.50 --json
```

Add campaign negatives:

```bash
ads keywords add-negatives <campaign-id> --text "irrelevant term,free coins" --match EXACT --json
```

Find existing keywords before adding duplicates:

```bash
ads keywords find --text "photo" --json
```

Change bids conservatively:

```bash
ads keywords update-bid <campaign-id> <adgroup-id> <keyword-id> --bid 2.00 --json
```

## Campaign Structure

Audit first:

```bash
ads campaigns audit --json
```

Plan the four-campaign structure:

```bash
ads campaigns setup --prefix "<App Name>" --countries US --daily-budget 50 --json
```

Only execute after approval:

```bash
ads campaigns setup --prefix "<App Name>" --countries US --daily-budget 50 --apply --json
```

Expected campaign types:

- Brand: app/company terms, exact match.
- Category: non-branded category terms, exact match.
- Competitor: competitor brand terms, exact match.
- Discovery: search term mining and broad expansion.

## Optimization

`ads optimize` is plan-only by design:

```bash
ads optimize --days 14 --json
```

Agent policy:

- Winners: at least 2 installs and CPA at or below goal.
- Promote winners with `ads keywords add` using `EXACT`.
- Add promoted winners as Discovery negatives.
- Losers: spend with zero installs.
- Add losers as campaign negatives.
- Verify with reports after changes.

## Raw API

Use raw API for unsupported endpoints:

```bash
ads api GET /campaigns --query limit=100 --json
ads api POST /reports/campaigns --body @body.json --json
ads api POST /reports/campaigns --body @body.json --apply --json
ads api GET /me --no-org-context --json
```

Non-GET methods dry-run unless `--apply` is present.

## Platform API v1 Features

On v1 (`ads config api v1`), these commands are available. Use them for keyword research and campaign optimization:

```bash
# Search term popularity — trending terms by genre and country
ads terms --country US --genre PRODUCTIVITY --granularity WEEKLY_SUN_SAT --json
ads terms --country GB --genre GAMES --granularity MONTHLY --days 30 --json

# Recommendations — query first, then apply/dismiss only with user approval
ads recommendations keyword query --json
ads recommendations keyword apply --id rec-kw-001 --apply --json
ads recommendations target-cpa query --json
ads recommendations budget query --json

# Suggestions (read-only keyword/phrase/category/target-CPA research)
ads suggestions keywords --json
ads suggestions target-cpa --json

# Change history audit
ads change-history query --entity-type Campaign --json
ads change-history detail <detail-id> --json

# Account + budget administration
ads ad-accounts list --json
ads ad-accounts resources --resource-type CONTENT_PROVIDER --json
ads shared-budgets list --json

# Synchronous impression share
ads insights impression-share <campaign-id> --days 14 --json
```

Search term popularity powers keyword strategy: identify high-popularity terms in a genre/country before adding exact keywords, and monitor rank trends weekly.
