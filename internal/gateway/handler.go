package gateway

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"

	"kpo-vyshbuild/internal/api"
)

type Handler struct {
	storeURL      string
	analyzeURL    string
	storeClient   *http.Client
	analyzeClient *http.Client
}

func Routes(storeURL, analyzeURL string, storeClient, analyzeClient *http.Client) http.Handler {
	h := Handler{storeURL: storeURL, analyzeURL: analyzeURL, storeClient: storeClient, analyzeClient: analyzeClient}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", h.submit)
	mux.HandleFunc("GET /submissions", h.summary)
	mux.HandleFunc("GET /submissions/latest", h.latest)
	mux.HandleFunc("GET /assignments/{assignment}/reports", h.summary)
	mux.HandleFunc("GET /assignments/{assignment}/reports.html", h.summaryPage)
	mux.HandleFunc("GET /submissions/{id}/file", h.download)
	mux.HandleFunc("GET /submissions/{id}/report", h.report)
	mux.HandleFunc("GET /submissions/{id}/report.html", h.card)
	return mux
}

type Result struct {
	api.Submission
	Status    string `json:"status"`
	Success   *bool  `json:"success"`
	Details   string `json:"details"`
	ReportURL string `json:"report_url"`
	CardURL   string `json:"card_url"`
}

func resultFor(submission api.Submission, report api.Report) Result {
	base := "/submissions/" + submission.ID
	result := Result{
		Submission: submission, Status: api.NoReport, Details: "Отчёта пока нет",
		ReportURL: base + "/report", CardURL: base + "/report.html",
	}
	if report.SubmissionID != "" {
		result.Status = report.Status
		result.Success = &report.Success
		result.Details = report.Details
	}
	return result
}

func (h Handler) submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, api.MaxUploadSize)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			api.Fail(w, http.StatusRequestEntityTooLarge, "запрос превышает 9 МиБ")
			return
		}
		api.Fail(w, http.StatusBadRequest, "не удалось прочитать запрос")
		return
	}

	var submission api.Submission
	err = api.ReadJSON(r.Context(), h.storeClient, http.MethodPost, h.storeURL+"/submissions", r.Header.Get("Content-Type"), body, &submission)
	if err != nil {
		replyError(w, "Store", "", err)
		return
	}
	if !api.ValidID(submission.ID) {
		replyError(w, "Store", "", errors.New("в ответе отсутствует корректный ID сдачи"))
		return
	}
	var report api.Report
	err = api.ReadJSON(r.Context(), h.analyzeClient, http.MethodPost, h.analyzeURL+"/reports/"+submission.ID, "", nil, &report)
	if err == nil && report.SubmissionID != submission.ID {
		err = errors.New("в ответе отсутствует отчёт по принятой сдаче")
	}
	if err != nil {
		replyError(w, "Analyze", submission.ID, err)
		return
	}
	w.Header().Set("Location", "/submissions/"+submission.ID+"/report")
	api.JSON(w, http.StatusCreated, resultFor(submission, report))
}

func (h Handler) download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID(id) {
		api.Fail(w, http.StatusBadRequest, "некорректный ID сдачи")
		return
	}
	response, err := api.Request(r.Context(), h.storeClient, http.MethodGet, h.storeURL+"/submissions/"+id+"/file", "", nil)
	if err != nil {
		replyError(w, "Store", "", err)
		return
	}
	defer response.Body.Close()
	data, err := api.ReadLimited(response.Body, api.MaxFileSize)
	if err != nil {
		replyError(w, "Store", "", err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", response.Header.Get("Content-Disposition"))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

func (h Handler) report(w http.ResponseWriter, r *http.Request) {
	if result, ok := h.findResult(w, r); ok {
		api.JSON(w, http.StatusOK, result)
	}
}

func (h Handler) findResult(w http.ResponseWriter, r *http.Request) (Result, bool) {
	id := r.PathValue("id")
	if !api.ValidID(id) {
		api.Fail(w, http.StatusBadRequest, "некорректный ID сдачи")
		return Result{}, false
	}
	var submission api.Submission
	err := api.ReadJSON(r.Context(), h.storeClient, http.MethodGet, h.storeURL+"/submissions/"+id, "", nil, &submission)
	if err != nil {
		replyError(w, "Store", "", err)
		return Result{}, false
	}
	return h.withReport(w, r, submission)
}

func (h Handler) withReport(w http.ResponseWriter, r *http.Request, submission api.Submission) (Result, bool) {
	var report api.Report
	err := api.ReadJSON(r.Context(), h.analyzeClient, http.MethodGet, h.analyzeURL+"/reports/"+submission.ID, "", nil, &report)
	if err != nil && !api.HasStatus(err, http.StatusNotFound) {
		replyError(w, "Analyze", "", err)
		return Result{}, false
	}
	return resultFor(submission, report), true
}

func replyError(w http.ResponseWriter, service, acceptedID string, err error) {
	var remote *api.RemoteError
	if service == "Store" && errors.As(err, &remote) {
		switch remote.Status {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge:
			api.Fail(w, remote.Status, remote.Message)
			return
		}
	}
	log.Printf("%s: %v", service, err)
	status := http.StatusBadGateway
	message := "сервис " + service + " недоступен или не выполнил запрос"
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		status = http.StatusGatewayTimeout
		message = "истекло время ожидания сервиса " + service
	} else if errors.As(err, &remote) && remote.Message != "" {
		message = service + ": " + remote.Message
	}
	if acceptedID != "" {
		message = "сдача сохранена, но результат проверки не получен. " + message
	}
	api.JSON(w, status, api.Error{Message: message, SubmissionID: acceptedID})
}
