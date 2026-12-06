// Package logging пишет ошибки сервера в JSONL-файлы по дням.
//
// Что было не так: CreateLogFile создавал файл в logging/logs, а WriteLog
// писал в файл с тем же именем в текущей папке без O_CREATE. Запись всегда
// падала, а после неё в любом случае печаталось «Ошибка записи ошибки в логи».
// Файлы были доступны на чтение всем пользователям системы (0644).
package logging

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Log struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
}

var (
	mu  sync.Mutex
	dir = "logs"
)

// Init задаёт папку логов и создаёт её (только для владельца).
// Пустая строка — папка logs в текущем каталоге.
func Init(logDir string) error {
	mu.Lock()
	defer mu.Unlock()
	if logDir != "" {
		dir = logDir
	}
	return os.MkdirAll(dir, 0o700)
}

// Path возвращает путь к файлу логов за день t.
func Path(t time.Time) string {
	mu.Lock()
	defer mu.Unlock()
	return pathLocked(t)
}

func pathLocked(t time.Time) string {
	return filepath.Join(dir, t.Format("2006-01-02")+"-logs.jsonl")
}

// AddLog добавляет запись в JSONL-файл (создаёт его при необходимости).
func AddLog(filePath string, logEntry Log) error {
	if logEntry.Timestamp.IsZero() {
		logEntry.Timestamp = time.Now().UTC()
	}
	data, err := json.Marshal(logEntry)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// WriteLog записывает ошибку err с описанием kind в файл за текущий день и
// дублирует её в стандартный лог процесса.
func WriteLog(err error, kind string) {
	if err == nil {
		return
	}
	log.Printf("%s: %v", kind, err)
	now := time.Now().UTC()
	mu.Lock()
	defer mu.Unlock()
	if werr := AddLog(pathLocked(now), Log{Timestamp: now, Type: kind, Message: err.Error()}); werr != nil {
		log.Printf("не удалось записать лог в файл: %v", werr)
	}
}

// ReadLogs читает все записи из JSONL.
func ReadLogs(filePath string) ([]Log, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var logs []Log
	scanner := bufio.NewScanner(file)
	// Увеличиваем максимальный размер одной строки до 10 МБ.
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		var logEntry Log
		if err := json.Unmarshal(scanner.Bytes(), &logEntry); err != nil {
			return nil, fmt.Errorf("ошибка чтения строки %d: %w", lineNumber, err)
		}
		logs = append(logs, logEntry)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

// DeleteLog удаляет запись по её порядковому номеру (с 0).
func DeleteLog(filePath string, index int) error {
	mu.Lock()
	defer mu.Unlock()
	logs, err := ReadLogs(filePath)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(logs) {
		return fmt.Errorf("лог с индексом %d не найден", index)
	}
	logs = append(logs[:index], logs[index+1:]...)

	tempFile, err := os.CreateTemp(filepath.Dir(filePath), "logs-*.tmp")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)

	writer := bufio.NewWriter(tempFile)
	for _, logEntry := range logs {
		data, err := json.Marshal(logEntry)
		if err != nil {
			tempFile.Close()
			return err
		}
		if _, err := writer.Write(append(data, '\n')); err != nil {
			tempFile.Close()
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		tempFile.Close()
		return err
	}
	if err := tempFile.Sync(); err != nil {
		tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, filePath)
}
