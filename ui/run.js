import { h, mount } from "./dom.js";
import { awf, getJSON, request } from "./api.js";
import { toast } from "./toast.js";
import { openModal } from "./modal.js";
import { t } from "./i18n.js";

// Collects the inputs of a workflow and starts it. Used by the editor and by
// the Replay action on a finished run, so both start a run the same way and
// both leave the same record behind for the next replay.
export function openRunModal({ scope, name, inputs, prefill = {}, note = "", queue = false, onStarted }) {
  let closeFn = () => {};
  const repoList = h("datalist", { id: "run-repos" });
  const isRepo = (input) => /^repos?(itory)?$/i.test(input.Name);
  const wantsRepos = inputs.some((input) => isRepo(input));

  const fields = inputs.map((input) => {
    const id = `run-${input.Name}`;
    const type = String(input.Type || "string").toLowerCase();
    const rules = input.Validation || {};
    const current = prefill[input.Name] ?? input.Default ?? "";
    const options = type === "bool" || type === "boolean"
      ? [["true", "true"], ["false", "false"]]
      : Array.isArray(rules.Enum) && rules.Enum.length
        ? rules.Enum.map((v) => [v, v])
        : null;
    let control;
    if (options) {
      control = h("select", { id },
        input.Required ? null : h("option", { value: "", selected: current === "" }, t("run.not_set")),
        options.map(([value, label]) => h("option", {
          value,
          selected: String(current) === value,
        }, label)),
      );
    } else if (type === "integer" || type === "number") {
      control = h("input", {
        id,
        type: "number",
        step: "1",
        value: current,
        min: rules.Min ?? null,
        max: rules.Max ?? null,
      });
    } else {
      control = h("input", {
        id,
        type: "text",
        value: current,
        placeholder: isRepo(input) ? "owner/repo" : (rules.Pattern || ""),
        autocomplete: "off",
      });
    }
    if (isRepo(input) && control.tagName === "INPUT") control.setAttribute("list", "run-repos");
    return { input, control, type };
  });

  const form = h("form", {
    id: "run-form",
    class: "stack",
    style: { gap: "14px" },
    onsubmit: (ev) => {
      ev.preventDefault();
      submit(closeFn);
    },
  },
  h("div", { class: "warning" },
    h("span", {}, t("run.this_starts_a_real_run")),
  ),
  note ? h("p", { class: "hint" }, note) : null,
  fields.length
    ? fields.map(({ input, control }) => h("div", { class: "field" },
      h("label", { for: `run-${input.Name}` },
        input.Name,
        input.Required ? h("span", { class: "req" }, " *") : null,
        input.Type ? h("span", { class: "hint" }, ` (${input.Type})`) : null,
      ),
      control,
      input.Description ? h("span", { class: "hint" }, input.Description) : null,
    ))
    : h("p", { class: "muted" }, t("run.this_workflow_takes_no_inputs")),
  repoList,
  );

  if (wantsRepos) {
    getJSON("/api/repos/names")
      .then((names) => mount(repoList, names.map((n) => h("option", { value: n }))))
      .catch(() => {});
  }

  const submit = async (close) => {
    const values = {};
    for (const { input, control, type } of fields) {
      const raw = control.value;
      if (raw === "" || raw == null) {
        if (input.Required) {
          toast(t("run.is_required", [input.Name]), { tone: "err" });
          control.focus();
          return;
        }
        continue;
      }
      if (type === "bool" || type === "boolean") values[input.Name] = raw === "true";
      else if (type === "integer" || type === "number") values[input.Name] = Number(raw);
      else values[input.Name] = raw;
    }
    try {
      const id = await startRun({ scope, name, inputs: values, queue });
      close();
      onStarted(id);
    } catch (err) {
      const detail = err.body?.error || err.message;
      toast(t("run.run_refused", [detail]), { tone: "err", timeout: 9000 });
    }
  };

  const modal = openModal({
    title: t("common.run", [name]),
    body: form,
    actions: [
      { label: t("common.cancel"), class: "ghost", onClick: (close) => close() },
      { label: t("run.run_now"), class: "primary", id: "run-submit", onClick: submit },
    ],
  });
  closeFn = () => modal.close();

  const primary = modal.querySelector("#run-submit");
  const missing = () => fields.some(({ input, control }) => input.Required && control.value === "");
  const sync = () => { primary.disabled = missing(); };
  for (const { control } of fields) {
    control.addEventListener("input", sync);
    control.addEventListener("change", sync);
  }
  sync();
}

// openWorkflowByName resolves a workflow's scope and inputs from awf, then opens
// the run dialog with the given inputs filled in. Nothing starts until the
// operator presses Run now.
export async function openWorkflowByName(name, prefill = {}, note = "") {
  try {
    const list = await getJSON("/awf/api/workflows");
    const workflows = list.body?.workflows || [];
    const wf = workflows.find((w) => `${w.scope}/${w.name}` === name) || workflows.find((w) => w.name === name);
    if (!wf) {
      toast(t("run.awf_has_no_workflow_named", [name]), { tone: "err" });
      return;
    }
    const detail = await getJSON(`/awf/api/workflows/${encodeURIComponent(wf.scope)}/${encodeURIComponent(wf.name)}`);
    openRunModal({ scope: wf.scope, name: wf.name, inputs: detail.body?.Inputs || [], prefill, note });
  } catch (err) {
    toast(t("run.cannot_open", [name, err.message]), { tone: "err" });
  }
}

// startRun posts the run and returns its execution id. It throws what the server refused.
export async function startRun({ scope, name, inputs, queue = false }) {
  const runPath = `/api/workflows/${encodeURIComponent(scope)}/${encodeURIComponent(name)}/run`;
  const opts = {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ inputs }),
    timeout: 30000,
  };
  // A run a worker did is run again through the queue: this machine's awf would not hold it.
  const res = await (queue ? request(`/queue${runPath}`, opts) : awf(runPath, opts));
  const id = res.body?.execution_id || "";
  rememberRun(id, { scope, name, inputs });
  return id;
}

// rememberRun keeps the exact inputs of a run this page started, so Replay can
// give them back later. The run log only holds a guess of them.
function rememberRun(id, run) {
  if (!id) return;
  try {
    localStorage.setItem(`dots-run-${id}`, JSON.stringify(run));
  } catch {
    // Private mode or a full quota: replay still works from the log.
  }
}

export function recalledRun(id) {
  if (!id) return null;
  try {
    return JSON.parse(localStorage.getItem(`dots-run-${id}`) || "null");
  } catch {
    return null;
  }
}
