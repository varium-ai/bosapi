package usagetime

import "time"

// QuotaPeriods defaults to the UTC calendar. Custom cycles use fixed 1/7/30 days.
// Before a future anchor, starts equal the anchor and no periodic budget applies.
func QuotaPeriods(now time.Time, anchor *time.Time) (starts, resets [3]time.Time) {
	return QuotaPeriodsScoped(now, anchor, [3]*time.Time{})
}

// QuotaPeriodsScoped resolves daily (24h), weekly (7d), and monthly (30d)
// quota periods, letting an individual period override the shared anchor.
func QuotaPeriodsScoped(now time.Time, shared *time.Time, overrides [3]*time.Time) (starts, resets [3]time.Time) {
	durations := [3]time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour}
	calStarts0, calStarts1, calStarts2 := PeriodStarts(now)
	calStarts := [3]time.Time{calStarts0, calStarts1, calStarts2}
	calResets := [3]time.Time{calStarts0.AddDate(0, 0, 1), calStarts1.AddDate(0, 0, 7), calStarts2.AddDate(0, 1, 0)}

	for i, duration := range durations {
		anchor := overrides[i]
		if anchor == nil {
			anchor = shared
		}
		if anchor == nil {
			starts[i], resets[i] = calStarts[i], calResets[i]
			continue
		}
		start := anchor.UTC()
		if !now.Before(start) {
			start = start.Add(now.Sub(start) / duration * duration)
		}
		starts[i], resets[i] = start, start.Add(duration)
	}
	return
}
