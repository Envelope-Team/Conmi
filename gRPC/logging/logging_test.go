package logging

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestWriteReadDelete(t *testing.T) {
	if err := Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	WriteLog(errors.New("first"), "test")
	WriteLog(errors.New("second"), "test")
	WriteLog(nil, "ignored")

	path := Path(time.Now().UTC())
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("log file mode %v, want 0600", info.Mode().Perm())
	}
	logs, err := ReadLogs(path)
	if err != nil || len(logs) != 2 || logs[0].Message != "first" {
		t.Fatalf("read: %v %+v", err, logs)
	}
	if err := DeleteLog(path, 0); err != nil {
		t.Fatal(err)
	}
	logs, _ = ReadLogs(path)
	if len(logs) != 1 || logs[0].Message != "second" {
		t.Fatalf("after delete: %+v", logs)
	}
}
