package geodesy

import (
	"math"
	"testing"
)

func almostEqual(got, want, tol float64) bool {
	return math.Abs(got-want) <= tol
}

func TestToECEFValidation(t *testing.T) {
	testCases := []struct {
		name         string
		latitudeDeg  float64
		longitudeDeg float64
		heightM      float64
		ell          Ellipsoid
		wantErr      bool
	}{
		{"valid Nairobi", -1.2921, 36.8219, 1795, WGS84(), false},
		{"valid north pole", 90, 0, 0, WGS84(), false},
		{"valid south pole", -90, 0, 0, WGS84(), false},
		{"valid lon 180", 0, 180, 0, WGS84(), false},
		{"valid lon -180", 0, -180, 0, WGS84(), false},
		{"latitude too high", 91, 0, 0, WGS84(), true},
		{"latitude too low", -91, 0, 0, WGS84(), true},
		{"longitude too high", 0, 181, 0, WGS84(), true},
		{"longitude too low", 0, -181, 0, WGS84(), true},
		{"NaN latitude", math.NaN(), 0, 0, WGS84(), true},
		{"NaN longitude", 0, math.NaN(), 0, WGS84(), true},
		{"NaN height", 0, 0, math.NaN(), WGS84(), true},
		{"infinite height", 0, 0, math.Inf(1), WGS84(), true},
		{"invalid ellipsoid", 0, 0, 0, Ellipsoid{}, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ToECEF(GeodeticCoord{LatitudeDeg: tc.latitudeDeg, LongitudeDeg: tc.longitudeDeg, HeightM: tc.heightM}, tc.ell)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("ToECEF(%v, %v, %v): err = %v, wantErr = %v",
					tc.latitudeDeg, tc.longitudeDeg, tc.heightM, err, tc.wantErr)
			}
		})
	}
}

func TestToECEF(t *testing.T) {
	wgs84 := WGS84()
	clarke := Clarke1880RGS()
	tests := []struct {
		name  string
		lat   float64
		lon   float64
		h     float64
		wantX float64
		wantY float64
		wantZ float64
		ell   Ellipsoid
	}{
		// hand-checkable: exact values from a and b
		{"equator prime meridian", 0, 0, 0, 6378137, 0, 0, wgs84},
		{"equator 90 E", 0, 90, 0, 0, 6378137, 0, wgs84},
		{"equator 90 W", 0, -90, 0, 0, -6378137, 0, wgs84},
		{"equator 180", 0, 180, 0, -6378137, 0, 0, wgs84},
		{"north pole", 90, 0, 0, 0, 0, 6356752.314245, wgs84},
		{"south pole", -90, 0, 0, 0, 0, -6356752.314245, wgs84},
		{"equator 1000 m up", 0, 0, 1000, 6379137, 0, 0, wgs84},

		// general points (computed independently; verify with an online converter)
		{"45 N 45 E", 45, 45, 0, 3194419.1451, 3194419.1451, 4487348.4089, wgs84},
		{"Nairobi", -1.2921, 36.8219, 1795, 5105860.6371, 3822716.4445, -142901.6315, wgs84},
		{"Sydney", -33.8688, 151.2093, 58, -4646093.4773, 2553229.5358, -3534404.7109, wgs84},

		// Clarke 1880 (RGS): catches ToECEF ignoring the ellipsoid argument
		{"Clarke equator prime meridian", 0, 0, 0, 6378249.145, 0, 0, clarke},                        // X = a
		{"Clarke north pole", 90, 0, 0, 0, 0, 6356514.8695, clarke},                                  // Z = b
		{"Clarke Nairobi", -1.2921, 36.8219, 1795, 5105950.5284, 3822783.7454, -142888.4514, clarke}, // pyproj
		{"Clarke Mombasa", -4.0435, 39.6682, 50, 4897582.6109, 4061461.7431, -446705.8973, clarke},   // pyproj
	}

	const tolerance = 1e-3 // 1 mm: expected values are rounded to 0.1 mm
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ToECEF(GeodeticCoord{LatitudeDeg: tc.lat, LongitudeDeg: tc.lon, HeightM: tc.h}, tc.ell)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !almostEqual(got.X, tc.wantX, tolerance) ||
				!almostEqual(got.Y, tc.wantY, tolerance) ||
				!almostEqual(got.Z, tc.wantZ, tolerance) {
				t.Errorf("ToECEF(%v, %v, %v) = (%.6f, %.6f, %.6f), want (%.6f, %.6f, %.6f) within tolerance %g",
					tc.lat, tc.lon, tc.h,
					got.X, got.Y, got.Z,
					tc.wantX, tc.wantY, tc.wantZ,
					tolerance)
			}
		})
	}
}

