package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUTMInverseHandler(t *testing.T) {
	const tol = 1e-9 // degrees, about 0.1 mm

	testCases := []struct {
		name       string
		body       string
		wantStatus int
		want       latLonJSON
	}{
		// the same pyproj pairs as TestUTMHandler, read backwards
		{"Nairobi 37S", `{"easting":257634.5018263317,"northing":9857079.966030994,"zone":37,"south":true}`,
			http.StatusOK, latLonJSON{Lat: -1.2921, Lon: 36.8219}},
		{"Lodwar 36N", `{"easting":788688.1382670412,"northing":345113.90347410855,"zone":36,"south":false}`,
			http.StatusOK, latLonJSON{Lat: 3.1191, Lon: 35.5973}},
		{"equator on central meridian", `{"easting":500000,"northing":10000000,"zone":37,"south":true}`,
			http.StatusOK, latLonJSON{Lat: 0, Lon: 39}},

		{"zone missing", `{"easting":500000,"northing":0,"south":false}`, http.StatusBadRequest, latLonJSON{}},
		{"south missing", `{"easting":500000,"northing":0,"zone":37}`, http.StatusBadRequest, latLonJSON{}},
		{"everything missing", `{}`, http.StatusBadRequest, latLonJSON{}},
		{"zone 61", `{"easting":500000,"northing":0,"zone":61,"south":false}`, http.StatusBadRequest, latLonJSON{}},
		{"unknown key", `{"e":500000,"northing":0,"zone":37,"south":false}`, http.StatusBadRequest, latLonJSON{}},
		{"wrong type", `{"easting":500000,"northing":0,"zone":"37","south":false}`, http.StatusBadRequest, latLonJSON{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/utm/inverse", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			utmInverseHandler(rec, req)

			checkJSONResponse(t, rec, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}

			var got latLonJSON
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if math.Abs(got.Lat-tc.want.Lat) > tol || math.Abs(got.Lon-tc.want.Lon) > tol {
				t.Errorf("got (%.10f, %.10f), want (%.10f, %.10f) within %g deg",
					got.Lat, got.Lon, tc.want.Lat, tc.want.Lon, tol)
			}
		})
	}
}

// TestMissingFieldsListed checks that every missing field is named, so a
// client can fix them all at once.
func TestMissingFieldsListed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/utm/inverse", strings.NewReader(`{"northing":0}`))
	rec := httptest.NewRecorder()

	utmInverseHandler(rec, req)

	var got errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	want := "missing required field(s): easting, zone, south"
	if got.Error != want {
		t.Errorf("error = %q, want %q", got.Error, want)
	}
}

func TestBodyTooLarge(t *testing.T) {
	body := `{"lat":0,"lon":0,"h":` + strings.Repeat("0", maxBodyBytes) + `}`
	req := httptest.NewRequest(http.MethodPost, "/v1/ecef", strings.NewReader(body))
	rec := httptest.NewRecorder()

	ecefHandler(rec, req)

	checkJSONResponse(t, rec, http.StatusBadRequest)
}

func TestLogRequests(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	handler := logRequests(routes())

	testCases := []struct {
		method, path, body string
		wantStatus         string
	}{
		{http.MethodGet, "/health", "", "status=200"},
		{http.MethodPost, "/v1/ecef", `{"lat":91,"lon":0}`, "status=400"},
		{http.MethodGet, "/nope", "", "status=404"},
	}

	for _, tc := range testCases {
		buf.Reset()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		handler.ServeHTTP(httptest.NewRecorder(), req)

		line := buf.String()
		for _, want := range []string{"method=" + tc.method, "path=" + tc.path, tc.wantStatus, "duration="} {
			if !strings.Contains(line, want) {
				t.Errorf("%s %s: log line %q does not contain %q", tc.method, tc.path, line, want)
			}
		}
	}
}

// TestGracefulShutdown starts a real server, cancels its context while a slow
// request is in flight, and checks that the request still completes and run
// returns without error.
func TestGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") // port 0: the OS picks a free port
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(200 * time.Millisecond)
		w.Write([]byte("done"))
	})}

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- run(ctx, srv, ln) }()

	respErr := make(chan error, 1)
	var status int
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err == nil {
			status = resp.StatusCode
			resp.Body.Close()
		}
		respErr <- err
	}()

	<-started
	cancel() // like Ctrl+C, while the request is still sleeping

	if err := <-respErr; err != nil {
		t.Fatalf("in-flight request failed: %v", err)
	}
	if status != http.StatusOK {
		t.Errorf("in-flight request status = %d, want 200", status)
	}
	select {
	case err := <-runErr:
		if err != nil {
			t.Errorf("run returned %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return after shutdown")
	}
}
