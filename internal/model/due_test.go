package model

import (
	"testing"
	"time"
)

func TestParseDue(t *testing.T) {
	loc := time.FixedZone("EET", 2*3600)
	now := time.Date(2026, 11, 30, 14, 15, 0, 0, loc)

	tests := []struct {
		name    string
		input   string
		want    time.Time
		wantErr bool
	}{
		{
			name:  "RFC3339",
			input: "2026-12-01T07:00:00Z",
			want:  time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC),
		},
		{
			name:  "date and time",
			input: "2026-12-01 07:00",
			want:  time.Date(2026, 12, 1, 7, 0, 0, 0, loc),
		},
		{
			name:  "date only",
			input: "2026-12-01",
			want:  time.Date(2026, 12, 1, 0, 0, 0, 0, loc),
		},
		{
			name:  "today with time",
			input: "today 18:00",
			want:  time.Date(2026, 11, 30, 18, 0, 0, 0, loc),
		},
		{
			name:  "today without time",
			input: "today",
			want:  time.Date(2026, 11, 30, 0, 0, 0, 0, loc),
		},
		{
			name:  "tomorrow with time",
			input: "tomorrow 07:00",
			want:  time.Date(2026, 12, 1, 7, 0, 0, 0, loc),
		},
		{
			name:  "tomorrow 9am",
			input: "tomorrow 9am",
			want:  time.Date(2026, 12, 1, 9, 0, 0, 0, loc),
		},
		{
			name:  "tomorrow 9:30 pm",
			input: "tomorrow 9:30 pm",
			want:  time.Date(2026, 12, 1, 21, 30, 0, 0, loc),
		},
		{
			name:  "tomorrow 12am midnight",
			input: "tomorrow 12am",
			want:  time.Date(2026, 12, 1, 0, 0, 0, 0, loc),
		},
		{
			name:  "tomorrow 12pm noon",
			input: "tomorrow 12pm",
			want:  time.Date(2026, 12, 1, 12, 0, 0, 0, loc),
		},
		{
			name:  "tomorrow single digit 24h",
			input: "tomorrow 9:00",
			want:  time.Date(2026, 12, 1, 9, 0, 0, 0, loc),
		},
		{
			name:  "today uppercase PM",
			input: "today 5PM",
			want:  time.Date(2026, 11, 30, 17, 0, 0, 0, loc),
		},
		{
			name:  "date with 12h time",
			input: "2026-12-01 9am",
			want:  time.Date(2026, 12, 1, 9, 0, 0, 0, loc),
		},
		{
			name:  "standalone 12h time",
			input: "9am",
			want:  time.Date(2026, 11, 30, 9, 0, 0, 0, loc),
		},
		{
			name:  "standalone 24h time",
			input: "18:30",
			want:  time.Date(2026, 11, 30, 18, 30, 0, 0, loc),
		},
		{
			name:  "tomorrow without time",
			input: "tomorrow",
			want:  time.Date(2026, 12, 1, 0, 0, 0, 0, loc),
		},
		{
			name:  "relative hours",
			input: "+2h",
			want:  now.Add(2 * time.Hour),
		},
		{
			name:  "relative minutes",
			input: "+30m",
			want:  now.Add(30 * time.Minute),
		},
		{
			name:  "relative days",
			input: "+1d",
			want:  now.AddDate(0, 0, 1),
		},
		{
			name:    "invalid empty",
			input:   "",
			wantErr: true,
		},
		{
			name:    "invalid garbage",
			input:   "next tuesday maybe",
			wantErr: true,
		},
		{
			name:    "invalid relative zero",
			input:   "+0h",
			wantErr: true,
		},
		{
			name:    "invalid relative unit",
			input:   "+5w",
			wantErr: true,
		},
		{
			name:    "invalid today time",
			input:   "today 25:99",
			wantErr: true,
		},
		{
			name:    "invalid 12h hour",
			input:   "tomorrow 13pm",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDue(tc.input, now)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseDue(%q) = %v, want error", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDue(%q) unexpected error: %v", tc.input, err)
			}
			if !got.Equal(tc.want) {
				t.Fatalf("ParseDue(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}
