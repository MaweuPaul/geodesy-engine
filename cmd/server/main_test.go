package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// checkJSONResponse fails the test unless the reply has the wanted status and
// a JSON content type. For an error status it also checks the body is
// {"error": "..."} with a non-empty message.
func checkJSONResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, wantStatus, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if wantStatus == http.StatusOK {
		return
	}
	var got errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if got.Error == "" {
		t.Errorf("error response has an empty \"error\" field")
	}
}

func TestECEFHandler(t *testing.T) {
	const tol = 1e-3 // metres

	testCases := []struct {
		name       string
		body       string
		wantStatus int
		want       ecefJSON // checked only on 200
	}{
		{"Nairobi", `{"lat":-1.2921,"lon":36.8219,"h":1795}`, http.StatusOK,
			ecefJSON{X: 5105860.637137717, Y: 3822716.444495002, Z: -142901.6315234278}},
		{"equator at Greenwich", `{"lat":0,"lon":0,"h":0}`, http.StatusOK,
			ecefJSON{X: 6378137, Y: 0, Z: 0}},
		{"height left out defaults to 0", `{"lat":0,"lon":0}`, http.StatusOK,
			ecefJSON{X: 6378137, Y: 0, Z: 0}},

		{"latitude missing", `{"lon":36.8219,"h":1795}`, http.StatusBadRequest, ecefJSON{}},
		{"empty object", `{}`, http.StatusBadRequest, ecefJSON{}},
		{"two objects", `{"lat":0,"lon":0}{"lat":1,"lon":1}`, http.StatusBadRequest, ecefJSON{}},
		{"latitude out of range", `{"lat":91,"lon":0,"h":0}`, http.StatusBadRequest, ecefJSON{}},
		{"broken JSON", `{"lat":`, http.StatusBadRequest, ecefJSON{}},
		{"unknown key", `{"latitude":-1.2921,"lon":36.8219}`, http.StatusBadRequest, ecefJSON{}},
		{"empty body", ``, http.StatusBadRequest, ecefJSON{}},
		{"wrong type", `{"lat":"north","lon":0,"h":0}`, http.StatusBadRequest, ecefJSON{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/ecef", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			ecefHandler(rec, req)

			checkJSONResponse(t, rec, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}

			var got ecefJSON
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

func TestGeodeticHandler(t *testing.T) {
	const angleTol = 1e-8  // degrees, about 1.1 mm on the ground
	const heightTol = 1e-3 // metres

	testCases := []struct {
		name       string
		body       string
		wantStatus int
		want       geodeticJSON // checked only on 200
	}{
		{"Nairobi", `{"x":5105860.637137717,"y":3822716.444495002,"z":-142901.6315234278}`, http.StatusOK,
			geodeticJSON{Lat: -1.2921, Lon: 36.8219, H: 1795}},
		{"equator at Greenwich", `{"x":6378137,"y":0,"z":0}`, http.StatusOK,
			geodeticJSON{Lat: 0, Lon: 0, H: 0}},
		{"north pole", `{"x":0,"y":0,"z":6356752.314245}`, http.StatusOK,
			geodeticJSON{Lat: 90, Lon: 0, H: 0}},
		// encoding/json matches keys case-insensitively, so "X" fills X.
		{"capitalised key", `{"X":6378137,"y":0,"z":0}`, http.StatusOK,
			geodeticJSON{Lat: 0, Lon: 0, H: 0}},

		{"z missing", `{"x":6378137,"y":0}`, http.StatusBadRequest, geodeticJSON{}},
		{"Earth's centre", `{"x":0,"y":0,"z":0}`, http.StatusBadRequest, geodeticJSON{}},
		{"unknown key", `{"lat":0,"y":0,"z":0}`, http.StatusBadRequest, geodeticJSON{}},
		{"broken JSON", `{"x":`, http.StatusBadRequest, geodeticJSON{}},
		{"empty body", ``, http.StatusBadRequest, geodeticJSON{}},
		{"wrong type", `{"x":"far","y":0,"z":0}`, http.StatusBadRequest, geodeticJSON{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/geodetic", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			geodeticHandler(rec, req)

			checkJSONResponse(t, rec, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}

			var got geodeticJSON
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if math.Abs(got.Lat-tc.want.Lat) > angleTol ||
				math.Abs(got.Lon-tc.want.Lon) > angleTol ||
				math.Abs(got.H-tc.want.H) > heightTol {
				t.Errorf("got (%.10f, %.10f, %.4f), want (%.10f, %.10f, %.4f)",
					got.Lat, got.Lon, got.H, tc.want.Lat, tc.want.Lon, tc.want.H)
			}
		})
	}
}

func TestHelmertHandler(t *testing.T) {
	testCases := []struct {
		name       string
		body       string
		wantStatus int
		want       ecefJSON
		tol        float64
	}{
		{"identity", `{"x":3657660.66,"y":255768.55,"z":5201382.11,"params":{}}`, http.StatusOK,
			ecefJSON{X: 3657660.66, Y: 255768.55, Z: 5201382.11}, 1e-3},
		// EPSG Guidance Note 7-2, WGS 72 -> WGS 84; published to the centimetre.
		{"EPSG WGS 72 to WGS 84", `{"x":3657660.66,"y":255768.55,"z":5201382.11,"params":{"tz":4.5,"rz":0.554,"s":0.219}}`,
			http.StatusOK, ecefJSON{X: 3657660.78, Y: 255778.43, Z: 5201387.75}, 0.01},

		{"params missing", `{"x":3657660.66,"y":255768.55,"z":5201382.11}`, http.StatusBadRequest, ecefJSON{}, 0},
		{"x missing", `{"y":0,"z":0,"params":{}}`, http.StatusBadRequest, ecefJSON{}, 0},
		{"unknown param", `{"x":0,"y":0,"z":0,"params":{"scale":1}}`, http.StatusBadRequest, ecefJSON{}, 0},
		{"broken JSON", `{"x":`, http.StatusBadRequest, ecefJSON{}, 0},
		{"empty body", ``, http.StatusBadRequest, ecefJSON{}, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/helmert", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			helmertHandler(rec, req)

			checkJSONResponse(t, rec, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}

			var got ecefJSON
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if math.Abs(got.X-tc.want.X) > tc.tol ||
				math.Abs(got.Y-tc.want.Y) > tc.tol ||
				math.Abs(got.Z-tc.want.Z) > tc.tol {
				t.Errorf("got (%.4f, %.4f, %.4f), want (%.4f, %.4f, %.4f) within %g m",
					got.X, got.Y, got.Z, tc.want.X, tc.want.Y, tc.want.Z, tc.tol)
			}
		})
	}
}

// TestTransformHandler goes through the router, because the handler reads the
// transformation name from the path.
func TestTransformHandler(t *testing.T) {
	const angleTol = 1e-8
	const heightTol = 1e-3

	mux := routes()

	testCases := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		want       geodeticJSON
	}{
		// pyproj, EPSG:1284 (same values as TestTransformDatum)
		{"Nairobi", "/v1/transform/arc1960-wgs84", `{"lat":-1.2921,"lon":36.8219,"h":1795}`, http.StatusOK,
			geodeticJSON{Lat: -1.294686441743659, Lon: 36.82273086342905, H: 1786.8719987319782}},
		{"Mombasa", "/v1/transform/arc1960-wgs84", `{"lat":-4.0435,"lon":39.6682,"h":50}`, http.StatusOK,
			geodeticJSON{Lat: -4.04583180358452, Lon: 39.669088648857205, H: 59.67820439301431}},

		{"unknown transformation", "/v1/transform/nad27-wgs84", `{"lat":0,"lon":0,"h":0}`, http.StatusNotFound, geodeticJSON{}},
		{"latitude out of range", "/v1/transform/arc1960-wgs84", `{"lat":91,"lon":0,"h":0}`, http.StatusBadRequest, geodeticJSON{}},
		{"unknown key", "/v1/transform/arc1960-wgs84", `{"latitude":0,"lon":0}`, http.StatusBadRequest, geodeticJSON{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			checkJSONResponse(t, rec, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}

			var got geodeticJSON
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if math.Abs(got.Lat-tc.want.Lat) > angleTol ||
				math.Abs(got.Lon-tc.want.Lon) > angleTol ||
				math.Abs(got.H-tc.want.H) > heightTol {
				t.Errorf("got (%.10f, %.10f, %.4f), want (%.10f, %.10f, %.4f)",
					got.Lat, got.Lon, got.H, tc.want.Lat, tc.want.Lon, tc.want.H)
			}
		})
	}
}

func TestUTMHandler(t *testing.T) {
	const tol = 1e-3 // metres

	testCases := []struct {
		name       string
		body       string
		wantStatus int
		want       utmResponse
	}{
		// zone and hemisphere worked out from the coordinate
		{"Nairobi, natural zone", `{"lat":-1.2921,"lon":36.8219}`, http.StatusOK,
			utmResponse{Easting: 257634.5018263317, Northing: 9857079.966030994, Zone: 37, South: true}},
		{"Lodwar, natural zone", `{"lat":3.1191,"lon":35.5973}`, http.StatusOK,
			utmResponse{Easting: 788688.1382670412, Northing: 345113.90347410855, Zone: 36, South: false}},

		// zone chosen by the caller
		{"Nairobi forced into 36", `{"lat":-1.2921,"lon":36.8219,"zone":36}`, http.StatusOK,
			utmResponse{Easting: 925491.8302710743, Northing: 9856863.518902332, Zone: 36, South: true}},
		{"equator, south forced", `{"lat":0,"lon":39,"zone":37,"south":true}`, http.StatusOK,
			utmResponse{Easting: 500000, Northing: 10000000, Zone: 37, South: true}},

		{"longitude missing", `{"lat":-1.2921}`, http.StatusBadRequest, utmResponse{}},
		{"latitude above 84", `{"lat":85,"lon":39}`, http.StatusBadRequest, utmResponse{}},
		{"zone 61", `{"lat":0,"lon":39,"zone":61}`, http.StatusBadRequest, utmResponse{}},
		{"longitude out of range", `{"lat":0,"lon":181}`, http.StatusBadRequest, utmResponse{}},
		{"unknown key", `{"lat":0,"lon":39,"hemisphere":"S"}`, http.StatusBadRequest, utmResponse{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/utm", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			utmHandler(rec, req)

			checkJSONResponse(t, rec, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}

			var got utmResponse
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if got.Zone != tc.want.Zone || got.South != tc.want.South ||
				math.Abs(got.Easting-tc.want.Easting) > tol ||
				math.Abs(got.Northing-tc.want.Northing) > tol {
				t.Errorf("got %+v, want %+v (within %g m)", got, tc.want, tol)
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
		{"geodetic", http.MethodPost, "/v1/geodetic", `{"x":6378137,"y":0,"z":0}`, http.StatusOK},
		{"helmert", http.MethodPost, "/v1/helmert", `{"x":1,"y":2,"z":3,"params":{}}`, http.StatusOK},
		{"transform", http.MethodPost, "/v1/transform/arc1960-wgs84", `{"lat":0,"lon":37,"h":0}`, http.StatusOK},
		{"utm", http.MethodPost, "/v1/utm", `{"lat":0,"lon":39}`, http.StatusOK},
		{"utm inverse", http.MethodPost, "/v1/utm/inverse", `{"easting":500000,"northing":0,"zone":37,"south":false}`, http.StatusOK},

		{"health wrong method", http.MethodPost, "/health", "", http.StatusMethodNotAllowed},
		{"ecef wrong method", http.MethodGet, "/v1/ecef", "", http.StatusMethodNotAllowed},
		{"geodetic wrong method", http.MethodGet, "/v1/geodetic", "", http.StatusMethodNotAllowed},
		{"helmert wrong method", http.MethodGet, "/v1/helmert", "", http.StatusMethodNotAllowed},
		{"transform wrong method", http.MethodGet, "/v1/transform/arc1960-wgs84", "", http.StatusMethodNotAllowed},
		{"utm wrong method", http.MethodGet, "/v1/utm", "", http.StatusMethodNotAllowed},
		{"utm inverse wrong method", http.MethodGet, "/v1/utm/inverse", "", http.StatusMethodNotAllowed},
		{"transform without name", http.MethodPost, "/v1/transform/", `{"lat":0,"lon":0,"h":0}`, http.StatusNotFound},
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
