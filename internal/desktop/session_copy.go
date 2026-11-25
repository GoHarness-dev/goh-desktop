package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func (h *Host) validateSessionProject(session Session) error {
	root, err := os.OpenRoot(h.sessions)
	if err != nil {
		return err
	}
	defer root.Close()
	file, _, header, err := openJournal(root, session.ID)
	if err != nil {
		return err
	}
	file.Close()
	if !samePath(header.Project, session.Project) {
		return errors.New("session belongs to another project")
	}
	return nil
}

// reserveSessionOperation prevents a run from opening a source journal while
// the bundled CLI holds its writer lock. Import creates a new journal.
func (h *Host) reserveSessionOperation(source, operation, trustedProject string) (func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.restarting {
		return nil, errors.New("desktop is closing")
	}
	if trustedProject != "" && h.trustedRootLocked(trustedProject) == "" {
		return nil, errProjectUntrusted
	}
	if source != "" {
		if h.sessionOperations[source] {
			return nil, errors.New("wait for the current session operation to finish")
		}
		for active := range h.runs {
			if active.ID == source {
				return nil, fmt.Errorf("wait for this run to finish before %s its session", operation)
			}
		}
		h.sessionOperations[source] = true
	}
	h.operations++
	h.wg.Add(1)
	return func() {
		h.mu.Lock()
		if source != "" {
			delete(h.sessionOperations, source)
		}
		h.operations--
		h.mu.Unlock()
		h.wg.Done()
	}, nil
}

func (h *Host) ImportSession(project, archive string) (Session, error) {
	access, err := h.ProjectAccess(project)
	if err != nil {
		return Session{}, err
	}
	if access.TrustedRoot == "" {
		return Session{}, errProjectUntrusted
	}
	if !filepath.IsAbs(archive) {
		return Session{}, errors.New("choose an absolute archive path")
	}
	info, err := os.Stat(archive)
	if err != nil {
		return Session{}, err
	}
	if !info.Mode().IsRegular() {
		return Session{}, errors.New("choose a regular GoHarness archive file")
	}
	return h.copySession(access.Path, "", "importing", "import", archive, "--project", access.Path)
}

func (h *Host) ForkSession(source Session) (Session, error) {
	if err := h.validateSessionProject(source); err != nil {
		return Session{}, err
	}
	return h.copySession(source.Project, source.ID, "forking", "fork", source.ID)
}

func (h *Host) copySession(project, source, operation string, args ...string) (Session, error) {
	if _, err := h.Versions(); err != nil {
		return Session{}, err
	}
	trustedProject := ""
	if source == "" {
		trustedProject = project
	}
	release, err := h.reserveSessionOperation(source, operation, trustedProject)
	if err != nil {
		return Session{}, err
	}
	defer release()

	command := append([]string{"sessions"}, args...)
	command = append(command, "--session-dir", h.sessions)
	cmd := exec.CommandContext(h.ctx, h.binary, command...)
	cmd.Dir = h.root
	cmd.Env = processEnv()
	hideConsole(cmd)
	var diagnostics tail
	cmd.Stderr = &diagnostics
	raw, err := cmd.Output()
	if err != nil {
		if details := diagnostics.String(); details != "" {
			return Session{}, fmt.Errorf("%s session: %s", operation, details)
		}
		return Session{}, fmt.Errorf("%s session: %w", operation, err)
	}
	var session Session
	if err := json.Unmarshal(raw, &session); err != nil {
		return Session{}, fmt.Errorf("read the new GoHarness session: %w", err)
	}
	if !sessionID.MatchString(session.ID) || session.ID == source || !samePath(session.Project, project) {
		return Session{}, errors.New("GoHarness returned an invalid new session")
	}
	return session, nil
}
