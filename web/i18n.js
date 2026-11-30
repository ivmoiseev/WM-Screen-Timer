const response = await fetch("/locales.json");
if (!response.ok) throw new Error("Could not load interface translations");
const locales = await response.json();
const preferenceKey = "wm-screen-timer-language";
let preference = "";
try { preference = localStorage.getItem(preferenceKey) || ""; } catch {}

function automaticLanguage() {
  for (const tag of navigator.languages?.length ? navigator.languages : [navigator.language]) {
    const code = tag?.toLowerCase().split("-")[0];
    if (Object.hasOwn(locales, code)) return code;
  }
  return "en";
}

let language = automaticLanguage();
export function t(key) {
  return locales[language].messages[key] ?? locales.en.messages[key];
}

export function translate(root = document) {
  for (const element of root.querySelectorAll("[data-text]")) {
    element.textContent = t(element.dataset.text);
  }
  for (const element of root.querySelectorAll("[data-label]")) {
    element.setAttribute("aria-label", t(element.dataset.label));
  }
  for (const element of root.querySelectorAll("[data-placeholder]")) {
    element.placeholder = t(element.dataset.placeholder);
  }
  for (const element of root.querySelectorAll("[data-title]")) {
    element.title = t(element.dataset.title);
  }
  for (const button of root.querySelectorAll("[data-delta]")) {
    const delta = Number(button.dataset.delta);
    button.textContent = (delta < 0 ? "−" : "+") +
      (Math.abs(delta) === 60 ? "1 " + t("min") : "10 " + t("sec"));
  }
}

const pickers = [...document.querySelectorAll("[data-language-picker]")];
function applyLanguage() {
  language = Object.hasOwn(locales, preference) ? preference : automaticLanguage();
  document.documentElement.lang = language === "zh" ? "zh-Hans" : language;
  document.documentElement.dir = language === "ar" ? "rtl" : "ltr";
  translate();
  for (const picker of pickers) {
    picker.replaceChildren(new Option(t("automatic"), ""), ...Object.entries(locales).map(([code, locale]) => {
      const option = new Option(locale.name, code);
      option.lang = code === "zh" ? "zh-Hans" : code;
      option.dir = code === "ar" ? "rtl" : "ltr";
      return option;
    }));
    picker.value = Object.hasOwn(locales, preference) ? preference : "";
  }
}

for (const picker of pickers) {
  picker.onchange = () => {
    preference = picker.value;
    try {
      if (preference) localStorage.setItem(preferenceKey, preference);
      else localStorage.removeItem(preferenceKey);
    } catch {}
    applyLanguage();
    document.dispatchEvent(new Event("wm-language-change"));
  };
}
applyLanguage();
