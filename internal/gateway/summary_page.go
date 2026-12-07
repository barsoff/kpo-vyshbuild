package gateway

import (
	_ "embed"
	"html/template"
	"net/http"
)

//go:embed summary.html
var summaryHTML string

var summaryTemplate = template.Must(template.New("summary").Parse(summaryHTML))

func (h Handler) summaryPage(w http.ResponseWriter, r *http.Request) {
	results, ok := h.results(w, r)
	if !ok {
		return
	}
	view := struct {
		Assignment string
		Rows       []reportView
		Passed     int
		Failed     int
		Pending    int
	}{
		Assignment: r.PathValue("assignment"),
		Rows:       make([]reportView, 0, len(results)),
	}
	for _, result := range results {
		view.Rows = append(view.Rows, newReportView(result))
		switch {
		case result.Success == nil:
			view.Pending++
		case *result.Success:
			view.Passed++
		default:
			view.Failed++
		}
	}
	renderHTML(w, summaryTemplate, view)
}
