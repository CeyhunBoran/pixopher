'use strict';
// The pixopher web viewer. It draws what the server renders (/frame.png) and
// paints each `op` event over it as a preview, until `tx` or `reload` says to
// read the document again. No framework and no build step.

const token = new URLSearchParams(location.search).get('token') || '';
const $ = (id) => document.getElementById(id);
const BACKGROUNDS = ['checker', 'dark', 'light'];

const S = {
  files: [], docs: {}, cur: null, readOnly: false,
  zoom: 0, // 0 fits the window
  grid: true, marks: true, bg: 0, onion: 'doc',
  playing: false, timer: 0, seq: [], pos: 0,
  replay: null, // the history being replayed: { d, timer, prev }
};

// ---- server ----

function url(path, params) {
  const q = new URLSearchParams({ token, ...params });
  return path + '?' + q;
}

async function getJSON(path, params) {
  const r = await fetch(url(path, params));
  const body = await r.json().catch(() => null);
  if (!r.ok || !body || body.ok === false) {
    throw new Error(body && body.error ? body.error.message : r.status + ' ' + r.statusText);
  }
  return body;
}

function notice(text, ms = 5000) {
  const el = $('notice');
  el.textContent = text;
  el.hidden = !text;
  clearTimeout(notice.t);
  if (text && ms) notice.t = setTimeout(() => (el.hidden = true), ms);
}

// ---- per-document state ----

function newDoc(file) {
  return {
    file, head: 0, view: null, // view: the rev being looked at, null for the live one
    frame: 0, activeFrame: -1, info: null, palette: null, lint: null, entries: [], revs: [0],
    colors: {}, bitmap: null, changed: false, flashes: [], focus: null, seq: 0, cache: new Map(),
    tile: '', around: false, // around: show the copies of a tile beside it
    caption: '', settle: false, // settle: the caption is out of date until the log is read
    rec: null, // rec: the rev Record started at
  };
}
const cur = () => S.docs[S.cur];

function revParam(d) {
  return d.view == null ? {} : { rev: d.view };
}

async function fetchBitmap(d, frame, onion, rev = d.view) {
  const key = [rev ?? 'head' + d.head, frame, onion].join('|');
  if (d.cache.has(key)) return d.cache.get(key);
  const r = await fetch(url('/frame.png', { file: d.file, frame, onion, ...(rev == null ? {} : { rev }) }));
  if (!r.ok) throw new Error('frame ' + frame + ': ' + r.status);
  const bm = await createImageBitmap(await r.blob());
  if (d.cache.size > 64) d.cache.clear();
  d.cache.set(key, bm);
  return bm;
}

// load reads the document again: structure, palette, the picture; then lint
// and the history without holding the picture up.
async function load(d, { history = true } = {}) {
  const n = ++d.seq;
  try {
    const p = { file: d.file, ...revParam(d) };
    const [info, palette] = await Promise.all([getJSON('/api/info', p), getJSON('/api/palette', p)]);
    if (n !== d.seq) return;
    d.info = info; d.palette = palette;
    d.colors = {};
    for (const e of palette.entries) d.colors[e.key] = e.color;
    // The switch follows the document whenever its tile mode changes.
    if ((info.tile || '') !== d.tile) { d.tile = info.tile || ''; d.around = d.tile !== ''; }
    const active = info.frames.findIndex((f) => f.active);
    if (active !== d.activeFrame) { d.activeFrame = active; d.frame = Math.max(active, 0); }
    d.frame = Math.min(d.frame, info.frames.length - 1);
    if (d.view == null) d.head = info.rev;
    const bm = await fetchBitmap(d, d.frame, S.onion);
    if (n !== d.seq) return;
    d.bitmap = bm;
    if (d === cur()) { render(); renderPanels(); }
  } catch (e) {
    if (n === d.seq) notice(d.file + ': ' + e.message);
    return;
  }
  if (history) loadLog(d);
  loadLint(d);
}

async function loadLog(d) {
  try {
    const log = await getJSON('/api/log', { file: d.file });
    d.entries = log.entries; // newest first
    d.head = log.rev;
    d.revs = [0, ...log.entries.map((e) => e.rev).reverse()];
    if (d.revs[d.revs.length - 1] !== log.rev) d.revs.push(log.rev);
    if (d.settle && d.view == null) setCaption(d, d.entries.length ? captionOf(d.entries[0]) : '');
    d.settle = false;
    if (d === cur()) renderTimeline();
  } catch (e) { notice(e.message); }
}

async function loadLint(d) {
  const n = d.seq;
  try {
    const lint = await getJSON('/api/lint', { file: d.file, frame: d.frame, ...revParam(d) });
    if (n !== d.seq) return;
    d.lint = lint;
    if (d === cur()) renderLint();
  } catch (e) { /* a frame that was just removed; the next load sorts it out */ }
}

