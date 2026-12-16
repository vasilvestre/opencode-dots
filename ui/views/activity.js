import { h, mount } from "../dom.js";
import { awf, getJSON, getText } from "../api.js";
import { ago, dur, elapsed, eventLine, formatLog, isHelper, when } from "../format.js";
import { toast } from "../toast.js";
import { confirmDialog, openModal } from "../modal.js";
import { openRunModal, openWorkflowByName, recalledRun, startRun } from "../run.js";
import { openAskModal } from "../ask.js";
import { openTranscriptModal } from "../transcript.js";
import { stepLabel, trailText } from "../steps.js";
import { t, ts } from "../i18n.js";

const REFRESH_MS = 5000;
const ARTIFACTS_MS = 15000;
const MAX_LOG_LINES = 800;

export function mountActivity(el) {
  const state = {
    executions: [],
    history: [],
    remote: { executors: [], executions: [], entries: [] },
    stats: { total: 0, failed: 0, avg: 0 },
    runs: [],
    targets: new Map(),
    routing: new Map(),
    filter: "",
    status: "all",
    page: 0,
    kinds: new Map(), // execution id -> "pr" | "issue"
    repo: "",
    picked: false, // the reader chose a repository; until then the rail's first one is shown
    itemFilter: "all",
    q: "",
    doneAll: false,
    open: new Set(), // keys of the items shown unfolded
    sig: "",
    artifacts: { reviews: [], replies: [], seen: [] },
  };
  const PAGE = 10; // history rows per page
  const DONE_LIMIT = 5; // finished items shown before folding
  const fileCache = new Map();
  const runCards = new Map(); // execution id -> {card, step, time, stream}
  const logText = new Map();

  // --- skeleton -----------------------------------------------------------
  const kpis = h("div", { class: "statusbar", "aria-label": t("activity.summary") });
  const runs = h("div", {});
  const remoteBox = h("div", { class: "stack" });
  const runsCount = h("span", { class: "muted" }, "");
  const historyBody = h("tbody", {});
  const historyCount = h("span", { class: "muted" }, "");
  const rail = h("nav", { class: "act-rail", "aria-label": t("activity.repos") });
  const main = h("div", { class: "stack" });
  const repoTitle = h("h2", {}, "");
  const repoSub = h("div", { class: "muted act-small" }, "");
  const itemSeg = h("div", { class: "seg", role: "group", "aria-label": t("activity.filter_items") });
  const itemSearch = h("input", {
    type: "search", placeholder: t("activity.filter_items"), "aria-label": t("activity.filter_items"),
    oninput: () => { state.q = itemSearch.value.trim(); state.sig = ""; renderItems(); },
  });
  const pager = h("div", { class: "pager" });

  const search = h("input", {
    type: "search",
    placeholder: t("activity.filter_by_workflow"),
    "aria-label": t("activity.filter_history_by_workflow"),
    oninput: () => { state.filter = search.value.trim().toLowerCase(); state.page = 0; renderHistory(); },
  });
  const status = h("select", {
    "aria-label": t("activity.filter_history_by_status"),
    onchange: () => { state.status = status.value; state.page = 0; renderHistory(); },
  },
  ["all", "succeeded", "failed", "running"].map((s) => h("option", { value: s }, s === "all" ? t("activity.all_statuses") : ts(s))),
  );

  const historySection = h("section", { id: "history" },
    h("div", { class: "section-head" },
      h("h2", {}, t("activity.all_runs")),
      historyCount,
      h("span", { class: "spacer" }),
      search,
      status,
      h("button", { class: "btn sm", onclick: () => refresh() }, t("activity.refresh")),
    ),
    h("div", { class: "table-wrap" },
      h("table", {},
        h("thead", {}, h("tr", {},
          h("th", {}, t("activity.workflow")), h("th", {}, t("common.status")), h("th", {}, t("activity.started")),
          h("th", {}, t("activity.duration")), h("th", {}, t("common.cost")),
          h("th", { class: "actions" }, ""),
        )),
        historyBody,
      ),
    ),
    pager,
  );

  mount(el,
    h("div", { class: "stack" },
      kpis,
      h("section", {},
        h("div", { class: "section-head" }, h("h2", {}, t("activity.running_now")), runsCount),
        runs,
        remoteBox,
      ),
      h("section", { class: "act-grid" },
        rail,
        h("div", { class: "stack" },
          h("div", { class: "act-head" }, h("div", {}, repoTitle, repoSub), h("span", { class: "spacer" }), itemSeg, itemSearch),
          main)),
      historySection,
    ),
  );
  renderSeg();

  // --- data ---------------------------------------------------------------
  async function refresh() {
    try {
      const [execRes, histRes, statsRes, logsRes, remote] = await Promise.all([
        awf("/api/executions"),
        awf("/api/history?limit=50"),
        awf("/api/history/stats"),
        getJSON("/api/logs").catch(() => []),
        getJSON("/api/remote-runs").catch(() => null),
      ]);
      state.remote = remote || { executors: [], executions: [], entries: [] };
      state.executions = execRes.body?.executions || [];
      state.runs = state.executions.filter((e) => e.status === "running");
      state.targets = new Map((logsRes || []).map((l) => [l.execution_id, targetOf(l)]));
      state.kinds = new Map((logsRes || []).filter((l) => l.pr || l.issue).map((l) => [l.execution_id, l.issue ? "issue" : "pr"]));
      state.routing = new Map((logsRes || []).filter((l) => l.provider).map((l) => [l.execution_id, { provider: l.provider, route: l.route }]));
      // Runs of an executor (another machine's awf) sit beside the local ones.
      state.history = attachLogIds(histRes.body?.entries || [], logsRes || [])
        .concat([...state.remote.entries, ...state.remote.executions.filter((e) => ["completed", "failed", "cancelled"].includes(e.status) && !state.remote.entries.some((h) => h.execution_id === e.execution_id))].map((e) => ({ ...e, logId: e.execution_id, rounds: [], cost: e.cost || 0, target: e.target || "", models: null, kind: e.kind || "", routing: e.provider ? { provider: e.provider, route: e.route } : null })))
        .sort((a, b) => String(b.started_at).localeCompare(String(a.started_at)));
      // Workflows named _x are called by another one; the caller's row stands for them.
      state.history = state.history.filter((e) => !isHelper(e.workflow_name));
      const s = statsRes.body || {};
      state.stats = { total: s.TotalExecutions || 0, failed: s.FailedCount || 0, avg: s.AvgDurationMs || 0 };
      renderKpis();
      renderRuns();
      renderRemote();
      renderHistory();
      renderItems();
    } catch {
      // app.js shows the awf banner; keep the last good data on screen.
      runsCount.textContent = t("activity.awf_unreachable");
    }
  }

  // awf records what each agent step cost; the backend sums it per run.
  async function runCost(id) {
    const q = new URLSearchParams({ id });
    try {
      const c = await getJSON(`/api/cost?${q}`);
      return c.available ? c : null;
    } catch {
      return null;
    }
  }

  function money(c) {
    return c.cost >= 0.01 ? `$${c.cost.toFixed(3)}` : `$${c.cost.toFixed(4)}`;
  }

  async function refreshArtifacts() {
    try {
      const data = await getJSON("/api/artifacts");
      state.artifacts = data;
      renderItems();
      renderKpis();
    } catch {
      // Keep the previous artifacts; the header pill reports the backend.
    }
  }

  // awf history records carry their own id, not the execution id, so rows join
  // on workflow plus start second, the key the backend writes to
  // logs/index.jsonl. Two runs can start in the same second: take each id once.
  function attachLogIds(entries, logs) {
    const byKey = new Map();
    const costs = new Map();
    const roundsById = new Map();
    const models = new Map();
    const wanted = new Map();
    for (const e of entries) {
      const key = runKey(e.workflow_name, e.started_at);
      wanted.set(key, (wanted.get(key) || 0) + 1);
    }
    const add = (workflow, startedAt, id, cost, rounds) => {
      const key = runKey(workflow, startedAt);
      const ids = byKey.get(key) || [];
      if (!ids.includes(id)) byKey.set(key, [...ids, id]);
      if (cost) costs.set(id, cost);
      if (rounds?.length) roundsById.set(id, rounds);
    };
    for (const l of logs) {
      add(l.workflow_name, l.started_at, l.execution_id, l.cost, l.rounds);
      if (l.models) models.set(l.execution_id, l.models);
    }
    for (const e of state.executions) add(e.workflow_name, e.started_at, e.execution_id, 0);
    return entries.map((e) => {
      const key = runKey(e.workflow_name, e.started_at);
      const list = byKey.get(key);
      const logId = list?.length && list.length === wanted.get(key) ? list.shift() : undefined;
      wanted.set(key, wanted.get(key) - 1);
      return { ...e, logId, rounds: (logId && roundsById.get(logId)) || [], cost: (logId && costs.get(logId)) || 0, target: (logId && state.targets.get(logId)) || "", models: (logId && models.get(logId)) || null, kind: (logId && state.kinds.get(logId)) || "", routing: (logId && state.routing.get(logId)) || null };
    });
  }

  // targetOf names the run target from the fields the backend parsed out of
  // the log: "owner/repo#123" for a review, "owner/repo#7" for an issue.
  function targetOf(row) {
    const num = row.pr || row.issue;
    return row.repo && num ? `${row.repo}#${num}` : "";
  }

  // --- summary ------------------------------------------------------------
  function renderKpis() {
    const failed = state.stats.failed;
    const stat = (label, value, { tone = "", onclick = null, title = "" } = {}) =>
      h(onclick ? "button" : "div", { class: `stat ${tone}`, onclick, title },
        h("b", {}, String(value)), h("span", {}, label));
    mount(kpis,
      stat(ts("running"), state.runs.length + liveRemote().length, { tone: state.runs.length + liveRemote().length ? "live" : "" }),
      stat(ts("failed"), failed, {
        tone: failed ? "bad" : "",
        title: failed ? t("activity.show_the_failed_runs_in") : "",
        onclick: failed ? () => {
          state.status = "failed";
          status.value = "failed";
          state.page = 0;
          renderHistory();
          historySection.scrollIntoView({ behavior: "smooth", block: "start" });
        } : null,
      }),
      stat(ts("recorded"), state.stats.total),
      stat(t("activity.avg_duration"), dur(state.stats.avg)),
    );
  }

  // --- running runs -------------------------------------------------------
  // Runs an executor reports as running: lines, not cards, since this machine has no log of them.
  const liveRemote = () => state.remote.executions.filter((e) => e.status === "running" && !isHelper(e.workflow_name));

  function renderRuns() {
    const total = state.runs.length + liveRemote().length;
    runsCount.textContent = total ? `${total} running` : t("activity.nothing_running");
    const alive = new Set(state.runs.map((e) => e.execution_id));
    for (const [id, entry] of runCards) {
      if (!alive.has(id)) {
        entry.stream?.close();
        entry.card.remove();
        runCards.delete(id);
      }
    }
    if (!state.runs.length) {
      // The empty notice is only true when no executor is running something either.
      if (liveRemote().length) runs.replaceChildren();
      else mount(runs, h("div", { class: "empty" }, t("activity.no_workflow_running_the_watcher")));
      return;
    }
    if (runs.querySelector(".empty")) runs.replaceChildren();
    for (const run of state.runs) {
      let entry = runCards.get(run.execution_id);
      if (!entry) {
        entry = createRunCard(run);
        runCards.set(run.execution_id, entry);
        runs.appendChild(entry.card);
      }
      const trail = trailText(run.workflow_name, entry.steps);
      entry.step.textContent = trail || (run.current_step ? stepLabel(run.workflow_name, run.current_step) : "starting");
      entry.step.title = run.current_step ? t("activity.current_step", [run.current_step]) : "";
      entry.target.textContent = state.targets.get(run.execution_id) || "";
      mount(entry.routing, routingChips(state.routing.get(run.execution_id)));
      entry.updateCost();
      entry.time.textContent = elapsed(run.started_at);
      const pre = entry.pre;
      const text = logText.get(run.execution_id);
      if (text && pre.textContent !== text) pre.textContent = text;
    }
  }

  // The executors run tasks this machine only watches. Their live runs have no
  // log here, so they are listed as lines, not as cards with a stream.
  function renderRemote() {
    const live = liveRemote();
    const down = state.remote.executors.filter((x) => !x.up);
    mount(remoteBox, [
      ...live.map((e) => h("div", { class: "row" },
        h("b", {}, e.workflow_name),
        h("span", { class: "badge running" }, t("activity.on_executor", [e.executor])),
        h("span", { class: "muted" }, e.current_step ? stepLabel(e.workflow_name, e.current_step) : "starting"),
        h("span", { class: "muted num" }, elapsed(e.started_at)))),
      ...down.map((x) => h("div", { class: "muted" },
        t("activity.executor_is_unreachable_its_runs", [x.name, x.checked ? ` (${ago(x.checked)})` : ""]))),
    ]);
  }

  function createRunCard(run) {
    const step = h("span", { class: "step muted" }, "starting");
    const target = h("span", { class: "muted", title: t("activity.target_guessed_from_the_run") }, state.targets.get(run.execution_id) || "");
    const routing = h("span", { class: "chips" }, routingChips(state.routing.get(run.execution_id)));
    const costEl = h("span", { class: "cost muted num" });
    const time = h("span", { class: "time muted num" });
    const pre = h("pre", { class: "log" }, logText.get(run.execution_id) || t("activity.connecting_to_the_stream"));
    const card = h("div", { class: "run" },
      h("div", { class: "row" },
        h("b", {}, run.workflow_name),
        target,
        routing,
        h("span", { class: "badge running" }, ts("running")),
        step,
        costEl,
        h("span", { class: "spacer" }),
        time,
        h("button", {
          class: "btn danger sm",
          onclick: () => cancelRun(run),
        }, t("common.cancel")),
      ),
      h("div", { class: "bar", role: "progressbar", "aria-label": t("activity.run_in_progress") }, h("i")),
      h("details", {}, h("summary", {}, t("activity.live_log")), pre),
    );
    const steps = [];
    const stream = follow(run.execution_id, (text) => {
      logText.set(run.execution_id, text);
      if (pre.isConnected) {
        pre.textContent = text;
        pre.scrollTop = pre.scrollHeight;
      }
    }, (name) => {
      if (name === null) steps.length = 0;
      else steps.push(name);
      step.textContent = trailText(run.workflow_name, steps);
    });
    const updateCost = async () => {
      const c = await runCost(run.execution_id);
      if (!c?.cost) return;
      costEl.textContent = money(c);
      costEl.title = t("activity.agent_step_so_far", [c.steps, c.steps === 1 ? "" : "s"]);
    };
    updateCost();
    return { card, step, steps, target, routing, costEl, time, pre, stream, updateCost };
  }

  // The backend records awf's single event stream, so the page tails that file
  // instead of opening awf's stream: a second reader would steal events from the
  // recorder. Tailing also replays the steps that ran before the page opened.
  function follow(id, paint, onStep) {
    let text = logText.get(id) || "";
    let poll = null;
    const es = new EventSource(`/api/stream?id=${encodeURIComponent(id)}`);
    // A reconnect replays the run from its first event: start the trail over.
    es.onopen = () => onStep?.(null);
    es.onmessage = (ev) => {
      let data;
      try { data = JSON.parse(ev.data); } catch { return; }
      const kind = data.kind || "event";
      if (kind === "step.started" && data.step) onStep?.(data.step);
      text = trimLines(`${text + eventLine({ ...data, kind })}\n`, MAX_LOG_LINES);
      paint(text);
      if (kind === "workflow.completed" || kind === "workflow.failed") {
        es.close();
        clearInterval(poll);
        setTimeout(refresh, 800);
      }
    };
    es.onerror = () => {
      if (es.readyState !== EventSource.CLOSED) return;
      es.close();
      if (poll) return;
      poll = setInterval(async () => {
        try {
          text = formatLog(await getText(`/api/log?id=${encodeURIComponent(id)}`));
          paint(text);
        } catch { /* the recorder may not have written yet */ }
      }, 2500);
    };
    return {
      close() { es.close(); clearInterval(poll); },
    };
  }

  async function cancelRun(run) {
    const ok = await confirmDialog({
      title: t("activity.cancel", [run.workflow_name]),
      message: t("activity.awf_stops_the_run_at"),
      confirm: t("activity.cancel_the_run"),
      danger: true,
    });
    if (!ok) return;
    try {
      await awf(`/api/executions/${encodeURIComponent(run.execution_id)}`, { method: "DELETE" });
      toast(t("activity.cancelled", [run.workflow_name]), { tone: "ok" });
      refresh();
    } catch (err) {
      toast(t("activity.awf_refused_the_cancel", [err.message]), { tone: "err" });
    }
  }

  function costOf(e) {
    return e.cost || 0;
  }

  function costCell(e) {
    const c = costOf(e);
    return c ? money({ cost: c }) : h("span", { class: "muted" }, "—");
  }

  // routingChips names the agent CLI a run used and, for fix-issue, whether the
  // token could push to the repository ("owned") or the branch went through a
  // fork ("external"). A run with no recorded state shows nothing.
  function routingChips(routing) {
    if (!routing?.provider) return [];
    const chips = [h("span", { class: `chip provider-${routing.provider}`, title: t("activity.agent_cli_the_steps_ran") }, routing.provider)];
    if (routing.route) {
      chips.push(h("span", {
        class: "chip",
        title: routing.route === "external" ? t("activity.the_token_cannot_push_here") : t("activity.the_token_can_push_here"),
      }, routing.route));
    }
    return chips;
  }

  function modelChips(models, routing) {
    const pairs = models && Object.entries(models);
    const chips = [
      ...routingChips(routing),
      ...(pairs || []).map(([key, value]) =>
        h("span", { class: "chip", title: `${key}=${value}` }, `${key.replace(/_model$/, "")}: ${value}`)),
    ];
    return chips.length ? h("span", { class: "chips" }, chips) : null;
  }

  // renderPager keeps the newest runs first and lets the table stay compact.
  function renderPager(total, pages) {
    if (total <= PAGE) {
      mount(pager);
      return;
    }
    const from = state.page * PAGE + 1;
    const to = Math.min(total, (state.page + 1) * PAGE);
    mount(pager,
      h("span", { class: "muted" }, `${from}–${to} of ${total}`),
      h("span", { class: "spacer" }),
      h("button", {
        class: "btn ghost sm",
        disabled: state.page === 0,
        onclick: () => { state.page = Math.max(0, state.page - 1); renderHistory(); },
      }, t("activity.newer")),
      h("span", { class: "muted num" }, `${state.page + 1} / ${pages}`),
      h("button", {
        class: "btn ghost sm",
        disabled: state.page >= pages - 1,
        onclick: () => { state.page = Math.min(pages - 1, state.page + 1); renderHistory(); },
      }, t("activity.older")),
    );
  }

  function renderHistory() {
    const rows = state.history.filter((e) =>
      (!state.filter || (e.workflow_name || "").toLowerCase().includes(state.filter)) &&
      (state.status === "all" || e.status === state.status));
    historyCount.textContent = t("activity.of_total", [rows.length, state.history.length]);
    const pages = Math.max(1, Math.ceil(rows.length / PAGE));
    state.page = Math.min(state.page, pages - 1);
    const shown = rows.slice(state.page * PAGE, state.page * PAGE + PAGE);
    renderPager(rows.length, pages);
    if (!shown.length) {
      mount(historyBody, h("tr", {}, h("td", { colspan: "6" }, h("div", { class: "empty" },
        state.history.length ? t("activity.no_run_matches_the_filter") : t("activity.no_finished_run_recorded_yet")))));
      return;
    }
    mount(historyBody, shown.map((e) => h("tr", {},
      h("td", {},
        h("b", {}, e.workflow_name),
        e.executor ? h("span", { class: "badge", title: t("activity.ran_on_another_machine_s") }, ` ${e.executor}`) : null,
        e.target ? h("span", { class: "muted", title: t("activity.target_guessed_from_the_run") }, ` ${e.target}`) : null,
        e.routing?.provider ? h("span", { class: "chips", style: { display: "inline-flex", marginLeft: "6px" } }, routingChips(e.routing)) : null),
      h("td", {}, h("span", { class: `badge ${e.status}` }, ts(e.status)),
        e.error ? h("span", { class: "badge failed", title: e.error }, e.error) : null),
      h("td", { class: "num muted", title: when(e.started_at) }, ago(e.started_at)),
      h("td", { class: "num" }, dur(e.duration_ms)),
      h("td", { class: "num" }, costCell(e)),
      h("td", { class: "actions" },
        h("button", {
          class: "btn sm",
          disabled: !e.logId,
          title: e.logId ? t("activity.steps_timing_and_log_of") : e.executor ? t("activity.the_log_of_this_run", [e.executor]) : t("activity.no_log_recorded_for_this"),
          onclick: () => showLog(e),
        }, t("common.details")),
        h("button", { class: "btn ghost sm", disabled: !!e.executor && !e.replayable, title: e.executor && !e.replayable ? t("activity.replay_from", [e.executor]) : t("activity.run_again", [e.workflow_name]), onclick: () => replay(e) }, t("activity.replay")),
      ),
    )));
  }

  async function copyId(id) {
    try {
      await navigator.clipboard.writeText(id);
      toast(t("activity.run_id_copied", [id]), { tone: "info" });
    } catch {
      toast(t("activity.run_id", [id]), { tone: "info", timeout: 15000 });
    }
  }

  // replay opens the run dialog of the same workflow. The inputs come from the
  // page's own record when it started the run, otherwise from the run log.
  async function replay(entry) {
    let info = { workflow: entry.workflow_name, scope: "global", inputs: {}, source: "none" };
    try {
      const q = new URLSearchParams({ workflow: entry.workflow_name || "" });
      if (entry.logId) q.set("id", entry.logId);
      info = await getJSON(`/api/replay?${q}`);
    } catch (err) {
      toast(t("activity.cannot_read_what_this_run", [err.message]), { tone: "err" });
    }
    const recalled = recalledRun(entry.logId);
    const prefill = recalled?.inputs || info.inputs || {};
    let detail;
    try {
      detail = (await awf(`/api/workflows/${encodeURIComponent(info.scope)}/${encodeURIComponent(info.workflow)}`)).body;
    } catch (err) {
      toast(t("activity.cannot_load", [info.workflow, err.message]), { tone: "err" });
      return;
    }
    const note = recalled
      ? t("activity.same_inputs_as_the_run")
      : info.source === "log"
        ? t("activity.these_inputs_are_read_back")
        : t("activity.no_record_of_what_this");
    openRunModal({
      scope: info.scope,
      name: info.workflow,
      queue: !!entry.replayable, // a run a worker did is run again through the queue, not on this awf
      inputs: detail.Inputs || [],
      prefill,
      note,
      onStarted: (id) => {
        toast(t("common.run_started", [String(id).slice(0, 8)]), { tone: "ok" });
        refresh();
      },
    });
  }

  // The timeline answers "why did this run take seven minutes": awf stamps
  // every step, so the split between a slow agent step and a slow command is
  // measured, not guessed. The raw log stays below it.
  async function timeline(id) {
    let run;
    try {
      run = await getJSON(`/api/run?id=${encodeURIComponent(id)}`);
    } catch {
      return null;
    }
    if (!run.steps?.length) return null;
    let sess = [];
    try {
      sess = (await getJSON(`/api/sessions?id=${encodeURIComponent(id)}`)).sessions || [];
    } catch { /* the sessions column is optional */ }
    const sessionCell = (name) => h("td", { class: "muted" }, sess.filter((x) => x.step === name).map((x) =>
      h("button", {
        class: "link mono",
        title: t("activity.open_the_transcript"),
        onclick: () => openTranscriptModal({ session: x.id, title: `${name} · ${x.model || x.id.slice(-8)}` }),
      },
        t("activity.tools_out", [x.id.slice(-8), x.model || "", x.tool_calls, x.output_tokens]),
        x.loop ? h("span", { class: "badge failed" }, ts("loop")) : null,
        x.orphan ? h("span", { class: "badge failed" }, ts("orphan")) : null)));
    const rows = run.steps.map((s) => h("tr", {},
      h("td", {}, s.name),
      h("td", { class: "muted" }, s.kind),
      h("td", { class: "muted" }, s.error ? h("span", { class: "badge failed" }, ts("error")) : s.status),
      h("td", { class: "num" }, dur(s.ms)),
      h("td", { class: "num" }, s.cost ? money(s) : "—"),
      h("td", { class: "num muted" }, s.prompt ? `${s.prompt} → ${s.answer}` : ""),
      sessionCell(s.name),
    ));
    return h("div", { class: "table-wrap", style: { marginBottom: "12px" } },
      h("table", {},
        h("thead", {}, h("tr", {},
          h("th", {}, t("activity.step")), h("th", {}, t("activity.kind")), h("th", {}, t("common.status")),
          h("th", { class: "num" }, t("activity.time")), h("th", { class: "num" }, t("common.cost")),
          h("th", { class: "num", title: t("activity.prompt_bytes_answer_bytes") }, t("common.prompt")),
          h("th", { title: t("activity.opencode_session_behind_the_step") }, t("activity.session")),
        )),
        h("tbody", {}, rows),
      ),
    );
  }

  async function showLog(entry) {
    const pre = h("pre", { style: { maxHeight: "60vh" } }, "loading…");
    const slot = h("div", {});
    const rounds = h("div", {});
    const modal = openModal({
      title: `${entry.workflow_name} · ${when(entry.started_at)} · ${entry.logId ? entry.logId.slice(0, 8) : "no id"}`,
      body: h("div", {},
        h("div", { class: "row", style: { marginBottom: "12px" } },
          h("span", { class: `badge ${entry.status}` }, ts(entry.status)),
          entry.target ? h("span", { class: "muted" }, entry.target) : null,
          modelChips(entry.models, entry.routing),
          h("span", { class: "spacer" }),
          improveButton(entry),
          entry.logId
            ? h("button", { class: "btn ghost sm mono", title: t("activity.copy_the_run_id"), onclick: () => copyId(entry.logId) }, entry.logId.slice(0, 8))
            : null,
        ),
        slot, rounds, pre),
    });
    if (entry.rounds?.length) {
      mount(rounds, entry.rounds.flatMap((p) => {
        const n = /diff\.round(\d+)\.patch$/.exec(p)?.[1];
        return n ? [artifactDetails(p, t("activity.diff_round", [n]))] : [];
      }));
    }
    if (entry.logId) {
      const tl = await timeline(entry.logId);
      if (tl) mount(slot, tl);
    }
    try {
      const raw = await getText(`/api/stream?id=${encodeURIComponent(entry.logId)}`);
      pre.textContent = formatLog(raw) || t("activity.the_log_is_empty");
      const c = await runCost(entry.logId);
      if (c?.cost) modal.querySelector("h2").textContent += ` · ${money(c)}`;
    } catch (err) {
      pre.textContent = t("activity.no_log_on_disk_for", [err.message]);
    }
    return modal;
  }

  // Improve writes the failure into the Ask conversation on the run's pull request: the agent
  // proposes the change to the workflow or its prompt, and the operator applies it in the editor.
  // A run with no pull request has no thread to continue, so it gets no button.
  function improveButton(entry) {
    const m = parseTarget(entry.target);
    if (!entry.logId || !m) return null;
    const why = entry.error ? ` : ${entry.error}` : "";
    return h("button", {
      class: "btn ghost sm",
      title: t("activity.improve_hint"),
      onclick: () => openAskModal({
        repo: m[1],
        pr: m[2],
        title: t("activity.improve_title", [entry.workflow_name, entry.logId.slice(0, 8)]),
        question: t("activity.improve_question", [entry.workflow_name, entry.logId.slice(0, 8), ts(entry.status), why]),
      }),
    }, t("activity.improve"));
  }

  // --- repository view ----------------------------------------------------
  // One repository at a time: a rail of repositories, and for the chosen one a
  // list of its pull requests and issues grouped by what the dot is doing with
  // them. An item is joined from the review/reply artifacts (title, state) and
  // from the runs whose target is "owner/repo#N".
  const isDone = (st) => st === "MERGED" || st === "CLOSED";
  const parseTarget = (s) => /^(.+)#(\d+)$/.exec(s || "");

  function buildItems() {
    const items = new Map();
    const get = (repo, num, kind) => {
      const key = `${repo}#${num}`;
      if (!items.has(key)) items.set(key, { key, repo, num: String(num), kind: kind || "", title: "", state: "", author: "", url: "", head: "", closes: [], children: [], parent: null, review: null, reply: null, runs: [], live: false, source: "" });
      return items.get(key);
    };
    for (const r of state.artifacts.reviews) {
      if (!r.repo || !r.pr) continue;
      Object.assign(get(r.repo, r.pr, "pr"), { title: r.title || "", state: r.state || "", author: r.author || "", url: r.url || "", review: r });
    }
    for (const r of state.artifacts.replies) {
      if (!r.repo || !r.pr) continue;
      const it = get(r.repo, r.pr, "pr");
      it.reply = r;
      it.title ||= r.title || "";
      it.state ||= r.state || "";
      it.author ||= r.author || "";
      it.url ||= r.url || "";
    }
    // What GitHub says now, for the items a run touched (bin/pr-states): wins over a run's guess.
    for (const x of state.artifacts.items || []) {
      const it = get(x.repo, x.num, x.kind);
      Object.assign(it, { kind: x.kind || it.kind, state: x.state || it.state });
      it.title ||= x.title || "";
      it.author ||= x.author || "";
      it.url ||= x.url || "";
      it.head = x.head || "";
      it.closes = x.closes || [];
      it.checks = x.checks || "";
      it.source = x.source || it.source || "";
    }
    const addRun = (target, kind, run) => {
      const m = parseTarget(target);
      if (!m) return;
      const it = get(m[1], m[2], kind);
      it.kind ||= kind;
      it.runs.push(run);
      if (run.status === "running") it.live = true;
    };
    for (const e of state.history) addRun(e.target, e.kind, e);
    for (const e of state.runs) addRun(state.targets.get(e.execution_id), state.kinds.get(e.execution_id) || "", { ...e, status: "running", logId: "" });
    for (const e of liveRemote()) addRun(e.target, "", { ...e, status: "running", logId: "" });
    // A pull request owns the issues it closes: they are drawn under it, not on their own.
    for (const pr of items.values()) {
      for (const n of pr.closes) {
        const issue = items.get(`${pr.repo}#${n}`);
        if (issue && !issue.parent && issue !== pr) { issue.parent = pr; pr.children.push(issue); }
      }
    }
    for (const it of items.values()) {
      it.kind ||= "pr";
      it.runs.sort((a, b) => String(b.started_at).localeCompare(String(a.started_at)));
    }
    return [...items.values()];
  }

  // An item no artifact describes (a review folder was pruned, or only an issue run touched it) has no
  // state: its last run says whether anything is left to do. A failed run still needs a look.
  const finished = (it) => isDone(it.state) || (!it.state && !it.live && ["succeeded", "completed"].includes(it.runs[0]?.status));
  const latest = (it) => it.runs[0]?.started_at || "";
  const failedNow = (it) => !finished(it) && !it.live && it.runs[0]?.status === "failed";
  // A pull request and the issues it closes make one group, judged together.
  const family = (it) => [it, ...it.children];
  const groupLive = (it) => family(it).some((x) => x.live);
  const groupDone = (it) => !groupLive(it) && family(it).every(finished);
  const groupLatest = (it) => family(it).map(latest).sort().pop() || "";

  function repoSummaries(items) {
    const byRepo = new Map();
    for (const it of items.filter((x) => !x.parent)) {
      const r = byRepo.get(it.repo) || { name: it.repo, live: 0, bad: 0, open: 0, last: "" };
      if (groupLive(it)) r.live++;
      if (family(it).some(failedNow)) r.bad++;
      if (!groupDone(it)) r.open++;
      if (groupLatest(it) > r.last) r.last = groupLatest(it);
      byRepo.set(it.repo, r);
    }
    return [...byRepo.values()].sort((a, b) => (b.live > 0) - (a.live > 0) || (b.bad > 0) - (a.bad > 0) || b.last.localeCompare(a.last) || a.name.localeCompare(b.name));
  }

  function renderSeg() {
    mount(itemSeg, [["all", t("activity.items_all")], ["open", t("activity.items_open")], ["closed", t("activity.items_closed")]].map(([key, label]) =>
      h("button", {
        "aria-selected": String(state.itemFilter === key),
        onclick: () => { state.itemFilter = key; state.sig = ""; renderSeg(); renderItems(); },
      }, label)));
  }

  function renderItems() {
    const items = buildItems();
    const repos = repoSummaries(items);
    if (!state.picked || !repos.some((r) => r.name === state.repo)) state.repo = repos[0]?.name || "";
    const mine = items.filter((i) => i.repo === state.repo);
    const q = state.q.toLowerCase();
    const matches = (i) => !q || `#${i.num} ${i.title}`.toLowerCase().includes(q);
    const shown = mine.filter((i) => !i.parent && family(i).some(matches));
    // The page polls every few seconds: skip a repaint when nothing changed, or an
    // opened review would fold itself shut under the reader.
    const sig = JSON.stringify([state.repo, state.itemFilter, state.q, state.doneAll, [...state.open], Math.floor(Date.now() / 60000),
      repos.map((r) => [r.name, r.live, r.bad, r.open]),
      mine.map((i) => [i.key, i.state, i.title, !!i.review?.has_review, !!i.reply?.has_reply, i.runs.map((r) => [r.workflow_name, r.started_at, r.status, r.cost || 0]), i.source])]);
    if (sig === state.sig) return;
    state.sig = sig;

    mount(rail, [
      h("div", { class: "act-rail-h" }, t("activity.repos"), h("span", {}, String(repos.length))),
      ...repos.map((r) => {
        const [owner, name] = r.name.split("/");
        return h("button", {
          class: "act-rr", "aria-current": String(r.name === state.repo),
          onclick: () => { state.repo = r.name; state.picked = true; state.doneAll = false; state.sig = ""; renderItems(); },
        },
        h("i", { class: `act-dot ${r.live ? "live" : r.bad ? "bad" : ""}`, "aria-hidden": "true" }),
        h("span", { class: "act-rn" }, name ? `${owner}/` : "", h("b", {}, name || owner)),
        r.live ? h("em", { class: "live" }, String(r.live)) : null,
        r.bad ? h("em", { class: "bad" }, String(r.bad)) : null,
        h("em", {}, String(r.open)));
      }),
    ]);

    const cur = repos.find((r) => r.name === state.repo);
    repoTitle.textContent = state.repo || "";
    repoSub.textContent = cur ? `${t("activity.items_open_count", [cur.open])}${cur.last ? ` · ${t("activity.last_run", [ago(cur.last)])}` : ""}` : "";
    if (!repos.length) {
      mount(main, h("div", { class: "empty" }, t("activity.no_items")));
      return;
    }

    const live = shown.filter(groupLive);
    const waiting = shown.filter((i) => !groupLive(i) && !groupDone(i));
    const done = shown.filter(groupDone);
    const byRecent = (a, b) => groupLatest(b).localeCompare(groupLatest(a));
    const doneRows = state.doneAll || state.itemFilter === "closed" ? done : done.slice(0, DONE_LIMIT);
    const group = (tone, label, rows, extra) => rows.length
      ? h("section", {},
        h("div", { class: "act-group" }, h("span", { class: `act-gt ${tone}` }, label), h("span", { class: "muted" }, String(rows.length)), h("span", { class: "spacer" }), extra),
        h("div", { class: "act-list" }, rows.sort(byRecent).map(itemRow)))
      : null;
    const only = state.itemFilter;
    const blocks = [
      only === "closed" ? null : group("live", t("activity.group_live"), live),
      only === "closed" ? null : group("warn", t("activity.group_waiting"), waiting),
      only === "open" ? null : group("ok", t("activity.group_done"), doneRows,
        done.length > DONE_LIMIT && only === "all"
          ? h("button", { class: "btn ghost sm", onclick: () => { state.doneAll = !state.doneAll; state.sig = ""; renderItems(); } },
            state.doneAll ? t("activity.show_fewer") : t("activity.show_all", [done.length]))
          : null),
    ].filter(Boolean);
    mount(main, blocks.length ? blocks : h("div", { class: "empty" }, t("activity.no_item_matches")));
  }

  // itemRow draws a pull request with the issues it closes beneath it, or a lone item.
  function itemRow(it) {
    return h("div", { class: "act-family" }, itemCard(it), it.children.map((c) => itemCard(c, true)));
  }

  function itemCard(it, child = false) {
    const open = state.open.has(it.key);
    const stateWord = it.state === "MERGED" ? ts("merged") : it.state === "CLOSED" ? ts("closed") : it.state ? t("activity.state_open") : "";
    const latestPerWorkflow = [...new Map(it.runs.map((r) => [r.workflow_name, r]).reverse()).values()].sort((a, b) => String(b.started_at).localeCompare(String(a.started_at))).slice(0, 3);
    const total = it.runs.reduce((n, r) => n + (r.cost || 0), 0);
    return h("div", { class: `act-item${child ? " child" : ""}${open ? " open" : ""}${finished(it) ? " done" : ""}` },
      h("div", { class: "act-line" },
      h("button", {
        class: "act-row", "aria-expanded": String(open),
        onclick: () => { open ? state.open.delete(it.key) : state.open.add(it.key); state.sig = ""; renderItems(); },
      },
      h("span", { class: `act-ic ${it.kind} ${it.state.toLowerCase()}`, "aria-hidden": "true" }),
      h("span", { class: "act-rt" },
        h("b", {}, `#${it.num}`, it.title ? ` ${it.title}` : ""),
        h("span", { class: "act-sub" },
          h("span", { class: `act-st ${it.state.toLowerCase()}` }, [it.kind === "issue" ? t("activity.kind_issue") : t("activity.kind_pr"), stateWord].filter(Boolean).join(" · ")),
          it.source ? h("span", { class: "tc-chip mono" }, it.source) : null,
          it.author ? h("span", {}, `@${it.author}`) : null,
          it.reply?.has_reply ? h("span", {}, t("activity.reply_drafted")) : it.review?.has_review ? h("span", {}, t("activity.review_written")) : null)),
      h("span", { class: "act-wf" }, latestPerWorkflow.map((r) => h("span", { class: `badge ${r.status}` }, r.workflow_name))),
      h("span", { class: "num muted" }, it.live ? "" : latest(it) ? ago(latest(it)) : "", total ? ` · ${money({ cost: total })}` : "")),
      quickActions(it)),
      open ? itemDetail(it) : null);
  }

  // The fast actions: start the workflow that fits this item, with no dialog. The target comes
  // from the item (bin/pr-states keeps the head commit), the other inputs from the last run of
  // that workflow. Offered only on an unfinished item nothing is running on.
  const QUICK = {
    pr: [
      { wf: "review-pr", label: "activity.review_again", hint: "activity.review_again_hint", needsHead: true },
      { wf: "reply-pr", label: "activity.reply", hint: "activity.reply_hint", needsHead: true },
      { wf: "fix-ci", label: "activity.fix_ci", hint: "activity.fix_ci_hint", needsHead: true, checks: "failing" },
    ],
    issue: [{ wf: "fix-issue", label: "activity.fix", hint: "activity.fix_hint" }],
  };

  function quickActions(it) {
    if (!it.repo || finished(it) || it.live) return null;
    return (QUICK[it.kind] || [])
      .filter((action) => !action.checks || it.checks === action.checks)
      .map((action) => quickButton(it, action));
  }

  function quickButton(it, action) {
    const btn = h("button", {
      class: "btn sm act-quick",
      title: t(action.hint),
      disabled: !!action.needsHead && !it.head,
    }, t(action.label));
    btn.onclick = async () => {
      btn.disabled = true;
      try {
        const last = it.runs.find((r) => r.workflow_name === action.wf && r.status !== "running");
        const q = new URLSearchParams({ workflow: action.wf, ...(last?.logId ? { id: last.logId } : {}) });
        const info = await getJSON(`/api/replay?${q}`);
        const inputs = { ...info.inputs, ...(recalledRun(last?.logId)?.inputs || {}), repo: it.repo };
        if (it.kind === "issue") inputs.issue = String(it.num);
        else inputs.pr = String(it.num);
        if (it.head) inputs.sha = it.head;
        if (action.needsHead && !inputs.sha) throw new Error(t("activity.no_head_commit"));
        const id = await startRun({ scope: info.scope, name: action.wf, inputs, queue: !!last?.replayable });
        toast(t("common.run_started", [String(id).slice(0, 8)]), { tone: "ok" });
        refresh();
      } catch (err) {
        toast(t("run.run_refused", [err.body?.error || err.message]), { tone: "err", timeout: 9000 });
        btn.disabled = false;
      }
    };
    return btn;
  }

  function itemDetail(it) {
    const art = (r, dir, label) => r?.id ? artifactDetails(`${dir}/${r.id}/${label}`, label.replace(/\.\w+$/, "")) : null;
    return h("div", { class: "act-detail" },
      it.runs.length
        ? h("div", { class: "act-runs" }, it.runs.map((e) => h("div", { class: "act-run" },
          h("b", {}, e.workflow_name),
          h("span", { class: `badge ${e.status}` }, ts(e.status)),
          e.error ? h("span", { class: "badge failed", title: e.error }, e.error) : null,
          e.executor ? h("span", { class: "badge", title: t("activity.ran_on_another_machine_s") }, e.executor) : null,
          h("span", { class: "muted num", title: when(e.started_at) }, ago(e.started_at)),
          h("span", { class: "muted num" }, e.status === "running" ? "" : dur(e.duration_ms)),
          h("span", { class: "muted num" }, e.cost ? money({ cost: e.cost }) : ""),
          h("span", { class: "spacer" }),
          e.status === "running" ? null : h("button", { class: "btn sm", disabled: !e.logId, onclick: () => showLog(e) }, t("common.details")),
          e.status === "running" ? null : h("button", { class: "btn ghost sm", disabled: !!e.executor && !e.replayable, onclick: () => replay(e) }, t("activity.replay")))))
        : h("div", { class: "muted" }, t("activity.no_runs_for_item")),
      h("div", { class: "row" },
        it.url ? h("a", { class: "btn sm", href: it.url, target: "_blank", rel: "noreferrer" }, t("common.open_on_github")) : null,
        it.kind === "pr" ? askButton({ repo: it.repo, pr: it.num, title: it.title }) : null),
      it.source ? h("div", { class: "row" },
        h("span", { class: "mono" }, it.source),
        h("button", {
          class: "btn sm",
          title: t("activity.fix_ticket_hint", [it.source]),
          disabled: it.live,
          onclick: () => openWorkflowByName("fix-issue", { repo: it.repo, issue: it.source, ticket: it.source }, t("activity.fix_ticket_from", [it.source])),
        }, t("activity.fix_ticket"))) : null,
      art(it.review?.has_review ? it.review : null, "reviews", "review.md"),
      art(it.reply?.has_reply ? it.reply : null, "replies", "reply.md"),
      art(it.review || it.reply, it.review ? "reviews" : "replies", "diff.patch"));
  }

  // askButton opens the conversation for this pull request, and next to it the
  // squash button starts the deterministic squash-pr run with repo and pr filled
  // in. The repository is unknown for artifacts written before workflows/
  // review-pr started recording it, so those cards get no button instead of a
  // wrong one.
  function askButton(item) {
    if (!item.repo || !item.pr) return null;
    return h("div", { class: "meta" },
      h("button", {
        class: "btn sm",
        title: t("activity.ask_the_agent_about", [item.repo, item.pr]),
        onclick: () => openAskModal({ repo: item.repo, pr: item.pr, title: item.title }),
      }, t("activity.ask")),
      h("button", {
        class: "btn ghost sm",
        title: t("activity.squash_the_commits_of", [item.repo, item.pr]),
        onclick: () => openWorkflowByName("squash-pr", { repo: item.repo, pr: item.pr }),
      }, t("activity.squash")));
  }

  function artifactDetails(path, label) {
    const pre = h("pre", {}, fileCache.get(path) ?? "loading…");
    const details = h("details", {},
      h("summary", {}, label),
      pre,
    );
    details.addEventListener("toggle", async () => {
      if (!details.open || fileCache.has(path)) return;
      try { fileCache.set(path, await getText(`/api/file?path=${encodeURIComponent(path)}`)); }
      catch (err) { fileCache.set(path, t("activity.cannot_read", [path, err.message])); }
      pre.textContent = fileCache.get(path);
    });
    return details;
  }

  // --- lifecycle ----------------------------------------------------------
  const tick = setInterval(() => {
    for (const run of state.runs) {
      const entry = runCards.get(run.execution_id);
      if (entry) entry.time.textContent = elapsed(run.started_at);
    }
  }, 1000);
  const timer = setInterval(refresh, REFRESH_MS);
  const artTimer = setInterval(refreshArtifacts, ARTIFACTS_MS);

  refresh();
  refreshArtifacts();

  return {
    destroy() {
      clearInterval(tick);
      clearInterval(timer);
      clearInterval(artTimer);
      for (const entry of runCards.values()) entry.stream?.close();
    },
  };
}

function runKey(workflow, startedAt) {
  // awf history drops the pack scope while the recorder keeps it (pack/name).
  const name = String(workflow || "").split("/").pop();
  return `${name}|${Math.floor(Date.parse(startedAt) / 1000)}`;
}

function trimLines(text, max) {
  const lines = text.split("\n");
  return lines.length <= max ? text : lines.slice(lines.length - max).join("\n");
}
