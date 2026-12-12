package appleads

import "context"

type TermPopularityQuery struct {
	Granularity string
	Start, End  string
	Countries   []string
	Genres      []string
	Terms       []string
	Contains    string
	StartsWith  string
	MaxRank     int
	Sort        []SortField
}

type SortField struct {
	Field string `json:"field"`
	Order string `json:"order"`
}

type LowVolumeQuery struct {
	AdamID     string
	Start, End string
	Countries  []string
	Terms      []string
	Contains   string
	Fields     []string
}

func (c *Client) QuerySearchTermPopularity(ctx context.Context, q TermPopularityQuery) ([]map[string]any, error) {
	filters := []any{}
	filters = appendInsightFilter(filters, "countryOrRegion", q.Countries)
	filters = appendInsightFilter(filters, "genre", q.Genres)
	filters = appendTermFilter(filters, q.Terms, q.Contains, q.StartsWith)
	if q.MaxRank > 0 {
		filters = append(filters, insightFilter("rankInGenre", "LESS_THAN_OR_EQUAL_TO", q.MaxRank))
	}
	body := map[string]any{
		"fields":    []string{"rankInGenre", "searchPopularityInGenre", "searchPopularity1to100", "searchPopularity1to5"},
		"filters":   filters,
		"timeRange": map[string]any{"start": q.Start, "end": q.End, "granularity": q.Granularity},
	}
	if len(q.Sort) > 0 {
		body["sorting"] = q.Sort
	}
	return c.queryTermInsights(ctx, "/insights/apps/search-term-popularity/query", body)
}

func (c *Client) QueryLowVolumeSearchTerms(ctx context.Context, q LowVolumeQuery) ([]map[string]any, error) {
	filters := []any{filter("promotedObjectId", q.AdamID)}
	filters = appendInsightFilter(filters, "countryOrRegion", q.Countries)
	filters = appendTermFilter(filters, q.Terms, q.Contains, "")
	fields := q.Fields
	if len(fields) == 0 {
		fields = []string{"taps", "ttr", "tapInstalls", "tapInstallRate", "cpt", "tapInstallCPI"}
	}
	return c.queryTermInsights(ctx, "/insights/apps/searchterm-low-volume/query", map[string]any{
		"fields":    fields,
		"filters":   filters,
		"timeRange": map[string]any{"start": q.Start, "end": q.End, "granularity": "WEEKLY_SUN_SAT"},
	})
}

func insightFilter(field, operator string, value any) map[string]any {
	return map[string]any{"field": field, "operator": operator, "value": value}
}

func appendInsightFilter(filters []any, field string, values []string) []any {
	switch len(values) {
	case 0:
		return filters
	case 1:
		return append(filters, filter(field, values[0]))
	default:
		return append(filters, insightFilter(field, "IN", values))
	}
}

func appendTermFilter(filters []any, terms []string, contains, startsWith string) []any {
	switch {
	case len(terms) > 0:
		return append(filters, insightFilter("searchTerm", "IN", terms))
	case contains != "":
		return append(filters, insightFilter("searchTerm", "CONTAINS", contains))
	case startsWith != "":
		return append(filters, insightFilter("searchTerm", "STARTS_WITH", startsWith))
	default:
		return filters
	}
}

func (c *Client) queryTermInsights(ctx context.Context, path string, body map[string]any) ([]map[string]any, error) {
	a, err := c.auth(ctx)
	if err != nil {
		return nil, err
	}
	payload, err := c.queryBodyPaged(ctx, path, a, body, 1000, true)
	if err != nil {
		return nil, err
	}
	raw := getReportRows(payload)
	rows := make([]map[string]any, 0, len(raw))
	for _, row := range raw {
		rows = append(rows, mapFromAny(row))
	}
	return rows, nil
}