let refreshTimer = 0;
function scheduleRefresh(d) {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(() => {
    d.cache.clear();
    load(d);
  }, 40);
}

// ---- events ----

function connect() {
  const es = new EventSource(url('/events'));
  es.onopen = () => { setLive(true); notice(''); };
  es.onerror = () => {
    setLive(false);
    // A closed source is not retried: the server was restarted with a new
    // token, or this address was never valid.
    if (es.readyState === EventSource.CLOSED) {
      notice('Lost the server. If `pxo serve` was restarted, open the address it printed now: it holds a new token.', 0);
    }
  };
  es.onmessage = (m) => handle(JSON.parse(m.data));
}

function setLive(on) {
  const el = $('live');
  el.textContent = on ? 'live' : 'offline';
  el.classList.toggle('on', on);
}

function handle(ev) {
  const d = S.docs[ev.file];
  if (!d) return;
  const shown = d === cur();
  if (ev.type === 'op') {
    if (shown && d.view == null && !S.playing) paintOp(d, ev);
    else if (!shown) markChanged(d);
    if (shown) { d.settle = false; setCaption(d, 'drawing: ' + ev.op); }
    return;
  }
  d.head = ev.rev;
  // A run that failed or an edit from outside has no tx event to caption it, and
  // a hidden tab doesn't caption its own.
  d.settle = ev.type !== 'tx' || !shown;
  if (ev.type === 'tx') {
    d.last = ev;
    if (d.rec != null && shown) renderRecord();
    if (shown && d.view == null) setCaption(d, captionOf(ev));
  }
  if (!shown) {
    d.cache.clear(); d.stale = true;
    if (d.info) markChanged(d); // a tab not yet opened has nothing to have changed since
    return;
  }
  if (d.view != null) loadLog(d); // looking at the past: only the scrubber grows
  else scheduleRefresh(d);
}

function markChanged(d) {
  d.changed = true;
  renderTabs();
}

// what is what an entry did, as the log and the caption say it.
function whatOf(e) {
  if (e.kind === 'checkpoint') return 'checkpoint "' + e.name + '"';
  if (e.kind) return e.kind + ' of rev ' + e.target;
  return e.msg || (e.ops || []).join('; ');
}

function captionOf(e) {
  const what = whatOf(e);
  return 'rev ' + e.rev + ' · ' + e.author + (what ? ' · ' + what : '');
}

function setCaption(d, text) {
  d.caption = text;
  if (d === cur()) $('caption').textContent = text;
}

// paintOp draws what a call wrote over the picture. It is a preview: layers
// above are ignored, and the next read of the document corrects it.
function paintOp(d, ev) {
  const c = $('pixels');
  if (!d.info) return; // the first read is on its way
  if (ev.size && (ev.size[0] !== d.info.size[0] || ev.size[1] !== d.info.size[1])) { scheduleRefresh(d); return; }
  if (ev.frame !== undefined && ev.frame !== d.frame) return;
  const g = c.getContext('2d');
  const colors = { ...d.colors, ...(ev.colors || {}) };
  const now = performance.now();
  for (const [x, y, key] of ev.pixels) {
    const col = colors[key];
    for (const [cx, cy] of copies(d)) {
      g.clearRect(cx + x, cy + y, 1, 1);
      if (col) { g.fillStyle = col; g.fillRect(cx + x, cy + y, 1, 1); }
    }
    d.flashes.push([x, y, now]);
  }
  if (d.flashes.length) animate();
}

// ---- drawing ----

// around is how many copies of the canvas are shown across and down: 3 in the
// directions a tile repeats, and both ways for art that isn't a tile.
function around(d) {
  if (!d.around) return [1, 1];
  const t = d.tile || 'xy';
  return [t.includes('x') ? 3 : 1, t.includes('y') ? 3 : 1];
}

// copies lists the canvas pixel at which each copy starts.
function copies(d) {
  const [w, h] = d.info.size, [nx, ny] = around(d), out = [];
  for (let j = 0; j < ny; j++) for (let i = 0; i < nx; i++) out.push([i * w, j * h]);
  return out;
}

// middle is where the copy starts that the marks and coordinates are on.
function middle(d) {
  const [w, h] = d.info.size, [nx, ny] = around(d);
  return [nx > 1 ? w : 0, ny > 1 ? h : 0];
}

// shownSize is the size in canvas pixels of all the copies.
function shownSize(d) {
  const [w, h] = d.info.size, [nx, ny] = around(d);
  return [w * nx, h * ny];
}

