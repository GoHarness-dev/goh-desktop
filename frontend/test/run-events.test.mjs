import assert from "node:assert/strict";
import test from "node:test";
import { circlesText, eventLine, runCard, runLabel } from "../src/run-events.ts";

const row = (run, head) => runCard(run).find(item => item.head === head)?.text;

test("a run from an engine without the new fields has no card", () => {
  assert.deepEqual(runCard({}), []);
  assert.deepEqual(runCard({ status: "completed", outcome: "unverified", verification_detail: { change_tracking: "known" } }), []);
  assert.deepEqual(runCard({ status: "completed", outcome: "no_changes", requests: 2, max_requests: 40, files: {} }), []);
});

test("labels cover checked, verified and a spent budget", () => {
  assert.equal(runLabel({ status: "completed", outcome: "checked" }), "Checked by the model");
  assert.equal(runLabel({ status: "completed", outcome: "verified" }), "Verified");
  assert.equal(runLabel({ status: "budget_exhausted", outcome: "checked" }), "Out of budget");
  assert.equal(runLabel({ status: "cancelled", outcome: "verified" }), "Cancelled");
  assert.equal(runLabel({ outcome: "no_changes" }), "No changes");
  assert.equal(runLabel({}), "Finished");
});

test("the card lists files, proof and missing files", () => {
  const run = {
    status: "completed", outcome: "checked", missing_files: ["report.md"],
    files: { created: ["1", "2", "3", "4", "5", "6"], modified: ["main.go"], deleted: ["old.go"] },
    verification_detail: { evidence: { command: "go test ./...", summary: "12 tests passed", passed: true } },
  };
  assert.deepEqual(runCard(run), [
    { head: "Created", text: "1, 2, 3, 4", more: ["5", "6"] },
    { head: "Changed", text: "main.go", more: undefined },
    { head: "Deleted", text: "old.go", more: undefined },
    { head: "Checked", text: "12 tests passed (go test ./...)" },
    { head: "Missing", text: "report.md (named in your request)" },
  ]);
});

test("proof never claims more than the check showed", () => {
  const files = { modified: ["a"] };
  const proof = (outcome, evidence) => row({ outcome, files, verification_detail: { evidence } }, "Proven");
  assert.equal(proof("unverified"), "nothing: no check passed after the last change");
  assert.equal(proof("unverified", { kind: "build", passed: true }), "it builds; nothing tested it");
  assert.equal(proof("failed_verification", { command: "make", passed: false }), "nothing: your check still fails (make)");
  assert.equal(proof("verified", { command: "make" }), "your check passed (make)");
  assert.equal(proof("checked"), undefined);
  assert.equal(row({ outcome: "checked", files }, "Checked"), "a check the model chose passed");
  assert.equal(row({ files }, "Proven"), "nothing: no check passed after the last change");
});

test("a stopped run says why, as far as it is known", () => {
  const status = "budget_exhausted";
  assert.match(row({ status, requests: 40, max_requests: 40 }, "Stopped"), /^all 40 model requests were used;/);
  assert.match(row({ status, requests: 3, max_requests: 40 }, "Stopped"), /^the time, token or tool limit was reached;/);
  assert.match(row({ status }, "Stopped"), /^a run limit was reached;/);
});

test("events read as sentences with and without their fields", () => {
  const line = (type, data, agent) => eventLine({ type, data }, agent);
  assert.equal(circlesText({ reason: "the same failure", count: 3 }), "Going in circles: the same failure, 3 times.");
  assert.equal(circlesText({}), "Going in circles.");
  assert.equal(line("finishing", { missing: ["a.md", "b.md"] }), "Almost out of budget; asked to write what is missing first: a.md, b.md");
  assert.equal(line("finishing"), "Almost out of budget; asked to write what is missing first");
  assert.equal(line("completion_check", { reason: "no test ran" }), "Checking before the end: no test ran");
  assert.equal(line("completion_check"), "Checking before the end");
  assert.equal(line("context_compacted", { before: 90400, after: 800, method: "superseded_writes" }),
    "Conversation shortened from 90k tokens to 800 tokens; older versions of rewritten files were left out");
  assert.equal(line("context_compacted"), "Conversation shortened; older steps were summarized");
  assert.equal(line("subagent_started", { agent: "explore" }), "Explore subagent started");
  assert.equal(line("subagent_finished", { status: "budget_exhausted" }, "explore"), "Explore subagent budget exhausted");
  assert.equal(line("subagent_finished"), "Subagent finished");
  assert.equal(line("assistant_started", { requests: 1 }), "");
});
