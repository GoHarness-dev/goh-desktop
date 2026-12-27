import { Clipboard } from "@wailsio/runtime";
import { api, type Session, type Smoke } from "./api";

const get = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id)! as T;
const terminalTabs = () => [...document.querySelectorAll<HTMLButtonElement>("#terminal-tabs .terminal-tab > button:first-child")];

async function waitFor(check: () => boolean, failure: string) {
  const until = performance.now() + 9000;
  while (performance.now() < until) {
    if (check()) return;
    await new Promise(resolve => setTimeout(resolve,45));
  }
  throw new Error(failure + (get("alert").textContent ? " · " + get("alert").textContent : ""));
}

export async function checkWorkspace(
  smoke: Smoke,
  choose: (path: string) => Promise<void>,
  open: (session: Session) => Promise<void>,
  saveQueue: () => Promise<void>,
  insertReferences: (session: Session, refs: string[]) => void,
  importArchive: (path: string, pickArchive: (path: string) => PromiseLike<Session | null>) => Promise<void>,
) {
  const mac = /Mac/.test(navigator.platform);
  document.dispatchEvent(new KeyboardEvent("keydown", { key:"P", shiftKey:true, metaKey:mac, ctrlKey:!mac }));

  await waitFor(() => get<HTMLDialogElement>("palette-dialog").open && get("palette-results").textContent!.includes("New terminal"), "command palette did not open");
  get<HTMLDialogElement>("palette-dialog").close();
  get("settings").click();
  get<HTMLSelectElement>("theme").value = "graphite";
  get("theme").dispatchEvent(new Event("change"));
  get<HTMLSelectElement>("density").value = "compact";
  get("density").dispatchEvent(new Event("change"));
  get("close-settings").click();
  await saveQueue();
  const stored = await api.workspace();
  if (stored.theme !== "graphite" || stored.density !== "compact" || document.documentElement.dataset.theme !== "graphite") {
    throw new Error("workspace settings did not save");
  }

  const first = (await api.projectAccess(smoke.projects[0])).path;
  const second = (await api.projectAccess(smoke.projects[1])).path;
  let blocked = false;
  try { await api.create(first); } catch (error) { blocked = String(error).includes("trust this folder"); }
  if (!blocked) throw new Error("engine session creation was allowed before trust");
  const trust = get<HTMLDialogElement>("trust-dialog");
  const review = async (path: string, allow: boolean) => {
    const selection = choose(path);
    await waitFor(() => trust.open, "folder trust prompt did not open");
    if (get("trust-path").textContent !== path) throw new Error("trust prompt omitted the selected path");
    trust.querySelector<HTMLButtonElement>(allow ? '[value="confirm"]' : '[value="cancel"]')!.click();
    await selection;
  };
  await review(first, false);
  if ((await api.projectAccess(first)).trusted_root) throw new Error("declining a folder granted trust");
  await review(first, true);
  get("welcome-terminal").click();
  await waitFor(() => terminalTabs().length === 1 && !!document.querySelector(".xterm"), "first terminal did not render");
  await review(second, true);
  get("terminal-add").click();
  await waitFor(() => terminalTabs().length === 2 && document.querySelectorAll(".xterm").length === 2, "second terminal did not render");
  get("terminal-split").click();
  await waitFor(() => get("terminal-panes").classList.contains("split") && document.querySelectorAll(".terminal-surface:not([hidden])").length === 2,
    "terminal split did not open");
  const panes = [...document.querySelectorAll<HTMLElement>(".terminal-surface")];
  for (const [index,pane] of panes.entries()) {
    const terminal = pane.dataset.terminalId!;
    await waitFor(() => !terminalTabs()[index].textContent!.startsWith("Terminal "), "terminal connection was not established");
    const marker = index === 0 ? "FIRST_PANE_OUTPUT" : "SECOND_PANE_OUTPUT";
    await api.writeTerminal(terminal,"echo " + marker + "\r");
    await api.writeTerminal(terminal,"pwd\r");
    const output = () => pane.querySelector(".xterm-rows")?.textContent ?? "";
    const directory = index === 0 ? "first project" : "second project";
    await waitFor(() => output().includes(marker) && output().includes(directory),
      "shell output did not reach its project terminal");
  }
  const allProjects = [...document.querySelectorAll("#projects .project")];
  if (!allProjects.some(node => node.textContent?.includes("first project")) ||
      !allProjects.some(node => node.textContent?.includes("second project"))) {
    throw new Error("opening a project removed its sibling from the workspace");
  }

  terminalTabs()[0].click();
  get("terminal-rename").click();
  get<HTMLInputElement>("terminal-rename-value").value = "Build shell";
  get<HTMLFormElement>("terminal-rename-form").requestSubmit();
  await waitFor(() => terminalTabs()[0].textContent!.includes("Build shell"),"terminal rename was not shown");
  const find = get<HTMLInputElement>("terminal-query");
  const search = async (term: string, expected: string) => {
    find.value = term;
    find.dispatchEvent(new Event("input"));
    await waitFor(() => get("terminal-match").textContent === expected,"terminal search returned an unexpected result");
  };
  get("terminal-find").click();
  await search("FIRST_PANE_OUTPUT","Match found");
  await search("SECOND_PANE_OUTPUT","No match");
  find.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape",bubbles:true}));
  await waitFor(() => get("terminal-search").hidden &&
    document.activeElement?.closest(".terminal-surface") === panes[0],"closing Find did not return to the original shell");
  get("palette").click();
  const query = get<HTMLInputElement>("palette-query");
  query.value = "switch to build shell";
  query.dispatchEvent(new Event("input"));
  const switchTerminal = get("palette-results").querySelector<HTMLButtonElement>("button");
  if (!switchTerminal?.textContent?.includes("Switch to Build shell")) throw new Error("renamed terminal was missing from the command palette");
  switchTerminal.click();

  if ((await api.projectAccess(first + "/common")).trusted_root !== first) throw new Error("folder trust was not inherited");
  const duplicateA = await api.select(first + "/common");
  const duplicateB = await api.select(second + "/common");
  await choose(second);
  const suffixes = [...document.querySelectorAll(".project-parent")].map(node => node.textContent);
  if (!suffixes.includes("first project") || !suffixes.includes("second project")) throw new Error("matching project names were not disambiguated");
  if (duplicateA === duplicateB) throw new Error("fixture did not create independent folders");

  // A fresh user starts New Session, completes provider setup, and lands in
  // the same project without requesting a second session.
  get("welcome-session").click();
  const provider = get<HTMLDialogElement>("provider-dialog");
  await waitFor(() => provider.open && get("provider-intent").textContent!.includes("second project"),"provider setup lost the selected project");
  get<HTMLDetailsElement>("provider-custom").open = true;
  get<HTMLInputElement>("endpoint").value = smoke.endpoint;
  get<HTMLInputElement>("model").value = "scripted";
  get<HTMLFormElement>("provider-form").requestSubmit();
  await waitFor(() => !provider.open && !get("session").hidden && get("session-path").textContent === second, "provider setup did not resume New Session");
  const created = (await api.sessions(second))[0];
  await waitFor(() => !get("starter-prompt").hidden,"the first session did not offer a starter prompt");
  get("starter-prompt").click();
  const prompt = get<HTMLTextAreaElement>("prompt");
  if (!prompt.value.includes("Do not modify") || (await api.history(created)).messages.length) {
    throw new Error("the starter prompt was not editable before sending");
  }
  const run = (text: string) => {
    prompt.value = text;
    prompt.dispatchEvent(new Event("input"));
    get<HTMLFormElement>("composer").requestSubmit();
  };
  get("rename-session").click();
  get<HTMLInputElement>("rename-value").value = "Review project";
  get<HTMLFormElement>("rename-form").requestSubmit();
  run("fixture write");
  // Opening a helper can take a moment. Let each project keep its own session
  // while the webview waits on real approval and question frames.
  const other = await api.create(first);
  await open(other);
  run("fixture question");
  await waitFor(() => get("attention-count").textContent === "Needs input · 2","the other project's blocked run was not surfaced");
  prompt.value = "follow-up draft";
  prompt.dispatchEvent(new Event("input"));
  const jump = (id: string) => {
    get("attention").click();
    const entry = [...get("attention-list").querySelectorAll<HTMLButtonElement>("button")].find(row => row.dataset.session === id);
    if (!entry) throw new Error("pending input was missing from the list");
    entry.click();
  };
  jump(created.id);
  const challenge = get("challenge");
  if (get("session-path").textContent !== second || document.activeElement !== challenge ||
      !challenge.textContent?.includes("Proposed edit") && !challenge.textContent?.includes("proposed edit")) {
    throw new Error("approval did not focus its owning session");
  }
  if (get("attention-count").textContent !== "Needs input · 2") throw new Error("viewing an approval marked it resolved");
  [...challenge.querySelectorAll<HTMLButtonElement>("button")].find(control => control.textContent === "Deny")!.click();
  await waitFor(() => get("attention-count").textContent === "Needs input · 1","the resolved approval stayed in the list");
  jump(other.id);
  if (prompt.value !== "follow-up draft" || get("session-path").textContent !== first || !challenge.textContent?.includes("Which color?")) {
    throw new Error("review navigation replaced the other session's draft or opened the wrong question");
  }
  [...challenge.querySelectorAll<HTMLButtonElement>("button")].find(control => control.textContent === "Dismiss")!.click();
  await waitFor(() => get("attention").hidden,"the resolved question stayed in the list");
  await open(created);
  const mode = get<HTMLSelectElement>("agent-mode");
  const idle = () => get("cancel").hidden && !mode.disabled;
  const changeMode = (value: string) => {
    mode.value = value;
    mode.dispatchEvent(new Event("change"));
  };
  const includesMessage = (text: string) => [...get("messages").querySelectorAll(".assistant")].some(node => node.textContent?.includes(text));
  await waitFor(idle, "first Build run did not finish");
  changeMode("plan");
  run("fixture plan review");
  await waitFor(() => challenge.textContent!.includes("Review proposed plan"), "Plan handoff was not presented for review");
  if (!mode.disabled || !challenge.textContent!.includes("Inspect fixture files before editing.")) throw new Error("Plan preview or active mode lock was missing");
  blocked = false;
  try { await api.smokeExportSession(created, "markdown", false); }
  catch (error) { blocked = String(error).includes("finish before exporting"); }
  if (!blocked) throw new Error("active-session export was allowed");
  blocked = false;
  try { await api.forkSession(created); } catch (error) { blocked = String(error).includes("finish before forking"); }
  if (!blocked) throw new Error("an active session was forked");
  [...challenge.querySelectorAll<HTMLButtonElement>("button")].find(control => control.textContent === "Continue in Plan")!.click();
  await waitFor(idle, "Plan did not finish after the manual review");
  const refs = await api.smokeFileReferences(created, [second + "/context café.txt", second + "/supplement.txt", second + "/context image.png"]);
  if (refs.length !== 3 || refs[0] !== '@"context café.txt"') throw new Error("picker did not quote a space and Unicode filename");
  let outside = false;
  try { await api.smokeFileReferences(created, [first + "/context café.txt"]); }
  catch (error) { outside = String(error).includes("inside this session's project"); }
  if (!outside) throw new Error("picker accepted a file from another project");
  const prefix = "fixture verify context";
  prompt.value = prefix;
  prompt.dispatchEvent(new Event("input"));
  prompt.setSelectionRange(prefix.length, prefix.length);
  insertReferences(created, refs);
  if (!prompt.value.includes(refs.join(" "))) throw new Error("the references were not inserted in the editable draft");
  get<HTMLFormElement>("composer").requestSubmit();
  await waitFor(() => idle() && includesMessage("Context files received"), "scripted provider did not receive text and image context");
  const attachments = get("messages").querySelector(".message-attachments");
  if (!attachments?.textContent?.includes("context café.txt") || !attachments.textContent.includes("supplement.txt") || !attachments.textContent.includes("context image.png") ||
      get("messages").textContent?.includes("CONTEXT_FIXTURE_SECRET_MARKER")) {
    throw new Error("the engine's attachment event failed to update the correct prompt");
  }
  run("fixture inspect tools");
  await waitFor(() => idle() && includesMessage("Plan tools only"), "engine did not restrict Plan tools");
  changeMode("build");
  run("fixture inspect tools <desktop-preview-fixture>");
  await waitFor(() => idle() && includesMessage("Build tools available"), "engine did not offer Build tools on the same session");
  const posix = !/Win/.test(navigator.platform);
  if (posix) {
    run("fixture write and verify");
    for (const preview of ["Review proposed edit", "test -f note.txt"]) {
      await waitFor(() => !challenge.hidden && challenge.textContent!.includes(preview), "missing verification fixture approval");
      [...challenge.querySelectorAll<HTMLButtonElement>("button")].find(control => control.textContent === "Allow once")!.click();
    }
    await waitFor(idle, "verification run did not complete");
  }
  for (const [variant, title] of [["one", "First review"], ["two", "Second review"]]) {
    run("fixture formatted reply " + variant);
    await waitFor(() => idle() && !![...get("messages").querySelectorAll("h2")].find(node => node.textContent === title),
      "the completed reply did not render Markdown");
  }
  const formatted = [...get("messages").querySelectorAll<HTMLElement>(".markdown")].find(node => node.querySelector("h2")?.textContent === "Second review");
  if (!formatted?.querySelector("strong") || !formatted.querySelector("ul li") ||
      !formatted.querySelector("pre code.language-js") || !formatted.querySelector("table td") ||
      formatted.querySelector("img, a, script, iframe") || !formatted.textContent?.includes("<span>Literal HTML fixture</span>") ||
      !formatted.textContent.includes("Image label") || !formatted.textContent.includes("Reference label")) {
    throw new Error("formatted reply rendered the wrong content or allowed active markup");
  }
  const copy = formatted.closest(".message")?.querySelector<HTMLButtonElement>('[aria-label="Copy reply"]');
  if (!copy) throw new Error("completed reply did not offer Copy");
  if (/Linux/.test(navigator.platform)) {
    copy.click();
    await waitFor(() => get("alert").textContent === "Reply copied.", "the app did not confirm the clipboard write");
    const source = await Clipboard.Text();
    if (!source?.startsWith("## Second review") || !source.includes("**Needle**")) throw new Error("Copy did not preserve the Markdown source");
  }
  document.dispatchEvent(new KeyboardEvent("keydown", { key:"f", metaKey:mac, ctrlKey:!mac }));
  const queryInSession = get<HTMLInputElement>("session-query");
  if (get("session-find").hidden || document.activeElement !== queryInSession) throw new Error("Find shortcut did not focus the transcript search");
  queryInSession.value = "needle review";
  queryInSession.dispatchEvent(new Event("input"));
  const result = () => get("session-match").textContent;
  const current = () => get("messages").querySelector(".find-current")?.textContent;
  if (result() !== "1 of 2 messages" || !current()?.includes("First review")) throw new Error("Find missed the formatted match");
  get("session-next").click();
  if (result() !== "2 of 2 messages" || !current()?.includes("Second review")) throw new Error("Find Next did not reveal the second reply");
  get("session-previous").click();
  if (result() !== "1 of 2 messages") throw new Error("Find Previous did not return to the first reply");
  queryInSession.dispatchEvent(new KeyboardEvent("keydown", { key:"Escape", bubbles:true }));
  if (!get("session-find").hidden || current() || document.activeElement !== prompt) throw new Error("closing Find left a match selected or lost composer focus");
  get("run-details").click();
  const runText = get("run-list").textContent ?? "";
  if (!runText.includes("No changes") || !runText.includes("plan") || !runText.includes("build") ||
      (posix && (!/Verified|Checked by the model/.test(runText) || !runText.includes("test -f note.txt") || !runText.includes("Exit code 0")))) {
    throw new Error("run history did not show the engine's outcomes and evidence: " + runText);
  }
  get("close-runs").click();
  get("create").click();
  await waitFor(() => get("session-name").textContent !== "Review project" && !get<HTMLButtonElement>("send").disabled,
    "could not create another session for the preview fixture");
  const filter = get<HTMLInputElement>("session-filter");
  const searchSessions = (term: string) => {
    filter.value = term;
    filter.dispatchEvent(new Event("input"));
  };
  searchSessions("missing session title");
  if (!get("existing").textContent?.includes("No matching sessions")) throw new Error("session filter did not show an empty result");
  searchSessions(created.id.slice(-8));
  if (!get("existing").textContent?.includes("Review project")) throw new Error("session filter did not match an ID");
  searchSessions("PROJECT review");
  const matches = get("existing").querySelectorAll<HTMLButtonElement>('[aria-haspopup="dialog"]');
  if (matches.length !== 1) throw new Error("session filter did not match the renamed title");
  matches[0].click();
  const preview = get<HTMLDialogElement>("preview-dialog");
  await waitFor(() => preview.open && get("preview-messages").textContent!.includes("GoHarness"), "engine preview did not load");
  if (get("preview-title").textContent !== "Review project" ||
      get("preview-project").textContent !== second || get("session-name").textContent === "Review project") {
    throw new Error("preview had the wrong identity or changed the active session");
  }
  let refused = false;
  try { await api.preview({id:created.id,project:first}); }
  catch (error) { refused = String(error).includes("belongs to another project"); }
  if (!refused) throw new Error("preview accepted a session in the wrong project");
  get("open-preview").click();
  await waitFor(() => !preview.open && get("session-name").textContent === "Review project", "could not open a session from its preview");
  searchSessions("");
  get("session-export").click();
  const format = get<HTMLSelectElement>("export-format");
  if (format.value !== "markdown" || get<HTMLInputElement>("export-tools").checked) throw new Error("export did not default to a transcript without tools");
  format.value = "html";
  format.dispatchEvent(new Event("change"));
  if (get("export-tools-option").hidden) throw new Error("HTML transcript did not offer tool output");
  format.value = "json";
  format.dispatchEvent(new Event("change"));
  if (!get("export-tools-option").hidden) throw new Error("portable archive offered a Markdown-only option");
  get("close-export").click();
  await api.smokeExportSession(created, "markdown", false);
  await api.smokeExportSession(created, "json", false);
  await api.smokeExportSession(created, "html", false);
  await api.smokeExportSession(created, "html", true);
  let collision = false;
  try { await api.smokeExportSession(created, "markdown", false); }
  catch (error) { collision = String(error).includes("must not exist"); }
  if (!collision) throw new Error("export replaced an existing transcript");
  searchSessions("Review project");
  get("existing").querySelector<HTMLButtonElement>('[aria-haspopup="dialog"]')!.click();
  await waitFor(() => preview.open && get("preview-messages").textContent!.includes("GoHarness"), "preview did not reopen for the fork");
  get("fork-preview").click();
  await waitFor(() => !preview.open && get("session-name").textContent === "Fork of Review project" &&
    includesMessage("Build tools available"), "fork did not open with the source conversation");
  await saveQueue();
  const forked = (await api.workspace()).active;
  if (forked === created.id || get("session-path").textContent !== second) throw new Error("fork did not create a new session in the same project");

  const target = (await api.projectAccess(first + "/common")).path;
  for (const [fixture, reason] of [["invalid-archive.json", "invalid portable session"], ["pending-archive.json", "uncertain effects"]]) {
    let rejected = false;
    try { await api.smokeImportSession(target, fixture); }
    catch (error) { rejected = String(error).includes(reason); }
    if (!rejected) throw new Error("GoHarness accepted " + fixture);
  }
  const beforeImport = await api.sessions(target);
  if (beforeImport.length) throw new Error("rejecting an archive left a session behind");
  await importArchive(target, path => api.smokeImportSession(path, "session-test.json"));
  if (get("session-path").textContent !== target || !get("session-name").textContent?.startsWith("Imported · ") ||
      !includesMessage("Build tools available")) throw new Error("portable archive failed to reopen in the chosen project");
  await saveQueue();
  const imported = (await api.workspace()).active;
  if (imported === created.id || imported === forked) throw new Error("archive import reused an existing session ID");
  run("fixture continue imported session");
  await waitFor(() => idle() && includesMessage("Imported conversation continued"), "provider did not receive the imported history");
  await open(created);
  if (includesMessage("Imported conversation continued")) throw new Error("imported session changed the source");
  await saveQueue();
  const savedWorkspace = await api.workspace();
  if (savedWorkspace.names[created.id] !== "Review project" ||
      !savedWorkspace.tabs.some(tab => tab.id === created.id && tab.project === second)) {
    throw new Error("session rename or restoration state did not persist");
  }

  const close = document.querySelector<HTMLButtonElement>("#terminal-tabs .terminal-tab:last-child .icon-button")!;
  close.click();
  await waitFor(() => terminalTabs().length === 1 && !get("terminal-panes").classList.contains("split"), "closing a terminal did not collapse the split");
  get("palette").click();
  query.value = "revoke folder trust";
  query.dispatchEvent(new Event("input"));
  const revoke = [...get("palette-results").querySelectorAll<HTMLButtonElement>("button")].find(row => row.textContent?.includes(first));
  if (!revoke) throw new Error("trusted folder missing from the palette");
  revoke.click();
  await waitFor(() => trust.open, "revoke confirmation did not open");
  get("trust-confirm").click();
  await waitFor(() => (get("alert").textContent ?? "").includes("Trust revoked"), "trust was not revoked");
  const access = await api.projectAccess(first + "/common");
  if (access.trusted_root) throw new Error("revoking trust did not remove inherited trust");
  blocked = false;
  try { await api.start(other, "fixture revoked"); } catch (error) { blocked = String(error).includes("trust this folder"); }
  if (!blocked) throw new Error("a reopened run was allowed after revoking trust");
  blocked = false;
  try { await api.smokeImportSession(target, "session-test.json"); }
  catch (error) { blocked = String(error).includes("trust this folder"); }
  if (!blocked) throw new Error("an archive was imported into an untrusted project");
  return savedWorkspace;
}
