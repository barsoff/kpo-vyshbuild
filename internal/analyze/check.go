package analyze

import (
	"archive/zip"
	"bytes"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"strings"

	"kpo-vyshbuild/internal/api"
)

const (
	maxZIPEntries   = 1000
	maxExpandedSize = 32 << 20
)

func Check(filename string, data []byte) (bool, string) {
	if len(data) == 0 {
		return false, "Файл пуст"
	}
	switch strings.ToLower(path.Ext(filename)) {
	case ".go":
		if err := checkGo(filename, data); err != nil {
			return false, err.Error()
		}
		return true, "Синтаксис файла Go корректен"
	case ".zip":
		count, err := checkZIP(data)
		if err != nil {
			return false, err.Error()
		}
		return true, fmt.Sprintf("Найден go.mod. Файлов Go проверено: %d", count)
	default:
		return false, "Поддерживаются только файлы .go и .zip"
	}
}

func checkGo(filename string, data []byte) error {
	_, err := parser.ParseFile(token.NewFileSet(), filename, data, parser.SkipObjectResolution)
	if list, ok := err.(scanner.ErrorList); ok && len(list) > 0 {
		return fmt.Errorf("%s:%d:%d: ошибка синтаксиса (%s)", filename, list[0].Pos.Line, list[0].Pos.Column, list[0].Msg)
	}
	return err
}

func checkZIP(data []byte) (int, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, fmt.Errorf("не удалось открыть ZIP: %w", err)
	}
	if len(archive.File) > maxZIPEntries {
		return 0, fmt.Errorf("в ZIP больше %d записей", maxZIPEntries)
	}

	modules := make(map[string]bool)
	for _, file := range archive.File {
		if file.FileInfo().Mode().IsRegular() && path.Base(file.Name) == "go.mod" {
			modules[path.Dir(file.Name)] = true
		}
	}
	if len(modules) == 0 {
		return 0, fmt.Errorf("в ZIP не найден go.mod")
	}

	remaining := int64(maxExpandedSize)
	checked := 0
	for _, file := range archive.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if !file.FileInfo().Mode().IsRegular() {
			return 0, fmt.Errorf("%s: ожидается обычный файл", file.Name)
		}
		if file.UncompressedSize64 > uint64(remaining) {
			return 0, fmt.Errorf("%s: содержимое ZIP превышает 32 МиБ", file.Name)
		}
		reader, err := file.Open()
		if err != nil {
			return 0, fmt.Errorf("%s: не удалось открыть запись ZIP: %w", file.Name, err)
		}
		source, err := api.ReadLimited(reader, remaining)
		reader.Close()
		if err != nil {
			return 0, fmt.Errorf("%s: не удалось прочитать запись ZIP: %w", file.Name, err)
		}
		remaining -= int64(len(source))
		if strings.EqualFold(path.Ext(file.Name), ".go") && insideModule(file.Name, modules) {
			if err := checkGo(file.Name, source); err != nil {
				return 0, err
			}
			checked++
		}
	}
	if checked == 0 {
		return 0, fmt.Errorf("в каталоге go.mod и его подкаталогах нет файлов .go")
	}
	return checked, nil
}

func insideModule(filename string, modules map[string]bool) bool {
	for dir := path.Dir(filename); ; dir = path.Dir(dir) {
		if modules[dir] {
			return true
		}
		if dir == "." || dir == "/" {
			return false
		}
	}
}
