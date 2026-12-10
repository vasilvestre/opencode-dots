// A small, safe Markdown reader for the dot's answers: headings, paragraphs, lists, fenced code,
// `code` and **bold**. It builds DOM nodes and never sets innerHTML, so a held text cannot inject markup.
import { h } from "./dom.js";

// Only http(s) leaves the page, so a held text cannot link to javascript: or a file path.
function anchor(tok) {
  const md = /^\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)$/.exec(tok);
  let label = md ? md[1] : tok;
  let url = md ? md[2] : tok;
  const pr = /^([\w.-]+\/[\w.-]+)#(\d+)$/.exec(url);
  if (pr) url = `https://github.com/${pr[1]}/issues/${pr[2]}`;
  if (!/^https?:\/\//i.test(url)) return null;
  return h("a", { href: url, target: "_blank", rel: "noopener noreferrer" }, label);
}

// A remote image stays text: loading one would tell its writer the reader's IP. Only our own
// artifacts folder is served, and a parenthesis still ends the url (see inline).
function image(tok) {
  const md = /^!\[([^\]]*)\]\((\/team\/artifacts\/[^)\s]+)\)$/.exec(tok);
  if (!md) return null;
  return h("img", { src: md[2], alt: md[1], class: "md-img", loading: "lazy" });
}

function inline(text) {
  const out = [];
  // shortcut: a parenthesis ends a bare URL, so a link that holds one is cut there; the channel
  // links to GitHub, whose URLs never do.
  const re = /(!\[[^\]]*\]\([^)\s]+\)|`[^`]+`|\*\*[^*]+\*\*|\[[^\]]+\]\((https?:\/\/[^)\s]+)\)|https?:\/\/[^\s`<>()]*[^\s`<>().,;:!?]|[\w.-]+\/[\w.-]+#\d+)/g;
  let last = 0;
  for (const m of text.matchAll(re)) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const tok = m[0];
    // Only our own folder loads; any other image stays text. A parenthesis ends the url.
    if (tok.startsWith("![")) out.push(image(tok) ?? tok);
    else if (tok.startsWith("`")) out.push(h("code", {}, tok.slice(1, -1)));
    else if (tok.startsWith("**")) out.push(h("strong", {}, tok.slice(2, -2)));
    else out.push(anchor(tok) ?? tok);
    last = m.index + tok.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

export function renderMarkdown(text) {
  const lines = text.replace(/\r/g, "").split("\n");
  const blocks = [];
  let para = [];
  let list = null;
  const flush = () => {
    if (para.length) blocks.push(h("p", {}, inline(para.join(" ")))); para = [];
    if (list) blocks.push(h(list.tag, {}, list.items.map((i) => h("li", {}, inline(i))))); list = null;
  };
  for (let i = 0; i < lines.length; i += 1) {
    const l = lines[i];
    if (l.startsWith("```")) {
      flush();
      const code = [];
      for (i += 1; i < lines.length && !lines[i].startsWith("```"); i += 1) code.push(lines[i]);
      blocks.push(h("pre", {}, code.join("\n")));
    } else if (!l.trim()) flush();
    else if (/^#{1,4}\s/.test(l)) { flush(); blocks.push(h("h3", {}, inline(l.replace(/^#+\s*/, "")))); }
    else if (/^\s*([-*]|\d+\.)\s+/.test(l)) {
      const tag = /^\s*\d+\./.test(l) ? "ol" : "ul";
      if (list && list.tag !== tag) flush();
      if (para.length) flush();
      list ??= { tag, items: [] };
      list.items.push(l.replace(/^\s*([-*]|\d+\.)\s+/, ""));
    } else { if (list) flush(); para.push(l.trim()); }
  }
  flush();
  return h("div", { class: "md" }, blocks);
}
