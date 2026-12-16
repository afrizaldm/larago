package logger

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Known log channels. Any other value fails boot.
const (
	ChannelStdout = "stdout"
	ChannelFile   = "file"
	ChannelNone   = "none"
)

// DefaultLogRoot stores daily logs in logs/YYYY-MM/DD.txt for the file channel.
const DefaultLogRoot = "logs"

// Entry is one request log line. The stdout channel writes it as a single
// JSON line; the file channel keeps the legacy text format.
type Entry struct {
	Level     string
	Time      time.Time
	Method    string
	Path      string
	Status    int
	Latency   time.Duration
	RequestID string
}

// Output is one writer opened once per channel. The daily file is reopened
// only when the date changes, not opened and closed per request.
type Output struct {
	channel string
	root    string
	stdout  io.Writer
	now     func() time.Time

	mu       sync.Mutex
	file     *os.File
	fileDate string
}

// NewOutput validates the channel and prepares the writer. The file is not opened
// until the first line is written.
func NewOutput(channel string, stdout io.Writer) (*Output, error) {
	switch channel {
	case ChannelStdout, ChannelFile, ChannelNone:
	default:
		return nil, fmt.Errorf("logger: unknown LOG_CHANNEL %q (want stdout|file|none)", channel)
	}
	if stdout == nil {
		stdout = os.Stdout
	}

	return &Output{
		channel: channel,
		root:    DefaultLogRoot,
		stdout:  stdout,
		now:     time.Now,
	}, nil
}

func (o *Output) Channel() string {
	return o.channel
}

// SetRoot changes the daily log folder; used by tests so they do not write to the repo.
func (o *Output) SetRoot(root string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.root = root
}

// LogRequest writes one request log line. The none channel writes nothing.
func (o *Output) LogRequest(entry Entry) error {
	if o.channel == ChannelNone {
		return nil
	}
	if entry.Time.IsZero() {
		entry.Time = o.now()
	}
	if entry.Level == "" {
		entry.Level = "info"
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	if o.channel == ChannelStdout {
		return o.writeStdout(entry)
	}

	line := fmt.Sprintf("%s %s %d %s %s",
		entry.Method,
		entry.Path,
		entry.Status,
		entry.Latency.String(),
		entry.RequestID,
	)
	return o.writeFile(entry.Time, line)
}

// Write writes one text description using the active channel. Kept from the
// old API; the request middleware uses LogRequest.
func (o *Output) Write(description string) error {
	if o.channel == ChannelNone {
		return nil
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	if o.channel == ChannelStdout {
		_, err := fmt.Fprintln(o.stdout, description)
		return err
	}
	return o.writeFile(o.now(), description)
}

func (o *Output) writeStdout(entry Entry) error {
	payload := map[string]interface{}{
		"level":      entry.Level,
		"time":       entry.Time.Format(time.RFC3339),
		"method":     entry.Method,
		"path":       entry.Path,
		"status":     entry.Status,
		"latency_ms": entry.Latency.Milliseconds(),
		"request_id": entry.RequestID,
	}
	line, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(o.stdout, string(line))
	return err
}

// writeFile writes the legacy format: "2006-01-02 15:04:05.000: description".
// The caller already holds o.mu.
func (o *Output) writeFile(at time.Time, description string) error {
	date := at.Format("2006-01-02")
	if o.file == nil || o.fileDate != date {
		if err := o.openFile(at); err != nil {
			return err
		}
	}

	_, err := fmt.Fprintf(o.file, "%s: %s\n", at.Format("2006-01-02 15:04:05.000"), description)
	return err
}

// openFile opens (or reopens) the daily file logs/YYYY-MM/DD.txt.
// The caller already holds o.mu.
func (o *Output) openFile(at time.Time) error {
	if o.file != nil {
		_ = o.file.Close()
		o.file = nil
	}

	dir := filepath.Join(o.root, at.Format("2006-01"))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	name := filepath.Join(dir, at.Format("02")+".txt")
	file, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}

	o.file = file
	o.fileDate = at.Format("2006-01-02")
	return nil
}

// Close closes the daily file when it is open.
func (o *Output) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.file == nil {
		return nil
	}
	err := o.file.Close()
	o.file = nil
	o.fileDate = ""
	return err
}

var current *Output

// Open opens the active log channel once at boot. An unknown channel is an error.
func Open(channel string) error {
	output, err := NewOutput(channel, os.Stdout)
	if err != nil {
		return err
	}
	if current != nil {
		_ = current.Close()
	}
	current = output
	return nil
}

// Current returns the active output, nil when boot has not opened the logger.
func Current() *Output {
	return current
}

// LogRequest writes through the active output; safe to call before the logger is opened.
func LogRequest(entry Entry) error {
	if current == nil {
		return nil
	}
	return current.LogRequest(entry)
}

// Write forwards to the active output; safe to call before the logger is opened.
func Write(description string) error {
	if current == nil {
		return nil
	}
	return current.Write(description)
}

// Reset closes and releases the active output, for tests.
func Reset() {
	if current != nil {
		_ = current.Close()
	}
	current = nil
}

// ErrorWriter receives Recovery error lines. Always stderr, including when
// LOG_CHANNEL=none; replaceable in tests.
var ErrorWriter io.Writer = os.Stderr

var errorMu sync.Mutex

// WriteError writes one JSON line with level=error to ErrorWriter.
func WriteError(requestID string, message string, stack []byte) error {
	payload := map[string]interface{}{
		"level":      "error",
		"time":       time.Now().Format(time.RFC3339),
		"request_id": requestID,
		"error":      message,
		"stack":      string(stack),
	}

	line, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	errorMu.Lock()
	defer errorMu.Unlock()

	_, err = fmt.Fprintln(ErrorWriter, string(line))
	return err
}

// EnsureLogsFolder creates the log folder when it does not exist.
func EnsureLogsFolder(folderName string) error {
	return os.MkdirAll(folderName, 0755)
}
