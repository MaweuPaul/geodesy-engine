package geodesy

import "fmt"

// Arc1960ToWGS84Kenya returns the Helmert parameters that move ECEF
// coordinates from the Arc 1960 datum (Clarke 1880 RGS ellipsoid) to WGS 84,
// as published for Kenya onshore (EPSG:1284, "Arc 1960 to WGS 84 (2)").
//
// The transformation is accurate to about 6 m: the maths can match pyproj to
// the millimetre, but the published parameters are only that good. It is
// translation-only, so the Position Vector and Coordinate Frame conventions
// give the same result.
//
// For Kenya and Tanzania together, EPSG:1122 uses -160, -6, -302 m instead
// (accurate to about 35 m).
func Arc1960ToWGS84Kenya() HelmertParams {
	return HelmertParams{TxM: -157, TyM: -2, TzM: -299}
}

// TransformDatum moves a geodetic coordinate from one datum to another. It
// converts the coordinate to ECEF on the source ellipsoid, shifts it into the
// target frame with the Helmert parameters p (Position Vector convention), and
// converts it back to latitude, longitude and height on the target ellipsoid.
// Heights are ellipsoidal, not above sea level.
//
// For Arc 1960 to WGS 84 in Kenya:
//
//	TransformDatum(coord, Clarke1880RGS(), Arc1960ToWGS84Kenya(), WGS84())
//
// It returns an error, naming the failed step, if the coordinate, either
// ellipsoid or any parameter is invalid.
func TransformDatum(coord GeodeticCoord, from Ellipsoid, p HelmertParams, to Ellipsoid) (GeodeticCoord, error) {

	// Geodetic on the source ellipsoid -> ECEF in the source frame.
	srcECEF, err := ToECEF(coord, from)
	if err != nil {
		return GeodeticCoord{}, fmt.Errorf("transform datum: to ECEF: %w", err)
	}

	// Shift from the source frame into the target frame.
	dstECEF, err := ApplyHelmert(srcECEF, p)
	if err != nil {
		return GeodeticCoord{}, fmt.Errorf("transform datum: helmert: %w", err)
	}

	// ECEF in the target frame -> geodetic on the target ellipsoid.
	out, err := ToGeodetic(dstECEF, to)
	if err != nil {
		return GeodeticCoord{}, fmt.Errorf("transform datum: to geodetic: %w", err)
	}

	return out, nil
}
