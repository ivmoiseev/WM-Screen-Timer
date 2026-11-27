"use strict";

const $ = id => document.getElementById(id);
const speaker = location.pathname === "/screen";
const labels = {ready:"Готов", running:"Идёт отсчёт", paused:"Пауза", finished:"Время вышло"};
let snapshot, received, connected = false, finish, audio, pending = false;
let presetsKey, initialized = false, settingsDirty = false;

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
  const response = await fetch("/api/state", options);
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

async function command(action, fields = {}) {
  if (!connected || pending) return false;
  pending = true;
  $("feedback").textContent = "";
  try {
    await pollRequest?.catch(() => {});
    await request({action, ...fields});
    return true;
  } catch (error) {
    $("feedback").textContent = error.message.includes("pause before") ?
      "Поставьте таймер на паузу и повторите команду." :
      "Команда не выполнена. Проверьте соединение и настройки.";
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
      $("target").textContent = (settings.mode === "down" ? "Обратный" : "Прямой") + " · " + format(seconds);
      $("status").textContent = connected ? (overtime && status === "running" ? "Сверх лимита" : labels[status]) : "Нет связи с таймером";
    }
  }
  if (speaker) {
    $("stage").classList.toggle("offline", speakerOffline);
    $("screen-status").textContent = speakerOffline ? "Нет связи с таймером" : "";
  } else {
    $("fields").disabled = !connected || pending;
    $("save-settings").disabled = !connected || pending;
    const status = snapshot?.status;
    for (const button of document.querySelectorAll("[data-action], [data-delta], #quick button")) {
      const action = button.dataset.action;
      button.disabled = !connected || pending ||
        (action === "pause" && status !== "running") ||
        (status === "running" && (action === "start" || action === "reset" || button.parentElement.id === "quick")) ||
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
  row.innerHTML = '<input aria-label="Название пресета" placeholder="Название" maxlength="40" required><select aria-label="Тип таймера пресета"><option value="down">Обратный</option><option value="up">Прямой</option></select><input aria-label="Длительность пресета" placeholder="05:00" required><button type="button" aria-label="Удалить пресет">×</button>';
  const [name, mode, duration, remove] = row.children;
  name.value = preset.name;
  mode.value = preset.mode;
  duration.value = format(preset.seconds);
  remove.onclick = () => { row.remove(); $("add").disabled = false; settingsDirty = true; };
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

function makeQRCode(url) {
  const code = new window.WMQRCode(-1, 0); // Error correction level M.
  code.addData(url);
  code.make();
  const canvas = document.createElement("canvas");
  const count = code.getModuleCount();
  const scale = 6;
  const border = 4;
  canvas.width = canvas.height = (count + border * 2) * scale;
  canvas.setAttribute("role", "img");
  canvas.setAttribute("aria-label", "QR-код для доступа к панели управления");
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

if (speaker) {
  $("stage").hidden = false;
  $("audio").onclick = async () => {
    const Context = window.AudioContext || window.webkitAudioContext;
    try {
      audio ||= new Context();
      await audio.resume();
      $("audio").hidden = audio.state === "running";
      if ($("audio").hidden) beep();
    } catch { $("audio").textContent = "Звук недоступен"; }
  };
  $("fullscreen").onclick = async () => {
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
      else if ($("stage").requestFullscreen) await $("stage").requestFullscreen();
      else $("fullscreen").textContent = "Полноэкранный режим недоступен";
    } catch { $("fullscreen").textContent = "Полноэкранный режим недоступен"; }
  };
} else {
  $("panel").hidden = false;
  for (const button of document.querySelectorAll("[data-tab]")) {
    button.onclick = () => {
      for (const tab of document.querySelectorAll("[data-tab]")) tab.setAttribute("aria-pressed", String(tab === button));
      const selected = button.dataset.tab;
      for (const id of ["control", "settings", "network"]) $(id).hidden = id !== selected;
      $("feedback").textContent = "";
      $("feedback").hidden = selected === "network";
      if (selected === "settings") {
        $("save-bar").prepend($("feedback"));
        if (snapshot && !settingsDirty) fillSettings(snapshot.settings);
      } else {
        $("network").before($("feedback"));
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
    const link = entry.url + "/#token=" + encodeURIComponent(networkState.token);
    $("network-link").href = link;
    $("network-address").textContent = entry.url;
    $("network-qr").replaceChildren(makeQRCode(link));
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
    $("network-status").textContent = "Загрузка…";
    try {
      const response = await fetch("/api/network", {cache:"no-store", signal:AbortSignal.timeout(5000)});
      if (response.status === 401) showAccessRequired();
      if (!response.ok) throw new Error();
      const state = await response.json();
      if (request !== networkRequest) return;
      showNetwork(state);
      $("network-status").textContent = state.addresses.length ? "" : "Нет доступных сетевых адресов.";
    } catch {
      if (request === networkRequest) $("network-status").textContent = "Не удалось получить сетевые адреса.";
    }
  }

  selector.onchange = async () => {
    const entry = networkState.addresses[selector.selectedIndex];
    if (!entry || savingNetwork) return;
    savingNetwork = selector.disabled = true;
    showNetworkChoice(entry);
    $("network-status").textContent = "Сохранение…";
    try {
      const response = await fetch("/api/network", {
        method:"POST", headers:{"Content-Type":"application/json"},
        body:JSON.stringify({interface:entry.interface, ip:entry.ip}), signal:AbortSignal.timeout(5000)
      });
      if (response.status === 401) showAccessRequired();
      if (!response.ok) throw new Error();
      showNetwork(await response.json());
      $("network-status").textContent = "Интерфейс сохранён.";
    } catch {
      showNetwork(networkState);
      $("network-status").textContent = "Не удалось сохранить интерфейс.";
    } finally { savingNetwork = false; }
  };
  $("settings").addEventListener("input", () => { settingsDirty = true; });
  $("add").onclick = () => { addPreset(); settingsDirty = true; };
  $("settings").onsubmit = async event => {
    event.preventDefault();
    const presets = Array.from($("preset-editor").children, row => {
      const [name, mode, duration] = row.children;
      return {name:name.value.trim(), mode:mode.value, seconds:parseDuration(duration.value)};
    });
    const settings = {mode:$("mode").value, seconds:parseDuration($("duration").value),
      warning:Number($("warning").value), normal:$("normal").value,
      alert:$("alert").value, sound:$("sound").checked, continue:$("end-behavior").value === "continue", presets};
    if (!settings.seconds || presets.some(p => !p.seconds || !p.name)) {
      $("feedback").textContent = "Укажите название каждого пресета и длительность от 00:01 до 99:59:59.";
      return;
    }
    if (await command("settings", {settings})) {
      settingsDirty = false;
      $("feedback").textContent = "Настройки сохранены.";
    }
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
