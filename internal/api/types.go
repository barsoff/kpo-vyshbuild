package api

import (
	"encoding/hex"
	"time"
)

const (
	MaxFileSize   = 8 << 20
	MaxUploadSize = MaxFileSize + (1 << 20)
	Completed     = "completed"
	NoReport      = "no_report"
)

type Submission struct {
	ID          string    `json:"id"`
	Student     string    `json:"student"`
	Assignment  string    `json:"assignment"`
	SubmittedAt time.Time `json:"submitted_at"`
	Filename    string    `json:"filename"`
	FileURL     string    `json:"file_url"`
}

type Report struct {
	SubmissionID string `json:"submission_id"`
	Status       string `json:"status"`
	Success      bool   `json:"success"`
	Details      string `json:"details"`
}

type Error struct {
	Message      string `json:"error"`
	SubmissionID string `json:"submission_id,omitempty"`
}

func ValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
