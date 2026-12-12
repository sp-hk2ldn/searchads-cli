package cli

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"searchads-cli/internal/appleads"
)

const insightDateLayout = "2006-01-02"
const insightWeekly = "WEEKLY_SUN_SAT"

func RunTermPopularity(ctx context.Context, client *appleads.Client, args []string) {
	const command = "search-term-popularity"
	jsonOut := hasFlag(args, "--json")
	fail := func(err error) { respondCommandError(command, jsonOut, err) }

	q, limit, err := parseTermPopularity(args, time.Now())
	if err != nil {
		fail(err)
		return
	}
	if err = ensureCredentialsPresent(); err != nil {
		fail(err)
		return
	}
	rows, err := client.QuerySearchTermPopularity(ctx, q)
	if err != nil {
		fail(err)
		return
	}
	period := "week"
	if q.Granularity == "MONTHLY" {
		period = "month"
	}
	printTermInsights(jsonOut, rows, limit, q.Start, q.End, q.Granularity, map[string]any{
		"report": command, "granularity": q.Granularity, "countries": q.Countries, "genres": q.Genres,
	}, []string{period, "countryOrRegion", "genre", "rankInGenre", "searchPopularityInGenre", "searchPopularity1to100", "searchPopularity1to5", "searchTerm"})
}

func parseTermPopularity(args []string, now time.Time) (appleads.TermPopularityQuery, int, error) {
	var q appleads.TermPopularityQuery
	flags, limit, err := parseTermInsightFlags(args, "--genre", "--startsWith", "--granularity", "--maxRank", "--sort")
	if err != nil {
		return q, 0, err
	}
	q.Countries = normalizeUpperValues(splitCSVValues(flags["--country"]))
	if len(q.Countries) == 0 {
		return q, 0, fmt.Errorf("--country is required")
	}
	q.Genres = normalizeUpperValues(splitCSVValues(flags["--genre"]))
	for _, genre := range q.Genres {
		switch genre {
		case "BUSINESS", "EDUCATION", "ENTERTAINMENT", "FINANCE", "FOOD_DRINK", "GAMES", "HEALTH_FITNESS", "LIFESTYLE",
			"NEW_PUBLICATION", "PHOTO_VIDEO", "PRODUCTIVITY_UTILITIES", "SHOPPING", "SOCIAL_NETWORKING", "SPORTS", "TRAVEL":
		default:
			return q, 0, fmt.Errorf("invalid --genre %q", genre)
		}
	}
	q.Terms, q.Contains, q.StartsWith = flags["--term"], flags.value("--contains"), flags.value("--startsWith")
	if q.StartsWith != "" && (len(q.Terms) > 0 || q.Contains != "") {
		return q, 0, fmt.Errorf("--startsWith cannot be combined with --term or --contains")
	}
	switch strings.ToUpper(flags.value("--granularity")) {
	case "", "WEEKLY":
		q.Granularity = insightWeekly
	case "MONTHLY":
		q.Granularity = "MONTHLY"
	default:
		return q, 0, fmt.Errorf("--granularity must be WEEKLY or MONTHLY")
	}
	q.Start, q.End, err = resolveTermInsightDates(flags, now, q.Granularity == "MONTHLY", false)
	if err != nil {
		return q, 0, err
	}
	q.MaxRank, err = flags.positiveInt("--maxRank")
	if err != nil {
		return q, 0, err
	}
	q.Sort, err = parsePopularitySort(flags["--sort"])
	return q, limit, err
}

func parsePopularitySort(values []string) ([]appleads.SortField, error) {
	if len(values) > 2 {
		return nil, fmt.Errorf("--sort accepts at most two fields")
	}
	var sorting []appleads.SortField
	for _, value := range values {
		field, order, hasOrder := strings.Cut(value, ":")
		switch field {
		case "week", "month", "countryOrRegion", "genre", "searchTerm", "rankInGenre", "searchPopularityInGenre", "searchPopularity1to100", "searchPopularity1to5":
		default:
			return nil, fmt.Errorf("invalid --sort field %q", field)
		}
		order = strings.ToUpper(order)
		if !hasOrder {
			order = "ASC"
		}
		if order != "ASC" && order != "DESC" {
			return nil, fmt.Errorf("--sort order must be ASC or DESC")
		}
		sorting = append(sorting, appleads.SortField{Field: field, Order: order})
	}
	return sorting, nil
}

type termInsightFlags map[string][]string

