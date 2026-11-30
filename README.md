# geodesy-engine

A geodesy library written from scratch in Go: the core mathematics of geodesy, implemented by hand and checked against pyproj.

This is a learning project. PROJ already solves these problems; the goal here is to implement the mathematics myself, understand every step, and verify the results against pyproj to the millimetre.

## What it covers

Geodesy is the foundation of geomatics: every survey, map and GIS layer depends on knowing the shape of the Earth and which reference frame a coordinate belongs to. This library builds that foundation piece by piece:

- **Reference ellipsoids**: WGS84, Clarke 1880, and others
- **Coordinate conversions**: geodetic ↔ Earth-Centred, Earth-Fixed (ECEF)
- **Datum transformations**: 7-parameter Helmert, Arc 1960 → WGS84 (Kenya)
- **Map projections**: Transverse Mercator / UTM
- **Geodetic computations** (later): geodesic distance and bearing, ellipsoidal area, geoid heights

> Status: stages 1–3 done. Geodetic ↔ ECEF works in both directions on any ellipsoid (tested on WGS84 and Clarke 1880), to 1 mm, and the 7-parameter Helmert transformation reproduces the EPSG worked example. Stage 4 (Arc 1960 → WGS84) is next.

## Stage 1 design: geodetic ↔ ECEF

### Problem

GPS positions come as geodetic coordinates (latitude, longitude, ellipsoidal height), which are angles on a curved surface. Distances, datum shifts (Helmert) and satellite geometry need straight-line Cartesian coordinates instead: Earth-Centred, Earth-Fixed (ECEF) X, Y, Z in metres. This stage converts geodetic coordinates to ECEF on a given ellipsoid, and back again.

### First idea

<!-- How you plan to solve it, in one statement. -->

### Information needed

<!-- Bullet list. Not just lat/lon/h: what do you need to know about the Earth? -->

-

### Generalised

<!-- Where does "WGS84" become something broader? -->

### Functions and types

<!-- Names, inputs, outputs. No bodies. -->

**Ellipsoid** ([ellipsoid.go](ellipsoid.go))

- `Ellipsoid{SemiMajorAxis, Flattening}`: `a` in metres, `f` dimensionless (not `1/f`)
- `WGS84() Ellipsoid`: WGS 84 parameters (NGA TR8350.2)
- `Clarke1880RGS() Ellipsoid`: Clarke 1880 (RGS), EPSG:7012, `a` = 6378249.145 m, `1/f` = 293.465; the ellipsoid of the Arc 1960 datum (Kenya, Tanzania, Uganda). Not Clarke 1880 (Arc), EPSG:7013
- `NewEllipsoid(a, f float64) (Ellipsoid, error)`: builds and validates an ellipsoid
- `ValidateEllipsoid(e Ellipsoid) error`: `a` finite and positive, `f` finite and in (0, 1)
- `(e Ellipsoid) SemiMinorAxis() float64`: `b = a(1 − f)`
- `(e Ellipsoid) EccentricitySquared() float64`: `e² = 2f − f²`
- `(e Ellipsoid) Eccentricity() float64`: `e = √e²`
- `(e Ellipsoid) PrimeVerticalRadius(latRad float64) float64`: `N = a / √(1 − e²·sin²φ)`, latitude in radians, result in metres

**Coordinates** ([ecef.go](ecef.go))

- `GeodeticCoord{LatitudeDeg, LongitudeDeg, HeightM}`: degrees, degrees, metres above the ellipsoid
- `ECEFCoord{X, Y, Z}`: metres
- `ValidateGeodeticCoord(coord GeodeticCoord) error`: latitude in [−90, 90], longitude in [−180, 180], finite height; NaN fails
- `ToECEF(coord GeodeticCoord, ell Ellipsoid) (ECEFCoord, error)`: validates the ellipsoid and the coordinate, then computes
  - `X = (N + h)·cosφ·cosλ`
  - `Y = (N + h)·cosφ·sinλ`
  - `Z = (N(1 − e²) + h)·sinφ`
- `ValidateECEFCoord(coord ECEFCoord) error`: X, Y and Z finite; rejects the Earth's centre, where latitude and longitude are undefined
- `ToGeodetic(coord ECEFCoord, ell Ellipsoid) (GeodeticCoord, error)`: validates the ellipsoid and the coordinate, then computes
  - `λ = atan2(Y, X)`
  - `p = √(X² + Y²)`, the distance from the polar axis
  - at the poles (`p = 0`): `φ = ±90°`, `h = |Z| − b`
  - otherwise, iterate from `φ₀ = atan2(Z, p)`: `φ = atan2(Z + e²·N·sinφ, p)` until the change is below 1e-12 rad (at most 10 passes)
  - `h = p / cosφ − N`

