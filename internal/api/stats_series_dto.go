package api

import (
	"time"

	"github.com/ovumcy/ovumcy-web/internal/models"
	"github.com/ovumcy/ovumcy-web/internal/services"
)

// StatsAggregates is the "总体" half of GET /api/v1/stats/overall: the
// recorded history recounted from every stored day, not the recent window the
// overview projection is derived from. Every field is a fact the owner could
// recount from the export, which is why none of them is suppressed.
type StatsAggregates struct {
	TotalLoggedDays  int     `json:"total_logged_days"`
	PeriodDays       int     `json:"period_days"`
	CycleStarts      int     `json:"cycle_starts"`
	FirstLoggedDate  *string `json:"first_logged_date"`
	LastLoggedDate   *string `json:"last_logged_date"`
	LoggedDaysLast30 int     `json:"logged_days_last_30"`
}

// StatsOverallResponse pairs the projection-bearing overview with the
// recounted totals, so one request answers both "where is my cycle now" and
// "what does the whole history hold".
type StatsOverallResponse struct {
	Overview   StatsOverviewResponse `json:"overview"`
	Aggregates StatsAggregates       `json:"aggregates"`
}

// StatsTodayResponse is today's slice: the same overview the dashboard shows,
// plus the day's own entry when one exists. Entry is null rather than an
// all-zero record, so a client never mistakes "nothing logged" for a stored
// row with id 0.
type StatsTodayResponse struct {
	Date     string                `json:"date"`
	Overview StatsOverviewResponse `json:"overview"`
	Entry    *dayResponse          `json:"entry"`
}

// StatsMonthSummary is one month's figures: how much was recorded, how much of
// it was bleeding, how many cycles began, and the two series the insights page
// plots over time.
type StatsMonthSummary struct {
	Year         int     `json:"year"`
	Month        int     `json:"month"`
	LoggedDays   int     `json:"logged_days"`
	PeriodDays   int     `json:"period_days"`
	CycleStarts  int     `json:"cycle_starts"`
	MoodDayCount int     `json:"mood_day_count"`
	AverageMood  float64 `json:"average_mood"`
	BBTReadings  int     `json:"bbt_readings"`
}

// StatsMonthlyResponse is one month in detail: its summary beside every stored
// day, in calendar order, so a client can render the month without a second
// request.
type StatsMonthlyResponse struct {
	Year    int               `json:"year"`
	Month   int               `json:"month"`
	Summary StatsMonthSummary `json:"summary"`
	Days    []dayResponse     `json:"days"`
}

// StatsMonthlySeriesResponse is the trailing year of month summaries, oldest
// first. It always carries twelve entries, including months with nothing
// logged, so a chart's x-axis does not change width as history fills in.
type StatsMonthlySeriesResponse struct {
	Months []StatsMonthSummary `json:"months"`
}

// newStatsAggregates recounts the stored days. First and last are the
// earliest and latest dates that carry a record; they are null only for an
// account with nothing logged.
func newStatsAggregates(logs []models.DailyLog, today time.Time) StatsAggregates {
	aggregates := StatsAggregates{}
	var first time.Time
	var last time.Time
	for _, entry := range logs {
		aggregates.TotalLoggedDays++
		if entry.IsPeriod {
			aggregates.PeriodDays++
		}
		if entry.CycleStart {
			aggregates.CycleStarts++
		}
		if first.IsZero() || entry.Date.Before(first) {
			first = entry.Date
		}
		if last.IsZero() || entry.Date.After(last) {
			last = entry.Date
		}
		if !entry.Date.Before(today.AddDate(0, 0, -30)) && !entry.Date.After(today) {
			aggregates.LoggedDaysLast30++
		}
	}
	aggregates.FirstLoggedDate = statsOverviewDate(first)
	aggregates.LastLoggedDate = statsOverviewDate(last)
	return aggregates
}

// newStatsMonthSummary folds one month's stored days into the summary a
// monthly series publishes.
func newStatsMonthSummary(year int, month int, logs []models.DailyLog) StatsMonthSummary {
	summary := StatsMonthSummary{Year: year, Month: month, LoggedDays: len(logs)}
	moodTotal := 0
	for _, entry := range logs {
		if entry.IsPeriod {
			summary.PeriodDays++
		}
		if entry.CycleStart {
			summary.CycleStarts++
		}
		if entry.Mood > 0 {
			moodTotal += entry.Mood
			summary.MoodDayCount++
		}
		if entry.BBT != nil {
			summary.BBTReadings++
		}
	}
	if summary.MoodDayCount > 0 {
		summary.AverageMood = float64(moodTotal) / float64(summary.MoodDayCount)
	}
	return summary
}

// monthStart is the first instant of year-month in the owner's zone. The
// month's end comes from lastDayOfMonth, so the range never relies on adding
// a month to a location anchor.
func monthStart(year int, month int, location *time.Location) time.Time {
	return services.StartOfCalendarDay(year, time.Month(month), 1, location)
}

// lastDayOfMonth is the last calendar day of year-month in the owner's zone.
// The subtraction runs on a UTC anchor, so a zone whose local midnight is
// skipped cannot walk the value back into the previous month; only the final
// day is then rebuilt through the sanctioned construction point.
func lastDayOfMonth(year int, month int, location *time.Location) time.Time {
	firstOfNextUTC := time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC)
	lastUTC := firstOfNextUTC.AddDate(0, 0, -1)
	return services.StartOfCalendarDay(lastUTC.Year(), lastUTC.Month(), lastUTC.Day(), location)
}

// monthlySeriesStart is the first day of the window the trailing-year series
// covers: the first of the month eleven months before today. The month
// arithmetic runs on components, then the day is built in the owner's zone by
// the one sanctioned construction point, so a skipped local midnight cannot
// move the window into the previous month.
func monthlySeriesStart(today time.Time, location *time.Location) time.Time {
	year, month := today.Year(), int(today.Month())
	month -= 11
	if month <= 0 {
		month += 12
		year--
	}
	return services.StartOfCalendarDay(year, time.Month(month), 1, location)
}
