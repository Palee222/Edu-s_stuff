'use strict';

// ---------------------------------------------------------------- geometry & tuning
// The DIY image format is 46 wide x 58 tall. Text/photo bitmaps are 16 rows high and are
// shown in a 16-row band in the middle of that same 46x58 matrix. These are ASSUMPTIONS
// about the real hardware; the numbers you may want to tune are right here.
const W = 46, H = 58, ROWS = 16;
const BAND_TOP = Math.floor((H - ROWS) / 2);
const PITCH = 10, DOT = 3.7;
const scrollColsPerSec = speed => 4 + speed * 0.25;       // SPEED byte -> columns/second (assumed)
const brightnessFactor = b => 0.15 + 0.85 * Math.min(b, 128) / 128; // LIGHT byte -> intensity (assumed)

// ---------------------------------------------------------------- state
let state = { view: 'blank', builtinId: 0, brightness: 100, audioMode: 0, audioBars: [], mode: 1, speed: 0, colorOn: false, colorMode: 0,
              fc: {on: false, r: 0, g: 0, b: 0}, bc: {on: false, r: 0, g: 0, b: 0}, playlist: [], slotsUsed: [], textCols: 0 };
let settings = { linkUp: true, latencyMs: 0, dropPercent: 0, dropNext: 0, clientConnected: false };
let text = { cols: 0, bitmap: new Uint8Array(0), colors: new Uint8Array(0) };
const slots = new Array(21).fill(null);
let frameMs = 150, scrollScale = 1, playStart = performance.now();

const $ = id => document.getElementById(id);
const b64 = s => { if (!s) return new Uint8Array(0); const bin = atob(s); const a = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) a[i] = bin.charCodeAt(i); return a; };

// ---------------------------------------------------------------- canvas
const canvas = $('mask'), ctx = canvas.getContext('2d');
const dpr = Math.max(1, window.devicePixelRatio || 1);
canvas.width = W * PITCH * dpr; canvas.height = H * PITCH * dpr;
ctx.scale(dpr, dpr);
const fb = new Uint8ClampedArray(W * H * 3);   // frame buffer, RGB, row-major

function setPx(x, y, c) { if (x < 0 || y < 0 || x >= W || y >= H) return; const i = (y * W + x) * 3; fb[i] = c[0]; fb[i + 1] = c[1]; fb[i + 2] = c[2]; }

function hsv(h, s, v) {
  h = ((h % 360) + 360) % 360; const c = v * s, x = c * (1 - Math.abs((h / 60) % 2 - 1)), m = v - c;
  let r = 0, g = 0, b = 0;
  if (h < 60) { r = c; g = x; } else if (h < 120) { r = x; g = c; } else if (h < 180) { g = c; b = x; }
  else if (h < 240) { g = x; b = c; } else if (h < 300) { r = x; b = c; } else { r = c; b = x; }
  return [(r + m) * 255, (g + m) * 255, (b + m) * 255];
}
const hash = (x, y, z) => { let h = (x * 374761393 + y * 668265263 + z * 2147483647) | 0; h = (h ^ (h >>> 13)) * 1274126177; return ((h ^ (h >>> 16)) >>> 0) / 4294967295; };

// "M" modes 0-3: text colour gradients (fixed to the screen, not to the text)
function gradient(mode, x, y, t) {
  switch (mode) {
    case 0: return hsv(hash(x, y, Math.floor(t / 250)) * 360, 1, 1);
    case 1: return hsv(x / W * 280, 1, 1);
    case 2: { const k = y / (H - 1); return [255 * (1 - k), 255 * (1 - k), 255 * k]; }
    default: { const d = Math.hypot((x - W / 2) / (W / 2), (y - H / 2) / (H / 2)); const k = Math.min(1, d);
      return [0, 255 * k, 255 * (1 - k)]; }
  }
}
// "M" modes 4-7: background images (placeholders; the real artwork is built into the firmware)
function bgImage(mode, x, y, t) {
  switch (mode) {
    case 4: return (Math.abs(x - W / 2 - (y - H / 2) * 0.8) < 2 || Math.abs(x - W / 2 + (y - H / 2) * 0.8) < 2) ? [150, 0, 0] : [10, 0, 0];
    case 5: { const tw = hash(x, y, Math.floor(t / 400)); return tw > 0.93 ? [200, 200, 200] : tw > 0.88 ? [160, 20, 20] : [0, 50, 10]; }
    case 6: { const k = y / H, p = 0.6 + 0.4 * Math.sin(t / 300); return [(110 + 70 * k) * p, 10, (60 - 30 * k) * p]; }
    default: return ((x + Math.floor(Math.sin(y / 3 + t / 250) * 3)) % 6 < 3) ? [60, 70, 85] : [25, 30, 40];
  }
}