**Helmert transformation** ([helmert.go](helmert.go))

- `HelmertParams{TxM, TyM, TzM, RxSec, RySec, RzSec, ScalePPM}`: translations in metres, rotations in arc-seconds, scale in parts per million, in the units parameters are published in. Position Vector convention (EPSG method 1033); Coordinate Frame parameters (EPSG method 1032) need their rotation signs flipped
- `ValidateHelmertParams(p HelmertParams) error`: all seven parameters finite
- `ApplyHelmert(coord ECEFCoord, p HelmertParams) (ECEFCoord, error)`: checks the coordinate is finite (the Earth's centre is allowed) and validates the parameters, then, with rotations in radians and `m = 1 + s·10⁻⁶`, computes
  - `X' = tX + m·( X − rZ·Y + rY·Z)`
  - `Y' = tY + m·( rZ·X + Y − rX·Z)`
  - `Z' = tZ + m·(−rY·X + rX·Y + Z)`
- `checkFinite(name string, v float64) error`: unexported helper; NaN or ±Inf gives an error naming the value

**Angles** ([angles.go](angles.go))

- `degToRad(degrees float64) float64`: unexported helper
- `radToDeg(radians float64) float64`: unexported helper
- `secToRad(seconds float64) float64`: unexported helper, arc-seconds to radians (`π / (180·3600)`)

### Invariants

<!-- Things that must always be true. Each one becomes a test. -->

1.
2.
3.

### Out of scope (for now)

-
-

## Stages

- [x] 1. Geodetic ↔ ECEF on WGS84
- [x] 2. Clarke 1880 ellipsoid
- [x] 3. 7-parameter Helmert transformation
- [ ] 4. Arc 1960 → WGS84
- [ ] 5. Transverse Mercator / UTM
- [ ] 6. HTTP service + benchmark against pyproj

## Later (not until stages 1–6 are done)

- Geodesic distance and bearing (Vincenty)
- Ellipsoidal area
- Geoid height lookup
- Traverse adjustment (Bowditch), COGO

## Testing

Expected values come from pyproj (EPSG:4326 → EPSG:4978) and from points that can be worked out by hand (for example, lat 0 / lon 0 gives X = a; the north pole gives Z = b). Coordinates are compared with a tolerance of 1 mm; angles with 1e-8° (about 1.1 mm on the ground).

```
go test -count=1 -v ./...
```

| Test | Checks |
|---|---|
| `TestWGS84DerivedParameters` | `b`, `e²`, `e`, `f`, and `N` at the equator, 45° and the pole for WGS84 |
| `TestClarke1880RGSDerivedParameters` | the same values for Clarke 1880 (RGS); `b` matches pyproj (EPSG:4210) |
| `TestNewEllipsoidValidation` | rejects zero, negative, NaN and infinite `a`; `f` of 0, NaN, or inverse flattening by mistake |
| `TestToECEFValidation` | rejects out-of-range and NaN lat/lon, non-finite height, and an invalid ellipsoid |
| `TestToECEF` | WGS84: equator (4 longitudes), both poles, a height offset, 45°/45°, Nairobi and Sydney; Clarke 1880: equator (X = a), north pole (Z = b), Nairobi and Mombasa; to 1 mm |
| `TestToGeodeticValidation` | rejects NaN and infinite X, Y, Z, the Earth's centre, and an invalid ellipsoid |
| `TestToGeodetic` | the WGS84 points of `TestToECEF` in reverse, to 1e-8° and 1 mm |
| `TestRoundTrip` | geodetic → ECEF → geodetic returns the start, on WGS84 and Clarke 1880: near the poles and date line, below the ellipsoid, up to GPS orbit height |
| `TestDegToRad` | cardinal, negative, fractional and multi-revolution angles |
| `TestRadToDeg` | the same angles in reverse |
| `TestSecToRad` | 0, ±1″, 1′, 1°, the EPSG 0.554″, a milli-arc-second, half and full circle, to 1e-15 rad |
| `TestApplyHelmert` | identity, translation, scale and each rotation alone (hand-checked), and the EPSG Guidance Note 7-2 WGS 72 → WGS 84 example (published to 1 cm) |
| `TestApplyHelmertValidation` | accepts zero, negative and EPSG parameters and the Earth's centre; rejects NaN and infinite coordinates and each NaN or infinite parameter |

## What I learned

<!-- Fill in at the end of each stage. -->

## Limits

<!-- Fill in honestly: accuracy, what it doesn't handle. -->
