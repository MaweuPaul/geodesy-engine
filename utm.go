package geodesy

import (
	"fmt"
	"math"
)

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
