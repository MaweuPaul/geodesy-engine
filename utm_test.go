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

// utmCases pairs latitude/longitude with UTM easting/northing, so TestToUTM
// reads them one way and TestFromUTM the other. Values come from a pyproj
// pipeline: +proj=utm +zone=<z> [+south] +ellps=WGS84 (Krüger series).
// Height plays no part in a map projection, so it is left at 0.
var utmCases = []struct {
	name       string
	lat        float64
	lon        float64
	zone       int
	south      bool
	wantEastM  float64
	wantNorthM float64
}{
	// hand-checkable: on the central meridian (39 for zone 37)
	{"equator on central meridian, north", 0, 39, 37, false, 500000, 0},
	{"equator on central meridian, south", 0, 39, 37, true, 500000, 10000000},
	{"central meridian, lat -1", -1, 39, 37, true, 500000, 9889469.841197625},

	// zone edge: 3 degrees east of the central meridian
	{"equator, 3 deg east of central meridian", 0, 42, 37, false, 833978.5569194616, 0},

	// Kenyan towns, each in its own zone and hemisphere
	{"Nairobi 37S", -1.2921, 36.8219, 37, true, 257634.5018263317, 9857079.966030994},
	{"Mombasa 37S", -4.0435, 39.6682, 37, true, 574171.7589188409, 9553033.816519344},
	{"Lodwar 36N", 3.1191, 35.5973, 36, false, 788688.1382670412, 345113.90347410855},
	{"Moyale 37N", 3.5167, 39.0561, 37, false, 506230.84997877677, 388706.0980849608},

	// stress test: 7.8 degrees outside the zone; Redfearn drifts here, Krüger does not
	{"Nairobi forced into 36S", -1.2921, 36.8219, 36, true, 925491.8302710743, 9856863.518902332},
}

// TestToUTM checks the forward projection against utmCases.
func TestToUTM(t *testing.T) {
	const tol = 1e-3 // metres

	wgs84 := WGS84()

	for _, tc := range utmCases {
		t.Run(tc.name, func(t *testing.T) {
			coord := GeodeticCoord{LatitudeDeg: tc.lat, LongitudeDeg: tc.lon}
			got, err := ToUTM(coord, wgs84, tc.zone, tc.south)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !almostEqual(got.EastingM, tc.wantEastM, tol) ||
				!almostEqual(got.NorthingM, tc.wantNorthM, tol) {
				t.Errorf("ToUTM(%v, %v, zone %d, south %v) = (E %.4f, N %.4f), want (E %.4f, N %.4f) within %g m",
					tc.lat, tc.lon, tc.zone, tc.south,
					got.EastingM, got.NorthingM, tc.wantEastM, tc.wantNorthM, tol)
			}
		})
	}
}

// TestToUTMValidation checks that bad input is rejected. UTM is only defined
// from 80 S to 84 N; the poles use a different projection (UPS).
func TestToUTMValidation(t *testing.T) {
	wgs84 := WGS84()

	testCases := []struct {
		name    string
		lat     float64
		lon     float64
		ell     Ellipsoid
		zone    int
		south   bool
		wantErr bool
	}{
		{"valid Nairobi", -1.2921, 36.8219, wgs84, 37, true, false},
		{"valid zone 1", 0, -177, wgs84, 1, false, false},
		{"valid zone 60", 0, 177, wgs84, 60, false, false},
		{"valid 84 N limit", 84, 39, wgs84, 37, false, false},
		{"valid 80 S limit", -80, 39, wgs84, 37, true, false},

		// latitude outside the UTM range
		{"latitude above 84 N", 84.0001, 39, wgs84, 37, false, true},
		{"latitude below 80 S", -80.0001, 39, wgs84, 37, true, true},

		// bad coordinate (should come from ValidateGeodeticCoord)
		{"NaN latitude", math.NaN(), 39, wgs84, 37, false, true},
		{"longitude out of range", 0, 181, wgs84, 37, false, true},

		// bad zone
		{"zone 0", 0, 39, wgs84, 0, false, true},
		{"zone 61", 0, 39, wgs84, 61, false, true},
		{"negative zone", 0, 39, wgs84, -37, false, true},

		// bad ellipsoid
		{"zero ellipsoid", 0, 39, Ellipsoid{}, 37, false, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			coord := GeodeticCoord{LatitudeDeg: tc.lat, LongitudeDeg: tc.lon}
			_, err := ToUTM(coord, tc.ell, tc.zone, tc.south)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("ToUTM(%v, %v, zone %d, south %v): err = %v, wantErr = %v",
					tc.lat, tc.lon, tc.zone, tc.south, err, tc.wantErr)
			}
		})
	}
}

