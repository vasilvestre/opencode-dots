import { h, mount } from "./dom.js";
import { getJSON } from "./api.js";
import { openModal } from "./modal.js";
import { t } from "./i18n.js";
import { ago } from "./format.js";

// One opencode session as a readable conversation: what each turn said and the
// tools it ran. The page writes nothing back; this is a reader for where an
// agent stalled.
const ROLE = { user: "transcript.role_user", assistant: "transcript.role_assistant" };

function toolLine(tool) {
  return h("li", { class: "mono" },
    h("span", {}, tool.name || "?"),
    tool.title ? h("span", { class: "muted" }, ` ${tool.title}`) : null,
    tool.status && tool.status !== "completed" ? h("span", { class: `badge ${tool.status}` }, tool.status) : null);
}

function bubble(m) {
  const at = m.time ? ago(new Date(m.time).toISOString()) : t("common.unknown");
  const role = t(ROLE[m.role] || "transcript.role_assistant");
  return h("div", { class: `bubble ${m.role === "user" ? "user" : "assistant"}` },
    h("div", { class: "bubble-meta muted" }, `${role} · ${at}`),
    m.text ? h("div", { class: "bubble-text", text: m.text }) : null,
    m.tools?.length ? h("ul", { class: "transcript-tools" }, m.tools.map(toolLine)) : null);
}

function render(data) {
  const messages = data.messages || [];
  if (!messages.length) {
    return h("div", { class: "chat-log" }, h("p", { class: "empty" }, t("transcript.empty")));
  }
  const kids = messages.map(bubble);
  if (data.truncated) kids.push(h("p", { class: "muted" }, t("transcript.truncated")));
  return h("div", { class: "chat-log" }, kids);
}

// openTranscriptModal opens the transcript of one opencode session. Loading and
// a failed fetch render in place, so the modal never opens empty.
export async function openTranscriptModal({ session, title }) {
  const body = h("div", { class: "transcript" }, h("p", { class: "muted" }, t("transcript.loading")));
  openModal({ title: title || t("transcript.title"), body, width: "820px" });
  try {
    const data = await getJSON(`/api/transcript?session=${encodeURIComponent(session)}`);
    mount(body, render(data));
  } catch (err) {
    mount(body, h("p", { class: "empty" }, t("transcript.error", [err.message])));
  }
}
