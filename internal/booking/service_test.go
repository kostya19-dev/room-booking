package booking

import (
	"reflect"
	"testing"
	"time"
)

func TestFreeIntervals(t *testing.T) {
	start := time.Date(2030, 1, 1, 9, 0, 0, 0, time.UTC)
	interval := func(from, to int) Interval {
		return Interval{StartsAt: start.Add(time.Duration(from) * time.Hour), EndsAt: start.Add(time.Duration(to) * time.Hour)}
	}
	tests := []struct {
		name string
		busy []Interval
		want []Interval
	}{
		{name: "empty room", want: []Interval{interval(0, 8)}},
		{name: "middle booking", busy: []Interval{interval(2, 4)}, want: []Interval{interval(0, 2), interval(4, 8)}},
		{name: "fully occupied", busy: []Interval{interval(-1, 10)}, want: []Interval{}},
		{name: "unsorted and adjacent", busy: []Interval{interval(4, 6), interval(2, 4)}, want: []Interval{interval(0, 2), interval(6, 8)}},
		{name: "outside range", busy: []Interval{interval(-2, 0), interval(8, 10)}, want: []Interval{interval(0, 8)}},
		{name: "clipped edges", busy: []Interval{interval(-1, 2), interval(6, 10)}, want: []Interval{interval(2, 6)}},
		{name: "nested intervals", busy: []Interval{interval(1, 6), interval(2, 3)}, want: []Interval{interval(0, 1), interval(6, 8)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := freeIntervals(interval(0, 8), tt.busy)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBookingPeriod(t *testing.T) {
	start := time.Date(2030, 1, 1, 12, 0, 0, 0, time.FixedZone("UTC+3", 3*3600))
	tests := []struct {
		name     string
		duration time.Duration
		valid    bool
	}{
		{name: "zero", duration: 0},
		{name: "reversed", duration: -time.Minute},
		{name: "over limit", duration: 24*time.Hour + time.Microsecond},
		{name: "below database precision", duration: time.Nanosecond},
		{name: "one hour", duration: time.Hour, valid: true},
		{name: "maximum", duration: 24 * time.Hour, valid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			period := normalize(Interval{StartsAt: start, EndsAt: start.Add(tt.duration)})
			if got := validPeriod(period, 24*time.Hour); got != tt.valid {
				t.Fatalf("valid=%v, want %v", got, tt.valid)
			}
			if period.StartsAt.Location() != time.UTC {
				t.Fatal("time was not normalized to UTC")
			}
		})
	}
}
