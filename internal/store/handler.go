package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"kpo-vyshbuild/internal/api"
	"kpo-vyshbuild/internal/records"
)

type Handler struct {
	submissions records.Directory[api.Submission]
	objects     objectStorage
}

type objectStorage interface {
	Save(ctx context.Context, id string, data []byte) error
	Read(ctx context.Context, id string) ([]byte, error)
}

func Routes(submissions records.Directory[api.Submission], objects objectStorage) http.Handler {
	h := Handler{submissions: submissions, objects: objects}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", h.create)
	mux.HandleFunc("GET /submissions", h.list)
	mux.HandleFunc("GET /submissions/{id}", h.get)
	mux.HandleFunc("GET /submissions/{id}/file", h.download)
	return mux
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, api.MaxUploadSize)
	if err := r.ParseMultipartForm(api.MaxUploadSize); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			api.Fail(w, http.StatusRequestEntityTooLarge, "запрос превышает 9 МиБ")
			return
		}
		api.Fail(w, http.StatusBadRequest, "ожидается форма multipart/form-data")
		return
	}
	defer r.MultipartForm.RemoveAll()

	var submission api.Submission
	for name, target := range map[string]*string{"student": &submission.Student, "assignment": &submission.Assignment} {
		values := r.MultipartForm.Value[name]
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" || len(values[0]) > 200 {
			api.Fail(w, http.StatusBadRequest, "укажите поле "+name+" один раз (до 200 байт)")
			return
		}
		*target = strings.TrimSpace(values[0])
	}
	if len(r.MultipartForm.File["file"]) != 1 {
		api.Fail(w, http.StatusBadRequest, "приложите один файл в поле file")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		api.Fail(w, http.StatusBadRequest, "не удалось прочитать поле file")
		return
	}
	defer file.Close()
	if header.Size > api.MaxFileSize {
		api.Fail(w, http.StatusRequestEntityTooLarge, "файл превышает 8 МиБ")
		return
	}
	data, err := api.ReadLimited(file, api.MaxFileSize)
	if err != nil {
		api.Fail(w, http.StatusBadRequest, "не удалось прочитать файл")
		return
	}

	var randomID [16]byte
	rand.Read(randomID[:])
	submission.ID = hex.EncodeToString(randomID[:])
	submission.Filename = header.Filename
	submission.FileURL = "/submissions/" + submission.ID + "/file"
	if err := h.objects.Save(r.Context(), submission.ID, data); err != nil {
		log.Printf("сохранить файл %s: %v", submission.ID, err)
		api.Fail(w, http.StatusServiceUnavailable, "не удалось сохранить файл в хранилище S3")
		return
	}
	submission.SubmittedAt = time.Now().UTC()
	if err := h.submissions.Save(submission.ID, submission); err != nil {
		log.Printf("зарегистрировать сдачу %s: %v", submission.ID, err)
		api.Fail(w, http.StatusInternalServerError, "не удалось зарегистрировать сдачу")
		return
	}
	api.JSON(w, http.StatusCreated, submission)
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	submissions, err := h.submissions.All()
	if err != nil {
		log.Printf("прочитать сдачи: %v", err)
		api.Fail(w, http.StatusInternalServerError, "не удалось прочитать список сдач")
		return
	}
	api.JSON(w, http.StatusOK, submissions)
}

func (h Handler) get(w http.ResponseWriter, r *http.Request) {
	if submission, ok := h.find(w, r.PathValue("id")); ok {
		api.JSON(w, http.StatusOK, submission)
	}
}

func (h Handler) download(w http.ResponseWriter, r *http.Request) {
	submission, ok := h.find(w, r.PathValue("id"))
	if !ok {
		return
	}
	data, err := h.objects.Read(r.Context(), submission.ID)
	if err != nil {
		log.Printf("прочитать файл %s: %v", submission.ID, err)
		api.Fail(w, http.StatusServiceUnavailable, "не удалось получить файл из хранилища S3")
		return
	}
	api.Download(w, submission.Filename, data)
}

func (h Handler) find(w http.ResponseWriter, id string) (api.Submission, bool) {
	if !api.ValidID(id) {
		api.Fail(w, http.StatusBadRequest, "некорректный ID сдачи")
		return api.Submission{}, false
	}
	submission, err := h.submissions.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		api.Fail(w, http.StatusNotFound, "сдача не найдена")
		return api.Submission{}, false
	}
	if err != nil {
		log.Printf("прочитать сдачу %s: %v", id, err)
		api.Fail(w, http.StatusInternalServerError, "не удалось прочитать сдачу")
		return api.Submission{}, false
	}
	return submission, true
}
