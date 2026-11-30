// A held patch is a `git format-patch` file: a mail header, the commit message, a stat, then the diff.
// Shown raw it is hard to read, so this splits it and colours the diff lines.
import { h } from "./dom.js";

export const looksLikePatch = (text) => typeof text === "string" && /^diff --git /m.test(text);

const kind = (l) => {
  if (l.startsWith("diff --git ")) return "file";
  if (l.startsWith("@@")) return "hunk";
  if (/^(\+\+\+|---|index |new file|deleted file|similarity|rename|old mode|new mode)/.test(l)) return "meta";
  if (l.startsWith("+")) return "add";
  if (l.startsWith("-")) return "del";
  return "ctx";
};

export function renderPatch(text) {
  const lines = text.split("\n");
  const start = lines.findIndex((l) => l.startsWith("diff --git "));
  const head = lines.slice(0, start);
  let subject = "";
  const body = [];
  let i = head.findIndex((l) => l.startsWith("Subject:"));
  if (i >= 0) {
    subject = head[i].replace(/^Subject:\s*(\[PATCH[^\]]*\]\s*)?/, "");
    for (i += 1; i < head.length && /^\s/.test(head[i]); i += 1) subject += ` ${head[i].trim()}`;
    for (; i < head.length && head[i] !== "---"; i += 1) body.push(head[i]);
  }
  const stat = head.slice(head.indexOf("---") + 1).filter((l) => l.trim());
  const files = lines.filter((l) => l.startsWith("diff --git ")).length;
  return h("div", { class: "patch" },
    subject ? h("h3", { class: "patch-subject" }, subject) : null,
    body.join("\n").trim() ? h("p", { class: "patch-body" }, body.join("\n").trim()) : null,
    stat.length ? h("pre", { class: "patch-stat" }, stat.join("\n")) : null,
    h("div", { class: "muted patch-count" }, `${files} file${files === 1 ? "" : "s"}`),
    h("pre", { class: "diff" }, lines.slice(start).map((l) => h("span", { class: `l ${kind(l)}` }, `${l}\n`))),
  );
}
