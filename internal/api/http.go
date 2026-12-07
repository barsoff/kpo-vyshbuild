package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"time"
)

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("записать ответ: %v", err)
	}
}

func Fail(w http.ResponseWriter, status int, message string) {
	JSON(w, status, Error{Message: message})
}

func Download(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

type RemoteError struct {
	Status  int
	Message string
}

func (err *RemoteError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", err.Status, err.Message)
}

func HasStatus(err error, status int) bool {
	var remote *RemoteError
	return errors.As(err, &remote) && remote.Status == status
}

func Request(ctx context.Context, client *http.Client, method, url, contentType string, body []byte) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()
	detail := Error{}
	json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&detail)
	return nil, &RemoteError{Status: response.StatusCode, Message: detail.Message}
}

func ReadJSON(ctx context.Context, client *http.Client, method, url, contentType string, body []byte, value any) error {
	response, err := Request(ctx, client, method, url, contentType, body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return json.NewDecoder(response.Body).Decode(value)
}

func ReadFile(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	response, err := Request(ctx, client, http.MethodGet, url, "", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return ReadLimited(response.Body, MaxFileSize)
}

func ReadLimited(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("превышен лимит в %d байт", limit)
	}
	return data, nil
}

func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func Serve(addr string, handler http.Handler) error {
	server := http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      40 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("сервер слушает %s", addr)
	return server.ListenAndServe()
}