function zoomNow() {
  const d = cur();
  if (!d || !d.info) return 1;
  if (S.zoom > 0) return S.zoom;
  const st = $('stage');
  const [w, h] = shownSize(d);
  return Math.max(1, Math.floor(Math.min((st.clientWidth - 48) / w, (st.clientHeight - 48) / h)));
}

function render() {
  const d = cur();
  if (!d || !d.info) return;
  const c = $('pixels');
  const [w, h] = shownSize(d);
  if (c.width !== w || c.height !== h) { c.width = w; c.height = h; }
  const g = c.getContext('2d');
  g.clearRect(0, 0, w, h);
  if (d.bitmap) for (const [x, y] of copies(d)) g.drawImage(d.bitmap, x, y);
  layout();
}

function layout() {
  const d = cur();
  if (!d || !d.info) return;
  const z = zoomNow();
  const [w, h] = shownSize(d);
  const c = $('pixels'), o = $('overlay');
  c.style.width = w * z + 'px'; c.style.height = h * z + 'px';
  o.width = w * z; o.height = h * z;
  $('zoom-label').textContent = z + 'x' + (S.zoom === 0 ? ' (fit)' : '');
  drawOverlay();
}

let hover = null;

function drawOverlay() {
  const d = cur();
  if (!d || !d.info) return;
  const z = zoomNow();
  const [w, h] = d.info.size;
  const o = $('overlay'), g = o.getContext('2d');
  g.clearRect(0, 0, o.width, o.height);
  // Everything below is about one canvas: the copy in the middle.
  const [mx, my] = middle(d);
  g.save();
  g.translate(mx * z, my * z);
  if (S.grid && z >= 6) {
    g.strokeStyle = 'rgba(128,128,128,.35)';
    g.lineWidth = 1;
    g.beginPath();
    for (let x = 1; x < w; x++) { g.moveTo(x * z + .5, 0); g.lineTo(x * z + .5, h * z); }
    for (let y = 1; y < h; y++) { g.moveTo(0, y * z + .5); g.lineTo(w * z, y * z + .5); }
    g.stroke();
  }
  if (S.marks) {
    g.font = '11px system-ui, sans-serif';
    g.textBaseline = 'top';
    for (const [name, [x, y, rw, rh]] of Object.entries(d.info.regions)) {
      g.strokeStyle = '#ffc857'; g.lineWidth = 1;
      g.strokeRect(x * z + .5, y * z + .5, rw * z - 1, rh * z - 1);
      g.fillStyle = '#ffc857';
      g.fillText('%' + name, x * z + 3, y * z + 2);
    }
    for (const [name, [x, y]] of Object.entries(d.info.anchors)) {
      const cx = (x + .5) * z, cy = (y + .5) * z, r = Math.max(4, z / 2);
      g.strokeStyle = '#ff5fa2'; g.lineWidth = 2;
      g.beginPath();
      g.moveTo(cx - r, cy); g.lineTo(cx + r, cy); g.moveTo(cx, cy - r); g.lineTo(cx, cy + r);
      g.stroke();
      g.fillStyle = '#ff5fa2';
      g.fillText('@' + name, cx + r + 2, cy - 5);
    }
  }
  const now = performance.now();
  d.flashes = d.flashes.filter((f) => now - f[2] < 500);
  for (const [x, y, t] of d.flashes) {
    g.fillStyle = 'rgba(255,255,255,' + (0.7 * (1 - (now - t) / 500)).toFixed(2) + ')';
    g.fillRect(x * z, y * z, z, z);
  }
  if (d.focus && now < d.focus.until) {
    g.strokeStyle = '#6ab0ff'; g.lineWidth = 2;
    g.strokeRect(d.focus.x * z - 1, d.focus.y * z - 1, z + 2, z + 2);
  }
  if (hover) {
    g.strokeStyle = 'rgba(255,255,255,.8)'; g.lineWidth = 1;
    g.strokeRect(hover[0] * z + .5, hover[1] * z + .5, z - 1, z - 1);
  }
  g.restore();
}

let animating = false;
function animate() {
  if (animating) return;
  animating = true;
  const tick = () => {
    const d = cur();
    drawOverlay();
    const busy = d && (d.flashes.length || (d.focus && performance.now() < d.focus.until));
    if (busy) requestAnimationFrame(tick); else animating = false;
  };
  requestAnimationFrame(tick);
}

// ---- panels ----

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

function renderTabs() {
  const nav = $('tabs');
  nav.replaceChildren();
  for (const f of S.files) {
    const b = el('button', (f === S.cur ? 'on ' : '') + (S.docs[f].changed ? 'changed' : ''), f);
    b.onclick = () => switchTo(f);
    nav.append(b);
  }
  nav.hidden = S.files.length < 2;
}

