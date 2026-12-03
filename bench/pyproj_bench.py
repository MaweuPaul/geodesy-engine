"""Time pyproj on the same conversions as the Go benchmarks.

Each conversion is timed two ways:
  per point: one transform() call per point, like the Go functions
  bulk:      one call on NumPy arrays, which is how pyproj is meant to be used

Run: python bench/pyproj_bench.py
"""

import statistics
import time

import numpy as np
from pyproj import Transformer
from pyproj import __version__ as pyproj_version
from pyproj import proj_version_str

DEG_TO_RAD = "+step +proj=unitconvert +xy_in=deg +xy_out=rad"
RAD_TO_DEG = "+step +proj=unitconvert +xy_in=rad +xy_out=deg"

# Pipelines spelled out to match the Go code exactly.
PIPELINES = {
    "ToECEF": f"+proj=pipeline {DEG_TO_RAD} +step +proj=cart +ellps=WGS84",
    "ToGeodetic": f"+proj=pipeline +step +inv +proj=cart +ellps=WGS84 {RAD_TO_DEG}",
    "TransformDatum": (
        f"+proj=pipeline {DEG_TO_RAD} "
        "+step +proj=cart +a=6378249.145 +rf=293.465 "
        "+step +proj=helmert +x=-157 +y=-2 +z=-299 "
        f"+step +inv +proj=cart +ellps=WGS84 {RAD_TO_DEG}"
    ),
    "ToUTM": f"+proj=pipeline {DEG_TO_RAD} +step +proj=utm +zone=37 +south +ellps=WGS84",
}

NAIROBI_GEODETIC = (36.8219, -1.2921, 1795.0)  # lon, lat, h
NAIROBI_ECEF = (5105860.637137717, 3822716.444495002, -142901.6315234278)

PER_POINT_N = 100_000
BULK_N = 1_000_000
REPEATS = 5


def inputs_for(name):
    return NAIROBI_ECEF if name == "ToGeodetic" else NAIROBI_GEODETIC


def time_per_point(t, point):
    x, y, z = point
    runs = []
    for _ in range(REPEATS):
        start = time.perf_counter()
        for _ in range(PER_POINT_N):
            t.transform(x, y, z)
        runs.append((time.perf_counter() - start) / PER_POINT_N)
    return statistics.median(runs)


def time_bulk(t, point, rng):
    x0, y0, z0 = point
    # Scatter points around Nairobi so PROJ cannot reuse one answer.
    if (x0, y0, z0) == NAIROBI_ECEF:
        spread = 50_000.0  # metres
    else:
        spread = 1.0  # degrees
    xs = x0 + rng.uniform(-spread, spread, BULK_N)
    ys = y0 + rng.uniform(-spread, spread, BULK_N)
    zs = np.full(BULK_N, z0)

    runs = []
    for _ in range(REPEATS):
        start = time.perf_counter()
        t.transform(xs, ys, zs)
        runs.append((time.perf_counter() - start) / BULK_N)
    return statistics.median(runs)


def main():
    print(f"pyproj {pyproj_version}, PROJ {proj_version_str}")
    print(f"per point: {PER_POINT_N:,} calls; bulk: {BULK_N:,} points in one call; "
          f"median of {REPEATS} runs\n")

    rng = np.random.default_rng(1)
    print(f"{'conversion':<16}{'per point':>14}{'bulk':>14}   Nairobi result")
    for name, pipeline in PIPELINES.items():
        t = Transformer.from_pipeline(pipeline)
        point = inputs_for(name)
        per_point = time_per_point(t, point)
        bulk = time_bulk(t, point, rng)
        result = t.transform(*point)
        print(f"{name:<16}{per_point * 1e9:>11.0f} ns{bulk * 1e9:>11.0f} ns   "
              f"({result[0]:.6f}, {result[1]:.6f})")


if __name__ == "__main__":
    main()
