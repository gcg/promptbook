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