function renderPanels() {
  const d = cur();
  if (!d || !d.info) return;
  $('opt-tile').checked = d.around;
  $('docinfo').textContent = d.info.size.join('×') + ' · rev ' + d.info.rev + ' · ' +
    d.info.frames.length + (d.info.frames.length === 1 ? ' frame' : ' frames');

  const pal = $('palette');
  pal.replaceChildren();
  $('n-palette').textContent = d.palette.entries.length;
  const chips = el('div', 'chips');
  for (const e of d.palette.entries) {
    const chip = el('span', 'chip');
    chip.title = e.name + ' ' + e.color;
    const sw = el('span', 'swatch'); sw.style.background = e.color;
    chip.append(sw, el('span', 'key', e.key));
    chips.append(chip);
  }
  pal.append(chips);
  for (const [name, ramp] of Object.entries(d.palette.ramps)) {
    const row = el('div', 'row');
    row.append(el('span', 'muted', 'ramp ' + name));
    pal.append(row);
    const strip = el('div', 'ramp');
    ramp.steps.forEach((k) => {
      const s = el('span', 'swatch'); s.style.background = d.colors[k] || 'transparent'; s.title = k;
      strip.append(s);
    });
    pal.append(strip);
  }

  const layers = $('layers');
  layers.replaceChildren();
  $('n-layers').textContent = d.info.layers.length;
  for (const l of [...d.info.layers].reverse()) { // top first, as editors list them
    const r = el('div', 'row');
    r.append(el('span', '', l.name));
    if (l.active) r.append(el('span', 'tag', 'active'));
    if (!l.visible) r.append(el('span', 'tag', 'hidden'));
    if (l.locked) r.append(el('span', 'tag', 'locked'));
    if (l.opacity !== 255) r.append(el('span', 'tag', 'opacity ' + Math.round(l.opacity / 2.55) + '%'));
    if (l.blend && l.blend !== 'normal') r.append(el('span', 'tag', l.blend));
    layers.append(r);
  }

  const frames = $('frames');
  frames.replaceChildren();
  $('n-frames').textContent = d.info.frames.length;
  d.info.frames.forEach((f, i) => {
    const r = el('div', 'row click' + (i === d.frame ? ' on' : ''));
    r.append(el('span', 'key', String(i)), el('span', 'muted', f.duration_ms + ' ms'));
    for (const t of d.info.tags) if (i >= t.from && i <= t.to) r.append(el('span', 'tag', t.name));
    r.onclick = () => { stopPlay(); showFrame(d, i); };
    frames.append(r);
  });

  const sel = $('tag');
  const keep = sel.value;
  sel.replaceChildren(new Option('all frames', ''));
  for (const t of d.info.tags) sel.append(new Option(t.name + ' (' + t.from + '-' + t.to + ', ' + t.direction + ')', t.name));
  sel.value = [...sel.options].some((o) => o.value === keep) ? keep : '';

  $('frame-label').textContent = 'frame ' + d.frame + '/' + (d.info.frames.length - 1) + ' · ' + d.info.frames[d.frame].duration_ms + ' ms';
  $('undo').disabled = $('redo').disabled = S.readOnly;
  renderTimeline();
  renderLint();
}

function renderLint() {
  const d = cur();
  const box = $('lint');
  box.replaceChildren();
  if (!d || !d.lint) return;
  const c = d.lint.counts;
  $('n-lint').textContent = c.error + c.warn + c.info === 0 ? 'clean' : [c.error && c.error + ' error', c.warn && c.warn + ' warn', c.info && c.info + ' info'].filter(Boolean).join(' · ');
  if (!d.lint.findings.length) box.append(el('div', 'empty', 'No findings on frame ' + d.frame + '.'));
  for (const f of d.lint.findings) {
    const row = el('div', 'finding');
    const head = el('div');
    head.append(el('span', 'sev-' + f.severity, f.severity), document.createTextNode(' ' + f.rule + ' — ' + f.message));
    row.append(head);
    const where = (f.at ? 'at ' + f.at[0] + ',' + f.at[1] + ' · ' : '') + f.hint;
    if (where) row.append(el('small', '', where));
    row.onclick = () => focusFinding(d, f);
    box.append(row);
  }
}

function focusFinding(d, f) {
  if (f.frame != null && f.frame !== d.frame) { stopPlay(); showFrame(d, f.frame); }
  if (!f.at) return;
  const [x, y] = f.at;
  d.focus = { x, y, until: performance.now() + 2500 };
  const z = zoomNow(), st = $('stage'), b = $('board'), [mx, my] = middle(d);
  st.scrollLeft = b.offsetLeft + (mx + x + .5) * z - st.clientWidth / 2;
  st.scrollTop = b.offsetTop + (my + y + .5) * z - st.clientHeight / 2;
  animate();
}

