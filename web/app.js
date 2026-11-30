import {t, translate} from "./i18n.js";

const $ = id => document.getElementById(id);
const speaker = location.pathname === "/screen";

let snapshot, received, connected = false, finish, audio, pending = false;
let presetsKey, initialized = false, settingsDirty = false;
const presetValues = new WeakMap();
let settingsChanges = {}, settingsSaveTimer, settingsRevision = 0;

function format(seconds) {
  const part = n => String(n).padStart(2, "0");
  if (seconds < 3600) return part(Math.floor(seconds / 60)) + ":" + part(seconds % 60);
  return part(Math.floor(seconds / 3600)) + ":" + part(Math.floor(seconds / 60) % 60) + ":" + part(seconds % 60);
}

function parseDuration(value) {
  const parts = value.trim().split(":");
  if (parts.length < 2 || parts.length > 3 || !parts.every(part => /^\d{1,2}$/.test(part))) return 0;
  const numbers = parts.map(Number);
  if (numbers.at(-1) >= 60 || (numbers.length === 3 && numbers[1] >= 60)) return 0;
  return numbers.reduce((seconds, number) => seconds * 60 + number, 0);
}

function beep() {
  if (audio?.state !== "running") return;
  const tone = audio.createOscillator();
  const gain = audio.createGain();
  const now = audio.currentTime;
  tone.frequency.value = 880;
  gain.gain.setValueAtTime(0.18, now);
  gain.gain.exponentialRampToValueAtTime(0.001, now + 0.6);
  tone.connect(gain).connect(audio.destination);
  tone.start(now);
  tone.stop(now + 0.6);
}

function accept(state) {
  snapshot = state;
  received = performance.now();
  connected = true;
  if (speaker) {
    if (finish !== undefined && state.finish > finish && state.settings.sound) beep();
    finish = state.finish;
    $("audio").hidden = !state.settings.sound || audio?.state === "running";
    return;
  }
  if (!initialized) {
    fillSettings(state.settings);
    initialized = true;
  }
  const key = JSON.stringify(state.settings.presets);
  if (key !== presetsKey) {
    presetsKey = key;
    $("quick").replaceChildren(...(state.settings.presets || []).map((preset, index) => {
      const button = document.createElement("button");
      button.textContent = preset.name;
      button.onclick = () => command("preset", {index});
      return button;
    }));
    $("presets-heading").hidden = !$("quick").children.length;
  }
}

async function request(payload) {
  const options = {cache:"no-store", signal:AbortSignal.timeout(2500)};
  if (payload) Object.assign(options, {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify(payload)});
  const response = await fetch(speaker ? "/api/screen-state" : "/api/state", options);
  if (response.status === 401) showAccessRequired();
  if (!response.ok) throw new Error(await response.text());
  accept(await response.json());
}

let pollRequest, accessRequired = false;
function showAccessRequired() {
  accessRequired = true;
  connected = false;
  $("panel").hidden = $("stage").hidden = true;
  $("access-required").hidden = false;
}
async function poll() {
  if (!pending) {
    pollRequest = request();
    try { await pollRequest; } catch { connected = false; }
    finally { pollRequest = undefined; }
  }
  if (!accessRequired) setTimeout(poll, 250);
}

async function command(action, fields = {}, feedback = $("feedback")) {
  if (!connected || pending) return false;
  pending = true;
  feedback.textContent = "";
  try {
    await pollRequest?.catch(() => {});
    await request({action, ...fields});
    return true;
  } catch (error) {
    feedback.textContent = error.message.includes("pause before") ?
      t("pauseFirst") :
      t("commandError");
    return false;
  } finally { pending = false; }
}

function setReadout(target, value) {
  if (target.textContent === value) return;
  target.replaceChildren(...Array.from(value, character => {
    const cell = document.createElement("span");
    cell.className = character === ":" ? "readout-colon" :
      character === "+" ? "readout-plus" : "readout-digit";
    cell.textContent = character;
    return cell;
  }));
}

