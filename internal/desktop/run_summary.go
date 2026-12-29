package desktop

const maxRunFiles = 100 // the engine keeps at most 100 paths in each list

type RunContext struct {
	Agent string `json:"agent,omitempty"`
	Mode  string `json:"agent_mode,omitempty"`
}

type CheckEvidence struct {
	Source   string `json:"source,omitempty"`
	Command  string `json:"command,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Scope    string `json:"scope,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Passed   *bool  `json:"passed,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Revision string `json:"revision,omitempty"`
}

type VerificationDetail struct {
	ChangeTracking string         `json:"change_tracking,omitempty"`
	Evidence       *CheckEvidence `json:"evidence,omitempty"`
}

type RunFiles struct {
	Created  []string `json:"created,omitempty"`
	Modified []string `json:"modified,omitempty"`
	Deleted  []string `json:"deleted,omitempty"`
}

// Engines up to v1.1 do not send Requests, MaxRequests, Files or Missing.
type RunSummary struct {
	RunContext
	ID           string              `json:"run_id,omitempty"`
	Operation    string              `json:"operation,omitempty"`
	Status       string              `json:"status,omitempty"`
	Outcome      string              `json:"outcome,omitempty"`
	Duration     *int64              `json:"duration_ms,omitempty"`
	Time         int64               `json:"time,omitempty"`
	Verification *VerificationDetail `json:"verification_detail,omitempty"`
	Requests     int                 `json:"requests,omitempty"`
	MaxRequests  int                 `json:"max_requests,omitempty"`
	Files        *RunFiles           `json:"files,omitempty"`
	Missing      []string            `json:"missing_files,omitempty"`
}

func (r *RunSummary) limitDisplay() {
	if r.Verification != nil && r.Verification.Evidence != nil {
		r.Verification.Evidence.Command = clip(r.Verification.Evidence.Command, 4096)
		r.Verification.Evidence.Revision = clip(r.Verification.Evidence.Revision, 256)
		r.Verification.Evidence.Summary = clip(r.Verification.Evidence.Summary, 512)
	}
	if r.Files != nil {
		r.Files.Created = clipPaths(r.Files.Created, maxRunFiles)
		r.Files.Modified = clipPaths(r.Files.Modified, maxRunFiles)
		r.Files.Deleted = clipPaths(r.Files.Deleted, maxRunFiles)
	}
	r.Missing = clipPaths(r.Missing, maxRunFiles)
}

func clipPaths(paths []string, limit int) []string {
	paths = paths[:min(len(paths), limit)]
	for i, path := range paths {
		paths[i] = clip(path, 4096)
	}
	return paths
}
