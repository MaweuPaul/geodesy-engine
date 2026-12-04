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

const (
	utmK0             = 0.9996   // scale on the central meridian
	utmFalseEastingM  = 500000   // puts the central meridian at E 500 000
	utmFalseNorthingM = 10000000 // keeps southern northings positive
)

// UTMProjection projects onto the UTM grid for one ellipsoid. The constants
// that depend only on the ellipsoid are worked out once by NewUTMProjection,
// so build one projection and reuse it when converting many points.
type UTMProjection struct {
	e     float64    // first eccentricity
	k0A   float64    // k0 times the rectifying radius A
	alpha [6]float64 // forward Krüger coefficients
	beta  [6]float64 // inverse Krüger coefficients
}

// NewUTMProjection prepares a UTM projection for the given ellipsoid. It
// returns an error if the ellipsoid is invalid.
func NewUTMProjection(ell Ellipsoid) (UTMProjection, error) {
	if err := ValidateEllipsoid(ell); err != nil {
		return UTMProjection{}, fmt.Errorf("new utm projection: %w", err)
	}

	// Krüger series in the third flattening n (Karney 2011, eqs. 7, 14, 35),
	// the same method PROJ uses. A is the radius of a sphere with the same
	// meridian length as the ellipsoid.
	f := ell.Flattening
	n := f / (2 - f)
	n2 := n * n
	A := ell.SemiMajorAxis / (1 + n) * (1 + n2/4 + n2*n2/64 + n2*n2*n2/256)

	return UTMProjection{
		e:     ell.Eccentricity(),
		k0A:   utmK0 * A,
		alpha: krugerAlpha(n),
		beta:  krugerBeta(n),
	}, nil
}

// Project projects a geodetic coordinate onto the UTM grid in the given zone
// (1 to 60) and hemisphere. The zone is passed in rather than worked out, so a
// project can be kept on one grid even where it crosses a zone edge; use
// UTMZone for the natural zone. Height is ignored. It returns an error if the
// coordinate or zone is invalid, or the latitude is outside UTM's range of
// 80 S to 84 N (the poles use UPS instead).
func (p UTMProjection) Project(coord GeodeticCoord, zone int, south bool) (UTMCoord, error) {
	if err := ValidateGeodeticCoord(coord); err != nil {
		return UTMCoord{}, fmt.Errorf("utm project: %w", err)
	}
	if coord.LatitudeDeg < -80 || coord.LatitudeDeg > 84 {
		return UTMCoord{}, fmt.Errorf("utm project: latitude must be in [-80, 84], got %v", coord.LatitudeDeg)
	}
	if zone < 1 || zone > 60 {
		return UTMCoord{}, fmt.Errorf("utm project: zone must be in [1, 60], got %d", zone)
	}

	// Longitude measured from the zone's central meridian.
	centralMeridian := float64(zone*6 - 183)
	lat := degToRad(coord.LatitudeDeg)
	dLon := degToRad(coord.LongitudeDeg - centralMeridian)

	// Conformal latitude, as t = tan(conformal latitude).
	sinLat := math.Sin(lat)
	t := math.Sinh(math.Atanh(sinLat) - p.e*math.Atanh(p.e*sinLat))

	// Transverse Mercator on a sphere...
	xiPrime := math.Atan2(t, math.Cos(dLon))
	etaPrime := math.Atanh(math.Sin(dLon) / math.Sqrt(1+t*t))

	// ...then the series corrects it for the ellipsoid.
	xi, eta := xiPrime, etaPrime
	for j := 1; j <= len(p.alpha); j++ {
		k := 2 * float64(j)
		xi += p.alpha[j-1] * math.Sin(k*xiPrime) * math.Cosh(k*etaPrime)
		eta += p.alpha[j-1] * math.Cos(k*xiPrime) * math.Sinh(k*etaPrime)
	}

	easting := utmFalseEastingM + p.k0A*eta
	northing := p.k0A * xi
	if south {
		northing += utmFalseNorthingM
	}
	return UTMCoord{EastingM: easting, NorthingM: northing}, nil
}

