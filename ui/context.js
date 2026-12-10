// Which server is this, and which others can it see (ADR 0029). A coloured bar across the top and a
// badge in the header, so a person with a personal, a company and a client server never mistakes one
// for another; then one dot per connected server: its kind's colour when it answers, grey when not.
import { h } from "./dom.js";
import { getJSON } from "./api.js";

const versions = (x) => `checkout ${x.checkout || "?"}, binary ${x.build || "?"}`;

export async function showContext() {
  let c;
  try { c = await getJSON("/api/context"); } catch { return; } // 404: no context named, page as it was
  document.documentElement.dataset.context = c.kind;
  const tools = document.querySelector(".tools");
  if (!tools) return;
  const box = h("span", { class: "ctx-box" }, h("span", { class: "ctx", title: `${c.kind} · ${versions(c)}` }, c.name, c.checkout ? h("small", {}, ` ${c.checkout}`) : ""));
  tools.prepend(box);
  let peers = [];
  try { peers = await getJSON("/api/peers"); } catch { return; } // owner only: a visitor sees just this server
  for (const p of peers) {
    const name = p.name || p.label;
    const state = p.up ? (p.kind || "personal") : "down";
    const drift = p.up && p.checkout && c.checkout && p.checkout !== c.checkout;
    const counts = countsOf(p);
    const title = p.up ? `${name} · ${versions(p)}${drift ? ` · differs from here (${c.checkout})` : ""}` : `${name} (unreachable)`;
    box.append(h("span", { class: "peer", "data-kind": state, title }, h("i", { "aria-hidden": "true" }), name, drift ? h("b", { class: "drift" }, ` ${p.checkout}`) : "", counts ? h("small", { class: "counts", title: p.checked ? `read ${p.checked}` : "" }, counts) : ""));
  }
}

// countsOf says how much work a server has, never what it is: three reviews wait, two run, one failed.
// A server that is down, or that answers only some endpoints, is reported from its last answer,
// and the tooltip says when that was. A failed count cut at the peer's history limit is "50+".
function countsOf(p) {
  const s = p.summary;
  if (!s) return "";
  const parts = [];
  if (s.waiting) parts.push(`${s.waiting} wait`);
  if (s.comments) parts.push(`${s.comments} comments`);
  if (s.problems) parts.push(`${s.problems} problems`);
  if (s.notes) parts.push(`${s.notes} notes`);
  if (s.running) parts.push(`${s.running} running`);
  if (s.failed) parts.push(`${s.failed}${s.failedCapped ? "+" : ""} failed 7d`);
  if (!parts.length) parts.push(`${s.runs7d} runs 7d`);
  return parts.join(" · ");
}
