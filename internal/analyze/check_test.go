package analyze

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		data     []byte
		success  bool
		details  string
	}{
		{"Go", "main.go", []byte("package main\nfunc main() {}\n"), true, "Синтаксис"},
		{"синтаксис", "main.go", []byte("package main\nfunc {\n"), false, "main.go:2:"},
		{"пустой файл", "main.go", nil, false, "Файл пуст"},
		{"битый ZIP", "project.zip", []byte("не ZIP"), false, "не удалось открыть ZIP"},
		{"проект с верхней папкой", "project.zip", zipFiles(t, map[string]string{
			"project/go.mod":      "module example.com/project\n",
			"project/cmd/main.go": "package main\nfunc main() {}\n",
		}), true, "Файлов Go проверено: 1"},
		{"синтаксис внутри ZIP", "project.zip", zipFiles(t, map[string]string{
			"go.mod":        "module example.com/project\n",
			"src/broken.go": "package src\nfunc {\n",
		}), false, "src/broken.go:2:"},
		{"ZIP без go.mod", "project.zip", zipFiles(t, map[string]string{"main.go": "package main"}), false, "не найден go.mod"},
		{"модуль без Go", "project.zip", zipFiles(t, map[string]string{
			"project/go.mod": "module example.com/project\n",
			"other/main.go":  "package main",
		}), false, "нет файлов .go"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			success, details := Check(tt.filename, tt.data)
			if success != tt.success || !strings.Contains(details, tt.details) {
				t.Fatalf("получили (%v, %q), ожидали (%v, текст с %q)", success, details, tt.success, tt.details)
			}
		})
	}
}

func zipFiles(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
