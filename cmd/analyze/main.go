package main

import (
	"log"
	"net/http"
	"time"

	"kpo-vyshbuild/internal/analyze"
	"kpo-vyshbuild/internal/api"
	"kpo-vyshbuild/internal/records"
)

func main() {
	reports, err := records.Open[api.Report](api.Env("DATA_DIR", "/data"))
	if err != nil {
		log.Fatalf("открыть каталог отчётов: %v", err)
	}
	storeURL := api.Env("STORE_URL", "http://store:8080")
	client := &http.Client{Timeout: 6 * time.Second}
	log.Fatal(api.Serve(api.Env("LISTEN_ADDR", ":8080"), analyze.Routes(reports, storeURL, client)))
}
