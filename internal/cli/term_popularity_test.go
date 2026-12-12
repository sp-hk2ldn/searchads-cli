package cli

import (
	"slices"
	"strings"
	"testing"
	"time"

	"searchads-cli/internal/appleads"
)

func TestTermPopularityDates(t *testing.T) {
	for _, tc := range []struct {
		name, now, start, end string
		flags                 []string
	}{
		{"Wednesday", "2026-01-14", "2026-01-04", "2026-01-10", nil},
		{"Sunday", "2026-01-11", "2026-01-04", "2026-01-10", nil},
		{"January", "2026-01-11", "2025-12-01", "2025-12-31", []string{"--granularity", "MONTHLY"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := parseDate(tc.now)
			if err != nil {
				t.Fatal(err)
			}
			q, _, err := parseTermPopularity(append([]string{"--country", "GB"}, tc.flags...), now)
			if err != nil || q.Start != tc.start || q.End != tc.end {
				t.Fatalf("range=%s..%s, err=%v, want %s..%s", q.Start, q.End, err, tc.start, tc.end)
			}
		})
	}
}

func TestExplicitTermInsightDates(t *testing.T) {
	now := time.Date(2026, 1, 14, 0, 0, 0, 0, time.UTC)
	_, _, err := parseTermPopularity([]string{"--country", "GB", "--startDate", "2026-01-05", "--endDate", "2026-01-10"}, now)
	if err == nil || !strings.Contains(err.Error(), "Sunday") {
		t.Fatalf("expected Sunday validation, got %v", err)
	}
	_, _, err = parseLowVolumeSearchTerms([]string{"--adamId", "123", "--startDate", "2026-01-04", "--endDate", "2026-02-07"}, now)
	if err == nil || !strings.Contains(err.Error(), "28 days") {
		t.Fatalf("expected maximum range validation, got %v", err)
	}
}

func TestTermPopularityFilters(t *testing.T) {
	args := []string{"--country", "gb,us", "--country", "ca", "--genre", "health_fitness,LIFESTYLE", "--term", "sleep, sounds"}
	q, _, err := parseTermPopularity(args, time.Time{})
	if err != nil || !slices.Equal(q.Countries, []string{"GB", "US", "CA"}) ||
		!slices.Equal(q.Genres, []string{"HEALTH_FITNESS", "LIFESTYLE"}) ||
		!slices.Equal(q.Terms, []string{"sleep, sounds"}) {
		t.Fatalf("query=%+v, err=%v", q, err)
	}
	_, _, err = parseTermPopularity(append(args, "--genre", "UNKNOWN"), time.Time{})
	if err == nil || !strings.Contains(err.Error(), "--genre") {
		t.Fatalf("expected genre validation, got %v", err)
	}
	_, _, err = parseTermPopularity(append(args, "--contains", "sleep"), time.Time{})
	if err == nil || !strings.Contains(err.Error(), "--term and --contains") {
		t.Fatalf("expected conflicting filters error, got %v", err)
	}
}

func TestPopularitySort(t *testing.T) {
	got, err := parsePopularitySort([]string{"rankInGenre:DESC", "searchTerm"})
	want := []appleads.SortField{{Field: "rankInGenre", Order: "DESC"}, {Field: "searchTerm", Order: "ASC"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("sort=%v, err=%v, want %v", got, err, want)
	}
	if _, err = parsePopularitySort([]string{"rankInGenre", "searchTerm", "week"}); err == nil {
		t.Fatal("accepted three sort fields")
	}
}