function renderText(t) {
  const cols = text.cols, mode = state.mode;
  // background first (covers the whole matrix)
  let haveBg = false;
  if (state.colorOn && state.colorMode >= 4 && state.colorMode <= 7) {
    for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) setPx(x, y, bgImage(state.colorMode, x, y, t));
    haveBg = true;
  } else if (state.bc.on) {
    for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) setPx(x, y, [state.bc.r, state.bc.g, state.bc.b]);
    haveBg = true;
  }
  if (!cols) return;
  if (mode === 2 && Math.floor(t / 500) % 2 === 1) return;      // blink: text hidden every other half-second
  let offset;
  if (mode === 3 || mode === 4) {
    const total = cols + W, pos = (t / 1000 * scrollColsPerSec(state.speed) * scrollScale) % total;
    offset = mode === 3 ? W - pos : -cols + pos;
  } else {
    offset = cols <= W ? Math.floor((W - cols) / 2) : 0;        // short text centred, long text starts at its left end
  }
  offset = Math.round(offset);
  for (let vx = 0; vx < W; vx++) {
    const col = vx - offset; if (col < 0 || col >= cols) continue;
    const lo = text.bitmap[col * 2], hi = text.bitmap[col * 2 + 1];
    for (let row = 0; row < ROWS; row++) {
      const on = row < 8 ? (lo >> (7 - row)) & 1 : (hi >> (7 - (row - 8))) & 1;
      if (!on) continue;
      const y = BAND_TOP + row;
      let c;
      if (state.colorOn && state.colorMode <= 3) c = gradient(state.colorMode, vx, y, t);
      else if (state.fc.on) c = [state.fc.r, state.fc.g, state.fc.b];
      else { const i = col * 3; c = (i + 2 < text.colors.length) ? [text.colors[i], text.colors[i + 1], text.colors[i + 2]] : [255, 255, 255]; }
      setPx(vx, y, c);
    }
  }
}

let currentSlot = 0;
function renderDIY(t) {
  const pl = state.playlist; currentSlot = 0;
  if (!pl.length) return;
  const idx = pl.length > 1 ? Math.floor((t - playStart) / frameMs) % pl.length : 0;
  currentSlot = pl[idx];
  const d = slots[currentSlot]; if (!d) return;
  for (let x = 0; x < W; x++) for (let y = 0; y < H; y++) {
    const i = (x * H + y) * 3, o = (y * W + x) * 3; fb[o] = d[i]; fb[o + 1] = d[i + 1]; fb[o + 2] = d[i + 2];
  }
}

function renderBuiltin(t, anim) {
  const id = state.builtinId, hue = (id * 37) % 360;
  for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) {
    const d = Math.hypot(x - W / 2 + 0.5, y - H / 2 + 0.5);
    const v = Math.sin(d * 0.55 + id * 0.7 - (anim ? t / 140 : 0));
    if (v > 0) setPx(x, y, hsv(hue + (anim ? t / 25 : 0) + d * 3, 1, 0.4 + 0.6 * v));
  }
}

