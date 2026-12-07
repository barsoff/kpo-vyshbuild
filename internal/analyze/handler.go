package analyze

import (
	"errors"
	"log"
	"net/http"
	"os"

	"kpo-vyshbuild/internal/api"
	"kpo-vyshbuild/internal/records"
)

type Handler struct {
	reports  records.Directory[api.Report]
	storeURL string
	client   *http.Client
}

func Routes(reports records.Directory[api.Report], storeURL string, client *http.Client) http.Handler {
	h := Handler{reports: reports, storeURL: storeURL, client: client}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reports/{id}", h.build)
	mux.HandleFunc("GET /reports/{id}", h.get)
	mux.HandleFunc("GET /reports", h.list)
	return mux
}

func (h Handler) build(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID(id) {
		api.Fail(w, http.StatusBadRequest, "некорректный ID сдачи")
		return
	}
	report, err := h.reports.Get(id)
	if err == nil {
		api.JSON(w, http.StatusOK, report)
		return
	}
	if !errors.Is(err, os.ErrNotExist) {
		h.readError(w, err)
		return
	}

	url := h.storeURL + "/submissions/" + id
	var submission api.Submission
	err = api.ReadJSON(r.Context(), h.client, http.MethodGet, url, "", nil, &submission)
	if api.HasStatus(err, http.StatusNotFound) {
		api.Fail(w, http.StatusNotFound, "сдача не найдена в Store")
		return
	}
	if err != nil {
		log.Printf("получить сдачу %s из Store: %v", id, err)
		api.Fail(w, http.StatusBadGateway, "не удалось получить сведения о сдаче из Store")
		return
	}
	data, err := api.ReadFile(r.Context(), h.client, url+"/file")
	if err != nil {
		log.Printf("получить файл %s из Store: %v", id, err)
		api.Fail(w, http.StatusBadGateway, "не удалось получить исходник из Store")
		return
	}
	success, details := Check(submission.Filename, data)
	report = api.Report{SubmissionID: id, Status: api.Completed, Success: success, Details: details}
	if err := h.reports.Save(id, report); err != nil {
		log.Printf("сохранить отчёт %s: %v", id, err)
		api.Fail(w, http.StatusInternalServerError, "не удалось сохранить отчёт")
		return
	}
	api.JSON(w, http.StatusOK, report)
}

func (h Handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID(id) {
		api.Fail(w, http.StatusBadRequest, "некорректный ID сдачи")
		return
	}
	report, err := h.reports.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		api.Fail(w, http.StatusNotFound, "отчёта пока нет")
		return
	}
	if err != nil {
		h.readError(w, err)
		return
	}
	api.JSON(w, http.StatusOK, report)
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	reports, err := h.reports.All()
	if err != nil {
		h.readError(w, err)
		return
	}
	api.JSON(w, http.StatusOK, reports)
}

func (h Handler) readError(w http.ResponseWriter, err error) {
	log.Printf("прочитать отчёты: %v", err)
	api.Fail(w, http.StatusInternalServerError, "не удалось прочитать отчёты")
}
