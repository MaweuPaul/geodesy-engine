# geodesy-engine

The core maths of geodesy, written from scratch in Go and checked against pyproj.

PROJ already does all of this, and does it better. That's not the point. I'm building it myself so I understand every step: why latitude needs a loop, why the poles break the formulas, why one arc-second of rotation moves a point 31 metres. Every result is tested against independent sources to the millimetre.

## Why geodesy

Every survey, map and GIS layer rests on two questions: what shape is the Earth, and which reference frame does this coordinate belong to? Get either wrong and your points land in the wrong place, sometimes by hundreds of metres. This library builds the answers up one piece at a time:

- **Reference ellipsoids**: WGS84 and Clarke 1880 so far
- **Coordinate conversions**: latitude/longitude/height ↔ Earth-Centred, Earth-Fixed (ECEF) X, Y, Z
- **Datum transformations**: the 7-parameter Helmert transformation, and Arc 1960 → WGS84 for Kenya
- **Map projections**: latitude/longitude → UTM easting and northing
- **An HTTP API** that serves all of the above as JSON

## Where it's at

Stages 1–4 and 6 are done, and most of 5. You can convert between geodetic and ECEF coordinates in both directions on any ellipsoid, the Helmert transformation reproduces the official EPSG worked example, Kenyan Arc 1960 coordinates convert to GPS (WGS84) matching pyproj to the millimetre, and latitude/longitude projects onto the UTM grid, also to the millimetre. All of it is available over HTTP and benchmarked against pyproj. Still to come: UTM back to latitude/longitude.

- [x] 1. Geodetic ↔ ECEF on WGS84
- [x] 2. Clarke 1880 ellipsoid
- [x] 3. 7-parameter Helmert transformation
- [x] 4. Arc 1960 → WGS84
- [ ] 5. Transverse Mercator / UTM: forward done, inverse to come
- [x] 6. HTTP service + benchmark against pyproj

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

### Changing datum ([datum.go](datum.go))

A datum is an ellipsoid plus where it sits. Arc 1960, the old Kenyan datum, is the Clarke 1880 (RGS) ellipsoid shifted about 300 m from where WGS84 puts the Earth's centre. You can't shift latitude and longitude directly, because the two datums use different ellipsoids. So `TransformDatum` goes the long way round:

```
lat/lon/h on Clarke 1880  →  ECEF  →  Helmert shift  →  ECEF  →  lat/lon/h on WGS84
```

```go
wgs, err := geodesy.TransformDatum(arc, geodesy.Clarke1880RGS(), geodesy.Arc1960ToWGS84Kenya(), geodesy.WGS84())
```

`Arc1960ToWGS84Kenya()` returns the EPSG:1284 parameters for Kenya: a shift of −157, −2, −299 m with no rotation or scale. EPSG publishes several Arc 1960 sets; this is the Kenya-only one, accurate to about 6 m. (The Kenya + Tanzania mean, EPSG:1122, is only good to about 35 m.) Note the two different accuracies: the maths matches pyproj to the millimetre, but the published parameters themselves are only good to a few metres.

In Nairobi the shift moves a point about 290 m south, 90 m east and 8 m down. The same shift raises heights in Mombasa but lowers them by 30 m in northern Kenya, because a fixed X, Y, Z shift points in a different direction relative to "up" at each place.

### UTM ([utm.go](utm.go))

Surveys, CAD drawings and cadastral plans work on a flat grid in metres, not in latitude and longitude. UTM (Universal Transverse Mercator) is the grid most of the world uses. It splits the Earth into 60 zones, each 6° of longitude wide, and flattens each one onto a cylinder that touches the ellipsoid along the zone's central meridian. Distortion is smallest along that line.

`UTMZone(lon)` finds the zone: `floor((lon + 180) / 6) + 1`, with 180° folded into zone 60. Kenya straddles the 36° line, so it sits in zones 36 and 37, and because the equator runs through the middle, in both the north and south versions of each: 36N, 36S, 37N and 37S.

`ToUTM(coord, ell, zone, south)` does the projection. The caller picks the zone rather than the function, so a project that crosses a zone edge can stay on one grid. The steps:

1. swap latitude for the *conformal* latitude, so the ellipsoid can be handled like a sphere without bending angles
2. project onto the cylinder as if the Earth were a sphere
3. correct the result for the ellipsoid with a six-term Krüger series (Karney 2011), the same method PROJ uses
4. scale by `k₀ = 0.9996`, add the 500 000 m false easting, and in the south add a 10 000 000 m false northing so northings stay positive

The Krüger series stays accurate far outside the zone: Nairobi projected into zone 36, 7.8° from its central meridian, still matches pyproj to the millimetre. The older Redfearn formulas start to drift out there. UTM is only defined from 80°S to 84°N, so `ToUTM` rejects anything closer to the poles; those use a different projection (UPS).

The series constants depend only on the ellipsoid, so for many points, build a projection once and reuse it:

```go
p, err := geodesy.NewUTMProjection(geodesy.WGS84())
utm, err := p.Project(coord, 37, true)
```

`ToUTM` does exactly this, but builds a new projection on every call. The HTTP server builds one WGS84 projection at start-up and shares it across requests.

