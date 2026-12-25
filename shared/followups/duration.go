package followups

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var durationPattern = regexp.MustCompile(`^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

func parseAt(raw, zone string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}

	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}

	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: captured_tz: %v", ErrInvalid, err)
	}

	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("%w: at must be an ISO datetime", ErrInvalid)
}

func addAfter(now time.Time, raw, zone string) (time.Time, error) {
	years, months, weeks, days, hours, minutes, seconds, err := parseDuration(raw)
	if err != nil {
		return time.Time{}, err
	}

	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: captured_tz: %v", ErrInvalid, err)
	}

	local := now.In(loc)
	if years != 0 || months != 0 || weeks != 0 || days != 0 {
		local = local.AddDate(years, months, weeks*7+days)
	}

	if hours != 0 || minutes != 0 || seconds != 0 {
		local = local.Add(time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second)
	}

	return local, nil
}

func parseDuration(raw string) (years, months, weeks, days, hours, minutes, seconds int, err error) {
	raw = strings.TrimSpace(raw)

	match := durationPattern.FindStringSubmatch(raw)
	if match == nil || raw == "P" || raw == "PT" {
		return 0, 0, 0, 0, 0, 0, 0, fmt.Errorf("%w: after must be an ISO 8601 duration", ErrInvalid)
	}

	vals := make([]int, 7)

	for i := 1; i <= 7; i++ {
		if match[i] == "" {
			continue
		}

		n, convErr := strconv.Atoi(match[i])
		if convErr != nil {
			return 0, 0, 0, 0, 0, 0, 0, fmt.Errorf("%w: after must be an ISO 8601 duration", ErrInvalid)
		}

		vals[i-1] = n
	}

	if vals[0]+vals[1]+vals[2]+vals[3]+vals[4]+vals[5]+vals[6] == 0 {
		return 0, 0, 0, 0, 0, 0, 0, fmt.Errorf("%w: after must be an ISO 8601 duration", ErrInvalid)
	}

	return vals[0], vals[1], vals[2], vals[3], vals[4], vals[5], vals[6], nil
}
