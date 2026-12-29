package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDisplayEventRunFields(t *testing.T) {
	for _, c := range []struct{ name, kind, in, want string }{
		{"finished", "run_finished", `{"status":"completed","outcome":"checked","requests":7,"max_requests":40,"files":{"created":["a"],"modified":["b"],"deleted":["c"]},"missing_files":["d"],"verification_detail":{"evidence":{"summary":"12 tests passed","passed":true}},"secret":1}`,
			`{"run_id":"r","status":"completed","outcome":"checked","verification_detail":{"evidence":{"summary":"12 tests passed","passed":true}},"requests":7,"max_requests":40,"files":{"created":["a"],"modified":["b"],"deleted":["c"]},"missing_files":["d"]}`},
		{"finished, v1.1", "run_finished", `{"status":"completed","outcome":"no_changes"}`, `{"run_id":"r","status":"completed","outcome":"no_changes"}`},
		{"started", "assistant_started", `{"turn":1,"requests":2,"max_requests":40}`, `{"requests":2,"max_requests":40}`},
		{"started, v1.1", "assistant_started", `{"turn":1}`, `{}`},
		{"started, no data", "assistant_started", ``, `{}`},
		{"circles", "going_in_circles", `{"reason":"the same failure","count":3,"tool":"shell"}`, `{"reason":"the same failure","count":3}`},
		{"finishing", "finishing", `{"missing":["a"]}`, `{"missing":["a"]}`},
		{"check", "completion_check", `{"reason":"no test ran"}`, `{"reason":"no test ran"}`},
		{"check result", "verification", `{"command":"make","passed":true,"output":"long"}`, `{"command":"make","passed":true}`},
		{"hook", "hook", `{"event":"post_tool","tool":"shell","command":"lint","exit":1}`, `{"command":"lint","hook_event":"post_tool","exit":1}`},
		{"retry", "provider_retry", `{"attempt":2,"max":3,"delay_ms":28000,"reason":"provider HTTP 429"}`, `{"reason":"provider HTTP 429","attempt":2,"max":3,"delay_ms":28000}`},
		{"compacted", "context_compacted", `{"before":9,"after":3,"method":"superseded_writes","dropped":2}`, `{"before":9,"after":3,"method":"superseded_writes"}`},
	} {
		event := Event{RunID: "r", Type: c.kind, Data: json.RawMessage(c.in)}
		if !displayEvent(&event) || string(event.Data) != c.want {
			t.Errorf("%s: got %s\nwant %s", c.name, event.Data, c.want)
		}
	}
}

func TestDisplayEventBoundsRunFiles(t *testing.T) {
	paths, _ := json.Marshal(make([]string, 500))
	event := Event{Type: "run_finished", Data: json.RawMessage(fmt.Sprintf(`{"files":{"created":%s},"missing_files":%s}`, paths, paths))}
	var run RunSummary
	if !displayEvent(&event) || json.Unmarshal(event.Data, &run) != nil || len(run.Files.Created) != maxRunFiles || len(run.Missing) != maxRunFiles {
		t.Fatalf("lists were not bounded: %s", event.Data)
	}
}

func TestHistoryMarksUnfinishedRun(t *testing.T) {
	sessions, project := t.TempDir(), t.TempDir()
	session := Session{ID: "20000101T000000-000000000000000000000001", Project: project}
	journal := fmt.Sprintf(`{"type":"session_start","data":{"id":%q,"project":%q}}
{"type":"run_started","data":{}}
{"type":"run_finished","data":{"status":"completed","files":{"created":["a"]}}}
`, session.ID, project)
	host := Host{sessions: sessions}
	for _, unfinished := range []bool{false, true} {
		if unfinished {
			journal += `{"type":"run_started","data":{}}` + "\n"
		}
		if err := os.WriteFile(filepath.Join(sessions, session.ID+".jsonl"), []byte(journal), 0600); err != nil {
			t.Fatal(err)
		}
		history, err := host.History(session)
		if err != nil || history.Unfinished != unfinished || len(history.Runs) != 1 || history.Runs[0].Files == nil {
			t.Fatalf("got %+v, %v; want unfinished %v", history, err, unfinished)
		}
	}
}

func TestSteer(t *testing.T) {
	status, got := http.StatusAccepted, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + string(body)
		w.WriteHeader(status)
	}))
	defer server.Close()
	session := Session{ID: "s", Project: "p"}
	host := Host{ctx: context.Background(), runs: map[Session]*run{}}
	if host.Steer(session, "go left") == nil {
		t.Fatal("steered a session without a run")
	}
	host.runs[session] = &run{id: "r1", engine: &helper{endpoint: server.URL, client: server.Client()}}
	if err := host.Steer(session, "go left"); err != nil || got != `POST /v1/runs/r1/steer {"prompt":"go left"}` {
		t.Fatalf("got %q, %v", got, err)
	}
	if host.Steer(session, "  ") == nil {
		t.Fatal("sent an empty message")
	}
	status = http.StatusNotFound // what an engine without the route answers
	if err := host.Steer(session, "go left"); err == nil || !strings.Contains(err.Error(), "cannot be steered") {
		t.Fatalf("got %v", err)
	}
}
