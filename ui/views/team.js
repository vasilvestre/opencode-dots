import { h, mount } from "../dom.js";
import { getJSON, postJSON } from "../api.js";
import { failed, skeleton } from "../state.js";
import { t } from "../i18n.js";
import { renderMarkdown } from "../markdown.js";

// The channel's own subject is always owner/repo#N, so it points at the pull request.
function subjectLink(subject) {
  const m = /^([\w.-]+\/[\w.-]+)#(\d+)$/.exec(subject);
  if (!m) return h("span", { class: "mono muted" }, subject);
  return h("a", { class: "mono muted", href: `https://github.com/${m[1]}/issues/${m[2]}`, target: "_blank", rel: "noopener noreferrer" }, subject);
}


// The team channel (docs/team.md): the history for one period, and the owner
// writing as the PO. Nothing here starts a run.
const PERIODS = ["today", "24h", "7d", "all"];
const KINDS = ["say", "verdict", "ask", "note", "action"];

export function mountTeam(el) {
  const out = h("div", {});
  let period = "today";
  let day = "";
  let roster = { members: [], team: "", channel: "core" };
  // One channel per subject: the work item is the channel name. Empty means every channel.
  let channel = "";
  let channels = ["core"];
  let timer = null;
  let stopped = false;

  const periodSel = h("select", {
    "aria-label": t("team.which_period"),
    onchange: () => { period = periodSel.value; day = ""; dayPick.value = ""; load(); },
  }, PERIODS.map((p) => h("option", { value: p }, t(`team.period_${p}`))));

  const dayPick = h("input", {
    type: "date",
    "aria-label": t("team.one_working_day"),
    onchange: () => {
      day = dayPick.value;
      if (day) { period = "day"; periodSel.value = "today"; }
      load();
    },
  });

  const channelSel = h("select", {
    "aria-label": t("team.which_channel"),
    onchange: () => { channel = channelSel.value; load(); },
  });

  const text = h("textarea", { rows: "3", placeholder: t("team.write_as_the_po"), "aria-label": t("team.write_as_the_po") });
  const kindSel = h("select", { "aria-label": t("team.the_kind_of_the_message") },
    KINDS.map((k) => h("option", { value: k }, t(`team.kind_${k}`))));
  const send = h("button", { class: "primary", onclick: () => say() }, t("team.send"));

  mount(el, h("div", { class: "stack" },
    h("div", { class: "row between" },
      h("div", {},
        h("h1", {}, t("common.team")),
        h("p", { class: "muted" }, t("team.what_the_roles_said"))),
      h("div", { class: "row" }, channelSel, periodSel, dayPick)),
    out,
    h("div", { class: "stack" },
      h("div", { class: "row" }, kindSel, send),
      text),
  ));
  load();

  function range() {
    if (period === "day" && day) return `&from=${day}&to=${day}`;
    const now = Date.now();
    if (period === "24h") return `&from=${new Date(now - 864e5).toISOString()}`;
    if (period === "7d") return `&from=${new Date(now - 7 * 864e5).toISOString()}`;
    if (period === "today") {
      const d = new Date();
      d.setHours(0, 0, 0, 0);
      return `&from=${d.toISOString()}`;
    }
    return "";
  }

  function load() {
    clearInterval(timer);
    mount(out, skeleton());
    getJSON(`/api/team?limit=2000&channel=${encodeURIComponent(channel)}${range()}`)
      .then((r) => {
        roster = r.roster && r.roster.members ? r.roster : roster;
        paintChannels(r.channels || []);
        paint(r.messages || []);
        if (!stopped && period !== "day") timer = setInterval(() => getJSON(`/api/team?limit=2000&channel=${encodeURIComponent(channel)}${range()}`)
          .then((n) => paint(n.messages || [])).catch(() => {}), 10000);
      })
      .catch((err) => mount(out, failed(t("team.cannot_read_the_channel", [err.message]), load)));
  }

  function paintChannels(list) {
    const next = ["", ...list];
    if (next.join("\u0000") === channels.join("\u0000")) return;
    channels = next;
    mount(channelSel, channels.map((c) =>
      h("option", { value: c, selected: c === channel }, c === "" ? t("team.all_channels") : c)));
  }

  function paint(messages) {
    if (!messages.length) {
      mount(out, h("div", { class: "empty" }, t("team.nothing_said_yet")));
      return;
    }
    const roles = new Map((roster.members || []).map((m) => [m.role, m]));
    let lastDay = "";
    const blocks = [];
    for (const m of messages) {
      const d = m.at.slice(0, 10);
      if (d !== lastDay) {
        lastDay = d;
        blocks.push(h("div", { class: "row" }, h("h2", {}, new Date(`${d}T12:00:00`).toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" }))));
      }
      const member = roles.get(m.role);
      blocks.push(h("div", { class: "card" },
        h("div", { class: "row" },
          h("span", { class: `badge ${member && member.human ? "ok" : ""}` }, m.role),
          h("span", { class: "badge muted" }, t(`team.kind_${m.kind}`) || m.kind),
          m.subject ? subjectLink(m.subject) : null,
          h("span", { class: "muted", style: { marginLeft: "auto" } }, m.at.slice(11, 16))),
        renderMarkdown(m.body)),
      );
    }
    mount(out, h("div", { class: "stack" }, blocks));
  }

  function say() {
    const body = text.value.trim();
    if (!body) return;
    send.disabled = true;
    postJSON("/api/team/say", { channel: channel || roster.channel || "core", role: "po", kind: kindSel.value, body })
      .then(() => { text.value = ""; load(); })
      .catch((err) => mount(out, failed(t("team.cannot_write_in_the_channel", [err.message]), load)))
      .finally(() => { send.disabled = false; });
  }

  // A fetch that lands after the page is left must not arm a poll on a detached node.
  return { destroy() { stopped = true; clearInterval(timer); } };
}
