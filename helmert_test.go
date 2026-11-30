package geodesy

import (
	"math"
	"testing"
)

// TestApplyHelmert checks the 7-parameter Helmert transformation (Position
// Vector convention, EPSG method 1033). Hand-checkable rows isolate one
// parameter each; expected values computed in Python from the formula.
func TestApplyHelmert(t *testing.T) {
	testCases := []struct {
		name   string
		x      float64
		y      float64
		z      float64
		params HelmertParams
		wantX  float64
		wantY  float64
		wantZ  float64
		tol    float64
	}{
		// hand-checkable: one parameter at a time
		{"identity", 3657660.66, 255768.55, 5201382.11, HelmertParams{},
			3657660.66, 255768.55, 5201382.11, 1e-3},
		{"translation only", 3657660.66, 255768.55, 5201382.11, HelmertParams{TxM: 100, TyM: -50, TzM: 25},
			3657760.66, 255718.55, 5201407.11, 1e-3},
		{"scale only", 6378137, 0, 0, HelmertParams{ScalePPM: 1},
			6378143.378137, 0, 0, 1e-3},
		// 1" = pi/(180*3600) rad, so 1" of rotation moves a surface point ~31 m
		{"rotation about Z", 6378137, 0, 0, HelmertParams{RzSec: 1},
			6378137, 30.922081, 0, 1e-3},
		{"rotation about X", 0, 6378137, 0, HelmertParams{RxSec: 1},
			0, 6378137, 30.922081, 1e-3},
		{"rotation about Y", 0, 0, 6356752.314245, HelmertParams{RySec: 1},
			30.818405, 0, 6356752.314245, 1e-3},

		// EPSG Guidance Note 7-2 worked example, WGS 72 -> WGS 84 (Position Vector).
		// Published to the centimetre, hence the 1 cm tolerance. With the Coordinate
		// Frame convention (rotation signs flipped) X and Y would be ~20 m off.
		{"EPSG WGS 72 to WGS 84", 3657660.66, 255768.55, 5201382.11,
			HelmertParams{TzM: 4.5, RzSec: 0.554, ScalePPM: 0.219},
			3657660.78, 255778.43, 5201387.75, 0.01},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ApplyHelmert(ECEFCoord{X: tc.x, Y: tc.y, Z: tc.z}, tc.params)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !almostEqual(got.X, tc.wantX, tc.tol) ||
				!almostEqual(got.Y, tc.wantY, tc.tol) ||
				!almostEqual(got.Z, tc.wantZ, tc.tol) {
				t.Errorf("ApplyHelmert(%.4f, %.4f, %.4f, %+v) = (%.6f, %.6f, %.6f), want (%.6f, %.6f, %.6f) within %g m",
					tc.x, tc.y, tc.z, tc.params,
					got.X, got.Y, got.Z,
					tc.wantX, tc.wantY, tc.wantZ,
					tc.tol)
			}
		})
	}
}

func TestApplyHelmertValidation(t *testing.T) {
	// valid parameters, reused by the rows below
	p := HelmertParams{TzM: 4.5, RzSec: 0.554, ScalePPM: 0.219}

	testCases := []struct {
		name    string
		x       float64
		y       float64
		z       float64
		p       HelmertParams
		wantErr bool
	}{
		// valid
		{"valid EPSG example", 3657660.66, 255768.55, 5201382.11, p, false},
		{"valid zero params (identity)", 3657660.66, 255768.55, 5201382.11, HelmertParams{}, false},
		{"valid negative params", 3657660.66, 255768.55, 5201382.11, HelmertParams{TxM: -160, TyM: -6, TzM: -302}, false},
		{"valid origin point", 0, 0, 0, p, false},

		// coordinate: NaN and infinity
		{"NaN X", math.NaN(), 0, 0, p, true},
		{"NaN Y", 0, math.NaN(), 0, p, true},
		{"NaN Z", 0, 0, math.NaN(), p, true},
		{"+Inf X", math.Inf(1), 0, 0, p, true},
		{"-Inf Y", 0, math.Inf(-1), 0, p, true},
		{"+Inf Z", 0, 0, math.Inf(1), p, true},

		// parameters: NaN in each of the 7
		{"NaN TxM", 3657660.66, 255768.55, 5201382.11, HelmertParams{TxM: math.NaN()}, true},
		{"NaN TyM", 3657660.66, 255768.55, 5201382.11, HelmertParams{TyM: math.NaN()}, true},
		{"NaN TzM", 3657660.66, 255768.55, 5201382.11, HelmertParams{TzM: math.NaN()}, true},
		{"NaN RxSec", 3657660.66, 255768.55, 5201382.11, HelmertParams{RxSec: math.NaN()}, true},
		{"NaN RySec", 3657660.66, 255768.55, 5201382.11, HelmertParams{RySec: math.NaN()}, true},
		{"NaN RzSec", 3657660.66, 255768.55, 5201382.11, HelmertParams{RzSec: math.NaN()}, true},
		{"NaN ScalePPM", 3657660.66, 255768.55, 5201382.11, HelmertParams{ScalePPM: math.NaN()}, true},

		// parameters: infinity
		{"+Inf TxM", 3657660.66, 255768.55, 5201382.11, HelmertParams{TxM: math.Inf(1)}, true},
		{"-Inf RzSec", 3657660.66, 255768.55, 5201382.11, HelmertParams{RzSec: math.Inf(-1)}, true},
		{"+Inf ScalePPM", 3657660.66, 255768.55, 5201382.11, HelmertParams{ScalePPM: math.Inf(1)}, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ApplyHelmert(ECEFCoord{X: tc.x, Y: tc.y, Z: tc.z}, tc.p)
			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Errorf("ApplyHelmert(%v, %v, %v, %+v): err = %v, wantErr = %v",
					tc.x, tc.y, tc.z, tc.p, err, tc.wantErr)
			}
		})
	}
}
