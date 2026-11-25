package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type SessionPreview struct {
	Session
	Title     string    `json:"title"`
	User      string    `json:"user,omitempty"`
	Assistant string    `json:"assistant,omitempty"`
	Status    string    `json:"status,omitempty"`
	Outcome   string    `json:"outcome,omitempty"`
	Modified  time.Time `json:"modified"`
	Limited   bool      `json:"limited"`
}

func (h *Host) Preview(session Session) (SessionPreview, error) {
	var preview SessionPreview
	root, err := os.OpenRoot(h.sessions)
	if err != nil {
		return preview, err
	}
	file, _, header, err := openJournal(root, session.ID)
	root.Close()
	if err != nil {
		return preview, err
	}
	file.Close()
	if !samePath(header.Project, session.Project) {
		return preview, errors.New("session belongs to another project")
	}
	if _, err := h.Versions(); err != nil {
		return preview, err
	}
	h.mu.Lock()
	if h.closed || h.restarting {
		h.mu.Unlock()
		return preview, errors.New("desktop is closing")
	}
	h.operations++
	h.wg.Add(1)
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.operations--
		h.mu.Unlock()
		h.wg.Done()
	}()

	ctx, cancel := context.WithTimeout(h.ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.binary, "sessions", "preview", session.ID, "--session-dir", h.sessions)
	cmd.Dir = h.root
	cmd.Env = processEnv()
	hideConsole(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return preview, fmt.Errorf("could not preview this session: %w", err)
	}
	if err := json.Unmarshal(raw, &preview); err != nil {
		return SessionPreview{}, fmt.Errorf("read GoHarness session preview: %w", err)
	}
	if preview.ID != session.ID || !samePath(preview.Project, session.Project) {
		return SessionPreview{}, errors.New("GoHarness returned a preview for a different session")
	}
	// The CLI truncates excerpts before returning them. Remove the start of
	// any inlined attachment even if the excerpt ends before its closing tag.
	preview.User, _, _ = strings.Cut(preview.User, "\n\n<file path=")
	preview.Title, _, _ = strings.Cut(preview.Title, " <file path=")
	preview.User = strings.TrimSpace(preview.User)
	return preview, nil
}
