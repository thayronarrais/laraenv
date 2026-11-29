// Package applicationcontext reads bounded local diagnostic evidence. It never
// boots a Laravel application, executes its code or installs dependencies.
package applicationcontext

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

const evidenceLimit = 256 << 10

type LogEntry struct {
	Time        string        `json:"time,omitempty"`
	Environment string        `json:"environment,omitempty"`
	Level       string        `json:"level"`
	Message     string        `json:"message"`
	Stack       string        `json:"stack,omitempty"`
	Source      string        `json:"source"`
	Context     *LogJSONValue `json:"context,omitempty"`
	Extra       *LogJSONValue `json:"extra,omitempty"`
}
type Logs struct {
	Directory           string       `json:"directory"`
	ConfiguredDirectory string       `json:"configuredDirectory"`
	Mode                string       `json:"mode"`
	RawLines            []RawLogLine `json:"rawLines,omitempty"`
	Status              string       `json:"status"`
	Message             string       `json:"message,omitempty"`
	Lines               []string     `json:"lines"`
	Entries             []LogEntry   `json:"entries"`
	Errors              []LogEntry   `json:"errors"`
	Sources             []string     `json:"sources"`
	Truncated           bool         `json:"truncated"`
}

type RawLogLine struct {
	Source string `json:"source"`
	Text   string `json:"text"`
}

