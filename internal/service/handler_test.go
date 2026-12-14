package service

import (
	"strings"
	"testing"
	"time"
)

func TestParseIntervals(t *testing.T) {
	sunday, monday := time.Sunday, time.Monday
	tests := []struct {
		name    string
		input   []hoursInput
		wantErr string
	}{
		{
			name: "overlapping sunday intervals",
			input: []hoursInput{
				{DayOfWeek: &sunday, OpensAt: "09:00", ClosesAt: "12:00"},
				{DayOfWeek: &sunday, OpensAt: "08:00", ClosesAt: "15:00"},
			},
			wantErr: "overlap",
		},
		{
			name: "adjacent sunday intervals and overlapping times on monday",
			input: []hoursInput{
				{DayOfWeek: &sunday, OpensAt: "12:00", ClosesAt: "15:00"},
				{DayOfWeek: &monday, OpensAt: "09:00", ClosesAt: "14:00"},
				{DayOfWeek: &sunday, OpensAt: "08:00", ClosesAt: "12:00"},
			},
		},
		{
			name:    "missing weekday",
			input:   []hoursInput{{OpensAt: "08:00", ClosesAt: "15:00"}},
			wantErr: "day_of_week must be provided",
		},
		{
			name:    "missing intervals",
			wantErr: "provide an array",
		},
		{
			name:  "empty schedule",
			input: []hoursInput{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			intervals, err := parseIntervals(tt.input)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil || intervals == nil || len(intervals) != len(tt.input) {
				t.Fatalf("expected %d valid intervals, got %+v, %v", len(tt.input), intervals, err)
			}
			if len(intervals) > 0 && (intervals[0].DayOfWeek != sunday || intervals[0].OpensAt != "08:00:00") {
				t.Fatalf("expected sorted and normalized intervals, got %+v", intervals)
			}
		})
	}
}
