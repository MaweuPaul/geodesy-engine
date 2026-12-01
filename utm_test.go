package geodesy

import (
	"math"
	"testing"
)

func TestUTMZone(t *testing.T) {

	testCases := []struct {
		name    string
		long    float64
		want    int
		wantErr bool
	}{ // Kenya
		{"Lodwar", 35.5973, 36, false},
		{"Nairobi", 36.8219, 37, false},
		{"Mombasa", 39.6682, 37, false},
		{"Moyale", 39.0561, 37, false},

		// zone boundaries: an exact edge belongs to the zone to the east
		{"on the 36 degree boundary", 36, 37, false},
		{"just west of 36 degrees", 35.9999, 36, false},
		{"Greenwich", 0, 31, false},
		{"just west of Greenwich", -0.0001, 30, false},

		// ends of the range
		{"western edge", -180, 1, false},
		{"eastern edge (180 wraps into zone 60)", 180, 60, false},
		{"just inside zone 60", 179.9999, 60, false},

		// invalid longitudes
		{"just past 180", 180.0001, 0, true},
		{"below -180", -181, 0, true},
		{"NaN", math.NaN(), 0, true},
		{"+Inf", math.Inf(1), 0, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := UTMZone(tc.long)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("UTMZone(%v): err = %v, wantErr = %v", tc.long, err, tc.wantErr)
				return
			}
			// an expected error means got is meaningless, so stop here
			if tc.wantErr {
				return
			}
			if got != tc.want {
				t.Errorf("UTMZone(%v) = %d, want %d", tc.long, got, tc.want)
			}
		})
	}
}
