package geodesy

import (
	"fmt"
	"math"
)

// UTMCoord is a position on the UTM grid, in metres. Eastings include the
// 500 000 m false easting, so the central meridian of every zone is at
// E 500 000. In the southern hemisphere northings include the 10 000 000 m
// false northing, so they stay positive. The zone and hemisphere are not
// stored here: the caller chooses them and must keep track of them, because
// the same easting and northing mean different places in different zones.
type UTMCoord struct {
	EastingM  float64
	NorthingM float64
}

// ToUTM projects a geodetic coordinate onto the UTM grid in the given zone
// (1 to 60) and hemisphere. The zone is passed in rather than worked out, so a
// project can be kept on one grid even where it crosses a zone edge; use
// UTMZone for the natural zone. Height is ignored. It returns an error if the
// coordinate, ellipsoid or zone is invalid, or the latitude is outside UTM's
// range of 80 S to 84 N (the poles use UPS instead).
func ToUTM(coord GeodeticCoord, ell Ellipsoid, zone int, south bool) (UTMCoord, error) {
	if err := ValidateGeodeticCoord(coord); err != nil {
		return UTMCoord{}, fmt.Errorf("to utm: %w", err)
	}
	if err := ValidateEllipsoid(ell); err != nil {
		return UTMCoord{}, fmt.Errorf("to utm: %w", err)
	}
	if coord.LatitudeDeg < -80 || coord.LatitudeDeg > 84 {
		return UTMCoord{}, fmt.Errorf("to utm: latitude must be in [-80, 84], got %v", coord.LatitudeDeg)
	}
	if zone < 1 || zone > 60 {
		return UTMCoord{}, fmt.Errorf("to utm: zone must be in [1, 60], got %d", zone)
	}

	const (
		k0             = 0.9996   // scale on the central meridian
		falseEastingM  = 500000   // puts the central meridian at E 500 000
		falseNorthingM = 10000000 // keeps southern northings positive
	)

	// Krüger series in the third flattening n (Karney 2011, eqs. 7, 14, 35),
	// the same method PROJ uses. A is the radius of a sphere with the same
	// meridian length as the ellipsoid.
	f := ell.Flattening
	n := f / (2 - f)
	n2 := n * n
	A := ell.SemiMajorAxis / (1 + n) * (1 + n2/4 + n2*n2/64 + n2*n2*n2/256)
	alpha := krugerAlpha(n)

	// Longitude measured from the zone's central meridian.
	centralMeridian := float64(zone*6 - 183)
	lat := degToRad(coord.LatitudeDeg)
	dLon := degToRad(coord.LongitudeDeg - centralMeridian)

	// Conformal latitude, as t = tan(conformal latitude).
	e := ell.Eccentricity()
	sinLat := math.Sin(lat)
	t := math.Sinh(math.Atanh(sinLat) - e*math.Atanh(e*sinLat))

	// Transverse Mercator on a sphere...
	xiPrime := math.Atan2(t, math.Cos(dLon))
	etaPrime := math.Atanh(math.Sin(dLon) / math.Sqrt(1+t*t))

	// ...then the series corrects it for the ellipsoid.
	xi, eta := xiPrime, etaPrime
	for j := 1; j <= len(alpha); j++ {
		k := 2 * float64(j)
		xi += alpha[j-1] * math.Sin(k*xiPrime) * math.Cosh(k*etaPrime)
		eta += alpha[j-1] * math.Cos(k*xiPrime) * math.Sinh(k*etaPrime)
	}

	easting := falseEastingM + k0*A*eta
	northing := k0 * A * xi
	if south {
		northing += falseNorthingM
	}
	return UTMCoord{EastingM: easting, NorthingM: northing}, nil
}

// krugerAlpha returns the six coefficients of the forward Krüger series for
// third flattening n (Karney 2011, eq. 35). Six terms give sub-millimetre
// accuracy well beyond the edge of a UTM zone.
func krugerAlpha(n float64) [6]float64 {
	n2 := n * n
	n3 := n2 * n
	n4 := n3 * n
	n5 := n4 * n
	n6 := n5 * n
	return [6]float64{
		n/2 - 2*n2/3 + 5*n3/16 + 41*n4/180 - 127*n5/288 + 7891*n6/37800,
		13*n2/48 - 3*n3/5 + 557*n4/1440 + 281*n5/630 - 1983433*n6/1935360,
		61*n3/240 - 103*n4/140 + 15061*n5/26880 + 167603*n6/181440,
		49561*n4/161280 - 179*n5/168 + 6601661*n6/7257600,
		34729*n5/80640 - 3418889*n6/1995840,
		212378941 * n6 / 319334400,
	}
}

// UTMZone returns the UTM zone (1 to 60) that contains the given longitude in
// degrees. Each zone is 6 degrees wide, starting with zone 1 at -180:
//
//	zone = floor((lon + 180) / 6) + 1
//
// A longitude exactly on a zone edge belongs to the zone to the east, and 180
// is placed in zone 60. The Norway (32V) and Svalbard (31X-37X) exceptions are
// not handled. It returns an error if lon is NaN, infinite or outside
// [-180, 180].
func UTMZone(lon float64) (int, error) {
	if err := checkFinite("longitude", lon); err != nil {
		return 0, fmt.Errorf("utm zone: %w", err)
	}
	if lon < -180 || lon > 180 {
		return 0, fmt.Errorf("utm zone: longitude must be in [-180, 180], got %v", lon)
	}

	zone := int(math.Floor((lon+180)/6) + 1)

	// 180 is the same meridian as -180, the end of the last zone, so it
	// belongs in zone 60 rather than a non-existent zone 61.
	if zone == 61 {
		zone = 60
	}
	return zone, nil
}
