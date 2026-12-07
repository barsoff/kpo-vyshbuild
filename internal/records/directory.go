package records

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Directory[T any] struct {
	path string
}

func Open[T any](path string) (Directory[T], error) {
	return Directory[T]{path: path}, os.MkdirAll(path, 0750)
}

func (d Directory[T]) Get(id string) (T, error) {
	var value T
	data, err := os.ReadFile(filepath.Join(d.path, id+".json"))
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(data, &value)
	return value, err
}

func (d Directory[T]) All() ([]T, error) {
	entries, err := os.ReadDir(d.path)
	if err != nil {
		return nil, err
	}
	values := make([]T, 0, len(entries))
	for _, entry := range entries {
		id, found := strings.CutSuffix(entry.Name(), ".json")
		if !found || entry.IsDir() {
			continue
		}
		value, err := d.Get(id)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (d Directory[T]) Save(id string, value T) error {
	file, err := os.CreateTemp(d.path, ".record-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	writeErr := json.NewEncoder(file).Encode(value)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	// подменяем файл только после записи целого документа
	return os.Rename(file.Name(), filepath.Join(d.path, id+".json"))
}
