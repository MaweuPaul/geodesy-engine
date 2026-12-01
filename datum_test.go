package geodesy

import (
	"math"
	"testing"
)

// TestTransformDatum checks the full chain: geodetic -> ECEF on the source
// ellipsoid -> Helmert -> geodetic on the target ellipsoid. Arc 1960 expected
// values come from a pyproj pipeline with the ellipsoid spelled out
// (+a=6378249.145 +rf=293.465; PROJ's "clrk80" is a different Clarke variant)
// and the EPSG:1284 Kenya parameters (+x=-157 +y=-2 +z=-299).
func TestTransformDatum(t *testing.T) {
	const angleTol = 1e-8  // degrees, about 1.1 mm on the ground
	const heightTol = 1e-3 // metres

	wgs84 := WGS84()
	clarke := Clarke1880RGS()
	kenya := Arc1960ToWGS84Kenya()

	testCases := []struct {
		name    string
		in      GeodeticCoord
		from    Ellipsoid
		params  HelmertParams
		to      Ellipsoid
		wantLat float64
		wantLon float64
		wantH   float64
	}{
		// hand-checkable: same ellipsoid, no shift, so nothing should move
		{"identity on WGS84", GeodeticCoord{-1.2921, 36.8219, 1795}, wgs84, HelmertParams{}, wgs84,
			-1.2921, 36.8219, 1795},
		{"identity on Clarke 1880", GeodeticCoord{-1.2921, 36.8219, 1795}, clarke, HelmertParams{}, clarke,
			-1.2921, 36.8219, 1795},

		// Arc 1960 -> WGS 84, Kenya (EPSG:1284), from pyproj
		{"Nairobi", GeodeticCoord{-1.2921, 36.8219, 1795}, clarke, kenya, wgs84,
			-1.294686441743659, 36.82273086342905, 1786.8719987319782},
		{"Mombasa", GeodeticCoord{-4.0435, 39.6682, 50}, clarke, kenya, wgs84,
			-4.04583180358452, 39.669088648857205, 59.67820439301431},
		{"Lodwar", GeodeticCoord{3.1191, 35.5973, 506}, clarke, kenya, wgs84,
			3.116121253406753, 35.59810746332358, 472.219130218029},
		{"Moyale", GeodeticCoord{3.5167, 39.0561, 1100}, clarke, kenya, wgs84,
			3.5136841482558303, 39.05697617594273, 1069.5597727550194},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TransformDatum(tc.in, tc.from, tc.params, tc.to)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !almostEqual(got.LatitudeDeg, tc.wantLat, angleTol) ||
				!almostEqual(got.LongitudeDeg, tc.wantLon, angleTol) ||
				!almostEqual(got.HeightM, tc.wantH, heightTol) {
				t.Errorf("TransformDatum(%+v) = (%.10f, %.10f, %.4f), want (%.10f, %.10f, %.4f)",
					tc.in, got.LatitudeDeg, got.LongitudeDeg, got.HeightM,
					tc.wantLat, tc.wantLon, tc.wantH)
			}
		})
	}
}

// TestTransformDatumValidation checks that errors from each step of the chain
// come back to the caller instead of producing a wrong coordinate.
func TestTransformDatumValidation(t *testing.T) {
	wgs84 := WGS84()
	clarke := Clarke1880RGS()
	kenya := Arc1960ToWGS84Kenya()
	nairobi := GeodeticCoord{-1.2921, 36.8219, 1795}

	testCases := []struct {
		name    string
		in      GeodeticCoord
		from    Ellipsoid
		params  HelmertParams
		to      Ellipsoid
		wantErr bool
	}{
		{"valid", nairobi, clarke, kenya, wgs84, false},

		// bad input coordinate (caught by ToECEF)
		{"latitude out of range", GeodeticCoord{91, 36.8219, 1795}, clarke, kenya, wgs84, true},
		{"longitude out of range", GeodeticCoord{-1.2921, 181, 1795}, clarke, kenya, wgs84, true},
		{"NaN height", GeodeticCoord{-1.2921, 36.8219, math.NaN()}, clarke, kenya, wgs84, true},

		// bad source ellipsoid (caught by ToECEF)
		{"zero source ellipsoid", nairobi, Ellipsoid{}, kenya, wgs84, true},

		// bad parameters (caught by ApplyHelmert)
		{"NaN TxM", nairobi, clarke, HelmertParams{TxM: math.NaN()}, wgs84, true},
		{"+Inf RzSec", nairobi, clarke, HelmertParams{RzSec: math.Inf(1)}, wgs84, true},

		// bad target ellipsoid (caught by ToGeodetic)
		{"zero target ellipsoid", nairobi, clarke, kenya, Ellipsoid{}, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := TransformDatum(tc.in, tc.from, tc.params, tc.to)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("TransformDatum(%+v): err = %v, wantErr = %v", tc.in, err, tc.wantErr)
			}
		})
	}
}
