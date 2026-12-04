package main

import (
	"fmt"
	"net/http"

	"github.com/MaweuPaul/geodesy-engine"
)

// Request fields are pointers so a missing field (nil) can be told apart from
// one sent as 0. Response types use plain values.

type geodeticRequest struct {
	Lat *float64 `json:"lat"`
	Lon *float64 `json:"lon"`
	H   *float64 `json:"h"` // optional: defaults to 0, on the ellipsoid
}

func (r geodeticRequest) validate() error {
	return requireFields(field{"lat", r.Lat != nil}, field{"lon", r.Lon != nil})
}

func (r geodeticRequest) coord() geodesy.GeodeticCoord {
	var h float64
	if r.H != nil {
		h = *r.H
	}
	return geodesy.GeodeticCoord{LatitudeDeg: *r.Lat, LongitudeDeg: *r.Lon, HeightM: h}
}

type ecefRequest struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
	Z *float64 `json:"z"`
}

func (r ecefRequest) validate() error {
	return requireFields(field{"x", r.X != nil}, field{"y", r.Y != nil}, field{"z", r.Z != nil})
}

type helmertParamsJSON struct {
	TxM      float64 `json:"tx"`
	TyM      float64 `json:"ty"`
	TzM      float64 `json:"tz"`
	RxSec    float64 `json:"rx"`
	RySec    float64 `json:"ry"`
	RzSec    float64 `json:"rz"`
	ScalePPM float64 `json:"s"`
}

// Individual parameters may be left out (a missing one means 0), but the
// params object itself is required.
type helmertRequest struct {
	X      *float64           `json:"x"`
	Y      *float64           `json:"y"`
	Z      *float64           `json:"z"`
	Params *helmertParamsJSON `json:"params"`
}

func (r helmertRequest) validate() error {
	return requireFields(field{"x", r.X != nil}, field{"y", r.Y != nil}, field{"z", r.Z != nil},
		field{"params", r.Params != nil})
}

type utmRequest struct {
	Lat   *float64 `json:"lat"`
	Lon   *float64 `json:"lon"`
	Zone  *int     `json:"zone"`  // optional: defaults to the natural zone
	South *bool    `json:"south"` // optional: defaults to lat < 0
}

func (r utmRequest) validate() error {
	return requireFields(field{"lat", r.Lat != nil}, field{"lon", r.Lon != nil})
}

// A grid coordinate means nothing without its zone and hemisphere, so all
// four fields are required.
type utmInverseRequest struct {
	Easting  *float64 `json:"easting"`
	Northing *float64 `json:"northing"`
	Zone     *int     `json:"zone"`
	South    *bool    `json:"south"`
}

func (r utmInverseRequest) validate() error {
	return requireFields(field{"easting", r.Easting != nil}, field{"northing", r.Northing != nil},
		field{"zone", r.Zone != nil}, field{"south", r.South != nil})
}

type geodeticJSON struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	H   float64 `json:"h"`
}

type ecefJSON struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

type utmResponse struct {
	Easting  float64 `json:"easting"`
	Northing float64 `json:"northing"`
	Zone     int     `json:"zone"`
	South    bool    `json:"south"`
}

type latLonJSON struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type datumTransform struct {
	from   geodesy.Ellipsoid
	params geodesy.HelmertParams
	to     geodesy.Ellipsoid
}

var transforms = map[string]datumTransform{
	"arc1960-wgs84": {geodesy.Clarke1880RGS(), geodesy.Arc1960ToWGS84Kenya(), geodesy.WGS84()},
}

// Built once at start-up and shared by every request. WGS84 is a fixed,
// valid ellipsoid, so an error here is a programming bug, not bad input.
var wgs84UTM = func() geodesy.UTMProjection {
	p, err := geodesy.NewUTMProjection(geodesy.WGS84())
	if err != nil {
		panic(err)
	}
	return p
}()

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func ecefHandler(w http.ResponseWriter, r *http.Request) {
	var req geodeticRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	ecef, err := geodesy.ToECEF(req.coord(), geodesy.WGS84())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, ecefJSON{X: ecef.X, Y: ecef.Y, Z: ecef.Z})
}

func geodeticHandler(w http.ResponseWriter, r *http.Request) {
	var req ecefRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	coord := geodesy.ECEFCoord{X: *req.X, Y: *req.Y, Z: *req.Z}
	geo, err := geodesy.ToGeodetic(coord, geodesy.WGS84())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, geodeticJSON{Lat: geo.LatitudeDeg, Lon: geo.LongitudeDeg, H: geo.HeightM})
}

func helmertHandler(w http.ResponseWriter, r *http.Request) {
	var req helmertRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	coord := geodesy.ECEFCoord{X: *req.X, Y: *req.Y, Z: *req.Z}
	out, err := geodesy.ApplyHelmert(coord, geodesy.HelmertParams(*req.Params))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, ecefJSON{X: out.X, Y: out.Y, Z: out.Z})
}

func transformHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	tr, ok := transforms[name]
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("unknown transformation %q", name))
		return
	}

	var req geodeticRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	out, err := geodesy.TransformDatum(req.coord(), tr.from, tr.params, tr.to)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, geodeticJSON{Lat: out.LatitudeDeg, Lon: out.LongitudeDeg, H: out.HeightM})
}

func utmHandler(w http.ResponseWriter, r *http.Request) {
	var req utmRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	var zone int
	if req.Zone != nil {
		zone = *req.Zone
	} else {
		z, err := geodesy.UTMZone(*req.Lon)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		zone = z
	}

	south := *req.Lat < 0
	if req.South != nil {
		south = *req.South
	}

	coord := geodesy.GeodeticCoord{LatitudeDeg: *req.Lat, LongitudeDeg: *req.Lon}
	out, err := wgs84UTM.Project(coord, zone, south)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, utmResponse{Easting: out.EastingM, Northing: out.NorthingM, Zone: zone, South: south})
}

func utmInverseHandler(w http.ResponseWriter, r *http.Request) {
	var req utmInverseRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	utm := geodesy.UTMCoord{EastingM: *req.Easting, NorthingM: *req.Northing}
	out, err := wgs84UTM.Unproject(utm, *req.Zone, *req.South)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, latLonJSON{Lat: out.LatitudeDeg, Lon: out.LongitudeDeg})
}
