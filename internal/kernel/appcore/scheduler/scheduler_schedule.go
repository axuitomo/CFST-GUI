package scheduler

import (
	"strconv"
	"strings"
	"time"
)

func NextCanaryPeakEnd(now time.Time) time.Time {
	localNow := now
	day := localNow
	if localNow.Hour() >= 19 {
		day = localNow.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 1, 0, 0, 0, localNow.Location())
}

// IsCanaryPeakHours reports whether local wall clock at now falls inside
// the daily peak window (19:30 today to 01:00 tomorrow).
func IsCanaryPeakHours(now time.Time) bool {
	localNow := now
	minutesOfDay := localNow.Hour()*60 + localNow.Minute()
	return minutesOfDay >= 19*60+30 || minutesOfDay < 1*60
}

type CanarySchedulePlan struct {
	NextRunAt       time.Time
	NextRunLevel    string
	Level1NextRunAt time.Time
	Level2NextRunAt time.Time
	Level3NextRunAt time.Time
}

func ComputeCanarySchedule(now time.Time, status SchedulerStatus, cfg CanaryOpsConfig) CanarySchedulePlan {
	if !cfg.Enabled {
		return CanarySchedulePlan{}
	}
	l1Last := parseTimeRFC3339(status.Level1LastRunAt)
	l2Last := parseTimeRFC3339(status.Level2LastRunAt)
	l3Last := parseTimeRFC3339(status.Level3LastRunAt)
	if l3Last.IsZero() && status.Level1LastRunAt == "" && status.Level2LastRunAt == "" && status.LastRunLevel == "" {
		// Smooth upgrade from legacy scheduler-status.json that only recorded LastRunAt.
		l3Last = parseTimeRFC3339(status.LastRunAt)
	}
	plan := CanarySchedulePlan{
		Level1NextRunAt: NextSchedulerRun(now, l1Last, SchedulerTimingConfig{
			Enabled:         cfg.Level1IntervalMinutes > 0,
			IntervalMinutes: cfg.Level1IntervalMinutes,
		}),
		Level2NextRunAt: NextSchedulerRun(now, l2Last, SchedulerTimingConfig{
			Enabled:         cfg.Level2IntervalMinutes > 0 || len(cfg.Level2DailyTimes) > 0,
			IntervalMinutes: cfg.Level2IntervalMinutes,
			DailyTimes:      cfg.Level2DailyTimes,
		}),
		Level3NextRunAt: NextSchedulerRun(now, l3Last, SchedulerTimingConfig{
			Enabled:         cfg.Level3IntervalMinutes > 0 || len(cfg.Level3DailyTimes) > 0,
			IntervalMinutes: cfg.Level3IntervalMinutes,
			DailyTimes:      cfg.Level3DailyTimes,
		}),
	}
	if cfg.DisableLevel3DuringPeakHours && !plan.Level3NextRunAt.IsZero() && IsCanaryPeakHours(plan.Level3NextRunAt) {
		plan.Level3NextRunAt = NextCanaryPeakEnd(plan.Level3NextRunAt)
	}
	candidates := []struct {
		level string
		at    time.Time
	}{
		// Prefer higher level when timestamps tie (L3 > L2 > L1).
		{CanaryLevel3, plan.Level3NextRunAt},
		{CanaryLevel2, plan.Level2NextRunAt},
		{CanaryLevel1, plan.Level1NextRunAt},
	}
	for _, candidate := range candidates {
		if candidate.at.IsZero() {
			continue
		}
		if plan.NextRunAt.IsZero() || candidate.at.Before(plan.NextRunAt) {
			plan.NextRunAt = candidate.at
			plan.NextRunLevel = candidate.level
		}
	}
	return plan
}

func ResolveDueCanaryLevel(now time.Time, status SchedulerStatus, cfg CanaryOpsConfig, requestedLevel string) string {
	switch strings.ToLower(strings.TrimSpace(requestedLevel)) {
	case CanaryLevel1, "1":
		return CanaryLevel1
	case CanaryLevel2, "2":
		return CanaryLevel2
	case CanaryLevel3, "3":
		return CanaryLevel3
	}
	l3Next := parseTimeRFC3339(status.Level3NextRunAt)
	l2Next := parseTimeRFC3339(status.Level2NextRunAt)
	l1Next := parseTimeRFC3339(status.Level1NextRunAt)
	if !l3Next.IsZero() && !l3Next.After(now) {
		return CanaryLevel3
	}
	if !l2Next.IsZero() && !l2Next.After(now) {
		return CanaryLevel2
	}
	if !l1Next.IsZero() && !l1Next.After(now) {
		return CanaryLevel1
	}
	if !l3Next.IsZero() || !l2Next.IsZero() || !l1Next.IsZero() {
		// 三级下次执行时间均已计算且都未到期：说明本次唤醒早于计划（如手动试跑后旧的定时器/WorkManager 仍在原时间触发），不应回退执行。
		return ""
	}
	switch status.NextRunLevel {
	case CanaryLevel1, CanaryLevel2, CanaryLevel3:
		return status.NextRunLevel
	}
	if cfg.Level3IntervalMinutes > 0 || len(cfg.Level3DailyTimes) > 0 {
		return CanaryLevel3
	}
	if cfg.Level2IntervalMinutes > 0 || len(cfg.Level2DailyTimes) > 0 {
		return CanaryLevel2
	}
	if cfg.Level1IntervalMinutes > 0 {
		return CanaryLevel1
	}
	return CanaryLevel3
}

func parseTimeRFC3339(raw string) time.Time {
	parsed, _ := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	return parsed
}

type SchedulerTimingConfig struct {
	Enabled         bool
	IntervalMinutes int
	DailyTimes      []string
}

func NextSchedulerRun(now, lastRun time.Time, cfg SchedulerTimingConfig) time.Time {
	if !cfg.Enabled {
		return time.Time{}
	}
	var next time.Time
	if cfg.IntervalMinutes > 0 {
		interval := time.Duration(cfg.IntervalMinutes) * time.Minute
		candidate := now.Add(interval)
		if !lastRun.IsZero() {
			candidate = lastRun.Add(interval)
			for !candidate.After(now) {
				candidate = candidate.Add(interval)
			}
		}
		next = earlierSchedulerTime(next, candidate)
	}
	for _, raw := range cfg.DailyTimes {
		hour, minute, second, ok := ParseDailySchedulerTime(raw)
		if !ok {
			continue
		}
		candidate := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, second, 0, now.Location())
		if !candidate.After(now) {
			candidate = candidate.Add(24 * time.Hour)
		}
		next = earlierSchedulerTime(next, candidate)
	}
	return next
}

func ParseDailySchedulerTime(raw string) (int, int, int, bool) {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(raw), "：", ":"), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, false
	}
	hour := parseSchedulerInt(parts[0], -1)
	minute := parseSchedulerInt(parts[1], -1)
	second := 0
	if len(parts) == 3 {
		second = parseSchedulerInt(parts[2], -1)
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 || second < 0 || second > 59 {
		return 0, 0, 0, false
	}
	return hour, minute, second, true
}

func earlierSchedulerTime(current, candidate time.Time) time.Time {
	if candidate.IsZero() {
		return current
	}
	if current.IsZero() || candidate.Before(current) {
		return candidate
	}
	return current
}

func parseSchedulerInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}
