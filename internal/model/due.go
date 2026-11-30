package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func ParseDue(input string, now time.Time) (time.Time, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty due date")
	}

	loc := now.Location()
	if loc == nil {
		loc = time.UTC
	}

	if strings.HasPrefix(s, "+") {
		return parseRelativeDue(s, now)
	}

	lower := strings.ToLower(s)
	if lower == "today" || strings.HasPrefix(lower, "today ") {
		return parseNamedDayDue(now, strings.TrimSpace(s[len("today"):]), loc)
	}
	if lower == "tomorrow" || strings.HasPrefix(lower, "tomorrow ") {
		return parseNamedDayDue(now.AddDate(0, 0, 1), strings.TrimSpace(s[len("tomorrow"):]), loc)
	}

	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(loc), nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", s, loc); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
		return t, nil
	}

	return time.Time{}, fmt.Errorf("invalid due date %q", input)
}

func parseRelativeDue(s string, now time.Time) (time.Time, error) {
	if len(s) < 3 {
		return time.Time{}, fmt.Errorf("invalid relative due date %q", s)
	}
	unit := strings.ToLower(s[len(s)-1:])
	n, err := strconv.Atoi(s[1 : len(s)-1])
	if err != nil || n <= 0 {
		return time.Time{}, fmt.Errorf("invalid relative due date %q", s)
	}
	switch unit {
	case "m":
		return now.Add(time.Duration(n) * time.Minute), nil
	case "h":
		return now.Add(time.Duration(n) * time.Hour), nil
	case "d":
		return now.AddDate(0, 0, n), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported relative due unit in %q", s)
	}
}

func parseNamedDayDue(day time.Time, timePart string, loc *time.Location) (time.Time, error) {
	hour, minute := 0, 0
	if timePart != "" {
		t, err := time.Parse("15:04", timePart)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid time %q: %w", timePart, err)
		}
		hour, minute = t.Hour(), t.Minute()
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc), nil
}
