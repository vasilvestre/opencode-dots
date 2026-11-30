// Which server is this, and which others can it see (ADR 0029). A coloured bar across the top and a
// badge in the header, so a person with a personal, a company and a client server never mistakes one
// for another; then one dot per connected server: its kind's colour when it answers, grey when not.
import { h } from "./dom.js";
import { getJSON } from "./api.js";

export async function showContext() {
  let c;
  try { c = await getJSON("/api/context"); } catch { return; } // 404: no context named, page as it was
  document.documentElement.dataset.context = c.kind;
  const tools = document.querySelector(".tools");
  if (!tools) return;
  const box = h("span", { class: "ctx-box" }, h("span", { class: "ctx", title: c.kind }, c.name));
  tools.prepend(box);
  let peers = [];
  try { peers = await getJSON("/api/peers"); } catch { return; } // owner only: a visitor sees just this server
  for (const p of peers) {
    const name = p.name || p.label;
    const state = p.up ? (p.kind || "personal") : "down";
    box.append(h("span", { class: "peer", "data-kind": state, title: `${name}${p.up ? "" : " (unreachable)"}` }, h("i", { "aria-hidden": "true" }), name));
  }
}
