package web

// The page for /live/capture.
//
// It does three things: loads the channel's player in the person's own browser,
// records every .m3u8 the browser requests while the player starts (a Resource
// Timing observer sees requests the page's own JS hides), and posts the manifest
// it found back to the server.
//
// Deliberately small and dependency-free: it is served by the Android app and
// opened in whatever browser the phone has.

const liveCaptureHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Atlas — capture a stream</title>
<style>
  :root { color-scheme: dark; }
  body { margin:0; font:15px/1.45 system-ui, sans-serif; background:#0A101D; color:#E7ECF5; }
  header { padding:14px 16px 6px; }
  h1 { font-size:16px; margin:0 0 4px; font-weight:600; }
  p { margin:6px 0; color:#9AA7BD; font-size:13px; }
  #frame { width:100%; height:56vh; border:0; background:#000; display:block; }
  #bar { padding:12px 16px; }
  button { background:#E8A87C; color:#20160F; border:0; border-radius:10px; padding:10px 16px; font-size:15px; font-weight:600; }
  button[disabled] { opacity:.45; }
  code { display:block; word-break:break-all; font-size:12px; background:#111A2B; padding:8px; border-radius:8px; margin:6px 0; color:#BFE3C4; }
  .ok { color:#7BD88F; } .bad { color:#F08AA0; }
  ul { padding-left:18px; margin:6px 0; font-size:12px; color:#9AA7BD; }
</style>
</head>
<body>
<header>
  <h1>Capturing <span id="chan">…</span></h1>
  <p>Press play in the player below. This page records the stream address the
     player fetches, then saves it to your Atlas server.</p>
</header>
<iframe id="frame" allow="autoplay; fullscreen" allowfullscreen></iframe>
<div id="bar">
  <p id="state">Opening the player…</p>
  <ul id="found"></ul>
  <p id="err" class="bad"></p>
  <button id="save" disabled>Save this stream to Atlas</button>
</div>
<script>
const CHANNEL = "{{CHANNEL}}";
const PLAYER  = "{{PLAYER}}";

const stateEl = document.getElementById('state');
const foundEl = document.getElementById('found');
const errEl   = document.getElementById('err');
const saveBtn = document.getElementById('save');
const frame   = document.getElementById('frame');
document.getElementById('chan').textContent = CHANNEL;

const seen = new Set();
let chosen = null;

function isManifest(u) {
  if (!u || u.indexOf('.m3u8') < 0) return false;
  // A variant playlist or a segment is not the stream; prefer the top manifest.
  return !/\/hls\/|^v\d+\.m3u8/.test(u);
}

function remember(u) {
  u = String(u || '').replace(/\\\//g, '/');
  if (!u || seen.has(u) || u.indexOf('http') !== 0) return;
  if (u.indexOf('.m3u8') < 0) return;
  seen.add(u);
  const li = document.createElement('li');
  li.textContent = u;
  foundEl.appendChild(li);
  if (!chosen || (isManifest(u) && !isManifest(chosen))) {
    chosen = u;
    saveBtn.disabled = false;
    stateEl.textContent = 'Stream address captured.';
    stateEl.className = 'ok';
  }
}

// 1. Anything the browser has already fetched, including the player's own
//    requests, is in the resource timing buffer.
function scanPerformance() {
  try {
    performance.getEntriesByType('resource').forEach(e => remember(e.name));
  } catch (_) {}
}

// 2. Keep watching: a player may fetch its manifest after a click or a delay.
new PerformanceObserver(list => {
  list.getEntries().forEach(e => remember(e.name));
}).observe({ type: 'resource', buffered: true });

// 3. The player may hand the URL to the player library in JS; observe the
//    window-level functions HLS players announce themselves through.
(function hookPlayer() {
  const stash = (u) => { remember(u); };
  const wrap = (obj, key) => {
    if (!obj || typeof obj[key] !== 'function' || obj[key].__atlas) return;
    const orig = obj[key];
    const wrapped = function (...args) {
      try { args.slice(0, 3).forEach(a => typeof a === 'string' && stash(a)); } catch (_) {}
      return orig.apply(this, args);
    };
    wrapped.__atlas = true;
    obj[key] = wrapped;
  };
  Object.defineProperty(window, 'Hls', {
    configurable: true,
    set(v) {
      this.__hls = v;
      if (v && v.prototype) {
        wrap(v.prototype, 'loadSource');
        ['loadSource', 'attachMedia'].forEach(k => wrap(v, k));
      }
    },
    get() { return this.__hls; }
  });
})();

// 4. Re-scan on a timer: cheap, and catches players that never announce anything.
setInterval(scanPerformance, 1200);

frame.addEventListener('load', () => {
  stateEl.textContent = 'Player loaded — press play if it does not start itself.';
  try {
    frame.contentWindow.performance.getEntriesByType('resource').forEach(e => remember(e.name));
  } catch (_) { /* cross-origin: its requests still show up in the resource log */ }
});

// The address can also be pasted: the player's own URL is in the address bar of
// a normal tab, and pasting it is the least surprising thing a person can do.
const pasteRow = document.createElement('div');
pasteRow.innerHTML = '<p>Or paste a stream address you copied from the player:</p>' +
  '<input id="paste" placeholder="https://…index.m3u8?e=…&hash=…" ' +
  'style="width:100%;padding:10px;border-radius:8px;border:1px solid #2A3550;background:#111A2B;color:#E7ECF5;font-size:13px">';
document.getElementById('bar').appendChild(pasteRow);
document.getElementById('paste').addEventListener('input', e => {
  const v = e.target.value.trim();
  if (v.indexOf('.m3u8') >= 0) { remember(v); saveBtn.disabled = false; chosen = v; }
});

if (PLAYER) {
  frame.src = PLAYER;
} else {
  frame.src = 'about:blank';
  stateEl.textContent = 'No player address was given for this channel.';
  stateEl.className = 'bad';
}

saveBtn.addEventListener('click', async () => {
  if (!chosen) return;
  saveBtn.disabled = true;
  stateEl.textContent = 'Saving…';
  try {
    const res = await fetch('/api/live/capture', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ channel: CHANNEL, player: PLAYER, stream: chosen })
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
    stateEl.textContent = 'Saved. Close this tab and press play in Atlas.';
    stateEl.className = 'ok';
    const code = document.createElement('code');
    code.textContent = chosen;
    document.getElementById('bar').appendChild(code);
  } catch (e) {
    stateEl.textContent = 'Could not save.';
    errEl.textContent = String(e);
    saveBtn.disabled = false;
  }
});
</script>
</body>
</html>`
