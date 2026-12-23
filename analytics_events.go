package custd

import (
	"fmt"
	"time"
)

// MaxAnalyticsLabelFilters is the most label filters the service accepts on one query.
const MaxAnalyticsLabelFilters = 4

// AnalyticsMaxRangeDays is the longest inclusive range the service accepts. A longer
// request is rejected locally rather than spending a round trip on a 400.
const AnalyticsMaxRangeDays = 120

// AnalyticsRangeGroupByDay is the only bucket granularity the service supports today; a
// request that omits groupBy is accepted and means the same thing.
const AnalyticsRangeGroupByDay = "day"

func newAnalyticsEventClient(client *CustdClient) *AnalyticsEventClient {
	return &AnalyticsEventClient{client: client}
}

// Validate refuses what the service would refuse, before a request.
func (r AnalyticsEventQueryRequest) Validate() error {
	if r.Date == "" {
		return fmt.Errorf("custd: analytics query requires a date (YYYY-MM-DD)")
	}
	if len(r.LabelFilters) > MaxAnalyticsLabelFilters {
		return fmt.Errorf(
			"custd: analytics query accepts at most %d label filters, received %d",
			MaxAnalyticsLabelFilters,
			len(r.LabelFilters),
		)
	}
	return nil
}

// Validate refuses an over-long or malformed range, before a request.
func (r AnalyticsEventRangeQueryRequest) Validate() error {
	if r.From == "" || r.To == "" {
		return fmt.Errorf("custd: analytics range query requires from and to (YYYY-MM-DD)")
	}
	from, err := time.Parse("2006-01-02", r.From)
	if err != nil {
		return fmt.Errorf("custd: analytics range query from must be YYYY-MM-DD: %w", err)
	}
	to, err := time.Parse("2006-01-02", r.To)
	if err != nil {
		return fmt.Errorf("custd: analytics range query to must be YYYY-MM-DD: %w", err)
	}
	if to.Before(from) {
		return fmt.Errorf("custd: analytics range query to must not be before from")
	}
	if days := int(to.Sub(from).Hours()/24) + 1; days > AnalyticsMaxRangeDays {
		return fmt.Errorf(
			"custd: analytics range query spans %d days, the maximum is %d",
			days, AnalyticsMaxRangeDays,
		)
	}
	if len(r.LabelFilters) > MaxAnalyticsLabelFilters {
		return fmt.Errorf(
			"custd: analytics range query accepts at most %d label filters, received %d",
			MaxAnalyticsLabelFilters,
			len(r.LabelFilters),
		)
	}
	if r.GroupBy != "" && r.GroupBy != AnalyticsRangeGroupByDay {
		return fmt.Errorf("custd: analytics range query groupBy must be %q", AnalyticsRangeGroupByDay)
	}
	switch r.Source {
	case "", AnalyticsSourceAuto, AnalyticsSourceDuckDB:
	default:
		return fmt.Errorf(
			"custd: analytics range query source must be %q or %q",
			AnalyticsSourceAuto,
			AnalyticsSourceDuckDB,
		)
	}
	return nil
}
