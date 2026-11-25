export class TranscriptFind {
  private matches: HTMLElement[] = [];
  private index = -1;
  private readonly cache = new WeakMap<HTMLElement, string>();

  constructor(
    private readonly transcript: HTMLElement,
    private readonly bar: HTMLElement,
    private readonly query: HTMLInputElement,
    private readonly status: HTMLElement,
    private readonly previous: HTMLButtonElement,
    private readonly next: HTMLButtonElement,
    private readonly trigger: HTMLButtonElement,
    close: HTMLButtonElement,
    focusComposer: () => void,
  ) {
    this.query.oninput = () => this.update(true);
    this.previous.onclick = () => this.move(-1);
    this.next.onclick = () => this.move(1);
    this.trigger.onclick = () => this.open();
    close.onclick = () => { this.close(); focusComposer(); };
    this.bar.onkeydown = event => {
      if (event.key === "Escape") {
        event.preventDefault();
        this.close();
        focusComposer();
      } else if (event.key === "Enter" && event.target === this.query) {
        event.preventDefault();
        this.move(event.shiftKey ? -1 : 1);
      }
    };
  }

  open() {
    this.bar.hidden = false;
    this.trigger.setAttribute("aria-expanded", "true");
    this.update();
    this.query.focus();
    this.query.select();
  }

  close() {
    this.matches[this.index]?.classList.remove("find-current");
    this.matches = [];
    this.index = -1;
    this.query.value = "";
    this.bar.hidden = true;
    this.trigger.setAttribute("aria-expanded", "false");
  }

  update(newSearch = false) {
    if (this.bar.hidden) return;
    const needle = this.query.value.trim().toLocaleLowerCase();
    const prior = this.matches[this.index];
    this.matches = needle ? [...this.transcript.children].filter((node): node is HTMLElement => {
      const row = node as HTMLElement;
      let text = this.cache.get(row);
      if (text === undefined) {
        const content = row.querySelector(".message-text, pre")?.textContent ?? "";
        const attachments = row.querySelector(".message-attachments")?.textContent ?? "";
        text = (content + "\n" + attachments).toLocaleLowerCase();
        this.cache.set(row, text);
      }
      return text.includes(needle);
    }) : [];
    const retained = prior ? this.matches.indexOf(prior) : -1;
    this.select(newSearch ? 0 : retained >= 0 ? retained : this.index, newSearch, prior);
    if (!needle) this.status.textContent = "";
  }

  private move(delta: number) {
    const count = this.matches.length;
    if (count) this.select((this.index + delta + count) % count, true, this.matches[this.index]);
  }

  private select(index: number, reveal: boolean, prior?: HTMLElement) {
    const count = this.matches.length;
    this.index = count ? Math.min(Math.max(index, 0), count - 1) : -1;
    const selected = this.matches[this.index];
    if (selected !== prior) prior?.classList.remove("find-current");
    selected?.classList.add("find-current");
    if (reveal && selected) {
      const tool = selected.querySelector("details");
      if (tool) tool.open = true;
      selected.scrollIntoView({ block: "nearest" });
    }
    this.previous.disabled = this.next.disabled = !count;
    this.status.textContent = count ? `${this.index + 1} of ${count} messages` : "No matching messages";
  }
}