function render() {
  let canResetRunning = false;
  const speakerOffline = speaker && (!connected || !snapshot || performance.now() - received >= 2500);
  if (speakerOffline) {
    const clock = $("clock");
    setReadout(clock, "--:--");
    clock.style.color = "#ffffff";
    clock.classList.remove("long", "medium", "pulsing");
  }
  if (snapshot && !speakerOffline) {
    const {settings, seconds, elapsed, status, clockMillis, clockOffset} = snapshot;
    const showingClock = speaker && status === "ready";
    const advance = status === "running" ? Math.min((performance.now() - received) / 1000, 2.5) : 0;
    const liveElapsed = elapsed + advance;
    canResetRunning = settings.mode === "down" && liveElapsed >= seconds;
    const overtime = settings.continue && status !== "finished" && liveElapsed >= seconds;
    const progress = Math.min(seconds, liveElapsed);
    const remaining = seconds - progress;
    const value = overtime ? "+" + format(Math.floor(liveElapsed - seconds)) :
      format(settings.mode === "down" ? Math.ceil(remaining) : Math.floor(progress));
    const color = remaining <= settings.warning ? settings.alert : settings.normal;
    const target = $(speaker ? "clock" : "preview");
    const display = showingClock ? new Date(clockMillis + clockOffset * 1000 +
      performance.now() - received).toISOString().slice(11, 19) : value;
    setReadout(target, display);
    target.style.color = showingClock ? "#ffffff" : color;
    target.classList.toggle("long", display.length > 6);
    target.classList.toggle("medium", display.length === 6);
    if (speaker) $("stage").classList.toggle("showing-clock", showingClock);
    if (speaker) target.classList.toggle("pulsing", overtime && status === "running");
    const bar = $(speaker ? "bar" : "preview-bar");
    bar.style.backgroundColor = color;
    bar.style.width = (overtime ? 100 : (settings.mode === "down" ? remaining : progress) / seconds * 100) + "%";
    if (!speaker) {
      $("target").textContent = (settings.mode === "down" ? t("down") : t("up")) + " · " + format(seconds);
      $("status").textContent = connected ? (overtime && status === "running" ? t("overtime") : t(status)) : t("offline");
    }
  }
  if (speaker) {
    $("stage").classList.toggle("offline", speakerOffline);
    $("screen-status").textContent = speakerOffline ? t("offline") : "";
  } else {
    const status = snapshot?.status;
    $("fields").disabled = !connected;
    $("mode").disabled = $("duration").disabled = status === "running";
    for (const button of document.querySelectorAll("[data-action], [data-delta], #quick button")) {
      const action = button.dataset.action;
      button.disabled = !connected || pending ||
        (action === "pause" && status !== "running") ||
        (status === "running" && (action === "start" || (action === "reset" && !canResetRunning) || button.parentElement.id === "quick")) ||
        (status === "finished" && button.hasAttribute("data-delta"));
    }
  }
  requestAnimationFrame(render);
}

function addPreset(preset = {name:"", mode:$("mode").value, seconds:parseDuration($("duration").value) || 300}) {
  const editor = $("preset-editor");
  if (editor.children.length >= 24) return;
  const row = document.createElement("div");
  row.className = "preset";
  row.innerHTML = '<input data-label="presetName" data-placeholder="presetName" maxlength="40" required><select data-label="mode"><option value="down" data-text="down"></option><option value="up" data-text="up"></option></select><input dir="ltr" data-label="duration" placeholder="05:00" required><button type="button" data-label="removePreset">×</button>';
  translate(row);
  const [name, mode, duration, remove] = row.children;
  name.value = preset.name;
  mode.value = preset.mode;
  duration.value = format(preset.seconds);
  if (preset.name) presetValues.set(row, preset);
  remove.onclick = () => {
    row.remove();
    $("add").disabled = false;
    queueSettingsChange("presets");
  };
  editor.append(row);
  $("add").disabled = editor.children.length >= 24;
}

function fillSettings(settings) {
  $("mode").value = settings.mode;
  $("duration").value = format(settings.seconds);
  for (const key of ["warning", "normal", "alert"]) $(key).value = settings[key];
  $("sound").checked = settings.sound;
  $("end-behavior").value = settings.continue ? "continue" : "stop";
  $("preset-editor").replaceChildren();
  $("add").disabled = false;
  (settings.presets || []).forEach(addPreset);
}

function readPreset(row) {
  const [name, mode, duration] = row.children;
  return {name:name.value.trim(), mode:mode.value, seconds:parseDuration(duration.value)};
}

function settingsValue(field) {
  switch (field) {
    case "duration": return parseDuration($("duration").value) || undefined;
    case "warning": {
      const warning = $("warning").valueAsNumber;
      return Number.isInteger(warning) && $("warning").validity.valid ? warning : undefined;
    }
    case "sound": return $("sound").checked;
    case "end-behavior": return $("end-behavior").value === "continue";
    case "presets": return Array.from($("preset-editor").children).flatMap(row => {
      const preset = readPreset(row);
      if (preset.name && preset.seconds) presetValues.set(row, preset);
      return presetValues.has(row) ? [presetValues.get(row)] : [];
    });
    default: return $(field).value;
  }
}