function entryAt(d, rev) {
  return d.entries.find((e) => e.rev === rev);
}

function renderTimeline() {
  const d = cur();
  if (!d) return;
  const sc = $('scrubber');
  const last = d.revs.length - 1;
  const idx = d.view == null ? last : Math.max(d.revs.indexOf(d.view), 0);
  sc.max = last; sc.value = idx;
  const rev = d.view == null ? d.head : d.view;
  $('rev-label').textContent = d.view == null ? 'rev ' + d.head + ' · live' : 'rev ' + d.view + ' of ' + d.head + ' · viewing the past';
  $('to-live').disabled = d.view == null;
  $('restore').disabled = d.view == null || S.readOnly;
  $('step-back').disabled = idx <= 0;
  $('step-fwd').disabled = idx >= last;
  if (d.view != null) {
    const e = entryAt(d, rev);
    setCaption(d, e ? captionOf(e) : 'rev ' + rev + ' · the document as created');
  } else if (!d.caption && d.entries.length) {
    setCaption(d, captionOf(d.entries[0]));
  }

  const box = $('log');
  box.replaceChildren();
  $('n-log').textContent = d.entries.length;
  for (const e of d.entries.slice(0, 200)) {
    const row = el('div', 'entry' + (e.rev === rev ? ' on' : '') + (e.undone ? ' undone' : ''));
    row.append(el('div', '', whatOf(e) || '(no ops)'),
      el('small', '', 'rev ' + e.rev + ' · ' + e.author));
    row.onclick = () => seek(d, e.rev);
    box.append(row);
  }
  if (d.entries.length > 200) box.append(el('div', 'empty', (d.entries.length - 200) + ' older entries not listed'));
}

// ---- actions ----

let seekTimer = 0;
function seek(d, rev) {
  stopReplay(false);
  stopPlay();
  d.view = rev >= d.head ? null : rev;
  d.cache.clear();
  d.focus = null;
  if (d.view == null) d.caption = '';
  renderTimeline();
  clearTimeout(seekTimer);
  seekTimer = setTimeout(() => load(d, { history: false }), 50);
}

function stepHistory(d, by) {
  const last = d.revs.length - 1;
  const idx = d.view == null ? last : Math.max(d.revs.indexOf(d.view), 0);
  const next = Math.min(Math.max(idx + by, 0), last);
  seek(d, d.revs[next]);
}

async function showFrame(d, i) {
  d.frame = i;
  const n = ++d.seq;
  try {
    const bm = await fetchBitmap(d, i, S.onion);
    if (n !== d.seq) return;
    d.bitmap = bm;
    render();
    $('frame-label').textContent = 'frame ' + i + '/' + (d.info.frames.length - 1) + ' · ' + d.info.frames[i].duration_ms + ' ms';
    document.querySelectorAll('#frames .row').forEach((r, k) => r.classList.toggle('on', k === i));
    loadLint(d);
  } catch (e) { notice(e.message); }
}

function sequence(d) {
  const name = $('tag').value;
  const tag = d.info.tags.find((t) => t.name === name);
  const from = tag ? tag.from : 0, to = tag ? tag.to : d.info.frames.length - 1;
  const seq = [];
  const up = () => { for (let f = from; f <= to; f++) seq.push(f); };
  if (tag && tag.direction === 'reverse') for (let f = to; f >= from; f--) seq.push(f);
  else if (tag && tag.direction === 'pingpong') { up(); for (let f = to - 1; f > from; f--) seq.push(f); }
  else up();
  return seq;
}

async function startPlay() {
  stopReplay(true);
  const d = cur();
  if (!d || !d.info || d.info.frames.length < 2 && !$('tag').value) return;
  S.seq = sequence(d);
  if (!S.seq.length) return;
  S.playing = true; S.pos = 0;
  $('play').textContent = 'Pause';
  try { await Promise.all(S.seq.map((f) => fetchBitmap(d, f, 'off'))); } catch (e) { stopPlay(); notice(e.message); return; }
  const step = async () => {
    if (!S.playing) return;
    const f = S.seq[S.pos % S.seq.length];
    S.pos++;
    try {
      d.frame = f;
      d.bitmap = await fetchBitmap(d, f, 'off');
    } catch (e) { stopPlay(); return; }
    if (!S.playing) return;
    render();
    $('frame-label').textContent = 'frame ' + f + '/' + (d.info.frames.length - 1) + ' · ' + d.info.frames[f].duration_ms + ' ms';
    document.querySelectorAll('#frames .row').forEach((r, k) => r.classList.toggle('on', k === f));
    S.timer = setTimeout(step, Math.max(d.info.frames[f].duration_ms, 20));
  };
  step();
}

