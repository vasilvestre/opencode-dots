// Which server is this (ADR 0029). A coloured bar across the top and a badge in the header, so a
// person with a personal, a company and a client server never mistakes one for another.
import { h } from "./dom.js";
import { getJSON } from "./api.js";

export async function showContext() {
  let c;
  try { c = await getJSON("/api/context"); } catch { return; } // 404: no context named, page as it was
  document.documentElement.dataset.context = c.kind;
  const tools = document.querySelector(".tools");
  if (tools) tools.prepend(h("span", { class: "ctx", title: c.kind }, c.name));
}
