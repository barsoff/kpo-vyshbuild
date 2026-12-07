package main

import (
	"log"
	"net/http"
	"time"

	"kpo-vyshbuild/internal/api"
	"kpo-vyshbuild/internal/gateway"
)

func main() {
	storeURL := api.Env("STORE_URL", "http://store:8080")
	analyzeURL := api.Env("ANALYZE_URL", "http://analyze:8080")
	storeClient := &http.Client{Timeout: 6 * time.Second}
	analyzeClient := &http.Client{Timeout: 16 * time.Second}
	log.Fatal(api.Serve(api.Env("LISTEN_ADDR", ":8080"), gateway.Routes(storeURL, analyzeURL, storeClient, analyzeClient)))
}
