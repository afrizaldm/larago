package logger

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testEntry(at time.Time) Entry {
	return Entry{
		Method:    "GET",
		Path:      "/api/ping",
		Status:    200,
		Latency:   42 * time.Millisecond,
		RequestID: "req-log",
		Time:      at,
	}
}

func TestNewOutputRejectsUnknownChannel(t *testing.T) {
	if _, err := NewOutput("bogus", &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for unknown channel")
	}
}

func TestNoneChannelWritesNothing(t *testing.T) {
	var stdout bytes.Buffer
	output, err := NewOutput(ChannelNone, &stdout)
	if err != nil {
		t.Fatal(err)
	}
	output.SetRoot(t.TempDir())

	if err := output.LogRequest(testEntry(time.Now())); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("channel none wrote stdout: %q", stdout.String())
	}
	if entries, _ := os.ReadDir(output.root); len(entries) != 0 {
		t.Fatalf("channel none created files: %v", entries)
	}
}

func TestStdoutChannelWritesOneJSONLine(t *testing.T) {
	var stdout bytes.Buffer
	output, err := NewOutput(ChannelStdout, &stdout)
	if err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC)
	if err := output.LogRequest(testEntry(at)); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected one line, got %d: %q", len(lines), stdout.String())
	}

	var entry map[string]interface{}
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("expected JSON line, got %q: %v", lines[0], err)
	}

	want := map[string]interface{}{
		"level":      "info",
		"method":     "GET",
		"path":       "/api/ping",
		"status":     float64(200),
		"latency_ms": float64(42),
		"request_id": "req-log",
	}
	for key, value := range want {
		if entry[key] != value {
			t.Fatalf("%s = %v, want %v (line %s)", key, entry[key], value, lines[0])
		}
	}

	if _, err := time.Parse(time.RFC3339, entry["time"].(string)); err != nil {
		t.Fatalf("time is not RFC3339: %v", entry["time"])
	}
}

func TestFileChannelWritesDailyFileAndRollsOver(t *testing.T) {
	var stdout bytes.Buffer
	output, err := NewOutput(ChannelFile, &stdout)
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	output.SetRoot(root)
	t.Cleanup(func() { _ = output.Close() })

	first := time.Date(2026, 12, 6, 23, 59, 0, 0, time.UTC)
	output.now = func() time.Time { return first }
	if err := output.LogRequest(testEntry(first)); err != nil {
		t.Fatal(err)
	}

	name := filepath.Join(root, "2026-12", "06.txt")
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("expected daily file %s: %v", name, err)
	}
	if !strings.HasPrefix(string(content), "2026-12-06 23:59:00.000: GET /api/ping 200 42ms req-log") {
		t.Fatalf("unexpected file format: %q", content)
	}

	// Date rollover: a new file is opened and the old file is closed.
	second := first.Add(2 * time.Minute)
	output.now = func() time.Time { return second }
	if err := output.LogRequest(testEntry(second)); err != nil {
		t.Fatal(err)
	}

	next, err := os.ReadFile(filepath.Join(root, "2026-12", "07.txt"))
	if err != nil {
		t.Fatalf("expected rolled file: %v", err)
	}
	if !strings.HasPrefix(string(next), "2026-12-07 00:01:00.000:") {
		t.Fatalf("unexpected rolled file format: %q", next)
	}

	// The second line on the new date does not add to the old file.
	content, err = os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(content), "\n"); got != 1 {
		t.Fatalf("old file should keep one line, got %d", got)
	}
}

func TestWriteErrorAlwaysGoesToErrorWriter(t *testing.T) {
	previous := ErrorWriter
	buffer := &bytes.Buffer{}
	ErrorWriter = buffer
	t.Cleanup(func() { ErrorWriter = previous })

	if err := WriteError("req-err", "boom", []byte("stack-line")); err != nil {
		t.Fatal(err)
	}

	line := strings.TrimSpace(buffer.String())
	var entry map[string]string
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("expected JSON line, got %q: %v", line, err)
	}
	if entry["level"] != "error" || entry["request_id"] != "req-err" || entry["error"] != "boom" || entry["stack"] != "stack-line" {
		t.Fatalf("unexpected error entry: %#v", entry)
	}
}
