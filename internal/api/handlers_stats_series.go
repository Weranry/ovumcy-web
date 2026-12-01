package api

import (
	"sort"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/ovumcy/ovumcy-web/internal/models"
	"github.com/ovumcy/ovumcy-web/internal/services"
)

// GetStatsToday answers today's slice: the dashboard's overview plus the
// day's own entry. It is the one stats route that changes meaning at
// midnight, which is why it takes no date parameter — "today" is the day the
// request is made in the owner's zone, the same day the dashboard renders.
func (handler *Handler) GetStatsToday(c fiber.Ctx) error {
	user, ok := currentUser(c)
	if !ok {
		return handler.respondMappedError(c, unauthorizedErrorSpec())
	}

	location := handler.requestLocation(c)
	now := handler.clockNow().In(location)
	today := services.DateAtLocation(now, location)

	stats, logs, err := handler.statsService.BuildOverviewStats(c.Context(), user, now, location)
	if err != nil {
		return handler.respondMappedError(c, statsFetchErrorSpec())
	}
	published, suppression, confirmed := services.PublishedOverviewStats(user, logs, stats, today, location)

	entry, err := handler.viewerService.FetchLogByDateForViewer(c.Context(), user, today, location)
	if err != nil {
		return handler.respondMappedError(c, dayFetchErrorSpec())
	}

	var todayEntry *dayResponse
	if entry.ID != 0 {
		response := newDayResponse(entry)
		todayEntry = &response
	}

	return c.JSON(StatsTodayResponse{
		Date:     today.Format(statsOverviewDateLayout),
		Overview: newStatsOverviewResponse(published, suppression, confirmed, handler.medicalDisclaimer(c)),
		Entry:    todayEntry,
	})
}

// GetStatsOverall answers the whole history: the same overview the dashboard
// shows, beside totals recounted from every stored day.
func (handler *Handler) GetStatsOverall(c fiber.Ctx) error {
	user, ok := currentUser(c)
	if !ok {
		return handler.respondMappedError(c, unauthorizedErrorSpec())
	}

	location := handler.requestLocation(c)
	now := handler.clockNow().In(location)
	today := services.DateAtLocation(now, location)

	stats, logs, err := handler.statsService.BuildOverviewStats(c.Context(), user, now, location)
	if err != nil {
		return handler.respondMappedError(c, statsFetchErrorSpec())
	}
	published, suppression, confirmed := services.PublishedOverviewStats(user, logs, stats, today, location)

	allLogs, err := handler.viewerService.FetchLogsForViewer(c.Context(), user, time.Date(1900, time.January, 1, 0, 0, 0, 0, location), today, location)
	if err != nil {
		return handler.respondMappedError(c, dayLogsFetchErrorSpec())
	}

	return c.JSON(StatsOverallResponse{
		Overview:   newStatsOverviewResponse(published, suppression, confirmed, handler.medicalDisclaimer(c)),
		Aggregates: newStatsAggregates(allLogs, today),
	})
}

// GetStatsMonthly answers one month in detail. The month must be named in the
// path — /stats/monthly/{year}/{month} — so a client cannot ask for "the
// current month" in a spelling that silently changes at midnight.
func (handler *Handler) GetStatsMonthly(c fiber.Ctx) error {
	user, ok := currentUser(c)
	if !ok {
		return handler.respondMappedError(c, unauthorizedErrorSpec())
	}

	year, month, ok := parseStatsMonth(c.Params("year"), c.Params("month"))
	if !ok {
		return handler.respondMappedError(c, invalidDateErrorSpec())
	}

	location := handler.requestLocation(c)
	from, nextMonth := monthRange(year, month, location)
	to := nextMonth.AddDate(0, 0, -1)

	logs, err := handler.viewerService.FetchLogsForViewer(c.Context(), user, from, to, location)
	if err != nil {
		return handler.respondMappedError(c, dayLogsFetchErrorSpec())
	}

	sortLogsByDate(logs)

	return c.JSON(StatsMonthlyResponse{
		Year:    year,
		Month:   month,
		Summary: newStatsMonthSummary(year, month, logs),
		Days:    newDayResponses(logs),
	})
}

// GetStatsMonthlySeries answers the trailing twelve months at once, including
// the current one, oldest first. Months with nothing logged are present with
// zero counts, so the series always has a fixed length.
func (handler *Handler) GetStatsMonthlySeries(c fiber.Ctx) error {
	user, ok := currentUser(c)
	if !ok {
		return handler.respondMappedError(c, unauthorizedErrorSpec())
	}

	location := handler.requestLocation(c)
	now := handler.clockNow().In(location)
	start := monthlySeriesStart(now, location)
	end := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, location)

	logs, err := handler.viewerService.FetchLogsForViewer(c.Context(), user, start, end, location)
	if err != nil {
		return handler.respondMappedError(c, dayLogsFetchErrorSpec())
	}

	buckets := map[int][]models.DailyLog{}
	for _, entry := range logs {
		key := entry.Date.In(location).Year()*100 + int(entry.Date.In(location).Month())
		buckets[key] = append(buckets[key], entry)
	}

	months := make([]StatsMonthSummary, 0, 12)
	for offset := 0; offset < 12; offset++ {
		monthStart := start.AddDate(0, offset, 0)
		year, month := monthStart.Year(), int(monthStart.Month())
		months = append(months, newStatsMonthSummary(year, month, buckets[year*100+month]))
	}

	return c.JSON(StatsMonthlySeriesResponse{Months: months})
}

func parseStatsMonth(rawYear string, rawMonth string) (int, int, bool) {
	year, err := strconv.Atoi(rawYear)
	if err != nil || year < 1900 || year > 9999 {
		return 0, 0, false
	}
	month, err := strconv.Atoi(rawMonth)
	if err != nil || month < 1 || month > 12 {
		return 0, 0, false
	}
	return year, month, true
}

func sortLogsByDate(logs []models.DailyLog) {
	sort.Slice(logs, func(i int, j int) bool {
		return logs[i].Date.Before(logs[j].Date)
	})
}
