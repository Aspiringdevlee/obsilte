// Wails v3 serves its runtime at /wails/runtime.js
import { Call, Events } from "/wails/runtime.js";

const capture = (m, ...a) => Call.ByName(`main.CaptureService.${m}`, ...a);
const updates = (m, ...a) => Call.ByName(`main.UpdateService.${m}`, ...a);
const $ = (id) => document.getElementById(id);

let recording = false;
let recStart = 0;
let timer = null;

const setStatus = (t) => ($("status").textContent = t);

async function applyCamera() {
  try {
    await capture("SetCamera", $("cam").value, $("cam-corner").value, +$("cam-size").value);
  } catch (e) { setStatus(String(e)); $("cam").value = ""; }
}

async function startPreview() {
  try {
    await capture("StartPreview", +$("display").value, +$("fps").value);
    setStatus("");
    await applyCamera(); // camera size depends on the selected display
  } catch (e) { setStatus(String(e)); }
}

async function loadDevices() {
  setStatus("Looking for devices…");
  const keepCam = $("cam").value, keepMic = $("mic").value;
  const d = await capture("ListDevices");
  const opts = (list) => `<option value="">None</option>` +
    list.map((x) => `<option value="${x.id.replace(/"/g, "&quot;")}">${x.label}</option>`).join("");
  $("cam").innerHTML = opts(d.cameras);
  $("mic").innerHTML = opts(d.mics);
  $("cam").value = keepCam;
  $("mic").value = keepMic;
  setStatus(`${d.cameras.length} camera(s), ${d.mics.length} audio input(s)`);
}

function fmt(ms) {
  const s = Math.floor(ms / 1000);
  const p = (n) => String(n).padStart(2, "0");
  return `${p(Math.floor(s / 3600))}:${p(Math.floor(s / 60) % 60)}:${p(s % 60)}`;
}

function setRecordingUI(on, path) {
  recording = on;
  $("rec-btn").textContent = on ? "■ Stop Recording" : "● Start Recording";
  $("rec-badge").classList.toggle("hidden", !on);
  $("display").disabled = $("fps").disabled = $("mic").disabled = on;
  clearInterval(timer);
  if (on) {
    recStart = Date.now();
    timer = setInterval(() => ($("rec-time").textContent = fmt(Date.now() - recStart)), 250);
  } else if (path) {
    setStatus("Saved: " + path);
  }
}

$("rec-btn").onclick = async () => {
  try {
    if (!recording) {
      const path = await capture("StartRecording", +$("fps").value, $("mic").value);
      setRecordingUI(true);
      setStatus("Recording to " + path);
    } else {
      const path = await capture("StopRecording");
      setRecordingUI(false, path);
    }
  } catch (e) { setStatus(String(e)); }
};

$("display").onchange = startPreview;
$("fps").onchange = startPreview;
$("cam").onchange = $("cam-corner").onchange = $("cam-size").onchange = applyCamera;
$("dev-refresh").onclick = loadDevices;

// ---- updates (UI itself is Wails' built-in updater window) ----
function showUpdate(latest) {
  $("update-text").textContent = `Version ${latest} is available.`;
  $("update").classList.remove("hidden");
}
$("update-dismiss").onclick = () => $("update").classList.add("hidden");
$("update-btn").onclick = () => updates("Install");
$("check-btn").onclick = async () => {
  setStatus("Checking for updates…");
  try {
    const info = await updates("Check");
    if (!info.enabled) setStatus("Dev build: updates disabled.");
    else if (info.available) { showUpdate(info.latest); setStatus(""); }
    else setStatus("You're up to date.");
  } catch (e) { setStatus("Update check failed: " + e); }
};

// ---- init ----
async function init() {
  $("version").textContent = await updates("Version");
  const displays = await capture("ListDisplays");
  $("display").innerHTML = displays.map((d) => `<option value="${d.index}">${d.label}</option>`).join("");
  if (!displays.length) { $("placeholder").textContent = "No displays found."; return; }

  Events.On("frame", (e) => {
    $("preview").src = "data:image/jpeg;base64," + (e.data ?? e);
    $("placeholder").classList.add("hidden");
  });
  Events.On("app:error", (e) => setStatus(e.data ?? e));
  Events.On("recording:stopped", () => setRecordingUI(false));
  Events.On("update:available", (e) => showUpdate(e.data ?? e));

  await startPreview();
  loadDevices(); // ffmpeg device probe takes a moment; don't block the preview
}
init();