function renderAudio(t) {
  if (!state.audioBars || state.audioBars.length !== 28) return false;
  const active = state.audioBars.some(level => level > 0);
  if (!active) return false;

  for (let i = 0; i < 28; i++) {
    const level = Math.max(0, Math.min(15, state.audioBars[i] || 0));
    const bandHeight = Math.round(level / 15 * (H - 8));
    const left = Math.floor(i * W / 28);
    const right = Math.floor((i + 1) * W / 28);
    const hue = state.audioMode * 72 + i * 360 / 28;
    const c = state.audioMode === 4
      ? hsv(hue + t / 40, 1, 0.85)
      : hsv(hue, 1, 0.7 + level / 50);

    let top = H - 4 - bandHeight;
    let bottom = H - 4;
    if (state.audioMode === 1) {
      top = Math.floor(H / 2 - bandHeight / 2);
      bottom = top + bandHeight;
    }
    for (let x = left; x < right; x++) {
      for (let y = top; y < bottom; y++) {
        if (state.audioMode === 2) {
          if ((x + y + Math.floor(t / 100)) % 3 === 0) continue;
        } else if (state.audioMode === 3) {
          const pulse = 0.35 + 0.65 * (0.5 + 0.5 * Math.sin(t / 180 + i));
          if (level > 0 && y < bottom - bandHeight * pulse) continue;
        }
        setPx(x, y, c);
      }
    }
  }
  return true;
}

function draw(t) {
  fb.fill(0);
  if (state.view !== 'diy') currentSlot = 0;
  if (!renderAudio(t)) {
    if (state.view === 'text') renderText(t);
    else if (state.view === 'diy') renderDIY(t);
    else if (state.view === 'builtin-image') renderBuiltin(t, false);
    else if (state.view === 'builtin-anim') renderBuiltin(t, true);
  }

  const k = brightnessFactor(state.brightness);
  ctx.clearRect(0, 0, W * PITCH, H * PITCH);
  ctx.fillStyle = 'rgba(255,255,255,0.045)';
  ctx.beginPath();
  for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) { ctx.moveTo(x * PITCH + PITCH / 2 + DOT * 0.55, y * PITCH + PITCH / 2); ctx.arc(x * PITCH + PITCH / 2, y * PITCH + PITCH / 2, DOT * 0.55, 0, 6.2832); }
  ctx.fill();
  for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) {
    const i = (y * W + x) * 3, r = fb[i], g = fb[i + 1], b = fb[i + 2];
    if (!(r | g | b)) continue;
    const cx = x * PITCH + PITCH / 2, cy = y * PITCH + PITCH / 2;
    ctx.fillStyle = `rgba(${r},${g},${b},${0.16 * k})`;
    ctx.beginPath(); ctx.arc(cx, cy, DOT * 1.7, 0, 6.2832); ctx.fill();
    ctx.fillStyle = `rgb(${r * k | 0},${g * k | 0},${b * k | 0})`;
    ctx.beginPath(); ctx.arc(cx, cy, DOT, 0, 6.2832); ctx.fill();
  }
  markSlots();
}
function loop(t) { draw(t); requestAnimationFrame(loop); }

// ---------------------------------------------------------------- slot gallery
const slotEls = [];
(function buildSlots() {
  const host = $('slots');
  for (let n = 1; n <= 20; n++) {
    const d = document.createElement('div'); d.className = 'slot empty';
    const c = document.createElement('canvas'); c.width = W; c.height = H;
    const s = document.createElement('span'); s.textContent = n;
    d.append(c, s); host.append(d); slotEls[n] = d;
  }
})();
function drawSlotThumb(n) {
  const c = slotEls[n].querySelector('canvas'), g = c.getContext('2d'), data = slots[n];
  if (!data) { g.clearRect(0, 0, W, H); return; }
  const img = g.createImageData(W, H);
  for (let x = 0; x < W; x++) for (let y = 0; y < H; y++) {
    const i = (x * H + y) * 3, o = (y * W + x) * 4;
    img.data[o] = data[i]; img.data[o + 1] = data[i + 1]; img.data[o + 2] = data[i + 2]; img.data[o + 3] = 255;
  }
  g.putImageData(img, 0, 0);
}
let lastMark = '';
function markSlots() {
  const key = state.playlist.join(',') + '|' + currentSlot + '|' + state.slotsUsed.join('');
  if (key === lastMark) return; lastMark = key;
  for (let n = 1; n <= 20; n++) {
    slotEls[n].classList.toggle('empty', !slots[n]);
    slotEls[n].classList.toggle('inlist', state.view === 'diy' && state.playlist.includes(n));
    slotEls[n].classList.toggle('current', state.view === 'diy' && n === currentSlot);
  }
}

