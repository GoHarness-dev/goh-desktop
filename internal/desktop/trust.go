package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

var errProjectUntrusted = errors.New("trust this folder before starting a GoHarness session")

type ProjectAccess struct {
	Path        string `json:"path"`
	TrustedRoot string `json:"trusted_root,omitempty"`
}

func (h *Host) loadTrust() error {
	raw, err := os.ReadFile(filepath.Join(h.root, "trusted-projects.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &h.trusted); err != nil {
		return err
	}
	for _, folder := range h.trusted {
		if !filepath.IsAbs(folder) {
			return errors.New("trusted folder path must be absolute")
		}
	}
	return nil
}

func containsProject(folder, project string) bool {
	for path := project; ; path = filepath.Dir(path) {
		if samePath(folder, path) {
			return true
		}
		if filepath.Dir(path) == path {
			return false
		}
	}
}

func (h *Host) trustedRootLocked(project string) string {
	root := ""
	for _, folder := range h.trusted {
		if len(folder) > len(root) && containsProject(folder, project) {
			root = folder
		}
	}
	return root
}

func (h *Host) ProjectAccess(project string) (ProjectAccess, error) {
	dir, err := canonical(project)
	if err != nil {
		return ProjectAccess{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return ProjectAccess{Path: dir, TrustedRoot: h.trustedRootLocked(dir)}, nil
}

func (h *Host) TrustedProjects() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string{}, h.trusted...)
}

func (h *Host) TrustProject(project string) error {
	dir, err := canonical(project)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(dir, project); err != nil || rel != "." {
		return errors.New("the folder path changed; reopen it before granting trust")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.trustedRootLocked(dir) != "" {
		return nil
	}
	return h.saveTrustLocked(append(slices.Clone(h.trusted), dir))
}

func (h *Host) RevokeTrust(folder string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	index := slices.Index(h.trusted, folder)
	if index == -1 {
		return errors.New("that folder is no longer trusted")
	}
	for session := range h.runs {
		if containsProject(folder, session.Project) {
			return errors.New("finish or cancel runs in this folder before revoking trust")
		}
	}
	for path, current := range h.helpers {
		if containsProject(folder, path) && (current.helper == nil || current.users != 0) {
			return errors.New("wait for the current GoHarness operation before revoking trust")
		}
	}
	if err := h.saveTrustLocked(slices.Delete(slices.Clone(h.trusted), index, index+1)); err != nil {
		return err
	}
	for path, current := range h.helpers {
		if containsProject(folder, path) && h.trustedRootLocked(path) == "" {
			h.removeHelperLocked(path, current)
		}
	}
	return nil
}

func (h *Host) saveTrustLocked(folders []string) error {
	if err := writeJSON(h.root, "trusted-projects.json", folders); err != nil {
		return err
	}
	h.trusted = folders
	return nil
}