// TestFromUTM checks the inverse projection by reading utmCases backwards:
// the pyproj easting/northing in, the original latitude/longitude out.
func TestFromUTM(t *testing.T) {
	const tol = 1e-9 // degrees, about 0.1 mm

	wgs84 := WGS84()

	for _, tc := range utmCases {
		t.Run(tc.name, func(t *testing.T) {
			utm := UTMCoord{EastingM: tc.wantEastM, NorthingM: tc.wantNorthM}
			got, err := FromUTM(utm, wgs84, tc.zone, tc.south)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !almostEqual(got.LatitudeDeg, tc.lat, tol) ||
				!almostEqual(got.LongitudeDeg, tc.lon, tol) {
				t.Errorf("FromUTM(E %.4f, N %.4f, zone %d, south %v) = (%.10f, %.10f), want (%.10f, %.10f) within %g deg",
					tc.wantEastM, tc.wantNorthM, tc.zone, tc.south,
					got.LatitudeDeg, got.LongitudeDeg, tc.lat, tc.lon, tol)
			}
		})
	}
}

// TestUTMRoundTrip projects a grid of points across one zone, from 80 S to
// 84 N and 3 degrees either side of the central meridian, and checks that
// Unproject brings each one back.
func TestUTMRoundTrip(t *testing.T) {
	const tol = 1e-9 // degrees

	p, err := NewUTMProjection(WGS84())
	if err != nil {
		t.Fatal(err)
	}

	for lat := -80.0; lat <= 84; lat += 4 {
		for lon := 36.0; lon <= 42; lon += 1.5 {
			south := lat < 0
			in := GeodeticCoord{LatitudeDeg: lat, LongitudeDeg: lon}
			utm, err := p.Project(in, 37, south)
			if err != nil {
				t.Fatalf("Project(%v, %v): %v", lat, lon, err)
			}
			out, err := p.Unproject(utm, 37, south)
			if err != nil {
				t.Fatalf("Unproject(%v): %v", utm, err)
			}
			if !almostEqual(out.LatitudeDeg, lat, tol) || !almostEqual(out.LongitudeDeg, lon, tol) {
				t.Errorf("round trip (%v, %v) came back as (%.12f, %.12f)",
					lat, lon, out.LatitudeDeg, out.LongitudeDeg)
			}
		}
	}
}

// TestFromUTMValidation checks that bad input is rejected.
func TestFromUTMValidation(t *testing.T) {
	wgs84 := WGS84()
	nairobi := UTMCoord{EastingM: 257634.5018263317, NorthingM: 9857079.966030994}

	testCases := []struct {
		name    string
		utm     UTMCoord
		ell     Ellipsoid
		zone    int
		wantErr bool
	}{
		{"valid Nairobi", nairobi, wgs84, 37, false},

		// easting or northing not a finite number
		{"NaN easting", UTMCoord{EastingM: math.NaN(), NorthingM: 9857079}, wgs84, 37, true},
		{"infinite easting", UTMCoord{EastingM: math.Inf(1), NorthingM: 9857079}, wgs84, 37, true},
		{"NaN northing", UTMCoord{EastingM: 257634, NorthingM: math.NaN()}, wgs84, 37, true},
		{"infinite northing", UTMCoord{EastingM: 257634, NorthingM: math.Inf(-1)}, wgs84, 37, true},

		// bad zone
		{"zone 0", nairobi, wgs84, 0, true},
		{"zone 61", nairobi, wgs84, 61, true},

		// bad ellipsoid
		{"zero ellipsoid", nairobi, Ellipsoid{}, 37, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := FromUTM(tc.utm, tc.ell, tc.zone, true)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("FromUTM(%v, zone %d): err = %v, wantErr = %v",
					tc.utm, tc.zone, err, tc.wantErr)
			}
		})
	}
}

// TestKrugerSeries checks the Clenshaw summation against the series summed
// term by term, across a whole zone and beyond.
func TestKrugerSeries(t *testing.T) {
	const tol = 1e-15 // radians; about 6 nm on the ground

	n := WGS84().Flattening / (2 - WGS84().Flattening)
	for _, c := range [][6]float64{krugerAlpha(n), krugerBeta(n)} {
		for xi := -1.5; xi <= 1.5; xi += 0.25 {
			for eta := -0.15; eta <= 0.15; eta += 0.05 {
				var wantXi, wantEta float64
				for j := 1; j <= 6; j++ {
					k := 2 * float64(j)
					wantXi += c[j-1] * math.Sin(k*xi) * math.Cosh(k*eta)
					wantEta += c[j-1] * math.Cos(k*xi) * math.Sinh(k*eta)
				}
				gotXi, gotEta := krugerSeries(c, xi, eta)
				if !almostEqual(gotXi, wantXi, tol) || !almostEqual(gotEta, wantEta, tol) {
					t.Errorf("krugerSeries at (%v, %v) = (%g, %g), want (%g, %g)",
						xi, eta, gotXi, gotEta, wantXi, wantEta)
				}
			}
		}
	}
}
