package desktop

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

type journalRecord struct {
	Type string
	Data json.RawMessage
	Time int64
}

type Message struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Files   []string `json:"files,omitempty"`
}

type History struct {
	Messages  []Message    `json:"messages"`
	Truncated bool         `json:"truncated"`
	Runs      []RunSummary `json:"runs,omitempty"`
	// Unfinished: a run started after the last one in Runs and never ended.
	Unfinished bool `json:"unfinished,omitempty"`
}

func openJournal(root *os.Root, id string) (*os.File, *bufio.Reader, Session, error) {
	var header Session
	if !sessionID.MatchString(id) {
		return nil, nil, header, errors.New("invalid session ID")
	}
	name := id + ".jsonl"
	if info, err := root.Lstat(name); err != nil || !info.Mode().IsRegular() {
		return nil, nil, header, errors.New("session journal is unavailable")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, nil, header, err
	}
	reader := bufio.NewReaderSize(file, 16<<10)
	info, err := file.Stat()
	if err == nil && info.Mode().IsRegular() {
		line, e := reader.ReadSlice('\n')
		var record journalRecord
		if e == nil && json.Unmarshal(line, &record) == nil && record.Type == "session_start" && json.Unmarshal(record.Data, &header) == nil && header.ID == id {
			return file, reader, header, nil
		}
	}
	file.Close()
	return nil, nil, header, errors.New("invalid session journal header")
}

func (h *Host) Sessions(project string) ([]Session, error) {
	project, err := canonical(project)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(h.sessions)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := os.ReadDir(h.sessions)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		id       string
		modified time.Time
	}
	journals := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".jsonl")
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err == nil {
			journals = append(journals, candidate{id, info.ModTime()})
		}
	}
	sort.Slice(journals, func(i, j int) bool {
		if journals[i].modified.Equal(journals[j].modified) {
			return journals[i].id > journals[j].id
		}
		return journals[i].modified.After(journals[j].modified)
	})
	sessions := []Session{}
	for _, journal := range journals {
		file, _, header, err := openJournal(root, journal.id)
		if err != nil {
			continue
		}
		file.Close()
		if samePath(header.Project, project) {
			sessions = append(sessions, header)
		}
		if len(sessions) == 100 {
			break
		}
	}
	return sessions, nil
}

func (h *Host) History(session Session) (History, error) {
	history := History{Messages: []Message{}}
	root, err := os.OpenRoot(h.sessions)
	if err != nil {
		return history, err
	}
	defer root.Close()
	file, _, header, err := openJournal(root, session.ID)
	if err != nil {
		return history, err
	}
	defer file.Close()
	if !samePath(header.Project, session.Project) {
		return history, errors.New("session belongs to another project")
	}
	info, err := file.Stat()
	if err != nil {
		return history, err
	}
	const budget = 2 << 20
	const maxRecord = 16 << 20 // engine journal record limit, including encoded images
	start, complete := int64(0), true
	if info.Size() > budget {
		start = info.Size() - budget
		if boundary, ok := recentRecordStart(file, start, maxRecord); ok {
			start = boundary
		} else {
			complete = false
		}
		history.Truncated = true
	}
	// Keep a fixed snapshot of the recent byte window, including one record
	// crossing its start boundary. Concurrent appends belong to later reads.
	reader := bufio.NewReaderSize(io.NewSectionReader(file, start, info.Size()-start), 16<<10)
	if !complete {
		for {
			_, err := reader.ReadSlice('\n')
			if !errors.Is(err, bufio.ErrBufferFull) {
				break
			}
		}
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 16<<10), maxRecord+1)
	var context RunContext
	for scanner.Scan() {
		var record journalRecord
		if json.Unmarshal(scanner.Bytes(), &record) != nil {
			continue
		}
		switch record.Type {
		case "run_started":
			context = RunContext{}
			_ = json.Unmarshal(record.Data, &context)
			history.Unfinished = true
			continue
		case "run_finished":
			var run RunSummary
			if json.Unmarshal(record.Data, &run) == nil && run.Status != "" {
				run.RunContext = context
				run.Time = record.Time
				run.limitDisplay()
				history.Runs = append(history.Runs, run)
				if len(history.Runs) > 12 {
					history.Runs = history.Runs[1:]
				}
			}
			context = RunContext{}
			history.Unfinished = false
			continue
		case "message":
		default:
			continue
		}
		var msg struct {
			Message
			Images []struct {
				Path string `json:"path"`
			} `json:"images"`
		}
		if json.Unmarshal(record.Data, &msg) != nil || (msg.Role != "user" && msg.Role != "assistant" && msg.Role != "tool") || msg.Content == "" {
			continue
		}
		if msg.Role == "user" {
			msg.Content, msg.Files = displayUserContext(msg.Content)
			for _, image := range msg.Images[:min(len(msg.Images), maxContextImages)] {
				if image.Path != "" {
					msg.Files = append(msg.Files, clip(image.Path, 4096))
				}
			}
		}
		msg.Content = clip(msg.Content, 8192)
		history.Messages = append(history.Messages, msg.Message)
		if len(history.Messages) > 150 {
			history.Messages = history.Messages[1:]
			history.Truncated = true
		}
	}
	return history, scanner.Err()
}

// recentRecordStart locates the newline before offset without reading an
// unbounded amount of history when a large image record crosses the cutoff.
func recentRecordStart(file *os.File, offset, limit int64) (int64, bool) {
	floor := max(int64(0), offset-limit)
	var block [16 << 10]byte
	for end := offset; end > floor; {
		start := max(floor, end-int64(len(block)))
		buf := block[:end-start]
		if _, err := file.ReadAt(buf, start); err != nil {
			return 0, false
		}
		if index := bytes.LastIndexByte(buf, '\n'); index >= 0 {
			return start + int64(index) + 1, true
		}
		end = start
	}
	return 0, floor == 0
}

func clip(value string, n int) string {
	if len(value) <= n {
		return value
	}
	return strings.ToValidUTF8(value[:n], "") + "\n…"
}