// ---------------------------------------------------------------- panels
const MODE_NAMES = {1: 'steady', 2: 'blink', 3: 'scroll right→left', 4: 'scroll left→right', 5: 'steady'};
const COLOR_NAMES = ['random-colour dots', 'rainbow', 'yellow→blue fade', 'green→blue radial', 'bg: X mask', 'bg: christmas', 'bg: love', 'bg: scream'];
function colorCell(c) {
  const f = document.createDocumentFragment();
  const sw = document.createElement('span'); sw.className = 'swatch';
  sw.style.background = c.on ? `rgb(${c.r},${c.g},${c.b})` : 'transparent';
  f.append(sw, c.on ? '#' + [c.r, c.g, c.b].map(v => v.toString(16).padStart(2, '0')).join('') : 'off');
  return f;
}
function updatePanels() {
  const s = state;
  let view = s.view;
  if (view === 'text') view = `text/photo bitmap, ${s.textCols} columns`;
  else if (view === 'diy') view = s.playlist.length ? `DIY playlist [${s.playlist.join(', ')}]` : 'DIY (no valid slots)';
  else if (view === 'builtin-image') view = `built-in image ${s.builtinId} (placeholder pattern)`;
  else if (view === 'builtin-anim') view = `built-in animation ${s.builtinId} (placeholder pattern)`;
  else view = 'blank';
  $('viewLabel').textContent = view;

  const rows = [
    ['Brightness', s.brightness], ['Text mode', `${s.mode} · ${MODE_NAMES[s.mode] || 'undefined'}`], ['Text speed', s.speed],
    ['Effect (M)', s.colorOn ? `${s.colorMode} · ${COLOR_NAMES[s.colorMode]}` : 'off'],
    ['Text colour (FC)', colorCell(s.fc)], ['Background (BG/BC)', colorCell(s.bc)],
    ['Audio visualizer', s.audioBars && s.audioBars.some(level => level > 0) ? `mode ${s.audioMode} · ${s.audioBars.filter(level => level > 0).length} active bands` : 'inactive'],
    ['Slots used', s.slotsUsed.map((u, i) => u ? i + 1 : null).filter(Boolean).join(', ') || 'none'],
  ];
  const dl = $('stateList'); dl.replaceChildren();
  for (const [k, v] of rows) { const dt = document.createElement('dt'), dd = document.createElement('dd'); dt.textContent = k; dd.append(v); dl.append(dt, dd); }
}
function updateSettings() {
  const c = $('pillClient'); c.textContent = settings.clientConnected ? 'client connected' : 'waiting for client…';
  c.className = 'pill ' + (settings.clientConnected ? 'on' : 'off');
  const l = $('pillLink'); l.textContent = settings.linkUp ? 'link up' : 'link DOWN'; l.className = 'pill ' + (settings.linkUp ? 'on' : 'warn');
  $('btnLink').textContent = settings.linkUp ? 'Take link down' : 'Bring link up';
  if (document.activeElement !== $('latency')) { $('latency').value = settings.latencyMs; }
  $('latVal').textContent = settings.latencyMs;
  if (document.activeElement !== $('dropPct')) { $('dropPct').value = settings.dropPercent; }
  $('dropVal').textContent = settings.dropPercent;
  $('btnDrop').textContent = settings.dropNext > 0 ? `Drop next (${settings.dropNext} queued)` : 'Drop next';
}

