import { h, mount } from "../dom.js";
import { getJSON, postJSON } from "../api.js";
import { failed, skeleton } from "../state.js";
import { t } from "../i18n.js";
import { renderMarkdown } from "../markdown.js";

// The team channel (docs/team.md) as a chat: who said what, to whom, and what the
// researchers observed. Nothing here starts a run.
const PERIODS = ["today", "24h", "7d", "all"];
const KINDS = ["say", "verdict", "ask", "note", "action"];
const LAB_ROLES = new Set(["observer", "tester", "judge"]);

// A role keeps its colour everywhere: the hue comes from its name.
function hue(role) {
  let n = 0;
  for (const c of role) n = (n * 31 + c.charCodeAt(0)) % 360;
  return n;
}
const tint = (role) => `--hue:${hue(role)}`;

function avatar(role, human) {
  return h("span", { class: `tc-av${human ? " human" : ""}`, style: tint(role), "aria-hidden": "true" }, role.slice(0, 2));
}

function groupOf(ch) {
  if (ch.startsWith("research") || ch.startsWith("theory-")) return "lab";
  if (ch.startsWith("w-")) return "work";
  return "team";
}

function subjectLink(subject) {
  const m = /^([\w.-]+\/[\w.-]+)#(\d+)$/.exec(subject);
  if (!m) return h("span", { class: "tc-chip mono" }, subject);
  return h("a", { class: "tc-chip mono", href: `https://github.com/${m[1]}/issues/${m[2]}`, target: "_blank", rel: "noopener noreferrer" }, subject);
}