function hasSettingsDraft() {
  return settingsValue("duration") === undefined || settingsValue("warning") === undefined ||
    Array.from($("preset-editor").children).some(row => {
      const preset = readPreset(row);
      return !preset.name || !preset.seconds;
    });
}

function queueSettingsChange(field) {
  settingsDirty = true;
  settingsRevision++;
  const status = $("settings-status");
  const key = {"duration":"seconds", "end-behavior":"continue"}[field] || field;
  const value = settingsValue(field);
  if (value === undefined) {
    delete settingsChanges[key];
    status.textContent = field === "duration" ? t("invalidDuration") : t("invalidWarning");
    return;
  }
  settingsChanges[key] = value;
  clearTimeout(settingsSaveTimer);
  settingsSaveTimer = setTimeout(saveSettings, 0);
}

async function saveSettings() {
  if (pending) {
    settingsSaveTimer = setTimeout(saveSettings, 50);
    return;
  }
  const changes = settingsChanges;
  if (!Object.keys(changes).length) return;
  settingsChanges = {};
  const revision = settingsRevision;
  const status = $("settings-status");
  const applied = await command("settings", {settings:{...snapshot.settings, ...changes}}, status);
  if (!applied) {
    if (!status.textContent) status.textContent = t("commandError");
    return;
  }
  if (revision === settingsRevision) {
    settingsDirty = hasSettingsDraft();
    status.textContent = settingsDirty ? t("draft") : t("applied");
  }
}
function makeQRCode(url, destination) {
  const code = new window.WMQRCode(-1, 0); // Error correction level M.
  code.addData(url);
  code.make();
  const canvas = document.createElement("canvas");
  const count = code.getModuleCount();
  const scale = 6;
  const border = 4;
  canvas.width = canvas.height = (count + border * 2) * scale;
  canvas.setAttribute("role", "img");
  canvas.setAttribute("aria-label", "QR: " + destination);
  const ctx = canvas.getContext("2d");
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.fillStyle = "#000";
  for (let row = 0; row < count; row++) {
    for (let col = 0; col < count; col++) {
      if (code.isDark(row, col)) ctx.fillRect((col + border) * scale, (row + border) * scale, scale, scale);
    }
  }
  return canvas;
}

function bindFullscreen(button, element, iconOnly = false) {
  const synchronize = () => {
    const active = document.fullscreenElement === element;
    button.setAttribute("aria-pressed", String(active));
    if (iconOnly) {
      button.title = active ? t("exitFullscreen") + " (Esc)" : t("fullscreen");
      button.setAttribute("aria-label", t("fullscreen"));
    } else {
      button.textContent = active ? t("exitFullscreen") : t("fullscreen");
    }
  };
  button.onclick = async () => {
    try {
      if (document.fullscreenElement === element) await document.exitFullscreen();
      else await element.requestFullscreen();
    } catch {
      const message = t("fullscreenUnavailable");
      if (iconOnly) {
        button.title = message;
        button.setAttribute("aria-label", message);
      } else {
        button.textContent = message;
      }
    }
  };
  document.addEventListener("fullscreenchange", synchronize);
  document.addEventListener("wm-language-change", synchronize);
}