function stopPlay() {
  if (!S.playing) return;
  S.playing = false;
  clearTimeout(S.timer);
  $('play').textContent = 'Play';
  const d = cur();
  if (d) showFrame(d, d.frame); // back to the still, with the onion skin
}

async function undo(redo) {
  const d = cur();
  if (!d || S.readOnly) return;
  try {
    const r = await fetch(url('/api/undo', { file: d.file, redo: redo ? 1 : 0 }), { method: 'POST' });
    const body = await r.json();
    if (!body.ok) notice((redo ? 'Redo' : 'Undo') + ': ' + body.error.message + (body.error.hint ? ' (' + body.error.hint + ')' : ''));
  } catch (e) { notice(e.message); }
}

// restoreHere brings the document back to the rev on view, as one change
// that undo takes back, and follows the drawing again.
async function restoreHere() {
  const d = cur();
  if (!d || d.view == null || S.readOnly) return;
  const rev = d.view;
  try {
    const r = await fetch(url('/api/restore', { file: d.file, rev: rev }), { method: 'POST' });
    const body = await r.json();
    if (!body.ok) { notice('Restore: ' + body.error.message + (body.error.hint ? ' (' + body.error.hint + ')' : '')); return; }
    seek(d, body.rev);
    // The log may not have the restore yet: read it again, and caption the
    // newest entry from it.
    d.caption = '';
    loadLog(d);
  } catch (e) { notice(e.message); }
}

function switchTo(file) {
  stopReplay(true);
  stopPlay();
  S.cur = file;
  const d = cur();
  hover = null;
  renderTabs();
  $('caption').textContent = d.caption;
  renderRecord();
  if (d.info && !d.changed && !d.stale) { render(); renderPanels(); return; }
  d.changed = d.stale = false;
  renderTabs();
  load(d);
}

// ---- replay ----

// startReplay plays the history in this page: from the rev shown, or from
// the first when live, one step every half a second at 1x, up to the newest
// rev, then follows the drawing again. Each step is the server's picture of
// that rev; the pixels that changed flash and the caption reads the entry.
// Nothing is written, and the event stream is untouched.
function startReplay() {
  const d = cur();
  if (!d || !d.info) return;
  stopPlay();
  let i = d.view == null ? 0 : Math.max(d.revs.indexOf(d.view), 0);
  if (d.view == null && d.revs.length < 2) { notice('Nothing to replay yet: the history is empty.'); return; }
  // From live, the first step is far from the picture on screen: compare
  // nothing, so it doesn't flash every pixel.
  const r = { d, timer: 0, prev: d.view == null ? null : d.bitmap };
  S.replay = r;
  $('replay').textContent = 'Stop';
  $('replay').classList.add('on');
  const step = async () => {
    if (S.replay !== r) return;
    if (i >= d.revs.length) { stopReplay(false); seek(d, d.head); return; }
    const rev = d.revs[i++];
    const started = performance.now();
    let bm;
    try {
      bm = await replayBitmap(d, rev);
    } catch (e) {
      bm = null; // a rev the log no longer reaches: go on to the next
    }
    if (S.replay !== r) return;
    if (bm) {
      d.view = rev >= d.head ? null : rev;
      flashChanges(d, r.prev, bm);
      r.prev = d.bitmap = bm;
      render();
      renderTimeline();
      const e = entryAt(d, rev);
      setCaption(d, 'replay · ' + (e ? captionOf(e) : 'rev ' + rev + ' · the document as created'));
      if (d.flashes.length) animate();
    }
    const wait = 500 / +$('replay-speed').value;
    r.timer = setTimeout(step, Math.max(wait - (performance.now() - started), 0));
  };
  step();
}

// replayBitmap is the picture of rev, on the frame shown, or on that rev's
// active frame when it has no such frame; a change of size reads the rev's
// structure, so the canvas follows.
async function replayBitmap(d, rev) {
  let bm;
  try {
    bm = await fetchBitmap(d, d.frame, 'off', rev);
  } catch (e) {
    const info = await getJSON('/api/info', { file: d.file, rev });
    d.info = info;
    d.frame = Math.max(info.frames.findIndex((f) => f.active), 0);
    bm = await fetchBitmap(d, d.frame, 'off', rev);
  }
  if (bm.width !== d.info.size[0] || bm.height !== d.info.size[1]) {
    d.info = await getJSON('/api/info', { file: d.file, rev });
  }
  return bm;
}

