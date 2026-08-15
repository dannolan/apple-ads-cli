# Spottable Search Term Popularity

Top App Store search terms for **Spottable: Marketplace Alerts** (adamId `6758812746`, "Spottable"), by genre and market. Pulled live from the Apple Ads Platform API v1 search term popularity report on 2026-08-15 (week of 2026-08-02).

```bash
ads terms --country US --genre SHOPPING --api v1 --json
ads terms --country AU --genre SHOPPING --api v1 --json
ads terms --country US --genre BUSINESS --api v1 --json
ads terms --country AU --genre BUSINESS --api v1 --json
```

## US — Shopping

| Rank | Term | Popularity (1-100) |
| --- | --- | --- |
| 1 | amazon | 85 |
| 2 | walmart | 82 |
| 3 | shein | 82 |
| 4 | depop | 80 |
| 5 | temu | 80 |
| 6 | target | 79 |
| 7 | ebay | 78 |
| 8 | vinted | 78 |
| 9 | costco | 77 |
| 10 | sam's club | 76 |
| 11 | whatnot | 75 |
| 12 | aliexpress | 74 |
| 13 | etsy | 74 |
| 14 | walgreens | 74 |
| 15 | klarna | 74 |

## AU — Shopping

| Rank | Term | Popularity (1-100) |
| --- | --- | --- |
| 1 | vinted | 80 |
| 2 | shein | 77 |
| 3 | woolworths app | 77 |
| 4 | amazon australia | 75 |
| 5 | depop | 75 |
| 6 | amazon | 74 |
| 7 | temu | 74 |
| 8 | flipkart | 73 |
| 9 | aliexpress | 73 |
| 10 | everyday rewards | 73 |
| 11 | flybuys app | 72 |
| 12 | ebay | 70 |
| 13 | meesho | 69 |
| 14 | shop | 69 |
| 15 | carsales | 68 |
| 16 | apple store | 68 |
| 17 | shopback | 67 |
| 18 | gumtree | 67 |
| 19 | kmart australia | 66 |
| 20 | ebay australia | 66 |

## US — Business (secondary genre)

| Rank | Term | Popularity (1-100) |
| --- | --- | --- |
| 1 | indeed | 80 |
| 2 | microsoft authenticator | 78 |
| 3 | linkedin | 77 |
| 4 | authenticator app | 76 |
| 5 | teams | 76 |
| 6 | dasher | 76 |
| 7 | microsoft teams | 76 |
| 8 | google drive | 75 |
| 9 | amazon flex | 73 |
| 10 | workday | 73 |
| 11 | adp mobile app | 72 |
| 12 | word | 72 |
| 13 | doordash delivery driver | 71 |
| 14 | slack | 71 |
| 15 | google docs | 71 |

## AU — Business (secondary genre)

| Rank | Term | Popularity (1-100) |
| --- | --- | --- |
| 1 | teams | 79 |
| 2 | authenticator app | 77 |
| 3 | microsoft authenticator | 76 |
| 4 | linkedin | 75 |
| 5 | seek | 74 |
| 6 | word | 72 |
| 7 | google drive | 69 |
| 8 | australia post | 69 |
| 9 | ukg pro | 68 |
| 10 | drive | 67 |
| 11 | microsoft teams | 67 |
| 12 | airtasker | 67 |
| 13 | indeed | 66 |
| 14 | okta verify | 65 |
| 15 | intune company portal | 65 |

## Notes

- Data lags by roughly one week: the window is snapped to the most recent completed SUN-SAT week, so the default `ads terms` call returns rows immediately.
- `sorting` is not accepted by the live endpoint yet; rows come back ranked by `rankInGenre` already.
- The full result set (100 rows per market/genre) is available by raising `--limit`.