func TestToGeodeticValidation(t *testing.T) {
	testCases := []struct {
		name    string
		x       float64
		y       float64
		z       float64
		ell     Ellipsoid
		wantErr bool
	}{
		// valid points
		{"valid Nairobi", 5105860.6371, 3822716.4445, -142901.6315, WGS84(), false},
		{"valid north pole", 0, 0, 6356752.314245, WGS84(), false},
		{"valid south pole", 0, 0, -6356752.314245, WGS84(), false},
		{"valid equator", 6378137, 0, 0, WGS84(), false},
		{"valid Sydney (negative X and Z)", -4646093.4773, 2553229.5358, -3534404.7109, WGS84(), false},

		// NaN
		{"NaN X", math.NaN(), 0, 0, WGS84(), true},
		{"NaN Y", 0, math.NaN(), 0, WGS84(), true},
		{"NaN Z", 0, 0, math.NaN(), WGS84(), true},

		// infinity
		{"+Inf X", math.Inf(1), 0, 0, WGS84(), true},
		{"-Inf Y", 0, math.Inf(-1), 0, WGS84(), true},
		{"+Inf Z", 0, 0, math.Inf(1), WGS84(), true},

		// centre of the Earth
		{"origin", 0, 0, 0, WGS84(), true},

		// invalid ellipsoid with a valid point
		{"invalid ellipsoid", 6378137, 0, 0, Ellipsoid{}, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ToGeodetic(ECEFCoord{X: tc.x, Y: tc.y, Z: tc.z}, tc.ell)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("ToGeodetic(%v, %v, %v): err = %v, wantErr = %v",
					tc.x, tc.y, tc.z, err, tc.wantErr)
			}
		})
	}
}

func TestToGeodetic(t *testing.T) {
	testCases := []struct {
		name       string
		x          float64
		y          float64
		z          float64
		wantedLat  float64
		wantedLong float64
		wantedH    float64
	}{
		// hand-checkable
		{"equator prime meridian", 6378137, 0, 0, 0, 0, 0},
		{"equator 90 E", 0, 6378137, 0, 0, 90, 0},
		{"equator 90 W", 0, -6378137, 0, 0, -90, 0},
		{"equator 180", -6378137, 0, 0, 0, 180, 0},
		{"north pole", 0, 0, 6356752.314245, 90, 0, 0},
		{"south pole", 0, 0, -6356752.314245, -90, 0, 0},
		{"equator 1000 m up", 6379137, 0, 0, 0, 0, 1000},

		// general points
		{"45 N 45 E", 3194419.1451, 3194419.1451, 4487348.4089, 45, 45, 0},
		{"Nairobi", 5105860.6371, 3822716.4445, -142901.6315, -1.2921, 36.8219, 1795},
		{"Sydney", -4646093.4773, 2553229.5358, -3534404.7109, -33.8688, 151.2093, 58},
	}
	ell := WGS84()
	const angleTol = 1e-8
	const heightTol = 1e-3
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ToGeodetic(ECEFCoord{X: tc.x, Y: tc.y, Z: tc.z}, ell)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !almostEqual(got.LatitudeDeg, tc.wantedLat, angleTol) ||
				!almostEqual(got.LongitudeDeg, tc.wantedLong, angleTol) ||
				!almostEqual(got.HeightM, tc.wantedH, heightTol) {
				t.Errorf("ToGeodetic(%.4f, %.4f, %.4f) = (%.10f, %.10f, %.4f), want (%.10f, %.10f, %.4f) within tolerances %g deg, %g m",
					tc.x, tc.y, tc.z,
					got.LatitudeDeg, got.LongitudeDeg, got.HeightM,
					tc.wantedLat, tc.wantedLong, tc.wantedH,
					angleTol, heightTol)
			}
		})

	}
}