// stopReplay ends a replay. With stay, the document is read at the rev the
// replay reached, so the panels show it too.
function stopReplay(stay) {
  const r = S.replay;
  if (!r) return;
  S.replay = null;
  clearTimeout(r.timer);
  $('replay').textContent = 'Replay';
  $('replay').classList.remove('on');
  if (stay) { r.d.caption = ''; load(r.d, { history: false }); }
}

// flashChanges marks the pixels that differ between two pictures of the
// same size, as a live stroke flashes.
function flashChanges(d, a, b) {
  if (!a || a.width !== b.width || a.height !== b.height) return;
  const w = b.width, h = b.height;
  const c = document.createElement('canvas');
  c.width = w; c.height = h;
  const g = c.getContext('2d', { willReadFrequently: true });
  g.drawImage(a, 0, 0);
  const pa = g.getImageData(0, 0, w, h).data;
  g.clearRect(0, 0, w, h);
  g.drawImage(b, 0, 0);
  const pb = g.getImageData(0, 0, w, h).data;
  const now = performance.now();
  for (let i = 0; i < pa.length; i += 4) {
    if (pa[i] !== pb[i] || pa[i + 1] !== pb[i + 1] || pa[i + 2] !== pb[i + 2] || pa[i + 3] !== pb[i + 3]) {
      d.flashes.push([(i / 4) % w, Math.floor(i / 4 / w), now]);
    }
  }
}

// ---- record ----

// Record notes the rev it starts at; Stop saves the timelapse from there to
// the newest rev. Save timelapse saves it from the rev shown, or the whole
// history when live. Both are the GIF of `export --timelapse`, made on the
// server, so neither writes anything.
function toggleRecord() {
  const d = cur();
  if (!d || !d.info) return;
  if (d.rec == null) {
    d.rec = d.head;
    renderRecord();
    return;
  }
  const from = d.rec;
  d.rec = null;
  renderRecord();
  if (d.head <= from) { notice('Nothing was drawn while recording, so there is no GIF to save.'); return; }
  saveTimelapse(d, from, d.head);
}

function renderRecord() {
  const d = cur();
  const b = $('record');
  const on = !!d && d.rec != null;
  b.classList.toggle('on', on);
  b.textContent = on ? '\u25A0 Stop · ' + (d.head - d.rec) + ' revs' : '\u25CF Record';
}

// saveTimelapse downloads the GIF of revs from..to (from null: the oldest
// the log reaches), about 512 pixels on its longest side, with captions.
async function saveTimelapse(d, from, to) {
  const [w, h] = d.info.size;
  const scale = Math.min(Math.max(Math.floor(512 / Math.max(w, h)), 1), 64);
  const p = { file: d.file, to, per: $('lapse-per').value, captions: 1, scale };
  if (from != null) p.from = from;
  notice('Making the timelapse…', 0);
  try {
    const r = await fetch(url('/api/timelapse.gif', p));
    if (!r.ok) {
      const body = await r.json().catch(() => null);
      throw new Error(body && body.error ? body.error.message + (body.error.hint ? ' (' + body.error.hint + ')' : '') : r.status + ' ' + r.statusText);
    }
    // Through a blob, so the address with the token is not kept in the
    // browser's list of downloads.
    const href = URL.createObjectURL(await r.blob());
    const a = el('a');
    a.href = href;
    a.download = d.file.replace(/^.*[\\/]/, '').replace(/\.pxo$/, '') + '-rev' + (from ?? 'start') + '-' + to + '.gif';
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(href), 60000);
    notice('Saved ' + a.download + '.');
  } catch (e) {
    notice('Timelapse: ' + e.message);
  }
}

// ---- wiring ----

