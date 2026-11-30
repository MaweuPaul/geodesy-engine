# geodesy-engine

The core maths of geodesy, written from scratch in Go and checked against pyproj.

PROJ already does all of this, and does it better. That's not the point. I'm building it myself so I understand every step: why latitude needs a loop, why the poles break the formulas, why one arc-second of rotation moves a point 31 metres. Every result is tested against independent sources to the millimetre.

## Why geodesy

Every survey, map and GIS layer rests on two questions: what shape is the Earth, and which reference frame does this coordinate belong to? Get either wrong and your points land in the wrong place, sometimes by hundreds of metres. This library builds the answers up one piece at a time:

- **Reference ellipsoids**: WGS84 and Clarke 1880 so far
- **Coordinate conversions**: latitude/longitude/height ↔ Earth-Centred, Earth-Fixed (ECEF) X, Y, Z
- **Datum transformations**: the 7-parameter Helmert transformation, and next, Arc 1960 → WGS84 for Kenya
- **Map projections**: Transverse Mercator / UTM (coming)

## Where it's at

Stages 1–3 are done. You can convert between geodetic and ECEF coordinates in both directions on any ellipsoid, and the Helmert transformation reproduces the official EPSG worked example. Next up is stage 4, which chains all of that together to turn Kenyan Arc 1960 coordinates into GPS (WGS84) coordinates.

- [x] 1. Geodetic ↔ ECEF on WGS84
- [x] 2. Clarke 1880 ellipsoid
- [x] 3. 7-parameter Helmert transformation
- [ ] 4. Arc 1960 → WGS84
- [ ] 5. Transverse Mercator / UTM
- [ ] 6. HTTP service + benchmark against pyproj

Once those six are done: geodesic distance and bearing (Vincenty), ellipsoidal area, geoid heights, and traverse adjustment (Bowditch) and COGO.

## A quick example

```go
ell := geodesy.WGS84()

// Nairobi: latitude, longitude in degrees, height in metres
nairobi := geodesy.GeodeticCoord{LatitudeDeg: -1.2921, LongitudeDeg: 36.8219, HeightM: 1795}

ecef, err := geodesy.ToECEF(nairobi, ell)
// ecef ≈ {X: 5105860.637, Y: 3822716.445, Z: -142901.632} metres

back, err := geodesy.ToGeodetic(ecef, ell)
// back ≈ nairobi again
```

## How it works

### Ellipsoids ([ellipsoid.go](ellipsoid.go))

The Earth is roughly a squashed sphere, modelled as an ellipsoid with two numbers: the equatorial radius `a` and the flattening `f`. Everything else is derived from those:

- semi-minor (polar) axis: `b = a(1 − f)`
- eccentricity squared: `e² = 2f − f²`
- prime vertical radius, how curved the ellipsoid is at latitude φ: `N = a / √(1 − e²·sin²φ)`

`Ellipsoid` stores `a` and `f` (not `1/f`, a classic mistake the validation catches). `WGS84()` gives the GPS ellipsoid, and `Clarke1880RGS()` gives Clarke 1880 (RGS, EPSG:7012), the ellipsoid behind Kenya's Arc 1960 datum. Careful: there are several "Clarke 1880" variants, and Clarke 1880 (Arc), EPSG:7013, is a different one. `NewEllipsoid` builds and validates your own.

### Geodetic ↔ ECEF ([ecef.go](ecef.go))

GPS gives you latitude, longitude and height: angles on a curved surface. But distances, datum shifts and satellite geometry need straight-line X, Y, Z coordinates in metres, measured from the Earth's centre.

**Going to ECEF** (`ToECEF`) is direct:

```
X = (N + h)·cosφ·cosλ
Y = (N + h)·cosφ·sinλ
Z = (N(1 − e²) + h)·sinφ
```

**Coming back** (`ToGeodetic`) is the interesting part. Longitude is easy: `λ = atan2(Y, X)`. Latitude isn't, because on a squashed Earth the "straight up" line doesn't point at the centre, and how far it misses depends on the latitude you're trying to find. So it's a loop: guess as if the Earth were a sphere, then improve.

