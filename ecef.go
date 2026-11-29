package geodesy

import (
	"errors"
	"fmt"
	"math"
)

// GeodeticCoord represents a point using geodetic latitude, longitude, and ellipsoidal height.
type GeodeticCoord struct {
	LatitudeDeg  float64
	LongitudeDeg float64
	HeightM      float64
}

// ECEFCoord represents a 3D Cartesian coordinate in the Earth-Centered, Earth-Fixed frame (in meters).
type ECEFCoord struct {
	X float64
	Y float64
	Z float64
}

// ToECEF converts a geodetic coordinate to Earth-Centred, Earth-Fixed (ECEF)
// X, Y, Z in metres on the given ellipsoid. It returns an error if the
// ellipsoid or the coordinate is invalid.
func ToECEF(coord GeodeticCoord, ell Ellipsoid) (ECEFCoord, error) {
	if err := ValidateEllipsoid(ell); err != nil {
		return ECEFCoord{}, err
	}

	if err := ValidateGeodeticCoord(coord); err != nil {
		return ECEFCoord{}, err
	}

	lat := degToRad(coord.LatitudeDeg)
	lon := degToRad(coord.LongitudeDeg)

	n := ell.PrimeVerticalRadius(lat)
	e2 := ell.EccentricitySquared()

	sinLat := math.Sin(lat)
	cosLat := math.Cos(lat)
	sinLon := math.Sin(lon)
	cosLon := math.Cos(lon)

	x := (n + coord.HeightM) * cosLat * cosLon
	y := (n + coord.HeightM) * cosLat * sinLon
	z := (n*(1-e2) + coord.HeightM) * sinLat

	return ECEFCoord{X: x, Y: y, Z: z}, nil
}

// ValidateGeodeticCoord reports an error if the latitude is outside [-90, 90],
// the longitude is outside [-180, 180], or the height is not a finite number.
// NaN values fail the range checks.
func ValidateGeodeticCoord(coord GeodeticCoord) error {
	// 1. Check if the latitude is in the range [-90, 90] (also catches NaN)
	if !(coord.LatitudeDeg >= -90 && coord.LatitudeDeg <= 90) {
		return fmt.Errorf("latitude must be between [-90, 90], got %v", coord.LatitudeDeg)
	}

	// 2. Check if the longitude is in the range [-180, 180] (also catches NaN)
	if !(coord.LongitudeDeg >= -180 && coord.LongitudeDeg <= 180) {
		return fmt.Errorf("longitude must be between [-180, 180], got %v", coord.LongitudeDeg)
	}

	// 3. Check if the height is a finite number
	if math.IsNaN(coord.HeightM) || math.IsInf(coord.HeightM, 0) {
		return fmt.Errorf("height must be a finite number, got %v", coord.HeightM)
	}

	return nil
}

// ToGeodetic converts an ECEF coordinate (X, Y, Z in metres) to geodetic
// latitude, longitude and ellipsoidal height on the given ellipsoid. It returns
// an error if the ellipsoid or the coordinate is invalid.
func ToGeodetic(coord ECEFCoord, ell Ellipsoid) (GeodeticCoord, error) {
	if err := ValidateEllipsoid(ell); err != nil {
		return GeodeticCoord{}, err
	}
	if err := ValidateECEFCoord(coord); err != nil {
		return GeodeticCoord{}, err
	}
	longitude := radToDeg(math.Atan2(coord.Y, coord.X))
	var latitude, heightM float64

	// Distance from the polar axis.
	p := math.Hypot(coord.X, coord.Y)
	b := ell.SemiMinorAxis()

	if p == 0 {
		if coord.Z > 0 {
			latitude = 90
		} else {
			latitude = -90
		}
		heightM = math.Abs(coord.Z) - b
		return GeodeticCoord{LatitudeDeg: latitude, LongitudeDeg: longitude, HeightM: heightM}, nil
	}

	e2 := ell.EccentricitySquared()

	// First guess: treat the Earth as a sphere.
	latRad := math.Atan2(coord.Z, p)

	// Improve the guess until it stops changing (usually 3-5 passes).
	for i := 0; i < 10; i++ {
		n := ell.PrimeVerticalRadius(latRad)
		newLat := math.Atan2(coord.Z+e2*n*math.Sin(latRad), p)
		if math.Abs(newLat-latRad) < 1e-12 {
			latRad = newLat
			break
		}
		latRad = newLat
	}

	n := ell.PrimeVerticalRadius(latRad)
	latitude = radToDeg(latRad)
	heightM = p/math.Cos(latRad) - n

	return GeodeticCoord{LatitudeDeg: latitude, LongitudeDeg: longitude, HeightM: heightM}, nil
}

// ValidateECEFCoord reports an error if X, Y or Z is NaN or infinite, or if
// the point is the Earth's centre, where latitude and longitude are undefined.
func ValidateECEFCoord(coord ECEFCoord) error {
	// TODO: refactor the three finite checks into a helper (reuse for height).
	if math.IsNaN(coord.X) || math.IsInf(coord.X, 0) {
		return fmt.Errorf("x must be a finite number, got %v", coord.X)
	}
	if math.IsNaN(coord.Y) || math.IsInf(coord.Y, 0) {
		return fmt.Errorf("y must be a finite number, got %v", coord.Y)
	}
	if math.IsNaN(coord.Z) || math.IsInf(coord.Z, 0) {
		return fmt.Errorf("z must be a finite number, got %v", coord.Z)
	}
	if coord.X == 0 && coord.Y == 0 && coord.Z == 0 {
		return errors.New("point is at the Earth's centre; latitude and longitude are undefined")
	}

	return nil
}