func parseTermInsightFlags(args []string, extra ...string) (termInsightFlags, int, error) {
	repeatable := []string{"--country", "--term", "--genre", "--sort"}
	allowed := append([]string{"--country", "--term", "--contains", "--dateRange", "--startDate", "--endDate", "--limit"}, extra...)
	flags := termInsightFlags{}
	for i := 0; i < len(args); i++ {
		name := args[i]
		if name == "--json" {
			continue
		}
		if !slices.Contains(allowed, name) {
			return nil, 0, fmt.Errorf("unexpected argument %q", name)
		}
		i++
		if i == len(args) || strings.HasPrefix(args[i], "--") || strings.TrimSpace(args[i]) == "" {
			return nil, 0, fmt.Errorf("%s requires a value", name)
		}
		switch name {
		case "--country", "--genre", "--fields":
			if len(splitCSVValues(args[i:i+1])) == 0 {
				return nil, 0, fmt.Errorf("%s requires a value", name)
			}
		}
		if len(flags[name]) > 0 && !slices.Contains(repeatable, name) {
			return nil, 0, fmt.Errorf("%s may only be provided once", name)
		}
		flags[name] = append(flags[name], args[i])
	}
	if len(flags["--term"]) > 0 && flags.value("--contains") != "" {
		return nil, 0, fmt.Errorf("--term and --contains cannot be combined")
	}
	limit, err := flags.positiveInt("--limit")
	return flags, limit, err
}

func (flags termInsightFlags) value(name string) string {
	if values := flags[name]; len(values) > 0 {
		return values[0]
	}
	return ""
}

func (flags termInsightFlags) positiveInt(name string) (int, error) {
	raw := flags.value(name)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func resolveTermInsightDates(flags termInsightFlags, now time.Time, monthly, lowVolume bool) (string, string, error) {
	startRaw, endRaw := flags.value("--startDate"), flags.value("--endDate")
	if startRaw != "" || endRaw != "" {
		start, startErr := parseDate(startRaw)
		end, endErr := parseDate(endRaw)
		if startErr != nil || endErr != nil {
			return "", "", fmt.Errorf("--startDate and --endDate are both required in YYYY-MM-DD format")
		}
		if start.After(end) {
			return "", "", fmt.Errorf("--startDate must be on or before --endDate")
		}
		if !monthly && start.Weekday() != time.Sunday {
			return "", "", fmt.Errorf("--startDate must be a Sunday")
		}
		if lowVolume && end.After(start.AddDate(0, 0, 27)) {
			return "", "", fmt.Errorf("date range must be at most 28 days inclusive")
		}
		if !monthly && !lowVolume && end.Weekday() != time.Saturday {
			return "", "", fmt.Errorf("--endDate must be a Saturday")
		}
		return start.Format(insightDateLayout), end.Format(insightDateLayout), nil
	}

	now = now.UTC()
	dateRange := strings.ToUpper(flags.value("--dateRange"))
	if monthly {
		months := 1
		switch dateRange {
		case "", "LAST_MONTH":
		case "LAST_3_MONTHS":
			months = 3
		default:
			return "", "", fmt.Errorf("--dateRange must be LAST_MONTH or LAST_3_MONTHS for MONTHLY")
		}
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		return month.AddDate(0, -months, 0).Format(insightDateLayout), month.AddDate(0, 0, -1).Format(insightDateLayout), nil
	}

	fallback, allowed := "LAST_WEEK", "LAST_WEEK or LAST_4_WEEKS"
	if lowVolume {
		fallback, allowed = "LAST_4_WEEKS", "LAST_WEEK, LAST_2_WEEKS or LAST_4_WEEKS"
	}
	weeks := 1
	switch firstNonEmptyString(dateRange, fallback) {
	case "LAST_WEEK":
	case "LAST_2_WEEKS":
		if !lowVolume {
			return "", "", fmt.Errorf("--dateRange must be %s", allowed)
		}
		weeks = 2
	case "LAST_4_WEEKS":
		weeks = 4
	default:
		return "", "", fmt.Errorf("--dateRange must be %s", allowed)
	}
	sunday := now.AddDate(0, 0, -int(now.Weekday()))
	return sunday.AddDate(0, 0, -7*weeks).Format(insightDateLayout), sunday.AddDate(0, 0, -1).Format(insightDateLayout), nil
}

func printTermInsights(jsonOut bool, rows []map[string]any, limit int, start, end, granularity string, payload map[string]any, columns []string) {
	count := len(rows)
	if limit > 0 && limit < count {
		rows = rows[:limit]
	}
	if jsonOut {
		payload["ok"], payload["source"] = true, "insights"
		payload["startDate"], payload["endDate"] = start, end
		payload["rowCount"], payload["returnedCount"], payload["rows"] = count, len(rows), rows
		printJSON(payload)
		return
	}
	fmt.Printf("%s..%s %s rows=%d\n", start, end, granularity, count)
	sanitize := strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")
	for _, row := range rows {
		values := make([]string, 0, len(columns))
		for _, column := range columns {
			value := row[column]
			if column == "localSpend" || column == "cpt" || column == "tapInstallCPI" {
				spend := mapFromAnyCLI(value)
				value = nil
				if spend["amount"] != nil && spend["currency"] != nil {
					value = insightCSVValue(spend["amount"]) + " " + insightCSVValue(spend["currency"])
				}
			}
			if value == nil {
				values = append(values, "-")
			} else {
				values = append(values, sanitize.Replace(insightCSVValue(value)))
			}
		}
		fmt.Println(strings.Join(values, "\t"))
	}
}