// ---------------------------------------------------------------- log
const logEl = $('log'); let lastKind = '', lastLine = null;
function addLog(e) {
  const stick = logEl.scrollTop + logEl.clientHeight >= logEl.scrollHeight - 24;
  let line;
  if (e.kind === 'pkt' && lastKind === 'pkt' && lastLine) line = lastLine; // collapse upload packets into one live line
  else { line = document.createElement('div'); logEl.append(line); }
  line.className = 'line k-' + e.kind;
  line.replaceChildren();
  const t = document.createElement('span'); t.className = 't'; t.textContent = e.time;
  const m = document.createElement('span'); m.className = 'm'; m.textContent = e.msg;
  line.append(t, m);
  if (e.hex && e.kind !== 'pkt') { const h = document.createElement('span'); h.className = 'hx'; h.textContent = e.hex; line.append(h); }
  lastKind = e.kind; lastLine = line;
  while (logEl.childElementCount > 600) logEl.firstElementChild.remove();
  if (stick) logEl.scrollTop = logEl.scrollHeight;
}
$('showHex').addEventListener('change', e => logEl.classList.toggle('showhex', e.target.checked));
$('btnClear').addEventListener('click', () => { logEl.replaceChildren(); lastKind = ''; lastLine = null; });

// ---------------------------------------------------------------- server events
let es;
function connect() {
  es = new EventSource('/events');
  es.onopen = () => $('pillUi').classList.add('hidden');
  es.onerror = () => $('pillUi').classList.remove('hidden');
  es.addEventListener('state', e => {
    const prev = state.playlist.join(',') + state.view; state = JSON.parse(e.data);
    if (state.playlist.join(',') + state.view !== prev) playStart = performance.now();
    updatePanels();
  });
  es.addEventListener('text', e => { const p = JSON.parse(e.data); text = { cols: p.cols, bitmap: b64(p.bitmap), colors: b64(p.colors) }; });
  es.addEventListener('slot', e => { const p = JSON.parse(e.data); slots[p.slot] = b64(p.rgb); drawSlotThumb(p.slot); lastMark = ''; });
  es.addEventListener('slotclear', e => { const p = JSON.parse(e.data); slots[p.slot] = null; drawSlotThumb(p.slot); lastMark = ''; });
  es.addEventListener('settings', e => { settings = JSON.parse(e.data); updateSettings(); });
  es.addEventListener('log', e => addLog(JSON.parse(e.data)));
  es.addEventListener('progress', e => {
    const p = JSON.parse(e.data), box = $('progress');
    box.classList.toggle('hidden', !p.active);
    if (p.active) { $('progressBar').style.width = (p.total ? 100 * p.got / p.total : 0) + '%';
      $('progressText').textContent = `uploading ${p.kind}: ${p.got}/${p.total} bytes`; }
  });
}

// ---------------------------------------------------------------- controls
function post(path, body) {
  return fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body || {}) });
}
let patchTimer = null, pending = {};
function patch(o) { Object.assign(pending, o); clearTimeout(patchTimer); patchTimer = setTimeout(() => { post('/api/settings', pending); pending = {}; }, 120); }
$('btnLink').addEventListener('click', () => patch({ linkUp: !settings.linkUp }));
$('latency').addEventListener('input', e => { $('latVal').textContent = e.target.value; patch({ latencyMs: +e.target.value }); });
$('dropPct').addEventListener('input', e => { $('dropVal').textContent = e.target.value; patch({ dropPercent: +e.target.value }); });
$('btnDrop').addEventListener('click', () => patch({ dropNext: settings.dropNext + 1 }));
$('frameMs').addEventListener('input', e => { frameMs = +e.target.value; $('frameVal').textContent = frameMs; playStart = performance.now(); });
$('scrollScale').addEventListener('input', e => { scrollScale = +e.target.value; $('scrollVal').textContent = scrollScale.toFixed(2).replace(/0$/, ''); });
$('btnReset').addEventListener('click', () => post('/api/reset'));

updatePanels(); updateSettings(); connect(); requestAnimationFrame(loop);
