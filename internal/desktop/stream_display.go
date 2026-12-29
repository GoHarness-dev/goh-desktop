package desktop

import "encoding/json"

// The engine journal retains the original records. Keep the UI transport
// bounded and send only the fields consumed by the session view.
func displayEvent(event *Event) bool {
	switch event.Type {
	case "run_started":
		var context RunContext
		_ = json.Unmarshal(event.Data, &context)
		event.Data, _ = json.Marshal(context)
		return true
	case "run_finished":
		var result RunSummary
		if err := json.Unmarshal(event.Data, &result); err != nil {
			return false
		}
		result.ID = event.RunID
		result.limitDisplay()
		event.Data, _ = json.Marshal(result)
		return true
	case "files_attached", "images_attached":
		var data struct {
			Paths []string `json:"paths"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			return false
		}
		limit := maxContextFiles
		if event.Type == "images_attached" {
			limit = maxContextImages
		}
		data.Paths = clipPaths(data.Paths, limit)
		event.Data, _ = json.Marshal(data)
		return true
	case "assistant_started":
		var data struct {
			Requests    int `json:"requests,omitempty"`
			MaxRequests int `json:"max_requests,omitempty"`
		}
		_ = json.Unmarshal(event.Data, &data)
		event.Data, _ = json.Marshal(data)
		return true
	case "going_in_circles", "finishing", "completion_check", "context_compacted":
		var data struct {
			Reason  string   `json:"reason,omitempty"`
			Count   int      `json:"count,omitempty"`
			Missing []string `json:"missing,omitempty"`
			Before  int      `json:"before,omitempty"`
			After   int      `json:"after,omitempty"`
			Method  string   `json:"method,omitempty"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			return false
		}
		data.Reason = clip(data.Reason, 512)
		data.Missing = clipPaths(data.Missing, maxRunFiles)
		event.Data, _ = json.Marshal(data)
		return true
	case "verification_started", "verification", "hook", "model_escalated", "project_snapshot_failed", "provider_retry", "provider_failover", "integration_degraded":
		var data struct {
			Command string `json:"command,omitempty"`
			Passed  bool   `json:"passed,omitempty"`
			Event   string `json:"hook_event,omitempty"`
			Exit    int    `json:"exit,omitempty"`
			Blocked bool   `json:"blocked,omitempty"`
			Model   string `json:"model,omitempty"`
			Kept    string `json:"kept,omitempty"`
			Reason  string `json:"reason,omitempty"`
			Error   string `json:"error,omitempty"`
			Attempt int    `json:"attempt,omitempty"`
			Max     int    `json:"max,omitempty"`
			DelayMS int64  `json:"delay_ms,omitempty"`
			To      string `json:"to,omitempty"`
			State   string `json:"state,omitempty"`
			Name    string `json:"name,omitempty"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			return false
		}
		if event.Type == "hook" {
			// "event" holds a nested event elsewhere in this transport.
			var hook struct {
				Event string `json:"event"`
			}
			_ = json.Unmarshal(event.Data, &hook)
			data.Event = clip(hook.Event, 64)
		}
		for _, text := range []*string{&data.Command, &data.Model, &data.Kept, &data.Reason, &data.Error, &data.To, &data.Name} {
			*text = clip(*text, 512)
		}
		event.Data, _ = json.Marshal(data)
		return true
	case "assistant_reset", "permission_resolved", "recovery_required", "steering_delivered":
		event.Data = nil
		return true
	case "assistant_updated", "assistant_completed", "tool_progress", "tool_started", "tool_updated", "tool_finished", "subagent_started", "subagent_finished", "subagent_event", "error":
	default:
		return false
	}
	var data struct {
		Text    string          `json:"text,omitempty"`
		ID      string          `json:"id,omitempty"`
		Name    string          `json:"name,omitempty"`
		TaskID  string          `json:"task_id,omitempty"`
		Agent   string          `json:"agent,omitempty"`
		Tool    string          `json:"tool,omitempty"`
		Target  string          `json:"target,omitempty"`
		Status  string          `json:"status,omitempty"`
		Message json.RawMessage `json:"message,omitempty"`
		Result  *struct {
			Content string `json:"content"`
			Error   bool   `json:"error,omitempty"`
		} `json:"result,omitempty"`
		Event *Event `json:"event,omitempty"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return false
	}
	data.Text = clip(data.Text, 8192)
	data.Target = clip(data.Target, 512)
	if data.Result != nil {
		data.Result.Content = clip(data.Result.Content, 8192)
	}
	if data.Message != nil {
		switch event.Type {
		case "assistant_completed":
			var message struct {
				Content string `json:"content"`
			}
			_ = json.Unmarshal(data.Message, &message)
			message.Content = clip(message.Content, 32768)
			data.Message, _ = json.Marshal(message)
		case "error":
			var message string
			_ = json.Unmarshal(data.Message, &message)
			data.Message, _ = json.Marshal(clip(message, 4096))
		default:
			data.Message = nil
		}
	}
	if event.Type == "subagent_event" {
		if data.Event == nil || (data.Event.Type != "tool_started" && data.Event.Type != "assistant_started") {
			return false
		}
		if !displayEvent(data.Event) {
			return false
		}
	} else {
		data.Event = nil
	}
	event.Data, _ = json.Marshal(data)
	return true
}