// ToUTM projects one coordinate onto the UTM grid. It builds a new
// UTMProjection on every call; to convert many points on the same ellipsoid,
// call NewUTMProjection once and use Project instead.
func ToUTM(coord GeodeticCoord, ell Ellipsoid, zone int, south bool) (UTMCoord, error) {
	p, err := NewUTMProjection(ell)
	if err != nil {
		return UTMCoord{}, err
	}
	return p.Project(coord, zone, south)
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

// krugerBeta returns the six coefficients of the inverse Krüger series for
// third flattening n (Karney 2011, eq. 36).
func krugerBeta(n float64) [6]float64 {
	n2 := n * n
	n3 := n2 * n
	n4 := n3 * n
	n5 := n4 * n
	n6 := n5 * n
	return [6]float64{
		n/2 - 2*n2/3 + 37*n3/96 - n4/360 - 81*n5/512 + 96199*n6/604800,
		n2/48 + n3/15 - 437*n4/1440 + 46*n5/105 - 1118711*n6/3870720,
		17*n3/480 - 37*n4/840 - 209*n5/4480 + 5569*n6/90720,
		4397*n4/161280 - 11*n5/504 - 830251*n6/7257600,
		4583*n5/161280 - 108847*n6/3991680,
		20648693 * n6 / 638668800,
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

// Unproject converts a UTM easting and northing in the given zone (1 to 60)
// and hemisphere back to latitude and longitude, the inverse of Project. The
// returned height is 0. It returns an error if the easting or northing is
// NaN or infinite, or the zone is invalid.
func (p UTMProjection) Unproject(utm UTMCoord, zone int, south bool) (GeodeticCoord, error) {
	for _, c := range []struct {
		name  string
		value float64
	}{{"easting", utm.EastingM}, {"northing", utm.NorthingM}} {
		if err := checkFinite(c.name, c.value); err != nil {
			return GeodeticCoord{}, fmt.Errorf("utm unproject: %w", err)
		}
	}
	if zone < 1 || zone > 60 {
		return GeodeticCoord{}, fmt.Errorf("utm unproject: zone must be in [1, 60], got %d", zone)
	}

	northing := utm.NorthingM
	if south {
		northing -= utmFalseNorthingM
	}
	xi := northing / p.k0A
	eta := (utm.EastingM - utmFalseEastingM) / p.k0A

	// Remove the ellipsoid correction to get back to the sphere.
	xiPrime, etaPrime := xi, eta
	for j := 1; j <= len(p.beta); j++ {
		k := 2 * float64(j)
		xiPrime -= p.beta[j-1] * math.Sin(k*xi) * math.Cosh(k*eta)
		etaPrime -= p.beta[j-1] * math.Cos(k*xi) * math.Sinh(k*eta)
	}

	// Undo the sphere projection: tauPrime = tan(conformal latitude).
	sinXiP, cosXiP := math.Sincos(xiPrime)
	sinhEtaP := math.Sinh(etaPrime)
	tauPrime := sinXiP / math.Sqrt(sinhEtaP*sinhEtaP+cosXiP*cosXiP)
	dLon := math.Atan2(sinhEtaP, cosXiP)

	// Conformal to geodetic latitude has no closed form, so solve
	// tau = tan(latitude) by Newton's method (Karney 2011, eqs. 19-21),
	// starting from the conformal value. It converges in 2-3 iterations.
	e2m := 1 - p.e*p.e
	tau := tauPrime
	for i := 0; i < 10; i++ {
		sqrt1Tau2 := math.Sqrt(1 + tau*tau)
		sigma := math.Sinh(p.e * math.Atanh(p.e*tau/sqrt1Tau2))
		tauPrimeGuess := tau*math.Sqrt(1+sigma*sigma) - sigma*sqrt1Tau2
		dTau := (tauPrime - tauPrimeGuess) / math.Sqrt(1+tauPrimeGuess*tauPrimeGuess) *
			(1 + e2m*tau*tau) / (e2m * sqrt1Tau2)
		tau += dTau
		if math.Abs(dTau) < 1e-14 {
			break
		}
	}

	centralMeridian := float64(zone*6 - 183)
	return GeodeticCoord{
		LatitudeDeg:  radToDeg(math.Atan(tau)),
		LongitudeDeg: centralMeridian + radToDeg(dLon),
	}, nil
}

// FromUTM converts one UTM coordinate back to latitude and longitude. It
// builds a new UTMProjection on every call; to convert many points on the
// same ellipsoid, call NewUTMProjection once and use Unproject instead.
func FromUTM(utm UTMCoord, ell Ellipsoid, zone int, south bool) (GeodeticCoord, error) {
	p, err := NewUTMProjection(ell)
	if err != nil {
		return GeodeticCoord{}, err
	}
	return p.Unproject(utm, zone, south)
}