function bind() {
  $('undo').onclick = () => undo(false);
  $('redo').onclick = () => undo(true);
  $('play').onclick = () => (S.playing ? stopPlay() : startPlay());
  $('tag').onchange = () => { if (S.playing) { stopPlay(); startPlay(); } };
  $('scrubber').oninput = (e) => { const d = cur(); seek(d, d.revs[+e.target.value]); };
  $('step-back').onclick = () => stepHistory(cur(), -1);
  $('step-fwd').onclick = () => stepHistory(cur(), 1);
  $('to-live').onclick = () => { const d = cur(); seek(d, d.head); };
  $('restore').onclick = restoreHere;
  $('replay').onclick = () => (S.replay ? stopReplay(true) : startReplay());
  $('record').onclick = toggleRecord;
  $('save-lapse').onclick = () => { const d = cur(); if (d && d.info) saveTimelapse(d, d.view, d.head); };
  $('zoom-in').onclick = () => zoomBy(1);
  $('zoom-out').onclick = () => zoomBy(-1);
  $('zoom-fit').onclick = () => { S.zoom = 0; layout(); };
  $('opt-grid').onchange = (e) => { S.grid = e.target.checked; drawOverlay(); };
  $('opt-marks').onchange = (e) => { S.marks = e.target.checked; drawOverlay(); };
  $('opt-tile').onchange = (e) => { const d = cur(); if (d && d.info) { d.around = e.target.checked; render(); } };
  $('opt-onion').onchange = (e) => {
    S.onion = e.target.value;
    const d = cur();
    d.cache.clear();
    if (!S.playing) showFrame(d, d.frame);
  };
  $('bg').onclick = cycleBg;
  window.onresize = () => layout();

  const st = $('stage'), board = $('board');
  let drag = null;
  st.onmousedown = (e) => {
    if (e.button !== 0) return;
    drag = { x: e.clientX, y: e.clientY, sl: st.scrollLeft, st: st.scrollTop };
    st.classList.add('panning');
  };
  window.onmouseup = () => { drag = null; st.classList.remove('panning'); };
  window.onmousemove = (e) => {
    if (drag) { st.scrollLeft = drag.sl - (e.clientX - drag.x); st.scrollTop = drag.st - (e.clientY - drag.y); }
    const d = cur();
    if (!d || !d.info) return;
    const r = $('pixels').getBoundingClientRect();
    const z = zoomNow();
    // On a copy, the pixel is the one it repeats.
    const px = Math.floor((e.clientX - r.left) / z), py = Math.floor((e.clientY - r.top) / z);
    const [w, h] = d.info.size, [sw, sh] = shownSize(d);
    const inside = px >= 0 && py >= 0 && px < sw && py < sh;
    const x = px % w, y = py % h;
    hover = inside ? [x, y] : null;
    $('cursor').textContent = inside ? x + ', ' + y + '  ' + pixelHex(x, y) : '';
    drawOverlay();
  };
  st.onwheel = (e) => { if (e.ctrlKey || e.metaKey) { e.preventDefault(); zoomBy(e.deltaY < 0 ? 1 : -1); } };
  void board;

  document.onkeydown = (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const t = e.target.tagName;
    if (t === 'SELECT' || (t === 'INPUT' && e.target.type !== 'range' && e.target.type !== 'checkbox')) return;
    const d = cur();
    if (!d) return;
    const onRange = t === 'INPUT' && e.target.type === 'range';
    switch (e.key) {
      case ' ': e.preventDefault(); S.playing ? stopPlay() : startPlay(); break;
      case 'ArrowLeft': if (!onRange) { e.preventDefault(); stepHistory(d, -1); } break;
      case 'ArrowRight': if (!onRange) { e.preventDefault(); stepHistory(d, 1); } break;
      case ',': stopPlay(); showFrame(d, (d.frame + d.info.frames.length - 1) % d.info.frames.length); break;
      case '.': stopPlay(); showFrame(d, (d.frame + 1) % d.info.frames.length); break;
      case 'u': undo(false); break;
      case 'U': undo(true); break;
      case 'g': $('opt-grid').click(); break;
      case 't': $('opt-tile').click(); break;
      case 'b': cycleBg(); break;
      case '+': case '=': zoomBy(1); break;
      case '-': zoomBy(-1); break;
      case '0': $('zoom-fit').click(); break;
    }
  };
}

function pixelHex(x, y) {
  const p = $('pixels').getContext('2d').getImageData(x, y, 1, 1).data;
  if (p[3] === 0) return 'transparent';
  const h = (v) => v.toString(16).padStart(2, '0');
  return '#' + h(p[0]) + h(p[1]) + h(p[2]) + (p[3] < 255 ? h(p[3]) : '');
}

function zoomBy(dir) {
  const z = zoomNow();
  S.zoom = Math.min(Math.max(z + dir * Math.max(1, Math.round(z / 6)), 1), 64);
  layout();
}

function cycleBg() {
  S.bg = (S.bg + 1) % BACKGROUNDS.length;
  $('board').className = BACKGROUNDS[S.bg];
  $('bg').textContent = BACKGROUNDS[S.bg][0].toUpperCase() + BACKGROUNDS[S.bg].slice(1);
}

async function main() {
  bind();
  $('board').className = BACKGROUNDS[0];
  if (!token) {
    notice('Open the address that `pxo serve` printed: it carries the token this page needs.', 0);
    return;
  }
  try {
    const f = await getJSON('/api/files');
    S.files = f.files; S.readOnly = f.read_only;
    for (const name of f.files) S.docs[name] = newDoc(name);
  } catch (e) {
    notice('Could not reach the server: ' + e.message, 0);
    return;
  }
  S.cur = S.files[0];
  renderTabs();
  connect(); // its first events are a reload of each document
}

main();
