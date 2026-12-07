package main

import (
	"log"

	"kpo-vyshbuild/internal/api"
	"kpo-vyshbuild/internal/records"
	"kpo-vyshbuild/internal/store"
)

func main() {
	submissions, err := records.Open[api.Submission](api.Env("DATA_DIR", "/data"))
	if err != nil {
		log.Fatalf("открыть каталог сдач: %v", err)
	}
	objects, err := store.NewS3(
		api.Env("S3_ENDPOINT", "s3:8333"),
		api.Env("S3_BUCKET", "submissions"),
		api.Env("S3_ACCESS_KEY", "vyshbuild"),
		api.Env("S3_SECRET_KEY", "vyshbuild-local"),
	)
	if err != nil {
		log.Fatalf("настроить S3: %v", err)
	}
	log.Fatal(api.Serve(api.Env("LISTEN_ADDR", ":8080"), store.Routes(submissions, objects)))
}
