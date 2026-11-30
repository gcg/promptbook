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
	if len(s) > 10 && s[10] == ' ' {
		if day, err := time.ParseInLocation("2006-01-02", s[:10], loc); err == nil {
			return parseNamedDayDue(day, strings.TrimSpace(s[11:]), loc)
		}
	}
	if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
		return t, nil
	}
	if hour, minute, err := parseClockTime(s); err == nil {
		return time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, loc), nil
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
		var err error
		hour, minute, err = parseClockTime(timePart)
		if err != nil {
			return time.Time{}, err
		}
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc), nil
}

func parseClockTime(raw string) (int, int, error) {
	s := strings.ToLower(strings.Join(strings.Fields(raw), " "))
	if len(s) == 4 && s[1] == ':' {
		s = "0" + s
	}
	layouts := []string{
		"15:04",
		"3:04pm",
		"3:04 pm",
		"03:04pm",
		"03:04 pm",
		"3pm",
		"3 pm",
		"03pm",
		"03 pm",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Hour(), t.Minute(), nil
		}
	}
	return 0, 0, fmt.Errorf("invalid time %q (expected e.g. 09:00, 9am, 5:30pm)", raw)
}
