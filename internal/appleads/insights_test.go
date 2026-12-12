package appleads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

func TestQuerySearchTermPopularity(t *testing.T) {
	const example = `{"week":"2025-01-12","countryOrRegion":"US","genre":"PRODUCTIVITY_UTILITIES","searchTerm":"task manager","rankInGenre":1,"searchPopularityInGenre":95,"searchPopularity1to100":88,"searchPopularity1to5":5}`
	for _, tc := range []struct {
		name  string
		pages []string
		terms []string
	}{
		{"short page", []string{`{"result":{"rows":[` + example + `]},"pagination":{"offset":0,"pageSize":20}}`}, []string{"task manager"}},
		{"total count", []string{
			`{"result":{"rows":[{"searchTerm":"task manager","metadata":{"id":2},"searchPopularity1to5":null}]},"pagination":{"offset":0,"pageSize":20,"totalCount":2}}`,
			`{"result":{"rows":[{"searchTerm":"todo","metadata":{"id":1}}]},"pagination":{"offset":1,"pageSize":20,"totalCount":2}}`,
		}, []string{"task manager", "todo"}},
		{"empty", []string{`{"result":{"rows":[]},"pagination":{"offset":0,"pageSize":0}}`}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := platformTestClient(t, func(r *http.Request) (*http.Response, error) {
				if calls >= len(tc.pages) {
					t.Fatal("queried after the final page")
				}
				assertInsightRequest(t, r, "/v1/insights/apps/search-term-popularity/query", fmt.Sprintf(`{
					"fields":["rankInGenre","searchPopularityInGenre","searchPopularity1to100","searchPopularity1to5"],
					"filters":[
						{"field":"countryOrRegion","operator":"EQUALS","value":"US"},
						{"field":"genre","operator":"IN","value":["PRODUCTIVITY_UTILITIES","BUSINESS"]},
						{"field":"searchTerm","operator":"IN","value":["task manager"]},
						{"field":"rankInGenre","operator":"LESS_THAN_OR_EQUAL_TO","value":5}
					],
					"timeRange":{"start":"2025-01-12","end":"2025-01-18","granularity":"WEEKLY_SUN_SAT"},
					"sorting":[{"field":"rankInGenre","order":"ASC"}],
					"pagination":{"offset":%d,"pageSize":1000}
				}`, calls))
				page := tc.pages[calls]
				calls++
				return jsonResponse(200, page), nil
			})
			rows, err := c.QuerySearchTermPopularity(context.Background(), TermPopularityQuery{
				Granularity: "WEEKLY_SUN_SAT", Start: "2025-01-12", End: "2025-01-18",
				Countries: []string{"US"}, Genres: []string{"PRODUCTIVITY_UTILITIES", "BUSINESS"}, Terms: []string{"task manager"},
				MaxRank: 5, Sort: []SortField{{Field: "rankInGenre", Order: "ASC"}},
			})
			if err != nil || calls != len(tc.pages) || len(rows) != len(tc.terms) {
				t.Fatalf("rows=%v, calls=%d, err=%v", rows, calls, err)
			}
			for i, term := range tc.terms {
				if rows[i]["searchTerm"] != term {
					t.Fatalf("row %d: %v", i, rows[i])
				}
			}
			if tc.name == "total count" {
				if value, present := rows[0]["searchPopularity1to5"]; !present || value != nil {
					t.Fatalf("expected explicit null in %v", rows[0])
				}
			}
		})
	}
}

func TestQueryLowVolumeSearchTerms(t *testing.T) {
	const response = `{"result":{"rows":[{"week":"2026-10-04","promotedObjectId":"123","appName":"App","countryOrRegion":"US","adAccountId":456,"searchTerm":"x","localSpend":{"amount":"4.20","currency":"USD"},"impressions":38,"pctLowVolumeImpressions":100,"taps":3}]},"pagination":{"offset":0,"pageSize":20,"totalCount":1}}`
	c := platformTestClient(t, func(r *http.Request) (*http.Response, error) {
		assertInsightRequest(t, r, "/v1/insights/apps/searchterm-low-volume/query", `{
			"fields":["taps","ttr","tapInstalls","tapInstallRate","cpt","tapInstallCPI"],
			"filters":[
				{"field":"promotedObjectId","operator":"EQUALS","value":"123"},
				{"field":"countryOrRegion","operator":"IN","value":["US","GB"]},
				{"field":"searchTerm","operator":"CONTAINS","value":"x"}
			],
			"timeRange":{"start":"2026-10-04","end":"2026-10-10","granularity":"WEEKLY_SUN_SAT"},
			"pagination":{"offset":0,"pageSize":1000}
		}`)
		return jsonResponse(200, response), nil
	})
	rows, err := c.QueryLowVolumeSearchTerms(context.Background(), LowVolumeQuery{
		AdamID: "123", Start: "2026-10-04", End: "2026-10-10", Countries: []string{"US", "GB"}, Contains: "x",
	})
	if err != nil || len(rows) != 1 || rows[0]["promotedObjectId"] != "123" || mapFromAny(rows[0]["localSpend"])["amount"] != "4.20" {
		t.Fatalf("rows=%v, err=%v", rows, err)
	}
}

func TestTermInsightsSurfacesBadRequest(t *testing.T) {
	c := platformTestClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResponse(400, `{"error":{"message":"invalid filter"}}`), nil
	})
	_, err := c.QueryLowVolumeSearchTerms(context.Background(), LowVolumeQuery{AdamID: "123"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 {
		t.Fatalf("expected HTTP 400, got %v", err)
	}
}

func assertInsightRequest(t *testing.T, r *http.Request, path, body string) {
	t.Helper()
	if r.Method != http.MethodPost || r.URL.Path != path {
		t.Fatalf("request = %s %s, want POST %s", r.Method, r.URL.Path, path)
	}
	var got, want map[string]any
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request body = %v, want %v", got, want)
	}
}
