import MarkdownIt from "markdown-it";

const markdown = new MarkdownIt({ html: false, linkify: false });

// Conversation content stays in the webview. Show link labels and image
// descriptions as text, with no navigation or image requests.
markdown.renderer.rules.link_open = () => '<span class="markdown-link">';
markdown.renderer.rules.link_close = () => "</span>";
markdown.renderer.rules.image = (tokens, index, options, env, renderer) => {
  const label = renderer.renderInlineAsText(tokens[index].children ?? [], options, env);
  return markdown.utils.escapeHtml(label || "Image");
};

export function renderReply(target: HTMLElement, source: string) {
  target.classList.add("markdown");
  target.innerHTML = markdown.render(source);
}
