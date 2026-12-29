import type { EngineEvent, RunSummary } from "./api";

// Wording for what a run reports. Every field may be absent: the pinned
// engine can be older than the one that introduced it.

const words = (value: string) => value.replaceAll("_", " ");
const capital = (value: string) => value.replace(/^./, char => char.toUpperCase());
export const formatRunValue = (value: string) => capital(words(value));

export function runLabel(run: RunSummary) {
  if (run.status === "budget_exhausted") return "Out of budget";
  if (run.status && run.status !== "completed") return formatRunValue(run.status);
  switch (run.outcome) {
    case "verified": return "Verified";
    case "checked": return "Checked by the model";
    case "unverified": return "Changes unverified";
    case "no_changes": return "No changes";
    case "failed_verification": return "Verification failed";
    default: return run.status ? formatRunValue(run.status) : "Finished";
  }
}

export type CardRow = { head: string; text: string; more?: string[] };

// runCard sums a run up where the reader looks when it ends. A run that
// changed nothing and finished needs none.
export function runCard(run: RunSummary): CardRow[] {
  const rows: CardRow[] = [];
  const { created = [], modified = [], deleted = [] } = run.files ?? {};
  if (run.status === "budget_exhausted") {
    const why = !run.max_requests ? "a run limit was reached"
      : (run.requests ?? 0) >= run.max_requests ? `all ${run.max_requests} model requests were used`
      : "the time, token or tool limit was reached";
    rows.push({ head: "Stopped", text: why + "; send a message to go on" });
  }
  for (const [head, paths] of [["Created", created], ["Changed", modified], ["Deleted", deleted]] as const) {
    if (paths.length) rows.push({ head, text: paths.slice(0, 4).join(", "), more: paths.length > 4 ? paths.slice(4) : undefined });
  }
  if (created.length + modified.length + deleted.length) rows.push({ head: run.outcome === "checked" ? "Checked" : "Proven", text: proven(run) });
  if (run.missing_files?.length) rows.push({ head: "Missing", text: run.missing_files.join(", ") + " (named in your request)" });
  return rows;
}

function proven(run: RunSummary) {
  const evidence = run.verification_detail?.evidence;
  const command = evidence?.command ? ` (${evidence.command})` : "";
  if (run.outcome === "failed_verification") return "nothing: your check still fails" + command;
  if (run.outcome === "verified") return "your check passed" + command;
  if (run.outcome === "checked") return (evidence?.summary || "a check the model chose passed") + command;
  if (evidence?.kind === "build" && evidence.passed !== false) return "it builds; nothing tested it";
  return "nothing: no check passed after the last change";
}

const tokens = (n: number) => n < 1000 ? `${n} tokens` : `${Math.round(n / 1000)}k tokens`;

export function circlesText({ reason, count }: { reason?: string; count?: number }) {
  return "Going in circles" + (reason ? ": " + reason : "") + (count ? `, ${count} times` : "") + ".";
}

// eventLine puts a run event into words; "" means there is nothing to say.
// agent names the child of a subagent event.
export function eventLine({ type, data = {} }: EngineEvent, agent = data.agent) {
  switch (type) {
    case "subagent_started": return capital((agent ? agent + " " : "") + "subagent started");
    case "subagent_finished": return capital((agent ? agent + " " : "") + "subagent " + words(data.status || "finished"));
    case "context_compacted": {
      const how = data.method?.startsWith("observation_masking") ? "older tool output was left out"
        : data.method === "large_result_excerpt" ? "a large result was cut to an excerpt"
        : data.method === "superseded_writes" ? "older versions of rewritten files were left out"
        : "older steps were summarized";
      const size = data.before && data.after ? ` from ${tokens(data.before)} to ${tokens(data.after)}` : "";
      return `Conversation shortened${size}; ${how}`;
    }
    case "going_in_circles": return circlesText(data) + " The model was told.";
    case "finishing":
      return "Almost out of budget; asked to write what is missing first" + (data.missing?.length ? ": " + data.missing.join(", ") : "");
    case "completion_check": return "Checking before the end" + (data.reason ? ": " + data.reason : "");
    case "verification_started": return "Running your check" + (data.command ? ": " + data.command : "");
    case "verification": return data.passed ? "Your check passed" : "Your check failed";
    case "steering_delivered": return "Your message reached the model";
    case "recovery_required": return "A tool was interrupted and may have changed something. Check the project before you go on.";
    case "project_snapshot_failed": return "No whole-project snapshot for this run" + (data.error ? ": " + data.error : "");
    case "model_escalated":
      return data.kept ? `Could not switch models, staying on ${data.kept}` + (data.error ? ": " + data.error : "")
        : "Switched to " + (data.model || "another model") + (data.reason ? ": " + data.reason : "");
    case "hook": // a blocked call says so in its own result; a hook that passed is no news
      return data.exit && !data.blocked ? `Your ${words(data.hook_event || "tool")} hook exited with ${data.exit}` + (data.command ? ": " + data.command : "") : "";
    case "provider_failover":
      return data.state === "skipped" ? `Skipped fallback ${data.to || "provider"}`
        : `The provider failed; trying fallback ${data.to || "provider"}`;
    case "integration_degraded": return `${data.name || "An integration"} is unavailable for this run` + (data.error ? ": " + data.error : "");
    default: return "";
  }
}

// retryText is the short status while the engine waits to ask a provider again.
export function retryText({ reason, attempt, max, delay_ms }: { reason?: string; attempt?: number; max?: number; delay_ms?: number }) {
  return (reason?.includes("HTTP 429") ? "Rate limited" : "Provider busy") +
    (delay_ms ? `, waiting ${Math.ceil(delay_ms / 1000)}s` : "") + (attempt && max ? ` (${attempt}/${max})` : "");
}
