package logging

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"slices"
    "strings"

	"Server/cryptowallet/bitcoinmonitor"
)

type Log struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
}

// CreateLogFile создаёт файл логов, если его ещё нет.
// Возвращает путь к файлу.
func CreateLogFile() (string, error) {
	dir:="logging/logs"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	filename := time.Now().Format("2006-01-02") + "-logs.jsonl"
	path := filepath.Join(dir, filename)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}

	if err := file.Close(); err != nil {
		return "", err
	}

	return path, nil
}

// AddLog добавляет новую запись в JSONL.
func AddLog(filePath string, logEntry Log) error {
	file, err := os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	// Если дата не указана, устанавливаем текущее время.
	if logEntry.Timestamp.IsZero() {
		logEntry.Timestamp = time.Now().UTC()
	}

	data, err := json.Marshal(logEntry)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(file, string(data))
	return err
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

// DeleteLog удаляет запись по её порядковому номеру.
// Нумерация начинается с 0.
func DeleteLog(filePath string, index int) error {
	logs, err := ReadLogs(filePath)
	if err != nil {
		return err
	}

	if index < 0 || index >= len(logs) {
		return fmt.Errorf("лог с индексом %d не найден", index)
	}

	// Удаляем запись из среза.
	logs = append(logs[:index], logs[index+1:]...)

	dir := filepath.Dir(filePath)

	tempFile, err := os.CreateTemp(dir, "logs-*.tmp")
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

		if _, err := writer.Write(data); err != nil {
			tempFile.Close()
			return err
		}

		if err := writer.WriteByte('\n'); err != nil {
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

	// Заменяем исходный файл временным.
	if err := os.Rename(tempPath, filePath); err != nil {
		return err
	}

	return nil
}
//Функция для составления лога и сохранения в jsonl файле
func WriteLog(logErr error,TypeErr string){
	now := time.Now()
	//fmt.Println(now.Format("02.01.2006 15:04:05"),"/",TypeErr,"/",logErr.Error())
	filename := time.Now().Format("2006-01-02") + "-logs.jsonl"
	logEntry:=Log{
		Timestamp: now,
		Type: TypeErr,
		Message: logErr.Error(),
	}
	err:=AddLog(filename,logEntry)
	if err !=nil{
		fmt.Println(err)
	}
	fmt.Println(now.Format("02.01.2006 15:04:05"),"/","Ошибка записи ошибки в логи")
}
//Выводим логи заказов в терминал
func WriteScanLog(p []bitcoinmonitor.Payment, q *[]bitcoinmonitor.WatchedAddress,prevLines int)int {
	// 1. Возвращаем курсор на начало прошлого блока и стираем всё ниже него
	if prevLines > 0 {
		// \033[%dF — поднять курсор на prevLines вверх и поставить в начало строки
		// \033[J  — очистить экран от курсора до самого низа
		fmt.Printf("\033[%dF\033[J", prevLines)
	}

	if len(p) == 0 {
		fmt.Println("Входящих транзакций нет")
		prevLines = 1
		return prevLines
	}

	var sb strings.Builder
	linesCount := 0

	// 2. Идем с конца в начало (обратный цикл), чтобы удаление через slices.Delete
	// не ломало индексы оставшихся элементов
	for i := len(p) - 1; i >= 0; i-- {
		// Формируем строку (можно также собрать в обратном порядке, если важен порядок вывода)
		line := fmt.Sprintf("ID заказа: %v | Статус заказа: %v\n", p[i].OrderID, p[i].Status)
		sb.WriteString(line)
		linesCount++

		if p[i].Status == bitcoinmonitor.StatusReady {
			c := &bitcoinmonitor.Check{
				Sum:        5,
				Addr:       (*q)[i].Address,
				PayСonfirm: false,
			}
			c = bitcoinmonitor.PaymentProcessor(&p[i], c)
			if c.PayСonfirm {
				*q = slices.Delete(*q, i, i+1)
			}
		}
	}

	// 3. Выводим весь обновленный блок одним вызовом и запоминаем число строк
	fmt.Print(sb.String())
	prevLines = linesCount
    return prevLines
}
