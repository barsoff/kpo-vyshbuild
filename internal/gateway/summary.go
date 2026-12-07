package gateway

import (
	"net/http"
	"sort"
	"strings"

	"kpo-vyshbuild/internal/api"
)

func (h Handler) summary(w http.ResponseWriter, r *http.Request) {
	if results, ok := h.results(w, r); ok {
		api.JSON(w, http.StatusOK, results)
	}
}

func (h Handler) results(w http.ResponseWriter, r *http.Request) ([]Result, bool) {
	submissions, ok := h.submissions(w, r)
	if !ok {
		return nil, false
	}
	var reports []api.Report
	err := api.ReadJSON(r.Context(), h.analyzeClient, http.MethodGet, h.analyzeURL+"/reports", "", nil, &reports)
	if err != nil {
		replyError(w, "Analyze", "", err)
		return nil, false
	}
	byID := make(map[string]api.Report, len(reports))
	for _, report := range reports {
		byID[report.SubmissionID] = report
	}
	assignment := r.PathValue("assignment")
	results := make([]Result, 0)
	for _, submission := range submissions {
		if assignment == "" || submission.Assignment == assignment {
			results = append(results, resultFor(submission, byID[submission.ID]))
		}
	}
	return results, true
}

func (h Handler) latest(w http.ResponseWriter, r *http.Request) {
	student := strings.TrimSpace(r.URL.Query().Get("student"))
	assignment := strings.TrimSpace(r.URL.Query().Get("assignment"))
	if student == "" || assignment == "" {
		api.Fail(w, http.StatusBadRequest, "укажите student и assignment")
		return
	}
	submissions, ok := h.submissions(w, r)
	if !ok {
		return
	}
	for _, submission := range submissions {
		if submission.Student != student || submission.Assignment != assignment {
			continue
		}
		if result, ok := h.withReport(w, r, submission); ok {
			api.JSON(w, http.StatusOK, result)
		}
		return
	}
	api.Fail(w, http.StatusNotFound, "сдачи студента по этому заданию не найдены")
}

func (h Handler) submissions(w http.ResponseWriter, r *http.Request) ([]api.Submission, bool) {
	var submissions []api.Submission
	err := api.ReadJSON(r.Context(), h.storeClient, http.MethodGet, h.storeURL+"/submissions", "", nil, &submissions)
	if err != nil {
		replyError(w, "Store", "", err)
		return nil, false
	}
	sort.Slice(submissions, func(i, j int) bool {
		if submissions[i].SubmittedAt.Equal(submissions[j].SubmittedAt) {
			return submissions[i].ID > submissions[j].ID
		}
		return submissions[i].SubmittedAt.After(submissions[j].SubmittedAt)
	})
	return submissions, true
}