// TestRoundTrip checks that ToGeodetic undoes ToECEF: converting a point to
// ECEF and back must return the starting coordinate. No reference values are
// needed, so it can cover awkward points (near the poles, the date line,
// below the ellipsoid) that the fixed-value tests don't.
func TestRoundTrip(t *testing.T) {
	wgs84 := WGS84()
	clarke := Clarke1880RGS()
	testCases := []struct {
		name string
		lat  float64
		lon  float64
		h    float64
		ell  Ellipsoid
	}{
		{"origin", 0, 0, 0, wgs84},
		{"Nairobi", -1.2921, 36.8219, 1795, wgs84},
		{"Sydney", -33.8688, 151.2093, 58, wgs84},
		{"south west", -45, -120, 500, wgs84},
		{"near north pole", 89.9999, 10, 0, wgs84},
		{"near south pole", -89.9999, -10, 0, wgs84},
		{"near date line east", 10, 179.9999, 0, wgs84},
		{"near date line west", 10, -179.9999, 0, wgs84},
		{"below ellipsoid", 31.5, 35.5, -430, wgs84}, // Dead Sea shore
		{"aircraft altitude", 51.5, -0.1, 10000, wgs84},
		{"satellite altitude", 20, 60, 20200000, wgs84}, // GPS orbit
		// Clarke 1880 (RGS): proves the conversions work on any ellipsoid
		{"Clarke origin", 0, 0, 0, clarke},
		{"Clarke Nairobi", -1.2921, 36.8219, 1795, clarke},
		{"Clarke Mombasa", -4.0435, 39.6682, 50, clarke},
		{"Clarke near north pole", 89.9999, 10, 0, clarke},
		{"Clarke below ellipsoid", 31.5, 35.5, -430, clarke},
	}
	const angleTol = 1e-8
	const heightTol = 1e-3
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			start := GeodeticCoord{LatitudeDeg: tc.lat, LongitudeDeg: tc.lon, HeightM: tc.h}
			ecef, err := ToECEF(start, tc.ell)
			if err != nil {
				t.Fatalf("ToECEF: unexpected error: %v", err)
			}
			got, err := ToGeodetic(ecef, tc.ell)
			if err != nil {
				t.Fatalf("ToGeodetic: unexpected error: %v", err)
			}
			if !almostEqual(got.LatitudeDeg, tc.lat, angleTol) ||
				!almostEqual(got.LongitudeDeg, tc.lon, angleTol) ||
				!almostEqual(got.HeightM, tc.h, heightTol) {
				t.Errorf("round trip of (%.10f, %.10f, %.4f) gave (%.10f, %.10f, %.4f), want within %g deg, %g m",
					tc.lat, tc.lon, tc.h,
					got.LatitudeDeg, got.LongitudeDeg, got.HeightM,
					angleTol, heightTol)
			}
		})
	}
}

// TestToGeodeticAccuracy sweeps every latitude at heights from the ocean
// floor to geostationary orbit, on both ellipsoids. Bowring's method takes a
// second step above 100 km; this checks both paths stay inside 0.1 mm.
func TestToGeodeticAccuracy(t *testing.T) {
	const angleTol = 1e-9  // degrees, about 0.1 mm on the ground
	const heightTol = 1e-6 // metres

	for _, ell := range []Ellipsoid{WGS84(), Clarke1880RGS()} {
		for _, h := range []float64{-11000, 0, 1795, 10000, 99000, 101000, 1e6, 2.02e7, 3.6e7} {
			for lat := -89.99; lat <= 90; lat += 0.37 {
				in := GeodeticCoord{LatitudeDeg: lat, LongitudeDeg: 37, HeightM: h}
				ecef, err := ToECEF(in, ell)
				if err != nil {
					t.Fatal(err)
				}
				got, err := ToGeodetic(ecef, ell)
				if err != nil {
					t.Fatal(err)
				}
				if !almostEqual(got.LatitudeDeg, lat, angleTol) || !almostEqual(got.HeightM, h, heightTol) {
					t.Errorf("a=%.0f, (%v, h %v) came back as (%.12f, h %.6f)",
						ell.SemiMajorAxis, lat, h, got.LatitudeDeg, got.HeightM)
				}
			}
		}
	}
}