### Angles ([angles.go](angles.go))

Small unexported helpers: `degToRad`, `radToDeg`, and `secToRad` for arc-seconds.

## HTTP API ([cmd/server](cmd/server))

The library also runs as a JSON web service, using only Go's standard library:

```
go run ./cmd/server
```

It listens on port 8080, or on whatever the `PORT` environment variable says.

| Endpoint | Send | Get back |
|---|---|---|
| `GET /health` | | `{"status":"ok"}` |
| `POST /v1/ecef` | `{"lat","lon","h"}` | `{"x","y","z"}` |
| `POST /v1/geodetic` | `{"x","y","z"}` | `{"lat","lon","h"}` |
| `POST /v1/helmert` | `{"x","y","z","params":{"tx","ty","tz","rx","ry","rz","s"}}` | `{"x","y","z"}` |
| `POST /v1/transform/arc1960-wgs84` | `{"lat","lon","h"}` (Arc 1960) | `{"lat","lon","h"}` (WGS84) |
| `POST /v1/utm` | `{"lat","lon"}`, plus optional `"zone"` and `"south"` | `{"easting","northing","zone","south"}` |

Everything is WGS84 except the transform's input. Units match the library: degrees, metres, arc-seconds and ppm. If you leave out `zone` and `south` for UTM, they're worked out from the coordinate.

For example, Nairobi to UTM (in PowerShell, the inner quotes need escaping):

```
curl.exe -X POST http://localhost:8080/v1/utm -d '{\"lat\":-1.2921,\"lon\":36.8219}'
{"easting":257634.5018263317,"northing":9857079.966030994,"zone":37,"south":true}
```

Bad input gets a `400` with `{"error": "..."}` explaining what was wrong, and an unknown transformation name gets a `404`. Request bodies are decoded strictly, so a misspelt key like `"latitude"` is rejected instead of being quietly read as latitude 0.

## Benchmarks

```
go test -bench . -benchmem -run '^$' ./...
python bench/pyproj_bench.py
```

The Go benchmarks time each library function and each HTTP endpoint on Nairobi. [bench/pyproj_bench.py](bench/pyproj_bench.py) times pyproj on the same conversions, with the pipelines spelled out to match the Go code, and checks it gets the same Nairobi answers.

Time per point, on a laptop (Intel i5-8350U, 64-bit Go 1.27, pyproj 3.8 / PROJ 9.8). Laptop timings wander from run to run, so read these as sizes rather than exact figures:

| Conversion | Go | pyproj, one call per point | pyproj, 1 million points in one call |
|---|---|---|---|
| `ToECEF` | ~240 ns | 1550 ns | 165 ns |
| `ToGeodetic` | ~1200 ns | 2490 ns | 255 ns |
| `TransformDatum` | ~1100 ns | 2570 ns | 424 ns |
| `ToUTM` | ~630 ns | 1540 ns | 267 ns |
| `UTMProjection.Project` | ~590 ns | | |

None of the Go functions allocate memory. A full HTTP request takes about 10 µs, of which the maths is 2–10%: almost all of it is JSON and request handling.

What the numbers say:

- **One point at a time, Go is 2–6× faster.** Each pyproj call crosses from Python into C and back, which costs about 1.3 µs before any maths happens. Go has no boundary to cross, so for an API answering one point per request, Go comes out ahead.
- **In bulk, pyproj is 1.5–5× faster.** Handing PROJ a million points at once pays that crossing cost only once, leaving PROJ's tuned C code. Two techniques explain most of the gap, and neither is about the language:
  - PROJ converts ECEF to latitude with a closed-form formula (Bowring's method) in one pass, where `ToGeodetic` loops 3–5 times.
  - PROJ sums the UTM series with Clenshaw's method, which replaces most of the twelve `sinh`/`cosh` calls with multiplications.

Both would carry over to Go. Working out the UTM constants once per ellipsoid, as PROJ also does, turned out to be worth only about 7% (`Project` against `ToUTM`), because those twelve hyperbolic functions dominate the cost.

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
| `TestTransformDatum` | identity on both ellipsoids, then Arc 1960 → WGS84 at Nairobi, Mombasa, Lodwar and Moyale against pyproj (with the ellipsoid spelled out, since PROJ's `clrk80` is a different Clarke variant) |
| `TestTransformDatumValidation` | an error from each step of the chain reaches the caller |
| `TestUTMZone` | Kenyan towns, zone edges, Greenwich, ±180, and out-of-range or NaN longitudes |
| `TestToUTM` | the central meridian, a zone edge, Nairobi, Mombasa, Lodwar and Moyale, and a point 7.8° outside its zone, against pyproj |
| `TestToUTMValidation` | latitude outside 80°S–84°N, zones outside 1–60, bad coordinates and ellipsoids |
| `TestDegToRad`, `TestRadToDeg`, `TestSecToRad` | angle conversions, including a milli-arc-second at 1e-15 rad |

The API has its own tests in [cmd/server](cmd/server). They use `httptest`, so no real server or port is needed. Each endpoint has a handler test (correct answers, plus 400s for bad JSON, unknown keys, wrong types and invalid coordinates), and `TestRoutes` sends a request to every path through the real router to check it's registered with the right method.
