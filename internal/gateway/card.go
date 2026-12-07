package gateway

import (
	"bytes"
	_ "embed"
	"html/template"
	"log"
	"net/http"

	"kpo-vyshbuild/internal/api"
)

//go:embed report.html
var cardHTML string

var reportCard = template.Must(template.New("report").Parse(cardHTML))

func (h Handler) card(w http.ResponseWriter, r *http.Request) {
	result, ok := h.findResult(w, r)
	if !ok {
		return
	}
	renderHTML(w, reportCard, newReportView(result))
}

type reportView struct {
	Result
	Time  string
	Label string
	Class string
}

func newReportView(result Result) reportView {
	view := reportView{Result: result, Time: result.SubmittedAt.Format("02.01.2006 15:04:05 MST")}
	switch {
	case result.Success == nil:
		view.Label, view.Class = "Отчёта пока нет", "pending"
	case *result.Success:
		view.Label, view.Class = "Проверка пройдена", "passed"
	default:
		view.Label, view.Class = "Проверка не пройдена", "failed"
	}
	return view
}

func renderHTML(w http.ResponseWriter, tmpl *template.Template, data any) {
	var page bytes.Buffer
	if err := tmpl.Execute(&page, data); err != nil {
		log.Printf("построить страницу: %v", err)
		api.Fail(w, http.StatusInternalServerError, "не удалось построить страницу")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(page.Bytes())
}
