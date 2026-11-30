// A small, safe Markdown reader for the dot's answers: headings, paragraphs, lists, fenced code,
// `code` and **bold**. It builds DOM nodes and never sets innerHTML, so a held text cannot inject markup.
import { h } from "./dom.js";

function inline(text) {
  const out = [];
  const re = /(`[^`]+`|\*\*[^*]+\*\*)/g;
  let last = 0;
  for (const m of text.matchAll(re)) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const tok = m[0];
    out.push(tok.startsWith("`") ? h("code", {}, tok.slice(1, -1)) : h("strong", {}, tok.slice(2, -2)));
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
