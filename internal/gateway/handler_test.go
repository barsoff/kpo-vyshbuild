package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"kpo-vyshbuild/internal/analyze"
	"kpo-vyshbuild/internal/api"
	"kpo-vyshbuild/internal/records"
	"kpo-vyshbuild/internal/store"
)

func TestSubmissionWorkflow(t *testing.T) {
	const student = "<Анна>"
	const assignment = "hw3"
	const good = "package main\nfunc main() {}\n"
	const broken = "package main\nfunc {\n"

	submissions, err := records.Open[api.Submission](t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	storage := &memoryStorage{files: make(map[string][]byte)}
	storeServer := httptest.NewServer(store.Routes(submissions, storage))
	defer storeServer.Close()
	dir := t.TempDir()
	reports, err := records.Open[api.Report](dir)
	if err != nil {
		t.Fatal(err)
	}
	var offline atomic.Bool
	analyzer := analyze.Routes(reports, storeServer.URL, storeServer.Client())
	reportServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			api.Fail(w, http.StatusServiceUnavailable, "сервис остановлен")
			return
		}
		analyzer.ServeHTTP(w, r)
	}))
	defer reportServer.Close()
	gateway := Routes(storeServer.URL, reportServer.URL, storeServer.Client(), reportServer.Client())

	first := decode[Result](t, submitTestFile(t, gateway, student, assignment, good), http.StatusCreated)
	second := decode[Result](t, submitTestFile(t, gateway, student, assignment, broken), http.StatusCreated)
	if first.ID == second.ID || first.Success == nil || !*first.Success || second.Success == nil || *second.Success {
		t.Fatalf("ожидались две разные попытки с разными результатами: %+v %+v", first, second)
	}
	for _, file := range []struct{ path, content string }{{first.FileURL, good}, {second.FileURL, broken}} {
		response := get(gateway, file.path)
		if response.Code != http.StatusOK || response.Body.String() != file.content {
			t.Fatalf("скачивание %s: %d %q", file.path, response.Code, response.Body)
		}
	}
	query := url.Values{"student": {student}, "assignment": {assignment}}
	latestPath := "/submissions/latest?" + query.Encode()
	latest := decode[Result](t, get(gateway, latestPath), http.StatusOK)
	if latest.ID != second.ID || latest.Success == nil || *latest.Success {
		t.Fatalf("ожидалась вторая, неуспешная попытка: %+v", latest)
	}

	offline.Store(true)
	failure := decode[api.Error](t, submitTestFile(t, gateway, student, assignment, good), http.StatusBadGateway)
	if !api.ValidID(failure.SubmissionID) || !strings.Contains(failure.Message, "Analyze") {
		t.Fatalf("ожидалась техническая ошибка с ID принятой сдачи: %+v", failure)
	}
	const summaryPath = "/assignments/hw3/reports"
	for _, path := range []string{summaryPath, summaryPath + ".html"} {
		decode[api.Error](t, get(gateway, path), http.StatusBadGateway)
	}

	offline.Store(false)
	rows := decode[[]Result](t, get(gateway, summaryPath), http.StatusOK)
	if len(rows) != 3 || rows[0].ID != failure.SubmissionID || rows[0].Status != api.NoReport || rows[0].Success != nil ||
		rows[1].ID != second.ID || rows[1].Status != api.Completed || rows[1].Success == nil || *rows[1].Success ||
		rows[2].ID != first.ID {
		t.Fatalf("ожидались принятая сдача без отчёта, отрицательный и положительный отчёты: %+v", rows)
	}
	latest = decode[Result](t, get(gateway, latestPath), http.StatusOK)
	if latest.ID != failure.SubmissionID || latest.Success != nil {
		t.Fatalf("ожидалась третья попытка без отчёта: %+v", latest)
	}

	page := get(gateway, summaryPath+".html")
	if page.Code != http.StatusOK || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") ||
		strings.Contains(page.Body.String(), student) {
		t.Fatalf("неожиданный HTML-ответ: %d %s", page.Code, page.Body)
	}
	for _, text := range []string{first.CardURL, second.CardURL, rows[0].CardURL, "&lt;Анна&gt;",
		`<dd class="passed">1</dd>`, `<dd class="failed">1</dd>`, `<dd class="pending">1</dd>`} {
		if !strings.Contains(page.Body.String(), text) {
			t.Errorf("в HTML-сводке отсутствует %q", text)
		}
	}
	reopened, err := records.Open[api.Report](dir)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := reopened.Get(second.ID)
	if err != nil || saved.Status != api.Completed || saved.Success {
		t.Fatalf("отчёт после повторного открытия каталога: %+v, %v", saved, err)
	}
}

func TestStoreFailureSkipsAnalysis(t *testing.T) {
	submissions, err := records.Open[api.Submission](t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	storeHandler := store.Routes(submissions, &memoryStorage{saveErr: errors.New("S3 недоступен")})
	storeServer := httptest.NewServer(storeHandler)
	defer storeServer.Close()
	var calls atomic.Int32
	analyzer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer analyzer.Close()

	gateway := Routes(storeServer.URL, analyzer.URL, storeServer.Client(), analyzer.Client())
	result := decode[api.Error](t, submitTestFile(t, gateway, "Анна", "hw3", "package main"), http.StatusBadGateway)
	if result.SubmissionID != "" || !strings.Contains(result.Message, "S3") || calls.Load() != 0 {
		t.Fatalf("Store не подтвердил приём, Analyze не должен вызываться: %+v, вызовов %d", result, calls.Load())
	}
	if rows := decode[[]api.Submission](t, get(storeHandler, "/submissions"), http.StatusOK); len(rows) != 0 {
		t.Fatalf("неподтверждённая сдача попала в список: %+v", rows)
	}
}

type memoryStorage struct {
	mu      sync.Mutex
	files   map[string][]byte
	saveErr error
}

func (s *memoryStorage) Save(_ context.Context, id string, data []byte) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = data
	return nil
}

func (s *memoryStorage) Read(_ context.Context, id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, found := s.files[id]
	if !found {
		return nil, fmt.Errorf("файл %s не найден", id)
	}
	return data, nil
}

func submitTestFile(t *testing.T, gateway http.Handler, student, assignment, source string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range map[string]string{"student": student, "assignment": assignment} {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	file, err := writer.CreateFormFile("file", "main.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, source); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/submissions", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	gateway.ServeHTTP(response, request)
	return response
}

func get(gateway http.Handler, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	gateway.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var result T
	if response.Code != status {
		t.Fatalf("HTTP %d, ожидался %d: %s", response.Code, status, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
