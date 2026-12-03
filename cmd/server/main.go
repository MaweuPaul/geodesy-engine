package main

import (
	"log"
	"net/http"
	"os"
)

func routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /v1/ecef", ecefHandler)
	mux.HandleFunc("POST /v1/geodetic", geodeticHandler)
	mux.HandleFunc("POST /v1/helmert", helmertHandler)
	mux.HandleFunc("POST /v1/transform/{name}", transformHandler)
	mux.HandleFunc("POST /v1/utm", utmHandler)
	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	log.Printf("starting server on %s", addr)
	if err := http.ListenAndServe(addr, routes()); err != nil {
		log.Fatal(err)
	}
}
