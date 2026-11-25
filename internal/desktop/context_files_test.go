package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDisplayUserContextUsesByteLength(t *testing.T) {
	body := "café\n</file> inside the attachment"
	prompt := "Compare @\"notes café.txt\" and @\"quoted\\\"name\""
	full := fmt.Sprintf("%s\n\n<file path=\"notes café.txt\" bytes=%d>\n%s\n</file>\n\n<file path=\"quoted\\\"name\" bytes=0>\n\n</file>", prompt, len(body), body)
	text, files := displayUserContext(full)
	if text != prompt || !slices.Equal(files, []string{"notes café.txt", "quoted\"name"}) {
		t.Fatalf("got %q with files %v", text, files)
	}
}

func TestDisplayUserContextKeepsMalformedPrompt(t *testing.T) {
	full := "Review this example\n\n<file path=\"fake\" bytes=4>\nExample contents\n</file>"
	text, files := displayUserContext(full)
	if text != full || len(files) != 0 {
		t.Fatalf("got %q with files %v", text, files)
	}
}

func TestHistoryIncludesImageRecordCrossingTailBoundary(t *testing.T) {
	sessions := t.TempDir()
	project := t.TempDir()
	session := Session{ID: "20000101T000000-000000000000000000000001", Project: project}
	generated := fmt.Sprintf(`{"type":"session_start","data":{"id":%q,"project":%q}}
{"type":"message","data":{"role":"user","content":"Inspect the image","images":[{"path":"large image.png","data":%q}]}}
{"type":"message","data":{"role":"assistant","content":"Received"}}
`, session.ID, project, strings.Repeat("A", 3<<20))
	if err := os.WriteFile(filepath.Join(sessions, session.ID+".jsonl"), []byte(generated), 0600); err != nil {
		t.Fatal(err)
	}
	host := Host{sessions: sessions}
	history, err := host.History(session)
	if err != nil {
		t.Fatal(err)
	}
	if !history.Truncated || len(history.Messages) != 2 ||
		history.Messages[0].Content != "Inspect the image" ||
		!slices.Equal(history.Messages[0].Files, []string{"large image.png"}) {
		t.Fatalf("unexpected bounded history: %+v", history)
	}
}