var logHeader = regexp.MustCompile(`^\[([^\]]{1,64})\] ([A-Za-z0-9_-]{1,64})\.([A-Z]{3,12}): ?(.*)$`)
var dailyLog = regexp.MustCompile(`(?i)^.+-(\d{4}-\d{2}-\d{2})\.log$`)
var secretAssignment = regexp.MustCompile(`(?i)(["']?(?:password|passwd|token|secret|authorization|api[_-]?key|cookie)["']?\s*[:=]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s,;}]+)`)
var bearer = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]+`)

func boundedText(s string, maximum int) string {
	s = strings.ToValidUTF8(s, "�")
	if len(s) > maximum {
		s = strings.ToValidUTF8(s[:maximum], "") + " [truncated]"
	}
	return s
}
func Redact(s string) string {
	s = secretAssignment.ReplaceAllString(s, "${1}[redacted]")
	return bearer.ReplaceAllString(s, "Bearer [redacted]")
}
func readTail(ctx context.Context, root *os.Root, name string, maximum int64) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !st.Mode().IsRegular() {
		return nil, false, errors.New("evidence is not a regular file")
	}
	truncated := st.Size() > maximum
	if truncated {
		if _, err = f.Seek(-maximum, io.SeekEnd); err != nil {
			return nil, false, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, maximum))
	if err != nil {
		return nil, false, err
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if truncated {
		if first := strings.IndexByte(string(data), '\n'); first >= 0 {
			data = data[first+1:]
		}
	}
	return data, truncated, nil
}

func ReadLogs(ctx context.Context, path string, count int) (Logs, error) {
	return ReadLogDirectory(ctx, path, "storage/logs", "", true, count)
}

// ReadLogDirectory confines all reads to a folder within the project. A filename
// restricts discovery (WordPress); otherwise it reads direct *.log children.
func ReadLogDirectory(ctx context.Context, path, directory, filename string, parse bool, count int) (Logs, error) {
	out := Logs{Status: "unavailable", Lines: []string{}, Entries: []LogEntry{}, Errors: []LogEntry{}, Sources: []string{}}
	if !validLogDirectory(directory) || (filename != "" && !validLogFilename(filename)) {
		return out, errors.New("invalid log location")
	}
	out.Directory = directory
	out.Mode = "raw"
	if parse {
		out.Mode = "laravel"
	}
	if count < 0 || count > 500 {
		return out, errors.New("lines must be between 1 and 500")
	}
	if count == 0 {
		count = 100
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return out, err
	}
	defer root.Close()
	logRoot, err := root.OpenRoot(directory)
	if os.IsNotExist(err) {
		out.Message = "No log files found"
		return out, nil
	}
	if err != nil {
		return out, errors.New("Log directory is unavailable or outside the project")
	}
	defer logRoot.Close()
	dir, err := logRoot.Open(".")
	if err != nil {
		return out, errors.New("Log directory is unavailable")
	}
	names, readErr := dir.Readdirnames(4096)
	dir.Close()
	if readErr != nil && readErr != io.EOF {
		return out, readErr
	}
	if len(names) == 4096 {
		out.Truncated = true
	}
	type logFile struct {
		name     string
		modified time.Time
	}
	selected := []logFile{}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if !validLogFilename(name) || (filename != "" && name != filename) {
			continue
		}
		// Resolve metadata through the same confined root used to read the file.
		// Never execute config/logging.php to discover channel paths.
		info, err := logRoot.Stat(name)
		if os.IsNotExist(err) {
			continue // Rotation may remove a file after directory enumeration.
		}
		if err != nil {
			return out, errors.New("Log file is unavailable or outside the log directory")
		}
		if !info.Mode().IsRegular() {
			continue
		}
		selected = append(selected, logFile{name: name, modified: info.ModTime()})
	}
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].modified.Equal(selected[j].modified) {
			return selected[i].name > selected[j].name
		}
		return selected[i].modified.After(selected[j].modified)
	})
	if len(selected) > 8 {
		selected = selected[:8]
		out.Truncated = true
	}
	type logLine struct{ time, text, source string }
	mergedLines := []logLine{}
	for _, file := range selected {
		name := file.name
		data, cut, err := readTail(ctx, logRoot, name, evidenceLimit/4)
		if err != nil {
			return out, errors.New("Log file is unavailable or outside the log directory")
		}
		out.Truncated = out.Truncated || cut
		out.Sources = append(out.Sources, name)
		var header []string
		var body strings.Builder
		incomplete := false
		stamp := file.modified.UTC().Format("2006-01-02 15:04:05")
		if match := dailyLog.FindStringSubmatch(name); match != nil {
			if _, err := time.Parse("2006-01-02", match[1]); err == nil {
				stamp = match[1] + " 00:00:00"
			}
		}
		flush := func() {
			if header == nil {
				return
			}
			message, stack, ctx, extra, safeBody := parseLogBody(body.String(), incomplete)
			if ctx == nil {
				first, rest, _ := strings.Cut(body.String(), "\n")
				out.Truncated = out.Truncated || len(Redact(first)) > 8192 || len(Redact(rest)) > 8192
			}
			out.Entries = append(out.Entries, LogEntry{Time: header[1], Environment: header[2], Level: header[3], Message: message, Stack: stack, Source: name, Context: ctx, Extra: extra})
			// Parsed JSON is reconstructed from redacted values, so the raw-lines
			// API cannot bypass masking via escaped keys, quotes or nested values.
			safeRecord := "[" + header[1] + "] " + header[2] + "." + header[3] + ": " + safeBody
			for _, line := range strings.Split(safeRecord, "\n") {
				if line == "" {
					continue
				}
				if len(line) > 8192 {
					out.Truncated = true
				}
				mergedLines = append(mergedLines, logLine{time: header[1], text: boundedText(line, 8192), source: name})
			}
		}
		appendBody := func(text string) {
			remaining := logRecordLimit - body.Len()
			if len(text) > remaining {
				body.WriteString(text[:remaining])
				incomplete = true
				out.Truncated = true
			} else {
				body.WriteString(text)
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			line = strings.TrimSuffix(line, "\r")
			if match := logHeader.FindStringSubmatch(line); parse && match != nil {
				flush()
				stamp = match[1]
				header = match
				body.Reset()
				incomplete = false
				appendBody(match[4])
			} else if header != nil {
				appendBody("\n" + line)
			} else if line != "" {
				if len(line) > 8192 {
					out.Truncated = true
				}
				mergedLines = append(mergedLines, logLine{time: stamp, text: boundedText(Redact(line), 8192), source: name})
			}
		}
		flush()
	}
	if len(selected) == 0 {
		out.Message = "No log files found"
		return out, nil
	}
	out.Status = "available"
	sort.SliceStable(mergedLines, func(i, j int) bool { return mergedLines[i].time < mergedLines[j].time })
	for _, line := range mergedLines {
		out.Lines = append(out.Lines, line.text)
	}
	sort.SliceStable(out.Entries, func(i, j int) bool { return out.Entries[i].Time < out.Entries[j].Time })
	if len(out.Entries) > count {
		out.Entries = out.Entries[len(out.Entries)-count:]
		out.Truncated = true
	}
	budget := evidenceLimit / 2
	for i := len(out.Entries) - 1; i >= 0; i-- {
		encoded, _ := json.Marshal(out.Entries[i])
		size := len(encoded)
		if size > budget {
			out.Entries = out.Entries[i+1:]
			out.Truncated = true
			break
		}
		budget -= size
	}
	for _, entry := range out.Entries {
		switch entry.Level {
		case "ERROR", "CRITICAL", "ALERT", "EMERGENCY":
			out.Errors = append(out.Errors, entry)
		}
	}
	if len(out.Lines) > count {
		out.Lines = out.Lines[len(out.Lines)-count:]
		out.Truncated = true
	}
	budget = evidenceLimit / 2
	for i := len(out.Lines) - 1; i >= 0; i-- {
		budget -= len(out.Lines[i])
		if budget < 0 {
			out.Lines = out.Lines[i+1:]
			out.Truncated = true
			break
		}
	}
	if !parse {
		for _, line := range mergedLines[len(mergedLines)-len(out.Lines):] {
			out.RawLines = append(out.RawLines, RawLogLine{Source: line.source, Text: line.text})
		}
	}
	return out, nil
}
