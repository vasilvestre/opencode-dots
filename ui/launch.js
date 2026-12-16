import { h, mount } from "./dom.js";
import { getJSON } from "./api.js";
import { openModal } from "./modal.js";
import { openWorkflowByName } from "./run.js";
import { toast } from "./toast.js";
import { t } from "./i18n.js";
import { isHelper } from "./format.js";

// One floating button, one window: a repository, a task, and what the task works on. The window
// lists the tickets the jira extension (bin/ext jira jira-poll) recorded, the open issues and the open pull requests; picking a
// line opens the run dialog with the inputs filled in. Nothing starts before Run.
export function mountLauncher() {
  document.body.append(h("button", {
    class: "fab",
    type: "button",
    title: t("launch.hint"),
    onclick: () => openLaunch().catch((err) => toast(err.message, { tone: "err" })),
  }, t("launch.button")));
}

export async function openLaunch() {
  const repo = h("input", { id: "launch-repo", type: "text", placeholder: "owner/repo", autocomplete: "off", list: "launch-repos" });
  const repoOptions = h("datalist", { id: "launch-repos" });
  const task = h("select", { id: "launch-task" }, h("option", { value: "" }, t("launch.choose_task")));
  const filter = h("input", { id: "launch-filter", type: "search", placeholder: t("launch.filter"), autocomplete: "off" });
  const list = h("div", { class: "palette-list launch-list" });
  const note = h("p", { class: "hint" }, t("launch.pick_repo"));
  const go = h("button", { class: "btn primary", type: "submit", disabled: true }, t("launch.continue"));
  const cancel = h("button", { class: "btn ghost", type: "button" }, t("common.cancel"));

  let targets = [];
  let defaults = {};
  let chosen = null;
  let asked = "";
  let timer = 0;

  const paint = () => {
    const q = filter.value.trim().toLowerCase();
    const shown = targets.filter((x) => !q || `${x.ref} ${x.title}`.toLowerCase().includes(q));
    mount(list, shown.length
      ? shown.map((x) => h("button", {
        type: "button",
        class: "palette-item",
        "aria-selected": String(chosen === x),
        onclick: () => { chosen = x; paint(); },
      }, h("span", { class: "mono" }, x.ref), h("span", { class: "launch-title" }, x.title), h("span", { class: "muted" }, t(`launch.kind_${x.kind}`))))
      : h("div", { class: "empty" }, targets.length ? t("common.nothing_matches") : t("launch.no_targets")));
  };

  const refreshGo = () => {
    go.disabled = !/^[^/\s]+\/[^/\s]+$/.test(repo.value.trim()) || !task.value;
  };

  async function load() {
    const name = repo.value.trim();
    if (!/^[^/\s]+\/[^/\s]+$/.test(name) || name === asked) return;
    asked = name;
    chosen = null;
    note.textContent = t("launch.loading");
    try {
      const res = await getJSON(`/api/pick?repo=${encodeURIComponent(name)}`);
      targets = res?.targets || [];
      // The repository's own run inputs (ceiling, identity, verify block): the dialog starts a run through
      // awf, which does not replay tend.list the way bin/run does, so they come from here.
      defaults = res?.defaults || {};
      const notes = res?.notes || [];
      note.textContent = notes.length ? notes.join(" · ") : t("launch.pick_target");
    } catch (err) {
      targets = [];
      note.textContent = err.message;
    }
    paint();
  }

  repo.addEventListener("input", () => {
    refreshGo();
    clearTimeout(timer);
    timer = setTimeout(load, 400);
  });
  task.addEventListener("change", refreshGo);
  filter.addEventListener("input", paint);

  const form = h("form", {
    class: "stack",
    style: { gap: "14px" },
    onsubmit: (ev) => {
      ev.preventDefault();
      if (go.disabled) return;
      const prefill = { repo: repo.value.trim() };
      if (chosen?.kind === "pr") prefill.pr = String(chosen.num);
      else if (chosen?.kind === "issue") prefill.issue = String(chosen.num);
      else if (chosen?.kind === "ticket") {
        prefill.issue = chosen.ref;
        prefill.ticket = chosen.ref;
      }
      for (const [key, value] of Object.entries(defaults)) if (!(key in prefill)) prefill[key] = value;
      modal.close();
      openWorkflowByName(task.value, prefill, t("launch.note", [repo.value.trim()]));
    },
  },
  h("div", { class: "field" },
    h("label", { for: "launch-repo" }, t("launch.repo")),
    repo, repoOptions),
  h("div", { class: "field" },
    h("label", { for: "launch-task" }, t("launch.task")),
    task),
  h("div", { class: "field" },
    h("label", { for: "launch-filter" }, t("launch.target")),
    filter, list, note),
  h("div", { class: "row" }, cancel, go));

  const modal = openModal({ title: t("launch.title"), width: "640px", body: form });
  cancel.addEventListener("click", modal.close);
  modal.querySelector("#launch-repo")?.focus();

  getJSON("/api/repos/names").then((res) => {
    mount(repoOptions, (res || []).map((name) => h("option", { value: name })));
  }).catch(() => {});

  getJSON("/awf/api/workflows").then((res) => {
    const entries = (res.body?.workflows || []).filter((w) => w.name && !isHelper(w.name));
    task.append(...entries.map((w) => {
      const value = w.scope ? `${w.scope}/${w.name}` : w.name;
      return h("option", { value }, value);
    }));
    if (!entries.length) note.textContent = t("launch.no_tasks");
  }).catch((err) => { note.textContent = err.message; });
}
