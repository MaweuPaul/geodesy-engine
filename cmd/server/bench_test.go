package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// benchEndpoint measures one request through the real router: JSON decode,
// the library call, and JSON encode. There is no network, so the difference
// from the library benchmarks is the cost of JSON and routing alone.
func benchEndpoint(b *testing.B, path, body string) {
	mux := routes()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
	}
}

func BenchmarkECEFEndpoint(b *testing.B) {
	benchEndpoint(b, "/v1/ecef", `{"lat":-1.2921,"lon":36.8219,"h":1795}`)
}

func BenchmarkGeodeticEndpoint(b *testing.B) {
	benchEndpoint(b, "/v1/geodetic", `{"x":5105860.637137717,"y":3822716.444495002,"z":-142901.6315234278}`)
}

func BenchmarkTransformEndpoint(b *testing.B) {
	benchEndpoint(b, "/v1/transform/arc1960-wgs84", `{"lat":-1.2921,"lon":36.8219,"h":1795}`)
}

func BenchmarkUTMEndpoint(b *testing.B) {
	benchEndpoint(b, "/v1/utm", `{"lat":-1.2921,"lon":36.8219}`)
}

func BenchmarkUTMInverseEndpoint(b *testing.B) {
	benchEndpoint(b, "/v1/utm/inverse", `{"easting":257634.5018263317,"northing":9857079.966030994,"zone":37,"south":true}`)
}