if (speaker) {
  $("stage").hidden = false;
  $("audio").onclick = async () => {
    const Context = window.AudioContext || window.webkitAudioContext;
    try {
      audio ||= new Context();
      await audio.resume();
      $("audio").hidden = audio.state === "running";
      if ($("audio").hidden) beep();
    } catch { $("audio").textContent = t("audioUnavailable"); }
  };
  bindFullscreen($("fullscreen"), $("stage"));
} else {
  $("panel").hidden = false;
  bindFullscreen($("panel-fullscreen"), $("panel"), true);
  for (const button of document.querySelectorAll("[data-tab]")) {
    button.onclick = () => {
      for (const tab of document.querySelectorAll("[data-tab]")) tab.setAttribute("aria-pressed", String(tab === button));
      const selected = button.dataset.tab;
      for (const id of ["control", "settings", "network"]) $(id).hidden = id !== selected;
      $("feedback").textContent = "";
      $("feedback").hidden = selected === "network";
      if (selected === "settings") {
        if (snapshot && !settingsDirty) fillSettings(snapshot.settings);
      }
      if (selected === "network") loadNetwork();
    };
  }
  for (const button of document.querySelectorAll("[data-action]")) button.onclick = () => command(button.dataset.action);
  for (const button of document.querySelectorAll("[data-delta]")) {
    button.onclick = () => command("adjust", {delta:Number(button.dataset.delta)});
  }
  const selector = $("network-interface");
  let networkState, networkRequest = 0, savingNetwork = false;

  function showNetworkChoice(entry) {
    $("network-preview").hidden = !entry;
    if (!entry) {
      $("network-link").removeAttribute("href");
      $("network-qr").replaceChildren();
      return;
    }
    const screen = document.querySelector('#network-destination input:checked').value === "screen";
    const url = entry.url + (screen ? "/screen" : "/");
    const destination = screen ? t("screen") : t("panel");
    const token = screen ? networkState.screenToken : networkState.token;
    const link = url + "#token=" + encodeURIComponent(token);
    $("network-link").href = link;
    $("network-link").textContent = screen ? t("openScreen") : t("openControl");
    $("network-address").textContent = url;
    $("network-qr").replaceChildren(makeQRCode(link, destination));
  }

  function showNetwork(state) {
    networkState = state;
    selector.replaceChildren(...state.addresses.map((entry, index) =>
      new Option(entry.interface + " · " + entry.ip + " · " + entry.subnet, index)));
    selector.selectedIndex = state.addresses.findIndex(entry =>
      entry.interface === state.selected?.interface && entry.ip === state.selected?.ip);
    selector.disabled = !state.addresses.length;
    showNetworkChoice(state.selected);
  }

  async function loadNetwork() {
    if (savingNetwork) return;
    const request = ++networkRequest;
    selector.disabled = true;
    $("network-status").textContent = t("loading");
    try {
      const response = await fetch("/api/network", {cache:"no-store", signal:AbortSignal.timeout(5000)});
      if (response.status === 401) showAccessRequired();
      if (!response.ok) throw new Error();
      const state = await response.json();
      if (request !== networkRequest) return;
      showNetwork(state);
      $("network-status").textContent = state.addresses.length ? "" : t("noAddresses");
    } catch {
      if (request === networkRequest) $("network-status").textContent = t("addressError");
    }
  }

  const refreshNetworkLink = () => showNetworkChoice(networkState?.addresses[selector.selectedIndex]);
  $("network-destination").onchange = refreshNetworkLink;
  document.addEventListener("wm-language-change", () => {
    $("feedback").textContent = $("settings-status").textContent = "";
    if (networkState) $("network-status").textContent = networkState.addresses.length ? "" : t("noAddresses");
    refreshNetworkLink();
  });

  selector.onchange = async () => {
    const entry = networkState.addresses[selector.selectedIndex];
    if (!entry || savingNetwork) return;
    savingNetwork = selector.disabled = true;
    showNetworkChoice(entry);
    $("network-status").textContent = t("saving");
    try {
      const response = await fetch("/api/network", {
        method:"POST", headers:{"Content-Type":"application/json"},
        body:JSON.stringify({interface:entry.interface, ip:entry.ip}), signal:AbortSignal.timeout(5000)
      });
      if (response.status === 401) showAccessRequired();
      if (!response.ok) throw new Error();
      showNetwork(await response.json());
      $("network-status").textContent = t("interfaceSaved");
    } catch {
      showNetwork(networkState);
      $("network-status").textContent = t("interfaceError");
    } finally { savingNetwork = false; }
  };
  const settingsForm = $("settings");
  settingsForm.addEventListener("input", () => { settingsDirty = true; settingsRevision++; });
  settingsForm.addEventListener("change", event => {
    const field = event.target;
    queueSettingsChange(field.closest(".preset") ? "presets" : field.id);
  });
  settingsForm.addEventListener("keydown", event => {
    if (event.key === "Enter" && event.target.matches('input[type="text"], input:not([type]), input[type="number"]')) {
      event.preventDefault();
      event.target.blur();
    }
  });
  settingsForm.onsubmit = event => event.preventDefault();
  $("add").onclick = () => {
    addPreset();
    settingsDirty = true;
    settingsRevision++;
    $("settings-status").textContent = t("newPreset");
  };
}

async function connect() {
  const token = new URLSearchParams(location.hash.slice(1)).get("token");
  if (token) {
    history.replaceState(null, "", location.pathname + location.search);
    try {
      const response = await fetch("/api/session", {
        method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify({token}),
        signal:AbortSignal.timeout(5000)
      });
      if (!response.ok) throw new Error();
    } catch {
      showAccessRequired();
      return;
    }
  }
  poll();
}

window.addEventListener("hashchange", () => {
  if (new URLSearchParams(location.hash.slice(1)).has("token")) location.reload();
});
connect();
requestAnimationFrame(render);
