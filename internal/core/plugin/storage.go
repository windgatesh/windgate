package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/windgatesh/windgate/internal/core/config"
)

const (
	storageFile = "storage.json"
	journalFile = "log.txt"
	folderPerm  = 0o700
	filePerm    = 0o600
	maxStorage  = 1 << 20
	maxJournal  = 256 << 10
	journalTime = "2006-01-02 15:04:05 "
)

var errStorageFull = errors.New("the plugin's storage is full")

type storage struct {
	folder string
	values map[string]any
	err    error
}

func openStorage(folder string) *storage {
	store := &storage{folder: folder, values: map[string]any{}}
	data, err := os.ReadFile(filepath.Join(folder, storageFile))

	if errors.Is(err, os.ErrNotExist) {
		return store
	}

	if err == nil {
		err = json.Unmarshal(data, &store.values)
	}

	if err != nil {
		store.err = fmt.Errorf("plugin: read storage: %w", err)
	}

	if store.values == nil {
		store.values = map[string]any{}
	}

	return store
}

func (store *storage) get(key string) (any, error) {
	return store.values[key], store.err
}

func (store *storage) set(key string, value any) error {
	if store.err != nil {
		return store.err
	}

	before, had := store.values[key]
	store.values[key] = value

	if value == nil {
		delete(store.values, key)
	}

	err := store.save()

	if err == nil {
		return nil
	}

	delete(store.values, key)

	if had {
		store.values[key] = before
	}

	return err
}

func (store *storage) save() error {
	data, err := json.Marshal(store.values)

	if err != nil {
		return fmt.Errorf("plugin: encode storage: %w", err)
	}

	if len(data) > maxStorage {
		return errStorageFull
	}

	if err := os.MkdirAll(store.folder, folderPerm); err != nil {
		return fmt.Errorf("plugin: create storage: %w", err)
	}

	if err := config.WriteAtomic(filepath.Join(store.folder, storageFile), data); err != nil {
		return fmt.Errorf("plugin: save storage: %w", err)
	}

	return nil
}

type journal struct {
	file *os.File
	size int
}

func openJournal(folder string) *journal {
	if os.MkdirAll(folder, folderPerm) != nil {
		return &journal{}
	}

	file, err := os.OpenFile(filepath.Join(folder, journalFile), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, filePerm)

	if err != nil {
		return &journal{}
	}

	return &journal{file: file}
}

func (log *journal) write(text string) {
	line := time.Now().Format(journalTime) + text + "\n"

	if log.file == nil || log.size+len(line) > maxJournal {
		return
	}

	written, _ := log.file.WriteString(line)
	log.size += written
}

func (log *journal) close() {
	if log.file != nil {
		log.file.Close()
	}
}
