package geodesy

import (
	"fmt"
	"math"
)

// HelmertParams holds the seven parameters of a Helmert transformation between
// two ECEF frames, in the units they are usually published in. Rotations follow
// the Position Vector convention (EPSG method 1033); parameters published in
// the Coordinate Frame convention (EPSG method 1032) need their rotation signs
// flipped.
type HelmertParams struct {
	// TxM, TyM and TzM are the translations along the X, Y and Z axes in
	// metres: how far the origin (Earth's centre) of one frame is shifted
	// from the other.
	TxM float64
	TyM float64
	TzM float64

	// RxSec, RySec and RzSec are the rotations about the X, Y and Z axes in
	// arc-seconds (1" = pi / (180 * 3600) radians). One arc-second moves a
	// point on the Earth's surface by about 31 m.
	RxSec float64
	RySec float64
	RzSec float64

	// ScalePPM is the scale change in parts per million: 1 ppm stretches
	// every distance by 1 mm per km (multiplier 1 + ScalePPM * 1e-6).
	ScalePPM float64
}

// ApplyHelmert transforms an ECEF coordinate from one frame to another with a
// 7-parameter Helmert transformation (Position Vector convention, small-angle
// form). It returns an error if the coordinate or any parameter is NaN or
// infinite. Unlike ToGeodetic it accepts the Earth's centre, since no latitude
// is computed.
func ApplyHelmert(coord ECEFCoord, p HelmertParams) (ECEFCoord, error) {
	// first check for errors
	for _, c := range []struct {
		name  string
		value float64
	}{{"x", coord.X}, {"y", coord.Y}, {"z", coord.Z}} {
		if err := checkFinite(c.name, c.value); err != nil {
			return ECEFCoord{}, fmt.Errorf("apply helmert failed: %w", err)
		}
	}
	if err := ValidateHelmertParams(p); err != nil {
		return ECEFCoord{}, fmt.Errorf("apply helmert failed: %w", err)
	}
	// rotations: arc-seconds to radians.
	rxRads, ryRads, rzRads := secToRad(p.RxSec), secToRad(p.RySec), secToRad(p.RzSec)
	// scale multiplier
	m := 1 + p.ScalePPM*1e-6

	x := p.TxM + m*(coord.X-rzRads*coord.Y+ryRads*coord.Z)
	y := p.TyM + m*(rzRads*coord.X+coord.Y-rxRads*coord.Z)
	z := p.TzM + m*(-ryRads*coord.X+rxRads*coord.Y+coord.Z)

	return ECEFCoord{X: x, Y: y, Z: z}, nil
}

// ValidateHelmertParams reports an error if any of the seven parameters is
// NaN or infinite.
func ValidateHelmertParams(p HelmertParams) error {
	params := []struct {
		name  string
		value float64
	}{
		{"TxM", p.TxM}, {"TyM", p.TyM}, {"TzM", p.TzM},
		{"RxSec", p.RxSec}, {"RySec", p.RySec}, {"RzSec", p.RzSec},
		{"ScalePPM", p.ScalePPM},
	}
	for _, param := range params {
		if err := checkFinite(param.name, param.value); err != nil {
			return err
		}
	}
	return nil
}

// checkFinite reports an error naming the value if it is NaN or infinite.
func checkFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s must be a finite number, got %v", name, v)
	}
	return nil
}
