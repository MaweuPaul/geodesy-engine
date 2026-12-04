package geodesy

import "testing"

// All benchmarks use Nairobi so the numbers compare like with like.
var (
	benchGeodetic = GeodeticCoord{LatitudeDeg: -1.2921, LongitudeDeg: 36.8219, HeightM: 1795}
	benchECEF     = ECEFCoord{X: 5105860.637137717, Y: 3822716.444495002, Z: -142901.6315234278}
)

func BenchmarkToECEF(b *testing.B) {
	ell := WGS84()
	for b.Loop() {
		ToECEF(benchGeodetic, ell)
	}
}

func BenchmarkToGeodetic(b *testing.B) {
	ell := WGS84()
	for b.Loop() {
		ToGeodetic(benchECEF, ell)
	}
}

func BenchmarkApplyHelmert(b *testing.B) {
	p := Arc1960ToWGS84Kenya()
	for b.Loop() {
		ApplyHelmert(benchECEF, p)
	}
}

func BenchmarkTransformDatum(b *testing.B) {
	from, p, to := Clarke1880RGS(), Arc1960ToWGS84Kenya(), WGS84()
	for b.Loop() {
		TransformDatum(benchGeodetic, from, p, to)
	}
}

func BenchmarkUTMZone(b *testing.B) {
	for b.Loop() {
		UTMZone(benchGeodetic.LongitudeDeg)
	}
}

func BenchmarkToUTM(b *testing.B) {
	ell := WGS84()
	for b.Loop() {
		ToUTM(benchGeodetic, ell, 37, true)
	}
}

func BenchmarkUTMProjection(b *testing.B) {
	p, err := NewUTMProjection(WGS84())
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		p.Project(benchGeodetic, 37, true)
	}
}

func BenchmarkUTMUnproject(b *testing.B) {
	p, err := NewUTMProjection(WGS84())
	if err != nil {
		b.Fatal(err)
	}
	utm := UTMCoord{EastingM: 257634.5018263317, NorthingM: 9857079.966030994}
	for b.Loop() {
		p.Unproject(utm, 37, true)
	}
}
