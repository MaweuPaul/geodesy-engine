package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestECEFHandler(t *testing.T) {
	const tol = 1e-3 // metres

	testCases := []struct {
		name       string
		body       string
		wantStatus int
		want       ecefResponse // checked only on 200
	}{
		{"Nairobi", `{"lat":-1.2921,"lon":36.8219,"h":1795}`, http.StatusOK,
			ecefResponse{X: 5105860.637137717, Y: 3822716.444495002, Z: -142901.6315234278}},
		{"equator at Greenwich", `{"lat":0,"lon":0,"h":0}`, http.StatusOK,
			ecefResponse{X: 6378137, Y: 0, Z: 0}},

		{"latitude out of range", `{"lat":91,"lon":0,"h":0}`, http.StatusBadRequest, ecefResponse{}},
		{"broken JSON", `{"lat":`, http.StatusBadRequest, ecefResponse{}},
		{"unknown key", `{"latitude":-1.2921,"lon":36.8219}`, http.StatusBadRequest, ecefResponse{}},
		{"empty body", ``, http.StatusBadRequest, ecefResponse{}},
		{"wrong type", `{"lat":"north","lon":0,"h":0}`, http.StatusBadRequest, ecefResponse{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/ecef", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			ecefHandler(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}

			if tc.wantStatus != http.StatusOK {
				var got errorResponse
				if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
					t.Fatalf("decode error body: %v", err)
				}
				if got.Error == "" {
					t.Errorf("error response has an empty \"error\" field")
				}
				return
			}

			var got ecefResponse
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if math.Abs(got.X-tc.want.X) > tol ||
				math.Abs(got.Y-tc.want.Y) > tol ||
				math.Abs(got.Z-tc.want.Z) > tol {
				t.Errorf("got (%.4f, %.4f, %.4f), want (%.4f, %.4f, %.4f) within %g m",
					got.X, got.Y, got.Z, tc.want.X, tc.want.Y, tc.want.Z, tol)
			}
		})
	}
}

// TestRoutes goes through the real router, so it checks that each endpoint is
// registered with the right method, not just that its handler works.
func TestRoutes(t *testing.T) {
	mux := routes()

	testCases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{"health", http.MethodGet, "/health", "", http.StatusOK},
		{"ecef", http.MethodPost, "/v1/ecef", `{"lat":0,"lon":0,"h":0}`, http.StatusOK},

		{"health wrong method", http.MethodPost, "/health", "", http.StatusMethodNotAllowed},
		{"ecef wrong method", http.MethodGet, "/v1/ecef", "", http.StatusMethodNotAllowed},
		{"unknown path", http.MethodGet, "/nope", "", http.StatusNotFound},
		{"ecef without version", http.MethodPost, "/ecef", `{"lat":0,"lon":0,"h":0}`, http.StatusNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("%s %s: status = %d, want %d", tc.method, tc.path, rec.Code, tc.wantStatus)
			}
		})
	}
}

func TestHealthHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	healthHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Errorf("body = %s, want {\"status\":\"ok\"}", got)
	}
}
