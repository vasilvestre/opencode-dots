import { h, mount } from "../dom.js";
import { getJSON, putJSON, request } from "../api.js";
import { toast } from "../toast.js";
import { confirmDialog } from "../modal.js";
import { t } from "../i18n.js";

// The GitHub tokens of this machine, one per owner (ADR 0056). Write only: the page lists owners and
// whether each token still decrypts, never a value. The field is cleared as soon as the request leaves.
export function ghTokensPanel() {
  const list = h("div", {}, h("div", { class: "empty" }, t("common.loading")));
  const owner = h("input", { type: "text", class: "mono", placeholder: t("ghtokens.owner"), autocomplete: "off", style: { width: "200px" } });
  const token = h("input", { type: "password", class: "mono", placeholder: t("ghtokens.token"), autocomplete: "new-password", style: { width: "320px" } });
  const save = h("button", { class: "btn primary", type: "button" }, t("ghtokens.store"));

  const modeEl = h("div", {});
  let human = false;

  async function load() {
    try {
      const out = await getJSON("/api/gh-tokens");
      paintMode(out.mode);
      paint(out.tokens);
    } catch (err) {
      mount(list, h("div", { class: "empty" }, err.body?.error || err.message));
    }
  }

  // The identity the dot acts with on this machine (ADR 0059): a service token, or the person's own sign-in.
  function paintMode(mode) {
    human = mode === "human";
    const ok = mode === "service" || human;
    mount(modeEl, h("div", { class: human ? "warning" : "toolbar" },
      h("span", { class: ok ? "badge ok" : "badge failed", style: { whiteSpace: "nowrap" } }, ok ? t(`ghtokens.mode_${mode}`) : t("ghtokens.mode_invalid")),
      h("span", { class: "muted" }, ok ? t(`ghtokens.mode_${mode}_hint`) : t("ghtokens.mode_invalid_hint"))));
  }

  function paint(rows) {
    if (!rows.length) {
      mount(list, h("div", { class: "empty" }, t(human ? "ghtokens.none_human" : "ghtokens.none")));
      return;
    }
    mount(list, h("table", { class: "table" },
      h("thead", {}, h("tr", {}, h("th", {}, t("ghtokens.owner")), h("th", {}, t("ghtokens.storage")), h("th", {}, t("ghtokens.state")), h("th", {}))),
      h("tbody", {}, rows.map((r) => h("tr", {},
        h("td", { class: "mono" }, r.owner),
        h("td", {}, r.storage === "encrypted" ? t("ghtokens.encrypted") : t("ghtokens.file")),
        h("td", {}, h("span", { class: r.ok ? "badge ok" : "badge failed" }, r.ok ? t("ghtokens.ok") : t("ghtokens.unreadable"))),
        h("td", {}, r.storage === "encrypted" && h("button", { class: "btn sm", type: "button", onclick: () => forget(r.owner) }, t("ghtokens.remove"))))))));
  }

  async function forget(name) {
    if (!(await confirmDialog({ title: t("ghtokens.remove"), message: t("ghtokens.remove_confirm", [name]), danger: true }))) return;
    try {
      await request(`/api/gh-tokens?owner=${encodeURIComponent(name)}`, { method: "DELETE" });
      await load();
    } catch (err) {
      toast(err.body?.error || err.message, { tone: "err", timeout: 9000 });
    }
  }

  save.addEventListener("click", async () => {
    const value = token.value;
    token.value = "";
    if (!owner.value.trim() || !value.trim()) return;
    save.disabled = true;
    try {
      const out = await putJSON("/api/gh-tokens", { owner: owner.value.trim(), token: value.trim() });
      toast(t("ghtokens.stored", [out.owner, out.login || "?"]));
      owner.value = "";
      await load();
    } catch (err) {
      toast(err.body?.error || err.message, { tone: "err", timeout: 9000 });
    } finally {
      save.disabled = false;
    }
  });

  load();
  return h("div", { class: "stack" },
    h("h2", {}, t("ghtokens.title")),
    h("p", { class: "muted" }, t("ghtokens.hint")),
    modeEl,
    list,
    h("div", { class: "toolbar" }, owner, token, save));
}