// A message carries its own address (`to`, `reply_to`) since id/to/reply_to exist on every line,
// so the page links what the shell wrote instead of guessing from the text.
export function mountTeam(el) {
  const out = h("div", { class: "tc-feed" });
  const side = h("nav", { class: "tc-side", "aria-label": t("team.which_channel") });
  const people = h("div", { class: "tc-people" });
  // The drafts a role wrote for the prompt that drives it. The owner reads the diff here and
  // decides: a role never rewrites what governs it without a person saying yes.
  const drafts = h("section", { class: "tc-drafts" });
  // A question waits here until a verdict answers it: a channel that draws screens and never closes a
  // decision produces artifacts and no progress (theory 15 of the research log).
  const asks = h("section", { class: "tc-asks" });
  let period = "today";
  let day = "";
  let roster = { members: [], team: "", channel: "core" };
  let channel = ""; // empty: every channel
  let channels = [];
  let counts = {};
  let timer = null;
  let stopped = false;
  let msgs = [];
  // The feed is rebuilt on every poll. Two things must survive that: which messages the reader
  // opened, and where they were reading. A long answer is a page of text here.
  const expanded = new Set();
  let sig = "";

  const periodSel = h("select", { "aria-label": t("team.which_period"), onchange: () => { period = periodSel.value; day = ""; dayPick.value = ""; load(); } },
    PERIODS.map((p) => h("option", { value: p }, t(`team.period_${p}`))));
  const dayPick = h("input", { type: "date", "aria-label": t("team.one_working_day"), onchange: () => {
    day = dayPick.value;
    if (day) { period = "day"; periodSel.value = "today"; }
    load();
  } });

  const text = h("textarea", { rows: "2", placeholder: t("team.write_as_the_po"), "aria-label": t("team.write_as_the_po"),
    onkeydown: (e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) say(); } });
  const kindSel = h("select", { "aria-label": t("team.the_kind_of_the_message") }, KINDS.map((k) => h("option", { value: k }, t(`team.kind_${k}`))));
  const send = h("button", { class: "primary", onclick: () => say() }, t("team.send"));

  // What the compose box answers: set by the reply button on a message, cleared once sent.
  let reply = null; // {id, role}
  const replyChip = h("div", { class: "tc-replying" });

  mount(el, h("div", { class: "tc" },
    h("div", { class: "tc-head" },
      h("div", {}, h("h1", {}, t("common.team")), h("p", { class: "muted" }, t("team.what_the_roles_said"))),
      h("div", { class: "row" }, periodSel, dayPick)),
    people,
    drafts,
    h("div", { class: "tc-body" }, side,
      h("section", { class: "tc-main" }, asks, out,
        h("div", { class: "tc-compose" }, h("div", { class: "tc-compose-input" }, replyChip, text), h("div", { class: "tc-compose-bar" }, kindSel, send))))));

  function range() {
    if (period === "day" && day) return `&from=${day}&to=${day}`;
    const now = Date.now();
    if (period === "24h") return `&from=${new Date(now - 864e5).toISOString()}`;
    if (period === "7d") return `&from=${new Date(now - 7 * 864e5).toISOString()}`;
    if (period === "today") { const d = new Date(); d.setHours(0, 0, 0, 0); return `&from=${d.toISOString()}`; }
    return "";
  }
  // The channel filter is client-side: one fetch feeds the sidebar counts and the feed.
  const url = () => `/api/team?limit=2000${range()}`;

  // A poll that brings nothing new leaves the feed alone, and a poll that does bring something
  // keeps the reader where they were: only the first load jumps to the last message.
  function ingest(r, first) {
    roster = r.roster && r.roster.members ? r.roster : roster;
    msgs = (r.messages || []).filter((m) => m.body && m.body.trim());
    channels = r.channels || [];
    counts = {};
    for (const m of msgs) counts[m.channel] = (counts[m.channel] || 0) + 1;
    paintPeople();
    paintSide();
    paintAsks();
    const last = msgs.length ? (msgs[msgs.length - 1].id || msgs[msgs.length - 1].at) : "";
    const next = `${msgs.length}|${last}|${channel}`;
    if (!first && next === sig) return;
    sig = next;
    paint(!!first);
  }

  function load() {
    clearInterval(timer);
    mount(out, skeleton());
    paintDrafts();
    getJSON(url()).then((r) => {
      ingest(r, true);
      if (!stopped && period !== "day") timer = setInterval(() => getJSON(url()).then((n) => ingest(n)).catch(() => {}), 10000);
    }).catch((err) => mount(out, failed(t("team.cannot_read_the_channel", [err.message]), load)));
  }

  function paintDrafts() {
    getJSON("/api/team/prompts").then((r) => {
      const list = r.proposals || [];
      if (!list.length) { mount(drafts); return; }
      mount(drafts,
        h("h2", {}, t("team.prompt_drafts")),
        h("p", { class: "muted" }, t("team.prompt_drafts_help", [r.target || ""])),
        list.map((p) => h("article", { class: "tc-draft" },
          h("div", { class: "tc-draft-head" },
            h("b", {}, p.role),
            h("span", { class: "muted" }, p.why || ""),
            h("button", { class: "primary", onclick: () => applyDraft(p) }, t("team.apply_prompt"))),
          h("pre", { class: "tc-diff" }, p.diff || ""))));
    }).catch(() => mount(drafts));
  }

  function applyDraft(p) {
    if (!confirm(t("team.apply_prompt_confirm", [p.role]))) return;
    postJSON("/api/team/prompts/apply", { id: p.id })
      .then(() => paintDrafts())
      .catch((err) => mount(drafts, failed(err.message, paintDrafts)));
  }

  function paintPeople() {
    const seen = new Map();
    for (const m of roster.members || []) seen.set(m.role, { human: m.human, duties: m.duties || [] });
    for (const m of msgs) if (!seen.has(m.role)) seen.set(m.role, { lab: true, duties: [] });
    const lastAt = new Map();
    for (const m of msgs) lastAt.set(m.role, m.at);
    mount(people, [...seen].map(([role, i]) =>
      h("span", { class: `tc-person${lastAt.has(role) ? "" : " idle"}`, title: (i.duties || []).join(", ") },
        avatar(role, i.human), h("b", {}, role),
        i.lab || LAB_ROLES.has(role) ? h("em", {}, t("team.lab")) : null)));
  }

  function paintSide() {
    const all = new Set([...channels, ...Object.keys(counts)]);
    const groups = { team: [], work: [], lab: [] };
    for (const c of all) groups[groupOf(c)].push(c);
    const item = (c, label) => h("button", { class: `tc-chan${channel === c ? " on" : ""}`, onclick: () => { channel = c; paintSide(); paint(true); } },
      h("span", { class: "tc-chan-name" }, label || c),
      counts[c] || c === "" ? h("span", { class: "tc-count" }, c === "" ? msgs.length : counts[c]) : null);
    const sect = (key, list) => list.length ? [h("div", { class: "tc-group" }, t(`team.group_${key}`)), list.sort().map((c) => item(c, c.replace(/^w-[a-z0-9]+-/, "")))] : [];
    mount(side, [item("", t("team.all_channels")), sect("team", groups.team), sect("work", groups.work), sect("lab", groups.lab)]);
  }

  function paintReply() {
    if (!reply) { mount(replyChip); return; }
    mount(replyChip,
      h("span", {}, t("team.replying_to", [reply.role])),
      h("button", { class: "link", onclick: () => { reply = null; paintReply(); } }, t("team.cancel_reply")));
  }

  function startReply(i) {
    const m = msgs[i];
    if (!m || !m.id) return;
    reply = { id: m.id, role: m.role };
    paintReply();
    text.focus();
  }

  function bubble(m, i, to, first, sameChannelView) {
    const member = (roster.members || []).find((x) => x.role === m.role);
    const human = member && member.human;
    const lab = LAB_ROLES.has(m.role) || groupOf(m.channel) === "lab";
    const mine = human && m.role === "po";
    const body = h("div", { class: "tc-body-text" }, renderMarkdown(m.body));
    const long = m.body.length > 700;
    const card = h("div", { class: `tc-bubble kind-${m.kind || "say"}${lab ? " lab" : ""}`, style: tint(m.role) },
      first ? h("div", { class: "tc-meta" },
        h("b", { class: "tc-name" }, m.role),
        h("span", { class: "tc-kind" }, t(`team.kind_${m.kind}`) || m.kind),
        !sameChannelView ? h("span", { class: "tc-chip" }, `# ${m.channel}`) : null,
        m.to ? h("span", { class: "tc-chip tc-to" }, `→ ${m.to}`) : null,
        m.subject ? subjectLink(m.subject) : null,
        h("time", {}, m.at.slice(11, 16))) : null,
      to >= 0 ? h("button", { class: "tc-reply", style: tint(msgs[to].role), onclick: () => jump(to) },
        h("b", {}, `↳ ${msgs[to].role}`), h("span", {}, msgs[to].body.replace(/\s+/g, " ").slice(0, 110))) : null,
      body,
      // Every message can be answered, including one that continues a speaker's own block.
      m.id ? h("button", { class: "link tc-answer", title: t("team.reply"), onclick: () => startReply(i) }, "↩") : null);
    if (long) {
      const key = m.id || `${m.at}|${m.role}`;
      if (!expanded.has(key)) body.classList.add("clamp");
      card.appendChild(h("button", { class: "tc-more", onclick: (e) => {
        const open = body.classList.toggle("clamp");
        if (open) expanded.delete(key); else expanded.add(key);
        e.target.textContent = open ? t("team.show_more") : t("team.show_less");
      } }, expanded.has(key) ? t("team.show_less") : t("team.show_more")));
    }
    return h("div", { class: `tc-row${mine ? " mine" : ""}${first ? " first" : ""}`, id: `tc-${i}` }, first ? avatar(m.role, human) : h("span", { class: "tc-av-gap" }), card);
  }

  function jump(i) {
    const n = document.getElementById(`tc-${i}`);
    if (!n) return;
    n.scrollIntoView({ block: "center", behavior: "smooth" });
    n.classList.add("flash");
    setTimeout(() => n.classList.remove("flash"), 1400);
  }

  // The asks nobody has answered with a verdict, newest last. Answering one is one click, and the
  // verdict names the message it answers, so the answer is a reply and not a new subject.
  function paintAsks() {
    const closed = new Set(msgs.map((m) => m.reply_to).filter(Boolean));
    const humans = new Set((roster.members || []).filter((x) => x.human).map((x) => x.role));
    const list = msgs
      .filter((m) => m.kind === "ask" && m.id && !humans.has(m.role) && !closed.has(m.id) && (!channel || m.channel === channel))
      .slice(-3)
      .reverse();
    if (!list.length) { mount(asks); return; }
    const verdict = (m, yes) => postJSON("/api/team/say", {
      channel: m.channel, role: "po", kind: "verdict",
      body: yes ? t("team.accept") : t("team.refuse"), reply_to: m.id,
    }).then(() => getJSON(url()).then((r) => ingest(r, true)))
      .catch((err) => mount(asks, failed(err.message, paintAsks)));
    mount(asks,
      h("h2", {}, t("team.open_questions")),
      list.map((m) => h("div", { class: "tc-ask" },
        h("div", { class: "tc-ask-text" }, h("b", {}, m.role), ` # ${m.channel} `, m.body.split("\n")[0].slice(0, 180)),
        h("div", { class: "row" },
          h("button", { class: "primary", onclick: () => verdict(m, true) }, t("team.accept")),
          h("button", { onclick: () => verdict(m, false) }, t("team.refuse"))))));
  }

  function paint(forceBottom) {
    const near = out.scrollHeight - out.scrollTop - out.clientHeight < 80;
    const keep = out.scrollTop;
    const view = msgs.map((m, i) => [m, i]).filter(([m]) => !channel || m.channel === channel);
    if (!view.length) { mount(out, h("div", { class: "empty" }, t("team.nothing_said_yet"))); return; }
    // A message names its parent by id; an id that is not in the window stays unanswered.
    const byID = new Map();
    msgs.forEach((m, i) => { if (m.id) byID.set(m.id, i); });
    let lastDay = "";
    let lastKey = "";
    let lastAt = 0;
    const blocks = [];
    for (const [m, i] of view) {
      const d = m.at.slice(0, 10);
      if (d !== lastDay) {
        lastDay = d; lastKey = "";
        blocks.push(h("div", { class: "tc-day" }, h("span", {}, new Date(`${d}T12:00:00`).toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" }))));
      }
      const key = `${m.channel}|${m.role}`;
      const to = m.reply_to ? (byID.has(m.reply_to) ? byID.get(m.reply_to) : -1) : -1;
      const at = Date.parse(m.at);
      // A message that names an addressee or a parent opens its own block: hiding its header would
      // hide who it was for.
      const first = key !== lastKey || at - lastAt > 6e5 || !!(m.to || m.reply_to);
      lastKey = key;
      lastAt = at;
      blocks.push(bubble(m, i, to >= 0 && msgs[to].channel === m.channel ? to : -1, first, !!channel));
    }
    mount(out, blocks);
    out.scrollTop = forceBottom || near ? out.scrollHeight : keep;
  }

  function say() {
    const body = text.value.trim();
    if (!body) return;
    send.disabled = true;
    // The box writes where the conversation is being read: the filter, else the newest message's
    // channel, else the roster's. A reply also names the message it answers.
    const target = channel || (msgs.length ? msgs[msgs.length - 1].channel : "") || roster.channel || "core";
    const payload = { channel: target, role: "po", kind: kindSel.value, body };
    if (reply) { payload.to = reply.role; payload.reply_to = reply.id; }
    postJSON("/api/team/say", payload)
      .then(() => { text.value = ""; reply = null; paintReply(); return getJSON(url()).then((r) => ingest(r, true)); })
      .catch((err) => mount(out, failed(t("team.cannot_write_in_the_channel", [err.message]), load)))
      .finally(() => { send.disabled = false; });
  }

  load();

  // A fetch that lands after the page is left must not arm a poll on a detached node.
  return { destroy() { stopped = true; clearInterval(timer); } };
}