```
p = √(X² + Y²)                     distance from the polar axis
φ = atan2(Z, p)                    first guess
repeat: φ = atan2(Z + e²·N·sinφ, p)   until it changes by less than 1e-12 rad
h = p / cosφ − N
```

It settles in 3–5 passes. The poles get special handling: there `p = 0` and `cos φ = 0`, so the height formula would divide by zero. Instead, latitude is ±90° and `h = |Z| − b`.

Both directions validate their inputs: latitude must be in [−90, 90], longitude in [−180, 180], nothing can be NaN or infinite, and `ToGeodetic` rejects the Earth's centre, where latitude has no meaning.

### Helmert transformation ([helmert.go](helmert.go))

Every datum places its ellipsoid slightly differently. Its centre might be a few hundred metres off the Earth's true centre, its axes slightly rotated, its scale slightly stretched. The Helmert transformation moves ECEF coordinates from one datum's frame into another's using seven numbers:

- 3 translations (`TxM`, `TyM`, `TzM`), in metres
- 3 rotations (`RxSec`, `RySec`, `RzSec`), in arc-seconds
- 1 scale change (`ScalePPM`), in parts per million

`HelmertParams` keeps them in the units they're published in, and `ApplyHelmert` converts them before use (rotations to radians, scale to `m = 1 + s·10⁻⁶`):

```
X' = tX + m·( X − rZ·Y + rY·Z)
Y' = tY + m·( rZ·X + Y − rX·Z)
Z' = tZ + m·(−rY·X + rX·Y + Z)
```

This is the **Position Vector** convention (EPSG method 1033). Watch out: some parameter sets are published in the **Coordinate Frame** convention (EPSG method 1032), which is the same except the rotation signs are flipped. Mix them up and you're off by metres.

The rotations are tiny for a reason: one arc-second of rotation moves a point on the surface by about 31 m.

### Angles ([angles.go](angles.go))

Small unexported helpers: `degToRad`, `radToDeg`, and `secToRad` for arc-seconds.

## Testing

```
go test -count=1 -v ./...
```

Expected values never come from the code being tested. They come from pyproj, the EPSG guidance notes, or points you can check by hand (the equator at longitude 0 gives X = a; the north pole gives Z = b). Coordinates have to match to 1 mm and angles to 1e-8° (about 1.1 mm on the ground). When a source is only published to the centimetre, the test says so and uses a 1 cm tolerance.

| Test | What it checks |
|---|---|
| `TestWGS84DerivedParameters` | `b`, `e²`, `e`, `f`, and `N` at the equator, 45° and the pole |
| `TestClarke1880RGSDerivedParameters` | the same for Clarke 1880; `b` matches pyproj (EPSG:4210) |
| `TestNewEllipsoidValidation` | rejects bad `a` and `f`, including passing `1/f` by mistake |
| `TestToECEF` | equator, poles, a height offset, 45°/45°, Nairobi and Sydney on WGS84; equator, pole, Nairobi and Mombasa on Clarke 1880 |
| `TestToECEFValidation` | out-of-range or NaN latitude/longitude, bad height, bad ellipsoid |
| `TestToGeodetic` | the WGS84 points above, in reverse |
| `TestToGeodeticValidation` | NaN or infinite X, Y, Z, the Earth's centre, bad ellipsoid |
| `TestRoundTrip` | geodetic → ECEF → geodetic gives back the start, on both ellipsoids: near the poles and the date line, below the ellipsoid, up to GPS orbit height |
| `TestApplyHelmert` | each parameter on its own (checked by hand), plus the EPSG Guidance Note 7-2 WGS 72 → WGS 84 example |
| `TestApplyHelmertValidation` | accepts zero, negative and real parameters; rejects NaN or infinite coordinates and parameters |
| `TestDegToRad`, `TestRadToDeg`, `TestSecToRad` | angle conversions, including a milli-arc-second at 1e-15 rad |

## What I learned

<!-- Fill in at the end of each stage. -->

## Limits

<!-- Fill in honestly: accuracy, what it doesn't handle. -->

<!--
Design notes for each stage (fill in as you go):
- First idea: how you plan to solve it, in one statement
- Information needed: what do you need to know about the Earth?
- Generalised: where does "WGS84" become something broader?
- Invariants: things that must always be true (each one becomes a test)
- Out of scope (for now)
-->
