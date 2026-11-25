package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"time"
)

func (h *Host) Export(session Session, format string, includeTools bool, destination string) error {
	if !filepath.IsAbs(destination) {
		return errors.New("choose an absolute export destination")
	}
	switch format {
	case "markdown", "html":
	case "json":
		if includeTools {
			return errors.New("including tool output is an option for Markdown and HTML transcripts")
		}
	default:
		return errors.New("choose Markdown, HTML, or a portable GoHarness archive")
	}
	if err := h.validateSessionProject(session); err != nil {
		return err
	}
	if _, err := h.Versions(); err != nil {
		return err
	}
	release, err := h.reserveSessionOperation(session.ID, "exporting", "")
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(h.ctx, 45*time.Second)
	defer cancel()
	args := []string{"sessions", "export", session.ID, "--session-dir", h.sessions, "--format", format, "--output", destination}
	if includeTools {
		args = append(args, "--include-tools")
	}
	cmd := exec.CommandContext(ctx, h.binary, args...)
	cmd.Dir = h.root
	cmd.Env = processEnv()
	hideConsole(cmd)
	var diagnostics tail
	cmd.Stdout, cmd.Stderr = io.Discard, &diagnostics
	if err := cmd.Run(); err != nil {
		if details := diagnostics.String(); details != "" {
			return fmt.Errorf("export session: %s", details)
		}
		return fmt.Errorf("export session: %w", err)
	}
	return nil
}
