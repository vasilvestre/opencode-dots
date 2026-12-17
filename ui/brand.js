import { getJSON } from "./api.js";

const DEFAULT_NAME = "dots";
const HEX = /^#[0-9a-fA-F]{6}$/;

const brand = {
  name: DEFAULT_NAME,
  accent: "",
  accentLight: "",
  logo: "",
  logoLight: "",
};

export function brandName() {
  return brand.name || DEFAULT_NAME;
}

function safeLogoSrc(value) {
  return typeof value === "string" && value.startsWith("/") && !value.startsWith("//") ? value : "";
}

function rgb(hex) {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
}

function readableOn(hex) {
  const [r, g, b] = rgb(hex).map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.55 ? "#111827" : "#ffffff";
}

function setVar(name, value) {
  if (value) document.documentElement.style.setProperty(name, value);
  else document.documentElement.style.removeProperty(name);
}

export function applyBrandVisuals() {
  const root = document.documentElement;
  const light = root.dataset.theme === "light";
  const accent = light ? (brand.accentLight || brand.accent) : brand.accent;
  if (HEX.test(accent)) {
    const [r, g, b] = rgb(accent);
    setVar("--accent", accent);
    setVar("--accent-soft", `rgb(${r} ${g} ${b} / ${light ? "10%" : "14%"})`);
    setVar("--on-accent", readableOn(accent));
  } else {
    setVar("--accent", "");
    setVar("--accent-soft", "");
    setVar("--on-accent", "");
  }

  const name = brandName();
  const link = document.querySelector(".brand");
  const nameEl = document.querySelector("#brand-name");
  if (nameEl) nameEl.textContent = name;
  if (link) link.setAttribute("aria-label", name);

  const logo = light ? (brand.logoLight || brand.logo) : (brand.logo || brand.logoLight);
  const img = document.querySelector("#brand-logo");
  if (img) {
    if (logo) {
      img.src = logo;
      img.hidden = false;
      link?.classList.add("has-logo");
    } else {
      img.hidden = true;
      img.removeAttribute("src");
      link?.classList.remove("has-logo");
    }
  }
}

export async function loadBranding() {
  try {
    const data = await getJSON("/api/branding");
    brand.name = typeof data.name === "string" && data.name.trim() ? data.name.trim() : DEFAULT_NAME;
    brand.accent = HEX.test(data.accent || "") ? data.accent : "";
    brand.accentLight = HEX.test(data.accent_light || "") ? data.accent_light : "";
    brand.logo = safeLogoSrc(data.logo);
    brand.logoLight = safeLogoSrc(data.logo_light);
  } catch {
    // Branding is optional; the default page stays usable.
  }
  applyBrandVisuals();
}
