// Coremon website: plain JavaScript, no build step, no third-party code.
import { sealForm } from '/formbox.js';
class Raw { constructor(s) { this.s = s; } }
const raw = (s) => new Raw(s);
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const r = (v) => (v == null || v === false ? '' : v instanceof Raw ? v.s : Array.isArray(v) ? v.map(r).join('') : esc(v));
function html(strings, ...vals) {
  let out = '';
  strings.forEach((s, i) => { out += s; if (i < vals.length) out += r(vals[i]); });
  return raw(out);
}
function setHTML(el, content) {
  if (!el) return;
  const s = r(content);
  if (el._last === s) return;
  const keep = [...el.querySelectorAll('[data-keep-scroll]')].map((e) => [e.dataset.keepScroll, e.scrollTop]);
  el.innerHTML = s;
  el._last = s;
  for (const [k, top] of keep) {
    const n = el.querySelector(`[data-keep-scroll="${k}"]`);
    if (n) n.scrollTop = top;
  }
}
const $ = (sel, root = document) => root.querySelector(sel);

const ICONS = {
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
  unlock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 7.6-1.7"/>',
  report: '<path d="M3 21h18"/><path d="M6 17V10"/><path d="M11 17V5"/><path d="M16 17v-4"/><path d="M21 17V8"/>',
  dash: '<rect x="3" y="3" width="7" height="9" rx="2"/><rect x="14" y="3" width="7" height="5" rx="2"/><rect x="14" y="12" width="7" height="9" rx="2"/><rect x="3" y="16" width="7" height="5" rx="2"/>',
  server: '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>',
  jobs: '<path d="M4 6h16M4 12h10M4 18h7"/><circle cx="18" cy="17" r="3"/>',
  box: '<path d="m21 8-9-5-9 5 9 5 9-5Z"/><path d="M3 8v8l9 5 9-5V8"/><path d="M12 13v8"/>',
  shield: '<path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6l-8-3Z"/>',
  cog: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z"/>',
  refresh: '<path d="M21 12a9 9 0 0 1-15.5 6.2L3 16"/><path d="M3 12a9 9 0 0 1 15.5-6.2L21 8"/><path d="M21 3v5h-5M3 21v-5h5"/>',
  download: '<path d="M12 3v12m0 0 5-5m-5 5-5-5"/><path d="M4 21h16"/>',
  zap: '<path d="M13 2 3 14h9l-1 8 10-12h-9l1-8Z"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  copy: '<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
  pause: '<rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/>',
  play: '<path d="m7 4 13 8-13 8V4Z"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16v4Z"/>',
  back: '<path d="M15 18 9 12l6-6"/>',
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
  more: '<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>',
  group: '<rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/>',
  logout: '<path d="M15 4h4a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1h-4M10 17l5-5-5-5M15 12H3"/>',
  check: '<path d="m5 12 5 5L20 7"/>',
  up: '<path d="M12 19V5m0 0-6 6m6-6 6 6"/>',
  down: '<path d="M12 5v14m0 0 6-6m-6 6-6-6"/>',
  grip: '<circle cx="9" cy="6" r="1.2"/><circle cx="15" cy="6" r="1.2"/><circle cx="9" cy="12" r="1.2"/><circle cx="15" cy="12" r="1.2"/><circle cx="9" cy="18" r="1.2"/><circle cx="15" cy="18" r="1.2"/>',
  chev: '<path d="m6 9 6 6 6-6"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  pulse: '<path d="M3 12h4l3-8 4 16 3-8h4"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.01"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
  bell: '<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
  send: '<path d="M21 3 10 14"/><path d="m21 3-7 18-4-7-7-4 18-7Z"/>',
  terminal: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3M13 15h4"/>',
  wifi: '<path d="M12 20h.01M2 8.8a15 15 0 0 1 20 0M5 12.9a10 10 0 0 1 14 0M8.5 16.4a5 5 0 0 1 7 0"/>',
  switch: '<rect x="2" y="7" width="20" height="10" rx="2"/><path d="M6 14v-3M10 14v-3M14 14v-3M18 14v-3"/>',
  network: '<rect x="9" y="3" width="6" height="5" rx="1"/><rect x="3" y="16" width="6" height="5" rx="1"/><rect x="15" y="16" width="6" height="5" rx="1"/><path d="M12 8v4M6 16v-2a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v2"/>',
};
const icon = (n) => raw(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${ICONS[n] || ''}</svg>`);

const now = () => Date.now() / 1000;
const p2 = (n) => String(n).padStart(2, '0');
const tzFmt = {};
function zfmt(key, opts) {
  const tz = session.time_zone || '';
  const k = `${key}|${tz}`;
  if (!tzFmt[k]) {
    try { tzFmt[k] = new Intl.DateTimeFormat('en-GB', { ...opts, ...(tz ? { timeZone: tz } : {}) }); } catch { tzFmt[k] = new Intl.DateTimeFormat('en-GB', opts); }
  }
  return tzFmt[k];
}
function zparts(d) {
  const o = {};
  for (const p of zfmt('p', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }).formatToParts(d)) o[p.type] = p.value;
  if (o.hour === '24') o.hour = '00';
  return o;
}
const zoneAbbr = (d = new Date()) => zfmt('z', { timeZoneName: 'short' }).formatToParts(d).find((p) => p.type === 'timeZoneName')?.value || '';
function fmtDate(ts, seconds = false) {
  if (!ts) return '—';
  const d = typeof ts === 'string' ? new Date(ts) : new Date(ts * 1000);
  if (isNaN(d)) return '—';
  const o = zparts(d);
  return `${o.day}-${o.month}-${o.year} ${o.hour}:${o.minute}${seconds ? ':' + o.second : ''}`;
}
setInterval(() => {
  const el = document.getElementById('clock');
  if (!el) return;
  const o = zparts(new Date()), t = `Local time: ${o.hour}:${o.minute}`;
  if (el.textContent !== t) el.textContent = t;
}, 1000);
const clockTitle = () => `${session.time_zone || 'UTC'} (${zoneAbbr()}) — Settings › General`;
function ago(ts) {
  if (!ts) return 'never';
  const d = Math.max(0, now() - ts);
  if (d < 45) return 'just now';
  if (d < 3600) return `${Math.round(d / 60)}m ago`;
  if (d < 86400) return `${Math.round(d / 3600)}h ago`;
  return `${Math.round(d / 86400)}d ago`;
}
const when = (ts, prefix = '') => (ts ? html`<span class="when" title="${fmtDate(ts, true)}">${prefix}${ago(ts)}</span>` : html`<span>${prefix}never</span>`);
function dur(s) {
  s = Math.floor(s || 0);
  const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60);
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`;
}
const jobDur = (s) => (s < 1 ? '<1s' : s < 60 ? `${Math.round(s)}s` : dur(s));
const inTime = (ts) => { const m = Math.round((ts - now()) / 60); return m < 1 ? 'in less than a minute' : m < 60 ? `in ${m}m` : `in ${Math.floor(m / 60)}h${m % 60 ? ` ${m % 60}m` : ''}`; };
const everyText = (min) => (min === 60 ? 'every hour' : min > 60 ? `every ${min / 60} hours` : `every ${min} minutes`);
const nOf = (n, w) => `${n} ${n === 1 ? w : w + 's'}`;
function bytes(n) {
  if (!n) return '—';
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(n < 10 && i ? 1 : 0)} ${u[i]}`;
}

async function api(method, path, body) {
  const res = await fetch('/api/ui/' + path, {
    method,
    headers: { 'X-Coremon': '1', ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
    credentials: 'same-origin',
  });
  const left = res.headers.get('X-Session-Left');
  if (res.ok && left) noteSession(+left);
  if (res.status === 401 && !['login', 'login/code', 'password'].includes(path) && !path.startsWith('account/2fa/')) {
    showLogin();
    throw new Error('Session expired');
  }
  if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
  return (res.headers.get('content-type') || '').includes('json') ? res.json() : null;
}
const GET = (p) => api('GET', p);
const POST = (p, b) => api('POST', p, b || {});
// For the forms that can hold an account password.
const POSTSEALED = async (p, b) => POST(p, await sealForm(b));

const TOAST = { gap: 14, visible: 3, max: 10, ms: { '': 4000, ok: 4000, err: 8000 } };
const TOAST_ICON = {
  ok: '<circle cx="10" cy="10" r="8" fill="currentColor"/><path d="m6.6 10.3 2.3 2.3 4.6-4.9" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>',
  err: '<circle cx="10" cy="10" r="8" fill="currentColor"/><path d="M10 6v4.6M10 13.6v.1" fill="none" stroke-width="1.9" stroke-linecap="round"/>',
};
const toastState = { list: [], open: false, wired: false };

function layoutToasts() {
  const box = $('#toasts');
  const { list, open } = toastState;
  const frontH = list[0] ? list[0].h : 0;
  let y = 0;
  list.forEach((t, i) => {
    const base = open ? `translateY(${-y}px)` : `translateY(${-i * TOAST.gap}px) scale(${1 - i * 0.05})`;
    t.base = base;
    if (!t.el.classList.contains('swiping')) t.el.style.transform = base;
    t.el.style.height = (open || i === 0 ? t.h : frontH) + 'px';
    t.el.style.zIndex = String(TOAST.max - i);
    t.el.style.opacity = i < TOAST.visible ? '' : '0';
    t.el.style.pointerEvents = i < TOAST.visible ? '' : 'none';
    t.el.classList.toggle('behind', !open && i > 0);
    if (i < TOAST.visible) y += t.h + TOAST.gap;
  });
  box.style.height = (open ? Math.max(0, y - TOAST.gap) : frontH) + 'px';
  box.classList.toggle('open', open);
}

function toastTimer(t, run) {
  clearTimeout(t.timer);
  if (t.sticky) return; // stays until closed
  if (run) { t.started = Date.now(); t.timer = setTimeout(() => dropToast(t), t.left); }
  else if (t.started) { t.left = Math.max(800, t.left - (Date.now() - t.started)); t.started = 0; }
}
const toastsRun = (run) => toastState.list.forEach((t) => toastTimer(t, run));

function dropToast(t, swiped = false) {
  const i = toastState.list.indexOf(t);
  if (i < 0) return;
  toastState.list.splice(i, 1);
  clearTimeout(t.timer);
  if (swiped) t.el.style.transform = `${t.base} translateX(110%)`;
  t.el.classList.add('leaving');
  setTimeout(() => t.el.remove(), 400);
  if (!toastState.list.length) toastState.open = false;
  layoutToasts();
}

function wireToasts(box) {
  toastState.wired = true;
  box.setAttribute('aria-live', 'polite');
  box.setAttribute('aria-label', 'Notifications');
  const setOpen = (open) => { if (toastState.open === open) return; toastState.open = open; toastsRun(!open); layoutToasts(); };
  box.addEventListener('mouseenter', () => setOpen(true));
  box.addEventListener('mouseleave', () => { if (!box.contains(document.activeElement)) setOpen(false); });
  box.addEventListener('focusout', (e) => { if (!box.contains(e.relatedTarget) && !box.matches(':hover')) setOpen(false); });
  box.addEventListener('focusin', () => setOpen(true));
  document.addEventListener('visibilitychange', () => { if (!toastState.open) toastsRun(!document.hidden); });
}

function swipeToast(t) {
  let x0 = null, dx = 0, t0 = 0;
  t.el.addEventListener('pointerdown', (e) => {
    if (e.button !== 0 || e.target.closest('.tclose, .tact')) return;
    x0 = e.clientX; dx = 0; t0 = Date.now();
    t.el.setPointerCapture(e.pointerId);
  });
  t.el.addEventListener('pointermove', (e) => {
    if (x0 === null) return;
    const raw = e.clientX - x0;
    dx = raw > 0 ? raw : raw / 6;
    t.el.classList.add('swiping');
    t.el.style.transform = `${t.base} translateX(${dx}px)`;
    t.el.style.opacity = String(Math.max(0.2, 1 - Math.max(0, dx) / 220));
  });
  const end = () => {
    if (x0 === null) return;
    x0 = null;
    t.el.classList.remove('swiping');
    if (dx > 45 || dx / Math.max(1, Date.now() - t0) > 0.11) return dropToast(t, true);
    t.el.style.opacity = '';
    t.el.style.transform = t.base;
  };
  t.el.addEventListener('pointerup', end);
  t.el.addEventListener('pointercancel', end);
}

function toast(msg, kind = '', sticky = false, action = null) {
  const box = $('#toasts');
  if (!toastState.wired) wireToasts(box);
  const el = document.createElement('div');
  el.className = `toast ${kind}${sticky ? ' sticky' : ''} entering`;
  el.setAttribute('role', kind === 'err' ? 'alert' : 'status');
  const ic = TOAST_ICON[kind] ? `<svg class="ti" viewBox="0 0 20 20" aria-hidden="true">${TOAST_ICON[kind]}</svg>` : '';
  el.innerHTML = `<button class="tclose" type="button" aria-label="Close"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button>${ic}<div class="tbody"></div>`;
  el.querySelector('.tbody').textContent = msg;
  if (action) {
    const b = document.createElement('button');
    b.type = 'button'; b.className = 'btn sm tact'; b.textContent = action.label;
    el.querySelector('.tbody').append(' ', b);
  }
  box.appendChild(el);
  const t = { el, h: el.getBoundingClientRect().height, left: action ? 8000 : TOAST.ms[kind] ?? 4000, started: 0, timer: 0, base: '', sticky };
  el.querySelector('.tclose').addEventListener('click', () => dropToast(t));
  if (action) el.querySelector('.tact').addEventListener('click', () => { dropToast(t); Promise.resolve(action.run()).catch(fail); });
  swipeToast(t);
  toastState.list.unshift(t);
  while (toastState.list.length > TOAST.max) dropToast(toastState.list[toastState.list.length - 1]);
  layoutToasts();
  el.offsetHeight;
  el.classList.remove('entering');
  if (!toastState.open && !document.hidden) toastTimer(t, true);
  return t;
}
const fail = (e) => toast(e.message || String(e), 'err');

// When this session ends (the master decides and tells with every answer):
// a message 5 minutes before, then the sign-in page.
const signOut = { at: 0, timer: 0, note: null };
function noteSession(left) {
  signOut.at = Date.now() + left * 1000;
  clearTimeout(signOut.timer);
  if (left > 300) {
    if (signOut.note) { dropToast(signOut.note); signOut.note = null; }
    signOut.timer = setTimeout(sessionTick, (left - 300) * 1000);
  } else sessionTick();
}
function sessionTick() {
  const left = Math.round((signOut.at - Date.now()) / 1000);
  if (!signOut.note && left > 0) {
    const min = Math.max(1, Math.round(left / 60));
    signOut.note = toast(`You will be signed out in ${min} minute${min === 1 ? '' : 's'}.`, '', true);
  }
  // Asked at the end: the master may have been given a longer time.
  signOut.timer = setTimeout(() => GET('session').then((x) => { if (!x.authenticated) showLogin(); }).catch(() => {}), Math.max(0, left + 1) * 1000);
}
document.addEventListener('click', async (e) => {
  const b = e.target.closest?.('[data-copy]');
  if (!b || !b.dataset.copy) return;
  e.preventDefault();
  try { await navigator.clipboard.writeText(b.dataset.copy); toast('Copied', 'ok'); }
  catch { toast('The browser does not allow copying here: select the address and press Ctrl+C'); }
});

const modals = [];
let modal = null;
function openModal(content, { wide = false, acts = {}, onClose, over = false } = {}) {
  if (!over) closeAllModals();
  const el = document.createElement('div');
  el.className = 'modal-back';
  el.innerHTML = `<div class="modal ${wide ? 'wide' : ''}">${r(content)}</div>`;
  $('#modal-root').appendChild(el);
  const m = { el, acts, onClose };
  modals.push(m);
  modal = m;
  el.addEventListener('mousedown', (e) => { if (e.target === el && modal === m) closeModal(); });
  const f = el.querySelector('[autofocus]');
  if (f) f.focus();
  return m;
}
function dropModal() {
  const m = modals.pop();
  modal = modals[modals.length - 1] || null;
  if (!m) return;
  m.el.remove();
  m.onClose && m.onClose();
}
function closeModal() {
  if (modal && dirtyIn(modal.el)) {
    const top = modal;
    confirmBox('Discard changes?', 'You changed fields in this dialog without saving them.', { okText: 'Discard changes', danger: true })
      .then((ok) => { if (ok && modal === top) { cleanIn(top.el); dropModal(); } });
    return;
  }
  dropModal();
}
function closeAllModals() {
  while (modals.length) dropModal();
}

const dirtyForms = new WeakSet();
const changedForm = (e) => {
  const t = e.target;
  if (!t.closest || t.classList?.contains('pick-q') || t.type === 'search') return;
  const f = t.closest('form[data-submit]');
  if (f) dirtyForms.add(f);
};
document.addEventListener('input', changedForm);
document.addEventListener('change', changedForm);
function dirtyIn(root) {
  return !!root && [...root.querySelectorAll('form[data-submit]')].some((f) => dirtyForms.has(f));
}
function cleanIn(root) {
  root?.querySelectorAll('form[data-submit]').forEach((f) => dirtyForms.delete(f));
}
const pageDirty = () => dirtyIn($('#view'));
window.addEventListener('beforeunload', (e) => { if (pageDirty() || dirtyIn($('#modal-root'))) { e.preventDefault(); e.returnValue = ''; } });

let menuEl = null, menuOwner = null;
function closeMenu() { menuEl?.remove(); menuEl = menuOwner = null; }
function openMenu(btn, items) {
  if (menuOwner && menuOwner.dataset.menu === btn.dataset.menu) { closeMenu(); return; }
  closeMenu();
  const b = btn.getBoundingClientRect();
  menuEl = document.createElement('div');
  menuEl.className = 'menu';
  menuEl.setAttribute('role', 'menu');
  menuEl.innerHTML = r(items.map(([act, ic, label, o = {}]) => html`<button type="button" role="menuitem" class="${o.danger ? 'danger' : ''}" data-act="${act}" ${o.off ? 'disabled' : ''} title="${o.title || ''}">${icon(ic)}${label}</button>`));
  menuEl.style.top = `${b.bottom + 4}px`;
  menuEl.style.right = `${Math.max(8, innerWidth - b.right)}px`;
  document.body.appendChild(menuEl);
  menuOwner = btn;
}
const menuButton = (name, items) => (items.length ? html`<button class="btn sm" data-act="menu" data-menu="${name}" aria-haspopup="menu" title="More actions">${icon('more')} More</button>` : '');
window.addEventListener('resize', closeMenu);
window.addEventListener('scroll', closeMenu, true);
function confirmBox(title, body, { okText = 'Confirm', danger = false } = {}) {
  return new Promise((resolve) => {
    let done = false;
    openModal(html`<h3>${title}</h3><div class="muted" style="margin-top:8px">${body}</div>
      <div class="actions"><button class="btn ghost" data-act="no">Cancel</button>
      <button class="btn ${danger ? 'danger' : 'primary'}" data-act="yes" autofocus>${okText}</button></div>`, {
      over: !!modal,
      acts: { yes: () => { done = true; closeModal(); resolve(true); }, no: () => closeModal() },
      onClose: () => { if (!done) resolve(false); },
    });
  });
}
document.addEventListener('keydown', (e) => {
  if (e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !modals.length && !e.target.closest?.('input, textarea, select, [contenteditable]')) {
    const box = $('#view input[type="search"]');
    if (box) { e.preventDefault(); box.focus(); box.select(); }
    return;
  }
  if (e.key !== 'Escape') return;
  if (menuEl) closeMenu(); else closeModal();
});

function pick(name, items, cur, { sm = false, change = '', ph = 'Search name or IP…', style = '' } = {}) {
  const sel = items.find((x) => x.v === cur) || items[0];
  return html`<div class="pick ${sm ? 'sm' : ''}" data-pick ${style ? raw(`style="${esc(style)}"`) : ''}>
    <input type="hidden" name="${name}" value="${sel ? sel.v : ''}" ${change ? raw(`data-change="${esc(change)}"`) : ''}>
    <button type="button" class="pick-btn" data-pick-open aria-haspopup="listbox">${pickLabel(sel)}</button>
    <div class="pick-pop" hidden><input type="search" class="pick-q" placeholder="${ph}" autocomplete="off" spellcheck="false">
      <div class="pick-list" role="listbox">${items.map((x) => html`<div class="pick-opt ${x.off ? 'off' : ''} ${x === sel ? 'sel' : ''}" role="option" data-v="${x.v}"
        data-label="${x.label}" data-sub="${x.sub || ''}" data-s="${`${x.label} ${x.sub || ''} ${x.find || ''}`.toLowerCase()}">${x.label}${x.note ? html` <span class="dim small">(${x.note})</span>` : ''}${x.sub ? html`<span class="pick-sub">${x.sub}</span>` : ''}</div>`)}
      <div class="pick-none" hidden>No match</div></div></div></div>`;
}
const pickLabel = (x) => html`<span class="pick-lbl">${x?.label || ''}</span>${x?.sub ? html`<span class="pick-sub">${x.sub}</span>` : ''}${icon('chev')}`;
function pickClose(p, focus = true) {
  if (!p) return;
  p.classList.remove('open');
  $('.pick-pop', p).hidden = true;
  if (focus) $('.pick-btn', p).focus();
}
function pickMove(p, d, start = false) {
  const opts = [...p.querySelectorAll('.pick-opt:not([hidden]):not(.off)')];
  let i = opts.findIndex((o) => o.classList.contains(start ? 'sel' : 'act'));
  p.querySelectorAll('.pick-opt.act').forEach((o) => o.classList.remove('act'));
  if (!opts.length) return;
  i = start ? Math.max(i, 0) : i < 0 ? 0 : (i + d + opts.length) % opts.length;
  opts[i].classList.add('act');
  opts[i].scrollIntoView({ block: 'nearest' });
}
function pickFilter(p) {
  const q = $('.pick-q', p).value.trim().toLowerCase();
  let n = 0;
  p.querySelectorAll('.pick-opt').forEach((o) => { o.hidden = !!q && !o.dataset.s.includes(q); if (!o.hidden) n++; });
  $('.pick-none', p).hidden = n > 0;
  pickMove(p, 0, true);
}
function pickChoose(p, o) {
  if (!o || o.classList.contains('off')) return;
  const inp = $('input[type=hidden]', p), changed = inp.value !== o.dataset.v;
  p.querySelectorAll('.pick-opt.sel').forEach((x) => x.classList.remove('sel'));
  o.classList.add('sel');
  inp.value = o.dataset.v;
  setHTML($('.pick-btn', p), pickLabel({ label: o.dataset.label, sub: o.dataset.sub }));
  pickClose(p);
  if (changed) inp.dispatchEvent(new Event('change', { bubbles: true }));
}
document.addEventListener('click', (e) => {
  const open = document.querySelector('.pick.open');
  const o = e.target.closest('.pick-opt');
  if (o) { pickChoose(o.closest('.pick'), o); return; }
  const b = e.target.closest('[data-pick-open]');
  if (b) {
    const p = b.closest('.pick');
    if (p === open) { pickClose(p); return; }
    pickClose(open, false);
    p.classList.add('open');
    $('.pick-pop', p).hidden = false;
    const q = $('.pick-q', p);
    q.value = '';
    pickFilter(p);
    q.focus();
    return;
  }
  if (open && !open.contains(e.target)) pickClose(open, false);
});
document.addEventListener('input', (e) => { if (e.target.classList?.contains('pick-q')) pickFilter(e.target.closest('.pick')); });
window.addEventListener('keydown', (e) => {
  const p = e.target.closest?.('.pick.open');
  if (!p) return;
  if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); pickClose(p); }
  else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); pickMove(p, e.key === 'ArrowDown' ? 1 : -1); }
  else if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); pickChoose(p, $('.pick-opt.act', p)); }
  else if (e.key === 'Tab') pickClose(p, false);
}, true);

function statusBadge(st, label) {
  const m = { queued: ['mute', 'queued'], running: ['info', 'running'], success: ['ok', 'success'], failed: ['sec', 'failed'], timeout: ['sec', 'timeout'], cancelled: ['mute', 'cancelled'] };
  const [c, t] = m[st] || ['mute', st];
  return html`<span class="badge ${c}">${st === 'running' ? raw('<span class="spin" style="width:10px;height:10px"></span>') : ''}${label || t}</span>`;
}
function lookupOf(j) {
  try { return typeof j.params === 'string' ? JSON.parse(j.params) : j.params; } catch { return { name: '', ports: [] }; }
}
function jobTitle(j) {
  switch (j.type) {
    case 'action': return `${j.feature} · ${j.action}`;
    case 'core.update': return `agent → ${j.artifact ? j.artifact.version : '?'}`;
    case 'agent.uninstall': return 'uninstall agent';
    case 'agent.mode': return /"report_only":true/.test(JSON.stringify(j.params)) ? 'report only' : 'allow changes';
    case 'agent.ping': return 'ping';
    case 'agent.pins': return 'master keys';
    case 'probe.list': return 'send check list';
    case 'probe.clear': return 'clear check list';
    case 'pve.guests': return 'read containers and VMs';
    case 'system.unitlog': return 'fetch log of a failed service';
    case 'net.ports': return 'detailed scan';
    case 'nut.list': return 'read the UPS list';
    case 'switch.lookup': { const p = lookupOf(j).ports; return `device lookup, ${p.length === 1 ? 'port' : 'ports'} ${p.join(', ')}`; }
    default: return j.type + (j.action ? ' · ' + j.action : '');
  }
}
function jobParams(j) {
  if (j.type !== 'action' || !j.params) return '';
  try {
    const p = typeof j.params === 'string' ? JSON.parse(j.params) : j.params;
    if (p.packages) return `${nOf(p.packages.length, 'package')}:${p.packages.join(', ')}`;
    const s = JSON.stringify(p);
    return s === '{}' ? '' : s;
  } catch { return ''; }
}
function openJob(id) {
  let offset = 0, timer = null, stopped = false;
  const m = openModal(html`
    <div class="row"><h3 id="jm-title">Job</h3><span id="jm-status"></span><span class="spacer"></span>
    <button class="btn ghost sm" data-act="close">Close</button></div>
    <div class="muted small" id="jm-sub" style="margin:4px 0 14px"></div>
    <div class="term" id="jm-term"></div>
    <div class="row small muted" style="margin-top:10px"><span id="jm-time"></span><span class="spacer"></span><span id="jm-err" class="err"></span></div>`,
  { wide: true, over: !!modal, acts: { close: () => closeModal() }, onClose: () => { stopped = true; clearTimeout(timer); } });
  const term = $('#jm-term', m.el);
  const tick = async () => {
    if (stopped) return;
    try {
      const d = await GET(`jobs/${id}?offset=${offset}`);
      const j = d.job;
      $('#jm-title', m.el).textContent = jobTitle(j);
      setHTML($('#jm-status', m.el), statusBadge(j.status));
      $('#jm-sub', m.el).textContent = `${d.agent_name || j.agent_id} · by ${j.actor} · created ${fmtDate(j.created, true)}${jobParams(j) ? ' · ' + jobParams(j) : ''}`;
      if (d.log) {
        const atBottom = term.scrollHeight - term.scrollTop - term.clientHeight < 40;
        if (term.querySelector('.dim')) term.innerHTML = '';
        for (const line of d.log.split('\n')) {
          if (line === '') continue;
          const span = document.createElement('div');
          if (line.startsWith('$ ')) span.className = 'cmd';
          else if (/^(ERROR|E:)/.test(line)) span.className = 'err';
          span.textContent = line;
          term.appendChild(span);
        }
        offset = d.offset;
        if (atBottom) term.scrollTop = term.scrollHeight;
      }
      const t = j.finished ? `finished ${fmtDate(j.finished, true)} · took ${jobDur(j.finished - (j.started || j.created))}` : j.started ? `started ${fmtDate(j.started, true)}` : `queued ${fmtDate(j.created, true)} - waiting for agent`;
      $('#jm-time', m.el).textContent = t;
      $('#jm-err', m.el).textContent = j.error || '';
      if (!term.childElementCount && j.status === 'queued') term.innerHTML = '<span class="dim">Waiting for the agent to pick up this job…</span>';
      if (j.status === 'queued' || j.status === 'running') timer = setTimeout(tick, 900);
      else { view?.refresh?.(); }
    } catch (e) { if (!stopped) timer = setTimeout(tick, 2500); }
  };
  tick();
}

let view = null;
const globalActs = {
  'open-job': (t) => openJob(t.dataset.id),
  menu: (t) => openMenu(t, view?.menu?.(t.dataset.menu) || []),
  logout: async () => { await POST('logout').catch(() => {}); navOpen.reset(); showLogin(); },
  version: () => versionClick(),
  'nav-fold': (t) => {
    const sec = t.dataset.sec;
    if (matchMedia('(max-width: 860px)').matches || !SUBNAV[sec]) { location.hash = '#/' + sec; return; }
    const open = navOpen.get();
    if (open.has(sec)) open.delete(sec); else open.add(sec);
    navOpen.set(open, sec);
    document.querySelectorAll('.nav a[data-sec]').forEach((a) => { a.classList.toggle('shut', !open.has(a.dataset.sec)); a.setAttribute('aria-expanded', String(open.has(a.dataset.sec))); });
    document.querySelectorAll('.subnav[data-sec]').forEach((x) => x.classList.toggle('folded', !open.has(x.dataset.sec)));
  },
};
document.addEventListener('click', (e) => {
  if (menuEl && !menuEl.contains(e.target) && !e.target.closest('[data-act="menu"]')) closeMenu();
  const t = e.target.closest('[data-act]');
  if (!t) return;
  if (menuEl?.contains(t)) closeMenu();
  const name = t.dataset.act;
  const inModal = modal && modal.el.contains(t);
  const h = (inModal && modal.acts[name]) || (!inModal && view?.acts?.[name]) || globalActs[name];
  if (!h) return;
  if (t.tagName !== 'INPUT' && t.tagName !== 'SELECT') e.preventDefault();
  e.stopPropagation();
  Promise.resolve(h(t, e)).catch(fail);
});
document.addEventListener('change', (e) => {
  const t = e.target.closest('[data-change]');
  if (!t) return;
  const name = t.dataset.change;
  const inModal = modal && modal.el.contains(t);
  const h = (inModal && modal.acts[name]) || view?.acts?.[name];
  if (h) Promise.resolve(h(t, e)).catch(fail);
});
document.addEventListener('submit', (e) => {
  const f = e.target.closest('form[data-submit]');
  if (!f) return;
  e.preventDefault();
  const name = f.dataset.submit;
  const inModal = modal && modal.el.contains(f);
  const h = (inModal && modal.acts[name]) || view?.acts?.[name];
  if (!h) return;
  const was = dirtyForms.has(f);
  dirtyForms.delete(f);
  Promise.resolve(h(f, e)).catch((err) => { if (was && f.isConnected) dirtyForms.add(f); fail(err); });
});

let session = { version: '', min_password: 6, max_password: 40 };
const pwMin = () => session.min_password || 6, pwMax = () => session.max_password || 40;
const pwRange = () => `${pwMin()}–${pwMax()} characters`;
const canChange = () => !!session.can_change;
const ifChange = (x) => (canChange() ? x : '');
let refreshTimer = null;
let pauseRefresh = false;
let pendingCount = 0;

function showLogin() {
  clearInterval(refreshTimer);
  view = null;
  location.reload();
}

const NAV = [
  ['devices', 'dash', 'Devices'],
  ['network', 'network', 'Network'],
  ['activity', 'jobs', 'Activity'],
  ['reporting', 'report', 'Reporting'],
  ['settings', 'cog', 'Settings'],
  ['about', 'info', 'About'],
];
const SUBNAV = {
  devices: () => [['cards', 'Cards'], ['list', 'List'], ['grouping', 'Grouping'], ['apps', 'Applications'], ['map', 'Map']],
  network: () => [['list', 'List'], ['matrix', 'Matrix'], ['macs', 'MAC Addresses'], ...(canChange() ? [['topology', 'Topology'], ['reach', 'Reachabilitizer']] : [])],
  about: () => [['about', 'About'], ['license', 'License']],
  activity: () => [['jobs', 'Jobs'], ['probes', 'Remote Probes'], ['connectivity', 'Connectivity'], ['notifications', 'Notifications'], ['audit', 'Audit log']],
  reporting: () => [['top', 'Top lists'], ['health', 'Health']],
  settings: () => [['general', 'General'], ['upstream', 'Upstream'], ...(canChange() ? [['network', 'Network scan'], ['notifications', 'Notifications']] : []), ...(canChange() ? [['users', 'Users']] : []), ['identity', 'Identity'], ...(canChange() ? [['backups', 'Backups'], ['system', 'System']] : []), ['updates', 'Updates']],
};
const crumbs = (name) => html`<div class="crumbs"><a href="#/devices/${backSub()}">${icon('back')}${SUBNAV.devices().find(([k]) => k === backSub())[1]}</a><span class="sep">›</span><span class="cur">${name}</span></div>`;
function currentRoute() {
  const p = location.hash.replace(/^#\/?/, '').split('/');
  if (p[0] === 'reporting' && !canChange()) return ['devices', devicesHome()];
  if (SUBNAV[p[0]]) {
    const items = SUBNAV[p[0]]();
    if (items.some(([k]) => k === p[1])) return [p[0], p[1]];
    return [p[0], p[0] === 'devices' ? devicesHome() : items[0][0]];
  }
  if (p[0] === '') return ['devices', devicesHome()];
  if (p[0] === 'device') return ['devices', backSub()];
  return [p[0], ''];
}
const releasedLabel = () => (session.build_date ? 'Released: ' + session.build_date.split('-').reverse().join('-') : '');
const subTabs = (section, cur) => html`<div class="settabs">${SUBNAV[section]().map(([k, l]) => html`<a href="#/${section}/${k}" class="${cur === k ? 'on' : ''}">${l}</a>`)}</div>`;
const settingsTabs = (cur) => subTabs('settings', cur);
const roleLabel = (r) => (r === 'admin' ? 'Administrator' : r === 'viewer' ? 'Read-only' : r);

const NAV_KEY = 'coremon.nav';
let navMem = null;
const navOpen = {
  get() {
    try { const v = JSON.parse(localStorage.getItem(NAV_KEY)); if (Array.isArray(v)) return new Set(v); } catch {}
    return new Set(navMem || ['devices']);
  },
  // At most two, or the menu gets longer than the screen: the oldest folds, but
  // not the one of the current page.
  set(s, last) {
    const here = currentRoute()[0];
    for (const x of [...s]) if (s.size > 2 && x !== here && x !== last) s.delete(x);
    navMem = [...s]; try { localStorage.setItem(NAV_KEY, JSON.stringify(navMem)); } catch {}
  },
  reset() { this.set(new Set(['devices'])); },
};
function navItems() {
  const [active, sub] = currentRoute(), open = navOpen.get();
  return html`${NAV.filter(([h]) => h !== 'reporting' || canChange()).map(([h, ic, lbl]) => html`<a href="#/${h}" class="${active === h ? 'active' : ''} ${open.has(h) ? '' : 'shut'}" data-act="nav-fold" data-sec="${h}" aria-expanded="${open.has(h)}">${icon(ic)}<span class="lbl">${lbl}</span>${h === 'devices' ? html`<span id="nav-pending-main"></span>` : ''}${SUBNAV[h] ? html`<span class="chev">${icon('down')}</span>` : ''}</a>
          ${SUBNAV[h] ? html`<div class="subnav ${open.has(h) ? '' : 'folded'}" data-sec="${h}">${SUBNAV[h]().map(([k, l]) => html`<a href="#/${h}/${k}" class="${active === h && sub === k ? 'active' : ''}">${l}${h === 'devices' && k === 'list' ? html`<span id="nav-pending"></span>` : h === 'devices' && k === 'map' ? html`<span id="nav-tips"></span>` : ''}</a>`)}</div>` : ''}`)}
          <a href="#/account" class="mobonly ${active === 'account' ? 'active' : ''}" title="My Account">${icon('user')}</a>`;
}
function renderNav() {
  setHTML($('.side .nav'), navItems());
  setPending(pendingCount);
}
function renderShell() {
  const [active, sub] = currentRoute();
  const open = navOpen.get();
  if (active && SUBNAV[active] && !open.has(active)) open.add(active);
  navOpen.set(open, active);
  setHTML($('#app'), html`
    <div class="shell">
      <aside class="side">
        <div class="brand"><img src="favicon.svg" alt=""><span>Coremon</span></div>
        <nav class="nav">${navItems()}</nav>
        <div class="foot"><div class="verinfo"><a class="who ${active === 'account' ? 'active' : ''}" href="#/account" title="My Account: password, 2FA and notification email">${icon('user')}<span><b>${session.user?.name}</b>${canChange() ? '' : html` <span class="badge info">read-only</span>`}<span class="dim small">My Account</span></span></a>
          <span title="Website and master version" data-act="version">Coremon v${session.version}</span>${releasedLabel() ? html`<span class="dim">${releasedLabel()}</span>` : ''}<span id="clock" class="dim" title="${clockTitle()}">Local time: ${hhmm(Date.now() / 1000)}</span></div>
          <button class="btn ghost sm iconbtn" data-act="logout" title="Sign out">${icon('logout')}</button></div>
      </aside>
      <main class="main" id="view"></main>
    </div>`);
  setPending(pendingCount);
}
function setPending(n) {
  pendingCount = n;
  for (const [id, cls] of [['#nav-pending', 'count'], ['#nav-pending-main', 'count count-main']]) {
    const el = $(id);
    if (el) { el.className = n ? cls : ''; el.textContent = n ? String(n) : ''; el.title = n ? `${n} device${n === 1 ? '' : 's'} waiting for approval` : ''; }
  }
  setTips(tipCount);
}
let tipCount = 0;
function setTips(n) {
  tipCount = canChange() ? n || 0 : 0;
  const el = $('#nav-tips');
  if (el) { el.className = tipCount ? 'count' : ''; el.textContent = tipCount || ''; el.title = tipCount ? `${tipCount} possible connection${tipCount === 1 ? '' : 's'} to review` : ''; }
}

function route() {
  closeAllModals();
  closeMenu();
  routedHash = location.hash;
  clearInterval(refreshTimer);
  if (view?.unmount) view.unmount();
  const parts = location.hash.replace(/^#\/?/, '').split('/');
  const [section, sub] = currentRoute();
  const subViews = {
    settings: { general: SettingsGeneral, upstream: SettingsUpstream, network: NetScanPage, notifications: SettingsNotify, updates: SettingsUpdates, users: SettingsUsers, backups: SettingsBackups, system: SettingsSystem, identity: SettingsIdentity },
    activity: { jobs: Jobs, probes: RemoteProbes, connectivity: Connectivity, notifications: NotifyLog, audit: Audit },
    reporting: { top: TopLists, health: HealthReport },
    devices: { cards: Dashboard, list: DeviceList, grouping: GroupingPage, apps: AppList, map: MapPage },
    network: { list: NetListPage, matrix: NetMapPage, macs: NetMacPage, topology: (p) => (p[1] === 'ports' ? SwitchPortsPage() : NetLLDPPage()), reach: ReachPage },
    about: { about: AboutPage, license: LicensePage },
  };
  const views = { device: (p) => (/^l_/.test(p[0]) ? LocalPage(p) : /^v_/.test(p[0]) ? VirtualPage(p) : AgentPage(p)), account: SettingsAccount };
  if (parts[0] === 'device' && !/^[alv]_[0-9a-f]{16}$/.test(parts[1] || '')) {
    location.hash = '#/';
    return;
  }
  const V = views[parts[0]] || (subViews[section] && subViews[section][sub]) || Dashboard;
  renderShell();
  view = V(parts.slice(1));
  const el = $('#view');
  view.mount(el);
  if (view.refresh) {
    view.refresh().catch(fail);
    refreshTimer = setInterval(() => { if (!document.hidden && !pauseRefresh) view.refresh().catch(() => {}); }, view.interval || 5000);
  }
}
let routedHash = '', leaving = false;
async function confirmLeave() {
  if (!pageDirty() || leaving) return true;
  leaving = true;
  try {
    const ok = await confirmBox('Discard changes?', 'You changed fields on this page without saving them.', { okText: 'Discard changes', danger: true });
    if (ok) cleanIn($('#view'));
    return ok;
  } finally { leaving = false; }
}
document.addEventListener('click', (e) => {
  const a = e.target.closest('a[href^="#"]');
  if (!a || a.dataset.act || e.defaultPrevented || e.ctrlKey || e.metaKey || e.shiftKey || !pageDirty() || a.closest('.modal')) return;
  const to = a.getAttribute('href');
  if (to === '#' || to === location.hash) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  confirmLeave().then((ok) => { if (ok) location.hash = to; });
}, true);
window.addEventListener('hashchange', () => {
  if (!view || !$('#view')) return;
  if (location.hash !== routedHash && pageDirty()) {
    const to = location.hash;
    history.replaceState(null, '', location.pathname + location.search + routedHash);
    confirmLeave().then((ok) => { if (ok) location.hash = to; });
    return;
  }
  route();
});

async function boot() {
  session = await GET('session');
  if (!session.authenticated || !session.app) return showLogin();
  // The master was updated while this page was open: load the new website.
  if (!import.meta.url.endsWith('/' + session.app)) return location.reload();
  if (session.must_change) return showMustChange();
  route();
}

function showMustChange() {
  clearInterval(refreshTimer);
  closeAllModals();
  setHTML($('#app'), html`
    <div class="login"><div class="panel">
      <div class="brand"><img src="favicon.svg" alt=""><span>Coremon</span></div>
      <div class="muted">Signed in as <b>${session.user?.name}</b> with a generated password. Choose your own password to continue.</div>
      <form data-submit="change" id="change-form">
        <label class="field">Current (generated) password<input type="password" name="cur" autocomplete="current-password" autofocus required></label>
        <label class="field">New password (${pwRange()})<input type="password" name="new" autocomplete="new-password" minlength="${pwMin()}" maxlength="${pwMax()}" required></label>
        <label class="field">Repeat new password<input type="password" name="new2" autocomplete="new-password" minlength="${pwMin()}" maxlength="${pwMax()}" required></label>
        <div class="loginerr" id="change-err" role="alert"></div>
        <button class="btn primary" type="submit">Change password and continue</button>
      </form>
      <div class="hint"><a href="#" data-act="logout">Sign out</a></div>
    </div><div class="globewrap"><canvas class="globe" aria-hidden="true"></canvas></div></div>`);
  import('/radar.js').then((R) => {
    const el = $('#app .login');
    if (!el) return;
    el.insertAdjacentHTML('afterbegin', R.backdrop());
    R.globe(el.querySelector('canvas.globe'), el, session.utc_offset || 0);
  }).catch(() => {});
  view = {
    acts: {
      change: async (f) => {
        const err = $('#change-err');
        err.textContent = '';
        if (f.new.value !== f.new2.value) { err.textContent = 'The new passwords do not match'; return; }
        try {
          await POSTSEALED('password', { current: f.cur.value, new: f.new.value });
          toast('Password changed', 'ok');
          if (location.hash && location.hash !== '#/') history.replaceState(null, '', location.pathname + location.search + '#/');
          await boot();
        } catch (e) {
          err.textContent = /wrong/i.test(e.message || '') ? 'The current password is wrong' : e.message;
        }
      },
    },
  };
}

const isLocal = (a) => a.monitor === 'local';
const isOff = (a) => a.dev_state?.s === 'off';
const isDown = (a) => !isVirtual(a) && !isOff(a) && !a.maint && !a.unreach && (isLocal(a) ? a.local.checked && !a.local.up : !a.online && a.status !== 'pending');
const unrText = (a) => `unreachable · behind ${a.unreach.name}`;
const devIP = (a) => {
  if (!a) return '';
  if (isLocal(a)) return a.local.address;
  const ips = a.facts?.ips || [];
  return ips.find((ip) => ip.includes('.') && !ip.startsWith('127.')) || ips.find((ip) => ip !== '::1') || '';
};
const isVirtual = (a) => a?.monitor === 'virtual';
const touchUI = matchMedia('(pointer: coarse)').matches;
const canPick = (a) => a.status === 'active' && !a.below_min && !isLocal(a) && !isVirtual(a) && canChange();
const virtualDevs = (d, withUp = false) => (d.virtuals || []).filter((v) => !v.special || (withUp && d.upstream?.enabled))
  .map((v) => ({ ...v, facts: {}, status: 'active', ...(v.special ? { upstream: d.upstream } : {}) }));
const upLast = (u) => Math.max(0, ...(u?.addrs || []).map((x) => x.at || 0));
function viaItems(ov, self) {
  const all = [...(ov?.agents || []), ...(ov?.virtuals || [])];
  const below = new Set([self]);
  for (let grew = true; grew;) {
    grew = false;
    for (const a of all) if (a.via && below.has(a.via.id) && !below.has(a.id)) { below.add(a.id); grew = true; }
  }
  const gw = ov?.gateway;
  const list = all.filter((a) => a.status !== 'pending' && !a.special && !below.has(a.id)).sort(byName);
  const up = (ov?.virtuals || []).find((v) => v.special === 'upstream');
  return [...(up && !below.has(up.id) ? [{ v: up.id, label: up.name, sub: 'the internet connection (Settings → Upstream)' }] : []),
    { v: '', label: 'None', sub: "directly on the master's network" },
    ...list.map((a) => ({ v: a.id, label: a.name,
      sub: isVirtual(a) ? 'virtual device' : `${devIP(a)} · ${isLocal(a) ? 'agentless' : 'agent'}${gw?.id === a.id ? ` · default gateway of ${gw.count} device${gw.count === 1 ? '' : 's'}` : ''}`,
      find: (a.facts?.ips || []).join(' ') }))];
}
function probeItems(pa, cur, curName, skip = '') {
  const ag = pa.agents.filter((p) => p.id !== skip);
  const items = [{ v: '', label: 'Master', sub: 'the master itself' },
    ...ag.map((p) => ({ v: p.id, label: p.name, sub: p.note ? '' : !p.online ? 'offline' : `${p.checks} of ${pa.max} checks`, note: p.note, off: !!p.note && cur !== p.id }))];
  if (cur && !ag.some((p) => p.id === cur)) items.push({ v: cur, label: curName || cur });
  return items;
}
const VIA_HINT = 'The device it sits behind on the network, such as a switch, a router or the host of a VM. When that device is down or in maintenance and this one fails too, it shows as unreachable instead of down.';
function statLetters(a) {
  const S = !isLocal(a) && a.status !== 'pending' && a.checks?.stats;
  if (!S || !S.length) return '';
  const what = { d: 'Disk space', m: 'Memory', c: 'CPU load' };
  return html`<span class="stl">${S.map((x) => html`<span class="${a.maint || (a.can_be_off && x.s === 'down') ? 'unk' : x.s}" title="${what[x.k] || x.k} is monitored">${x.k.toUpperCase()}</span>`)}</span>`;
}
const roleIcons = (a) => html`${a?.switch ? html`<span class="swico" title="Network switch">${icon('switch')}</span>` : ''}${a?.ap ? html`<span class="swico" title="Access point">${icon('wifi')}</span>` : ''}`;
const roleTags = (a) => html`${a?.switch ? html`<span class="verpill sw">network switch</span>` : ''}${a?.ap ? html`<span class="verpill ap">access point</span>` : ''}`;
const swText = (a) => {
  const n = a.switch_ports || a.snmp_ports;
  return a.switch ? `Yes${n ? `, ${n} ports` : ''}` : 'No';
};
const offField = (a, inline) => html`<label class="minisw swsel" title="Being off is normal for this device. It never counts as a problem.">Can be switched off<input type="checkbox" name="canoff" ${a?.can_be_off ? 'checked' : ''}><span class="track"></span><span class="on">Yes</span><span class="off">No</span></label>
  ${inline ? '' : html`<div class="dim small">Being off is normal for this device. It never counts as a problem.</div>`}`;
const FOLLOW_HINT = 'For a device whose IP address changes (DHCP): Coremon finds the new address by its MAC address.';
const followField = (a, inline) => html`<div class="followbox"><label class="minisw swsel" title="${FOLLOW_HINT}">Follow MAC address<input type="checkbox" name="follow" ${a?.local.follow_mac ? 'checked' : ''}><span class="track"></span><span class="on">Yes</span><span class="off">No</span></label>
  <input type="text" name="mac" value="${a?.local.follow_mac || ''}" maxlength="17" placeholder="MAC address" autocomplete="off" spellcheck="false" aria-label="MAC address" ${a?.local.follow_mac ? '' : 'hidden'}>
  ${inline ? '' : html`<div class="dim small">${FOLLOW_HINT}</div>`}</div>`;
// Only for a device with an IP address that the master checks itself.
const canFollow = (f) => !f.probe.value && !/[a-z:]/i.test(f.address.value);
async function followShow(f) {
  f.follow.closest('.followbox').hidden = !canFollow(f);
  f.mac.hidden = !f.follow.checked;
  const ip = f.address.value.trim();
  if (f.mac.hidden || f.mac.value || !canFollow(f) || !ip) return;
  const known = await GET(`network/mac?ip=${encodeURIComponent(ip)}`).catch(() => null);
  if (known?.mac && !f.mac.value) f.mac.value = known.mac;
}
const viaText = (a) => `${a.via.name}${a.via_port ? `, port ${a.via_port}` : ''}`;
// The Port field only shows while a switch is chosen (see the change listener below).
function portField(ov, a, inline) {
  const sw = [...(ov?.agents || []), ...(ov?.virtuals || [])].filter((x) => x.switch).map((x) => x.id), cur = a?.via?.id || '';
  const inp = html`<input type="text" name="via_port" value="${a?.via_port || ''}" maxlength="32" placeholder="${inline ? 'Port (optional)' : 'e.g. 7 or gi0/7'}" autocomplete="off" spellcheck="false" ${inline ? raw('style="width:140px"') : ''}>`;
  return html`<label class="${inline ? '' : 'field'} viaport" data-sw="${sw.join(' ')}" data-cur="${cur}" ${sw.includes(cur) ? '' : 'hidden'}>${inline ? '' : 'Port (optional)'}${inp}</label>`;
}
const viaFields = (ov, a) => html`<div class="viarow"><div class="field">Connected via${pick('via', viaItems(ov, a?.id), a?.via?.id || '')}</div>${portField(ov, a)}</div>`;
const switchFields = (a, inline) => html`<label class="minisw swsel">This device is a network switch<input type="checkbox" name="sw" ${a?.switch ? 'checked' : ''}><span class="track"></span><span class="on">Yes</span><span class="off">No</span></label>
  <label class="${inline ? '' : 'field'} swports" ${a?.switch ? '' : 'hidden'}>${inline ? '' : 'Number of ports (optional)'}<span class="swnum"><input type="number" name="swports" min="2" max="512" step="1" value="${a?.switch_ports || ''}" placeholder="${inline ? 'Ports (optional)' : a?.snmp_ports ? `${a.snmp_ports}, from the switch` : ''}" ${a?.switch ? '' : 'disabled'}><span class="dim small">2 to 512</span></span></label>
  <label class="minisw swsel">This device is an access point<input type="checkbox" name="ap" ${a?.ap ? 'checked' : ''}><span class="track"></span><span class="on">Yes</span><span class="off">No</span></label>`;
const wireBody = (f) => ({ via: f.via.value, via_port: f.via_port.value.trim(), switch: f.sw.checked, switch_ports: f.sw.checked ? +f.swports.value || 0 : 0, ap: f.ap.checked, ...(f.canoff ? { can_be_off: f.canoff.checked } : {}), ...(f.follow ? { follow: f.follow.checked && canFollow(f), mac: f.mac.value.trim() } : {}) });
document.addEventListener('change', (e) => {
  const x = e.target, f = x.form;
  if (!f) return;
  if (x.name === 'snmp' && f.snmpmin) f.snmpmin.disabled = f.portsec.disabled = !x.checked;
  if (x.name === 'sw' && f.swports) f.swports.closest('.swports').hidden = f.swports.disabled = !x.checked;
  if (['follow', 'address', 'probe'].includes(x.name) && f.follow) followShow(f);
  if (x.name === 'via' && f.via_port) {
    const box = f.via_port.closest('.viaport');
    box.hidden = !box.dataset.sw.split(' ').includes(x.value) || !x.value;
    f.via_port.value = x.value === box.dataset.cur ? f.via_port.defaultValue : '';
  }
});
async function unmarkOK(ov, a, f) {
  if (!a?.switch || f.sw.checked) return true;
  const snmp = isLocal(a) && (await GET(`locals/${a.id}/snmp`).catch(() => null))?.set;
  if (snmp) return confirmBox('No longer a switch?', `The SNMP settings of ${a.name} are removed, and the ports of the devices connected via it are cleared. The connections stay.`, { okText: 'Continue', danger: true });
  const n = [...ov.agents, ...(ov.virtuals || [])].filter((x) => x.via?.id === a.id && x.via_port).length;
  return !n || confirmBox('No longer a switch?', `The port${n === 1 ? '' : 's'} of ${nOf(n, 'device')} connected via ${a.name} ${n === 1 ? 'is' : 'are'} cleared. The connections stay.`, { okText: 'Clear the ports', danger: true });
}
const speedText = (m) => (!m ? '' : m >= 1000 ? `${+(m / 1000).toFixed(1)} Gbit/s` : `${m} Mbit/s`);
// The ports as the switch reports them (SNMP).
function snmpPanel(a, sn, open) {
  const dev = (d) => html`<div>${d.id ? html`<a href="#/device/${d.id}">${d.set ? html`<b>${d.name}</b>` : d.name}</a>${d.no_port ? html` <span class="dim small" title="Connected via this switch, but its port is not set. Set it with Edit, or accept it on the Map.">port not set</span>` : ''}` : d.name ? html`<span>${d.name}</span>` : ''}
    ${d.on ? html`<span class="dim small">on ${d.on}</span>` : ''}${d.id && !d.set && !d.above ? html`<span class="dim small" title="The switch sees it here, but it is not set as connected via this port">seen</span>` : ''}
    ${d.mac ? html`<span class="mono small">${d.mac}</span>` : ''} <span class="dim small">${[d.ip, d.vendor].filter(Boolean).join(' · ')}</span></div>`;
  const row = (p) => {
    const all = open.has(p.name), few = p.uplink && !p.hits ? 1 : 4, list = all ? p.devices : p.devices.slice(0, few), rest = p.devices.length + (p.more || 0) - list.length;
    const set = p.devices.filter((d) => d.set).length;
    if (p.uplink && !p.hits) p.devices[0].above = true;
    return html`<tr><td class="w1 nowrap"><span class="mono" title="${p.full || ''}">${p.name}</span>${p.alias ? html`<div class="dim small">${p.alias}</div>` : ''}</td>
      <td class="w1 nowrap small">${p.off ? html`<span class="dim">switched off</span>` : p.up ? html`<span class="c-green">up</span> <span class="dim">${speedText(p.speed)}</span>` : html`<span class="dim">not connected</span>`}</td>
      <td>${p.uplink ? html`<span class="badge info xs">Uplink</span>` : ''}${list.map(dev)}${set > 1 ? html`<span class="badge mute xs">shared port</span>` : ''}${rest > 0 && !all ? html`<a href="#" class="small" data-act="snmp-more" data-p="${p.name}">${rest} more</a>` : rest > 0 ? html`<span class="dim small">and ${rest} more</span>` : all && p.devices.length > few ? html`<a href="#" class="small" data-act="snmp-more" data-p="${p.name}">Show less</a>` : ''}</td></tr>`;
  };
  return html`<div class="tblwrap"><table class="tbl swtbl"><tbody>${sn.ports.map(row)}</tbody></table></div>
    ${sn.elsewhere?.length ? html`<div class="small" style="margin-top:10px"><span class="dim">Connected via it, but not found on a port:</span> ${sn.elsewhere.map((x, i) => html`${i ? ', ' : ''}<a href="#/device/${x.id}">${x.name}</a>${x.port ? ` (${x.port})` : ''}`)}</div>` : ''}
    ${sn.knows ? html`<div class="dim small" style="margin-top:10px">Knows the IP address of ${nOf(sn.knows, 'device')}</div>` : ''}`;
}
function apPanel(a, x) {
  if (!a.ap || !x) return '';
  const sw = x.switch && html`<a href="#/device/${x.switch.id}">${x.switch.name}</a>`;
  const body = !x.snmp ? html`<div class="dim small">Coremon shows them here once it reads the switch of this access point over SNMP.</div>`
    : !sw ? html`<div class="dim small">None of the switches that Coremon reads sees this access point on a port of its own.</div>`
      : x.others?.length ? html`<div class="small">Not clear: ${sw} also sees ${x.others.slice(0, 5).join(', ')}${x.others.length > 5 ? ` and ${x.others.length - 5} more` : ''} on the same port (${x.port}).</div>`
        : html`<div class="muted small">${sw} sees ${x.devices.length ? html`these on the same port (${x.port}), so most of them are probably on its Wi-Fi.` : html`nothing else on its port (${x.port}).`}</div>
          ${x.devices.length ? html`<div class="tblwrap" style="margin-top:10px"><table class="tbl"><thead><tr><th>Device</th><th>IP address</th><th>MAC address</th></tr></thead><tbody>${x.devices.map((d) => html`<tr>
            <td>${d.id ? html`<a href="#/device/${d.id}"><b>${d.name}</b></a>` : d.name || html`<span class="dim">—</span>`}</td><td class="mono small">${d.ip || html`<span class="dim">—</span>`}</td>
            <td class="small"><span class="mono">${d.mac}</span>${d.vendor ? html` <span class="dim">${d.vendor}</span>` : ''}</td></tr>`)}</tbody></table></div>` : ''}`;
  return html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:8px"><h2 style="margin:0">Seen behind this access point</h2>${x.devices.length ? html`<span class="muted small">${x.devices.length}</span>` : ''}
    <span class="spacer"></span>${x.read_at ? html`<span class="muted small">Read ${when(x.read_at)}</span>` : ''}</div>${body}</div>`;
}
const apLoad = (a) => (a.ap && canChange() ? GET(`network/behind/${a.id}`).catch(() => null) : null);
async function snmpModal(a, sn, done) {
  const v3 = sn.version !== '2c', from = sn.from || [];
  const opt = (list, cur) => list.map(([v, l]) => html`<option value="${v}" ${v === cur ? 'selected' : ''}>${l}</option>`);
  const body = (f) => (f.version.value === '3' ? { version: '3', user: f.user.value.trim(), auth: f.auth.value, auth_pass: f.auth_pass.value, priv: f.priv.value, priv_pass: f.priv_pass.value }
    : { version: '2c', community: f.community.value });
  const send = (f, more) => POST(`locals/${a.id}/snmp`, { ...body(f), from: f.from?.value || '', ...more });
  const m = openModal(html`<h3>SNMP of ${a.name}</h3>
    <div class="muted small" style="margin:8px 0 14px">Coremon reads the ports of the switch and which devices are on them, ${everyText(sn.every_min)}. It changes nothing on the switch.</div>
    <form class="form" data-submit="save">
      ${from.length ? html`<label class="field">Copy from<select name="from">${opt([['', 'Choose a switch'], ...from.map((x) => [x.id, x.name])], '')}</select></label>` : ''}
      <label class="field">Version<select name="version">${opt([['3', 'v3 (encrypted)'], ['2c', 'v2c']], v3 ? '3' : '2c')}</select></label>
      <div data-v="3" ${v3 ? '' : 'hidden'}>
        <label class="field">User name<input type="text" name="user" value="${sn.user || ''}" maxlength="64" autocomplete="off" spellcheck="false"></label>
        <div class="snmprow"><label class="field">Authentication<select name="auth">${opt(['SHA', 'SHA-224', 'SHA-256', 'SHA-384', 'SHA-512'].map((x) => [x, x]), sn.auth || 'SHA')}</select></label>
          <label class="field">Password<input type="password" name="auth_pass" maxlength="64" autocomplete="new-password"></label></div>
        <div class="snmprow"><label class="field">Encryption<select name="priv">${opt([['AES-128', 'AES-128'], ['AES-192', 'AES-192'], ['AES-256', 'AES-256'], ['AES-192-C', 'AES-192 (Cisco)'], ['AES-256-C', 'AES-256 (Cisco)'], ['DES', 'DES (outdated)']], sn.priv || 'AES-128')}</select></label>
          <label class="field">Password<input type="password" name="priv_pass" maxlength="64" autocomplete="new-password"></label></div>
        <div class="dim small">Use the same types and passwords as on the switch. If it only says AES, choose AES-128. Use DES only if the switch has no AES.</div>
      </div>
      <div data-v="2c" ${v3 ? 'hidden' : ''}>
        <label class="field">Community<input type="password" name="community" maxlength="64" autocomplete="new-password"></label>
        <div class="notice small" style="margin:12px 0 0">v2c sends the community unencrypted over the network. Use v3 if the switch supports it, and a community that can only read.</div>
      </div>
      <div class="small" id="snmp-res" aria-live="polite"></div>
      <div class="actions" style="flex-wrap:wrap">${sn.set ? html`<button type="button" class="btn ghost danger" data-act="remove">Remove</button><span class="spacer"></span>` : ''}
        <button type="button" class="btn ghost" data-act="cancel">Cancel</button><button type="button" class="btn" data-act="test">Test</button><button class="btn primary">Save</button></div>
    </form>`, {
    acts: {
      cancel: () => closeModal(),
      test: async (b) => {
        const f = m.el.querySelector('form'), out = m.el.querySelector('#snmp-res');
        b.disabled = true;
        out.innerHTML = r(html`<span class="spin"></span> Asking the switch…`);
        try {
          const x = await send(f, { test: true });
          out.innerHTML = r(x.error ? html`<span class="c-red">${x.error}</span>` : html`<span class="c-green">It works.</span> ${[x.name, nOf(x.ports, 'port'), `${x.up} up`].filter(Boolean).join(' · ')}<div class="dim">${x.descr}</div>`);
        } catch (e) { out.innerHTML = r(html`<span class="c-red">${e.message}</span>`); }
        b.disabled = false;
      },
      save: async (f) => { await send(f); closeModal(); toast('Saved, reading the switch', 'ok'); setTimeout(done, 1500); done(); },
      remove: async () => {
        if (!(await confirmBox('Remove SNMP?', `Coremon no longer reads the ports of ${a.name}. Connections and ports you set stay.`, { okText: 'Remove', danger: true }))) return;
        await POST(`locals/${a.id}/snmp/remove`);
        closeAllModals();
        toast('SNMP removed', 'ok');
        done();
      },
    },
  });
  const f = m.el.querySelector('form'), source = () => from.find((x) => x.id === f.from?.value);
  const show = () => {
    for (const d of f.querySelectorAll('[data-v]')) d.hidden = d.dataset.v !== f.version.value;
    const src = source(), old = src || (sn.set ? sn : null), text = src ? `Same as ${src.name}` : 'Unchanged';
    const same = old && old.version === f.version.value;
    f.community.placeholder = same ? text : '';
    f.auth_pass.placeholder = f.priv_pass.placeholder = same && old.user === f.user.value.trim() ? text : '';
  };
  f.version.addEventListener('change', () => { show(); m.el.querySelector('#snmp-res').innerHTML = ''; });
  f.user.addEventListener('input', show);
  f.from?.addEventListener('change', () => {
    const x = source() || sn;
    f.version.value = x.version || '3';
    f.user.value = x.user || '';
    f.auth.value = x.auth || 'SHA';
    f.priv.value = x.priv || 'AES-128';
    f.auth_pass.value = f.priv_pass.value = f.community.value = '';
    show();
    m.el.querySelector('#snmp-res').innerHTML = '';
  });
  show();
}
function switchPanel(a, sn, open) {
  if (!a.switch) return '';
  const next = !sn?.set || sn.reading ? '' : a.maint ? 'paused during maintenance' : sn.next_at ? html`<span title="${fmtDate(sn.next_at, true)}">next ${inTime(sn.next_at)}</span>` : '';
  const tools = sn?.can && sn.off ? html`<span class="spacer"></span><span class="muted small">SNMP is turned off in <a href="#/settings/general">Settings → General</a></span>`: sn?.can ? html`<span class="spacer"></span>${sn.read_at || next ? html`<span class="muted small">${sn.read_at ? html`Read ${when(sn.read_at)}` : ''}${sn.read_at && next ? ' · ' : ''}${next}</span>` : ''}
    ${sn.set ? html`<button class="btn sm" data-act="snmp-read" ${sn.reading ? 'disabled' : ''}>${sn.reading ? html`<span class="spin"></span>` : icon('refresh')} Read now</button>` : ''}
    <button class="btn sm" data-act="snmp-set" title="Read the ports from the switch itself">${sn.set ? 'SNMP' : 'Set up SNMP'}</button>` : '';
  const head = html`<div class="row" style="margin-bottom:12px"><h2 style="margin:0">Ports</h2>${tools}</div>
    ${sn?.error ? html`<div class="notice small" style="margin-bottom:12px"><b>The switch could not be read.</b> ${sn.error}${sn.read_at ? ' The ports are from the last time it worked.' : ''}</div>` : sn?.partial ? html`<div class="notice small" style="margin-bottom:12px">Not everything could be read: ${sn.partial} may be missing. A port that looks empty may not be.</div>` : ''}`;
  if (sn?.ports) return html`<div class="panel panel-pad" style="margin-bottom:16px">${head}${snmpPanel(a, sn, open)}</div>`;
  const cmp = (x, y) => String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: 'base' });
  const list = [...(a.connected || [])].sort((x, y) => !x.port - !y.port || cmp(x.port || '', y.port || '') || cmp(x.name, y.name));
  const count = {};
  for (const x of list) if (x.port) count[x.port.toLowerCase()] = (count[x.port.toLowerCase()] || 0) + 1;
  // gi0/7 is port 7; SFP1 and te1/0/1 are not port 1.
  const num = (p) => +(/^(?:p|ge|gi|g|fa|e|eth|(?:bridge\/)?ether|lan)?[\d/.:]*?(\d+)$/i.exec(p || '')?.[1] || 0);
  const used = new Set(list.map((x) => num(x.port))), free = [];
  for (let i = 1; i <= (a.switch_ports || 0); i++) {
    if (used.has(i)) continue;
    const r = free.at(-1);
    if (r && r[1] === i - 1) r[1] = i; else free.push([i, i]);
  }
  return html`<div class="panel panel-pad" style="margin-bottom:16px">${head}
    ${list.length ? html`<div class="tblwrap"><table class="tbl"><tbody>${list.map((x) => html`<tr><td class="w1 nowrap mono">${x.port || html`<span class="dim" title="Port not set">—</span>`}</td>
      <td><a href="#/device/${x.id}"><b>${x.name}</b></a>${x.port && count[x.port.toLowerCase()] > 1 ? html` <span class="badge mute xs">shared port</span>` : ''}</td><td class="muted">${x.kind}</td></tr>`)}</tbody></table></div>`
      : html`<div class="dim small">No devices are connected via it.</div>`}
    ${a.switch_ports ? html`<div class="dim small" style="margin-top:10px">${free.length ? `Free, as far as Coremon knows: ${free.map(([x, y]) => (x === y ? x : `${x}–${y}`)).join(', ')}` : 'No free ports'} (of ${a.switch_ports})</div>` : ''}</div>`;
}
function viaLine(a) {
  const ch = [...(a.via_chain || [])].reverse();
  return html`<div class="sub">Connected via ${ch.length ? ch.map((x, i) => html`${i ? ' › ' : ''}<a href="#/device/${x.id}">${x.name}</a>`) : html`<span class="dim">none</span>`}${a.via && a.via_port ? `, port ${a.via_port}` : ''}</div>`;
}
function ledRow(a, consoleWhy) {
  const led = (cls, txt, tip) => html`<span class="led ${cls}" title="${tip}"><i></i>${txt}</span>`;
  const ro = a.status === 'report_only';
  return html`<div class="leds">${consoleWhy === undefined ? '' : consoleWhy ? led('red', 'Console', `Console not allowed: ${consoleWhy}`) : led('green', 'Console', 'Console allowed')}
    ${consoleWhy === undefined ? '' : ro ? led('amber', 'Report only', 'Report only: Coremon can see this device but change nothing') : led('green', 'Report only', 'Not report only: changes are allowed')}
    ${consoleWhy === undefined ? '' : a.reboot_disabled ? led('red', 'Reboot', 'Reboot not allowed: switched off on the device itself') : led('green', 'Reboot', 'Reboot allowed')}
    ${a.maint ? led('blue', 'Maintenance', maintText(a.maint)) : led('green', 'Maintenance', 'Not in maintenance')}</div>`;
}
function unrNotice(a) {
  if (!a.unreach) return '';
  return html`<div class="notice unr"><b>Unreachable</b> — it does not answer, and <a href="#/device/${a.unreach.id}"><b>${a.unreach.name}</b></a>, which it is connected via, is down, off or in maintenance.</div>`;
}
const hhmm = (ts) => { const o = zparts(new Date(ts * 1000)); return `${o.hour}:${o.minute}`; };
const maintUntil = (m) => (m.until ? `until ${hhmm(m.until)}` : 'until ended');
const maintText = (m) => `in maintenance since ${hhmm(m.since)} by ${m.by}, ${maintUntil(m)}`;
const maintBlocked = (a) => !!a.maint && !a.online;
const MAINT_OFF = 'In maintenance and the agent is not connected';
const pctText = (x) => (x >= 1 ? '100%' : x >= 0.999 ? '99.9%' : (Math.floor(x * 1000) / 10).toFixed(1) + '%');
const rttText = (us) => (us < 1000 ? '<1 ms' : us < 10000 ? (us / 1000).toFixed(1) + ' ms' : Math.round(us / 1000) + ' ms');
const probeOut = (a) => (isLocal(a) && a.local.probe && a.local.probe.state !== 'ok' ? a.local.probe : null);
const unknownText = (p) => `unknown – ${p.note}`;
const chk = (a) => (isLocal(a) ? a.local : a.checks || null);
function agentChecksDown(a) {
  const L = a.checks;
  if (isLocal(a) || !L || a.maint || (L.probe && L.probe.state !== 'ok')) return null;
  const ping = !!(L.ping && L.ping_info?.checked && !L.ping_info.up);
  const n = L.svc_down + (ping ? 1 : 0);
  return n ? { n, total: L.svc_total + (L.ping ? 1 : 0), L, ping } : null;
}
function failedUnits(a) {
  const h = a.facts?.health, ign = new Set(a.ignored_units || []), names = h?.failed || [];
  const active = names.filter((x) => !ign.has(x)), ignored = names.filter((x) => ign.has(x));
  return { known: !!h && h.failed_count >= 0, n: h && h.failed_count > 0 ? h.failed_count - ignored.length : 0, active, ignored,
    quiet: [...ign].filter((x) => !names.includes(x)) };
}
const STATE = { ok: ['OK', 'zero', 'a-ok'], att: ['Attention', 'some', 'a-upd'], prob: ['Problem', 'sec', 'a-sec'], down: ['Down', 'sec', 'a-off'], off: ['Off', 'dim', 'a-idle'] };
const STATE_RANK = { off: -0.5, ok: 0, att: 1, prob: 2, down: 3 };
function stateReasons(st, max = 3) {
  if (!st?.reasons.length) return '';
  const shown = st.reasons.slice(0, max), more = st.reasons.length - shown.length;
  return html`<div class="reasons">${shown.map((x) => html`<div class="${x.c}" title="${x.t}">${x.t}</div>`)}${more ? html`<div class="dim" title="${st.reasons.slice(max).map((x) => x.t).join('\n')}">+${more} more</div>` : ''}</div>`;
}
const stateBadge = (st) => (st ? html`<span class="badge ${{ ok: 'ok', att: 'upd', prob: 'sec', down: 'sec', off: 'mute' }[st.s]} xs" title="${st.reasons.map((x) => x.t).join('\n')}">${STATE[st.s][0]}</span>` : html`<span class="dim">—</span>`);
const errText = (t) => (t || '').replace(/^(no|connected|connection|host|network|certificate|the)\b/, (w) => w[0].toUpperCase() + w.slice(1));
const checksDownText = (x) => `${x.n} of ${x.total} ${x.L.ping ? 'check' : 'service'}${x.total === 1 ? '' : 's'} down`;
const checksDownShort = (x) => `${x.n} ${x.L.ping ? 'check' : 'service'}${x.n === 1 ? '' : 's'} down`;
const checksFailText = (x) => (x.L.svc_fail ? `${x.L.svc_fail.name}${x.L.svc_fail.step && x.L.svc_fail.step !== 'connect' ? `: ${stepLabel(x.L.svc_fail.step).toLowerCase()}` : ''}` : x.ping ? 'ping: no answer' : '');
function agentDot(a) {
  if (a.special && a.upstream) {
    const s = a.upstream.state;
    return html`<span class="dot ${s === 'ok' ? 'on' : s === 'partial' ? 'pend' : s === 'down' ? 'off' : 'unk'}" title="${upWord[s] || s}"></span>`;
  }
  if (isVirtual(a)) return a.unreach ? html`<span class="dot unr" title="${unrText(a)}"></span>` : html`<span class="dot virt" title="virtual device"></span>`;
  if (a.maint) return html`<span class="dot maint" title="${maintText(a.maint)}"></span>`;
  if (a.unreach) return html`<span class="dot unr" title="${unrText(a)}"></span>`;
  if (isOff(a)) return html`<span class="dot unk" title="${offText(a)}"></span>`;
  if (isLocal(a)) {
    const L = a.local, p = probeOut(a);
    if (p) return html`<span class="dot unk" title="${unknownText(p)}"></span>`;
    if (!L.checked) return html`<span class="dot pend" title="${L.fails ? 'no answer yet' : 'waiting for the first ping'}"></span>`;
    return L.up ? upDot(a, 'up: answers ping') : html`<span class="dot off" title="down since ${fmtDate(L.since)}"></span>`;
  }
  if (a.status === 'pending') return html`<span class="dot pend" title="pending approval"></span>`;
  if (a.status === 'report_only') return html`<span class="dot pause" title="${a.report_locked ? 'report locked' : 'report only'}${a.online ? '' : ' · offline'}"></span>`;
  return a.online ? upDot(a, 'online') : html`<span class="dot off" title="offline since ${fmtDate(a.last_seen)}"></span>`;
}
const offText = (a) => `off since ${fmtDate(isLocal(a) ? a.local.since : a.last_seen)}`;
// Up but not fine: the dot shows the state's colour, so a green dot never sits next to Problem.
function upDot(a, word) {
  const s = a.dev_state?.s;
  const cls = s === 'prob' ? 'prob' : s === 'att' ? 'att' : 'on';
  return html`<span class="dot ${cls}" title="${word}${cls === 'on' ? '' : ' · ' + STATE[s][0]}"></span>`;
}
function osLabel(f) { return f.os_name || [f.os_id, f.os_version].filter(Boolean).join(' ') || 'unknown OS'; }
function platformLabel(f) { return f?.platform ? [f.platform.name, f.platform.version].filter(Boolean).join(' ') : '—'; }
const hasUpdates = (a) => !a.below_min && !isLocal(a);
const ymd = (s) => (s ? s.split('-').reverse().join('-') : '');
function osSupportText(o, osID) {
  if (!o) return '—';
  const esm = o.esm_until ? ` (ESM with Ubuntu Pro until ${ymd(o.esm_until)})` : '';
  switch (o.phase) {
    case 'security': return `security support until ${ymd(o.until)}${o.lts_until ? `, then LTS until ${ymd(o.lts_until)}` : ''}`;
    case 'lts': return o.reg_end ? `regular support ended ${ymd(o.reg_end)} · LTS until ${ymd(o.until)} (limited: not every package gets fixes)` : `LTS until ${ymd(o.until)}`;
    case 'standard': return `standard support until ${ymd(o.until)}${esm}`;
    case 'full': return `full support until ${ymd(o.until)}, then maintenance until ${ymd(o.maint_until)}`;
    case 'maintenance': return `maintenance support until ${ymd(o.until)}`;
    case 'until': return `supported until ${ymd(o.until)}`;
    case 'ended': return osID === 'ubuntu' ? `standard support ended ${ymd(o.end)}${esm}` : `support ended ${ymd(o.end)}`;
    default: return 'supported, no end date yet';
  }
}
const isEL = (f) => ['rocky', 'almalinux', 'rhel'].includes(f?.os_id);
const autoTool = (f) => (isEL(f) ? 'dnf-automatic' : 'unattended-upgrades');
const distName = (f) => ({ ubuntu: 'Ubuntu', rocky: 'Rocky Linux', almalinux: 'AlmaLinux', rhel: 'Red Hat', sles: 'SUSE', 'opensuse-leap': 'openSUSE', 'opensuse-tumbleweed': 'openSUSE', alpine: 'Alpine' })[f?.os_id] || 'Debian';
const PKG_MGR = { apt: 'apt (Debian, Ubuntu)', dnf: 'dnf (Rocky Linux, AlmaLinux, RHEL)', zypper: 'zypper (SUSE, openSUSE)', apk: 'apk (Alpine)' };
function noCVEsNote(f) {
  if (f.os_id === 'rhel') return 'CVEs are not looked up for RHEL yet.';
  if (f.os_id === 'sles' && /^15/.test(f.os_version || '')) return "CVEs are not looked up for SLES 15 yet: SUSE's data for it is split per module, not per system.";
  return '';
}
function upgradedBy(by) {
  if (by === 'coremon') return 'Coremon';
  if (by === 'automatic') return 'automatic updates';
  if (by === 'root') return 'root via apt';
  if (by?.startsWith('user:')) return `${by.slice(5)} via apt`;
  return 'apt';
}
function healthBadges(a) {
  const h = a.facts?.health, out = [];
  if (h?.auto_updates === 'on') out.push(html`<span class="badge info xs" title="Automatic updates (${autoTool(a.facts)}) are on">auto</span>`);
  return out;
}
const firstIP = (ips) => (ips || []).find((ip) => ip.includes('.')) || (ips || [])[0] || '';
function ipLabel(f) {
  const ips = f.ips || [];
  if (!ips.length) return html`<span class="dim">—</span>`;
  const first = firstIP(ips);
  const more = ips.length - 1;
  return html`<span class="ip" title="${ips.join('\n')}">${first}${more ? html` <span class="dim">+${more}</span>` : ''}</span>`;
}
const byName = (a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true });

function verPill(a) {
  if (!a.core_version) return '';
  const latest = a.core_is_latest;
  const tip = a.core_latest ? (latest ? 'latest agent version' : `latest is ${a.core_latest}`) : 'no agent files on the master yet';
  return html`<span class="verpill ${latest ? 'ok' : 'old'}" title="${tip}">agent ${a.core_version}</span>${!a.desired_core ? '' : a.online ? html`<span class="verpill busy" title="change requested"><span class="spin" style="width:9px;height:9px"></span> → ${a.desired_core}</span>` : html`<span class="verpill wait" title="The device is offline: the agent is updated when it is back">→ ${a.desired_core} when online</span>`}`;

}
const roBadge = (a) => (a.report_locked
  ? html`<span class="badge info" title="Report only, locked on the device itself.">${icon('lock')} report locked</span>`
  : html`<span class="badge info" title="Only reports: no checks, installs or reboots">${icon('pause')} report only</span>`);
function updBadges(a) {
  const u = a.updates;
  const out = [];
  if (a.status === 'report_only') out.push(roBadge(a));
  if (u?.security) out.push(html`<span class="badge sec">${u.security} security</span>`);
  const cve = cveBadge(a);
  if (cve) out.push(cve);
  if (u?.reboot_required) out.push(html`<span class="badge reboot">reboot</span>`);
  return out;
}

const SEV = ['unknown', 'low', 'medium', 'high', 'critical'];
const CVE_RED = 'fixed by an update and rated High or Critical, or actively exploited';
function cveBadge(a) {
  const n = a.vulns?.badge;
  return n ? html`<span class="badge sec" title="${n} known vulnerabilit${n === 1 ? 'y' : 'ies'} ${CVE_RED}">${n} CVE</span>` : '';
}
function sevBadge(c) {
  const cls = ['mute', 'mute', 'upd', 'sec', 'sec'][c.level] || 'mute';
  const from = { osv: 'CVSS score from the OSV record', nvd: 'CVSS score from NVD', distro: "the distribution's own rating (no CVSS score yet)" }[c.src] || 'no rating yet';
  return html`<span class="badge ${cls} xs" title="${from}">${SEV[c.level] || 'unknown'}${c.scored ? ' ' + c.score.toFixed(1) : ''}</span>`;
}
function openCves(appName, v, reload) {
  const pct = (x) => (x >= 0.1 ? Math.round(x * 100) + '%' : x >= 0.001 ? (x * 100).toFixed(1) + '%' : '<0.1%');
  const sum = [v.fixable ? `${v.fixable} fixed by an update` : '', v.open ? `${v.open} without a fix yet` : '', v.minor ? `${v.minor} minor` : '', v.accepted ? `${v.accepted} accepted` : '']
    .filter(Boolean).join(' · ');
  const again = async () => {
    const nv = await reload();
    if (nv?.cves?.length) openCves(appName, nv, reload); else closeAllModals();
  };
  const accTip = (x) => `Accepted by ${x.by} ${ago(x.at)}${x.note ? ': ' + x.note : ''}. It does not count for this or any other device.`;
  openModal(html`<h3>${appName}: known vulnerabilities</h3>
    <div class="muted small">${sum}${v.kev ? html` · <b class="c-red">${v.kev} actively exploited</b>` : ''}</div>
    <div class="tbl-wrap" style="margin-top:14px;max-height:60vh"><table class="tbl">
      <thead><tr><th>CVE</th><th>Severity</th><th>Fixed in</th><th title="EPSS: chance of exploitation in the next 30 days">Exploit chance</th>${ifChange(html`<th></th>`)}</tr></thead>
      <tbody>${v.cves.map((c) => html`<tr class="${c.minor || c.accepted ? 'dimrow' : ''}">
        <td><span class="nowrap"><a href="${c.link}" target="_blank" rel="noopener noreferrer">${c.id}</a>${c.kev ? html` <span class="badge sec xs" title="On CISA's list of actively exploited vulnerabilities">actively exploited</span>` : ''}${c.minor ? html` <span class="badge mute xs" title="${c.deb ? `Debian: ${c.deb}` : `The distribution rates it ${c.word}`}: not worth fixing. It never counts as serious.">minor</span>` : ''}${c.deb ? html` <span class="dim small">Debian: ${c.deb}</span>` : ''}${c.accepted ? html` <span class="badge info xs" title="${accTip(c.accepted)}">accepted</span>` : ''}</span>
          ${c.accepted ? html`<div class="dim small">by ${c.accepted.by} ${when(c.accepted.at)}${c.accepted.note ? html` · ${c.accepted.note}` : ''}</div>` : ''}</td>
        <td>${sevBadge(c)}</td>
        <td class="mono small">${c.fixed ? html`${c.fixed}${c.by_update ? html` <span class="badge ok xs" title="The waiting update installs this version or newer">in waiting update</span>` : ''}` : html`<span class="dim">no fix yet</span>`}</td>
        <td class="small">${c.epss ? html`<span title="Higher than ${Math.round(c.pct * 100)}% of all CVEs">${pct(c.epss)}</span>` : html`<span class="dim">—</span>`}</td>
        ${ifChange(html`<td class="nowrap">${c.accepted
          ? html`<button class="btn ghost sm" data-act="unaccept" data-id="${c.id}" title="Count it again, on all devices">Undo accept</button>`
          : html`<button class="btn ghost sm" data-act="accept" data-id="${c.id}" title="Accept it for all devices: it stays listed but no longer counts">Accept</button>`}</td>`)}</tr>`)}</tbody></table></div>
    <div class="dim small" style="margin-top:12px">Severity: the CVSS score from OSV or NVD, otherwise the distribution's own rating. Dimmed: the distribution considers it minor (for example Debian's unimportant: its own builds are not affected), or it is accepted. Neither counts, not even when actively exploited.
      ${/^Proxmox/.test(appName) ? 'Data: NVD (the CVEs listed for the product and the versions they affect), CISA (actively exploited), FIRST (EPSS). The CVE numbers link to NVD.'
        : 'Data: OSV.dev (the distribution\'s own advisories: Debian, Ubuntu, Rocky Linux, AlmaLinux, SUSE, Alpine), NVD, CISA (actively exploited), FIRST (EPSS). The CVE numbers link to OSV.dev.'}</div>
    <div class="actions"><button class="btn" data-act="cancel">Close</button></div>`, {
    wide: true,
    acts: {
      cancel: () => closeModal(),
      accept: (t) => {
        const id = t.dataset.id;
        openModal(html`<h3>Accept ${id}</h3>
          <div class="muted small">Accepted for all devices: it stays listed, dimmed, but no longer counts for the CVE badge or the device state. You can undo it. Once no device has it any more, the acceptance is forgotten.</div>
          <form class="form" data-submit="save">
            <label class="field">Note <span class="dim">(why it is accepted)</span><input type="text" name="note" maxlength="200" autofocus placeholder="e.g. the service is not reachable from outside"></label>
            <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary" type="submit">${icon('check')} Accept</button></div>
          </form>`, {
          over: true,
          acts: {
            cancel: () => closeModal(),
            save: async (f) => {
              await POST(`cves/${encodeURIComponent(id)}/accept`, { note: f.note.value });
              toast(`${id} accepted for all devices`, 'ok');
              await again();
            },
          },
        });
      },
      unaccept: async (t) => {
        await POST(`cves/${encodeURIComponent(t.dataset.id)}/unaccept`, {});
        toast(`${t.dataset.id} counts again`, 'ok');
        await again();
      },
    },
  });
}
function groupOptions(groups, sel) {
  return html`<option value="" ${!sel ? 'selected' : ''}>Ungrouped</option>${groups.map((g) => html`<option value="${g.id}" ${sel === g.id ? 'selected' : ''}>${g.name}</option>`)}`;
}
function versionOptions(repo, cur) {
  return (repo.core || []).map((v, i) => html`<option value="${v.version}" ${v.version === cur ? 'selected' : ''}>${v.version}${i === 0 ? ' (latest)' : ''}${v.version === cur ? ' — installed' : ''}</option>`);
}

async function runAction(ids, feature, action, params, { open = true } = {}) {
  const res = await POST('actions', { agent_ids: ids, feature, action, params });
  (res.errors || []).forEach((e) => toast(e, 'err'));
  if (res.jobs?.length) {
    toast(`${nOf(res.jobs.length, 'job')} queued`, 'ok');
    if (open && res.jobs.length === 1) openJob(res.jobs[0]);
  }
  view?.refresh?.();
  return res;
}

async function setAgentVersion(a, version) {
  if (version === a.core_version) return toast(`${a.name} already runs ${version}`);
  let res;
  try { res = await POST(`agents/${a.id}/core`, { version }); }
  catch (e) { throw new Error(`${a.name}: agent update to ${version} not requested: ${e.message || e}`); }
  toast(`${a.name}: agent ${a.core_version} → ${version} requested${res.job ? '' : ' (applies when the device is online)'}`, 'ok');
  view?.refresh?.();
}

function approveModal(a, groups) {
  openModal(html`
    <h3>Approve ${a.name}</h3>
    <div class="muted small">${osLabel(a.facts)} · ${a.facts.arch} · ${(a.facts.ips || []).join(', ')} · agent ${a.core_version}</div>
    <form class="form" data-submit="approve">
      <label class="field">Display name<input type="text" name="name" value="${a.name}" maxlength="64" autofocus></label>
      <label class="field">Group<select name="group">${groupOptions(groups, a.group_id)}</select></label>
      <div class="dim small">The first update check starts right after approval.</div>
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary" type="submit">${icon('check')} Approve</button></div>
    </form>`, {
    acts: {
      cancel: () => closeModal(),
      approve: async (f) => {
        await POST(`agents/${a.id}/approve`, { name: f.name.value, group_id: f.group.value });
        closeModal();
        toast(`${f.name.value} approved`, 'ok');
        view?.refresh?.();
      },
    },
  });
}

function layoutOf(data) {
  const lists = new Map(data.groups.map((g) => [g.id, []]));
  lists.set('', []);
  const all = [...data.agents, ...(data.vdev || virtualDevs(data))].sort((x, y) => (x.order ?? 0) - (y.order ?? 0));
  for (const a of all) (lists.get(a.group_id) || lists.get('')).push(a.id);
  return lists;
}
async function saveLayout(groupsOrder, lists) {
  const body = { groups: [...groupsOrder.map((id) => ({ id, agents: lists.get(id) || [] })), { id: '', agents: lists.get('') || [] }] };
  await POST('layout', body);
}

const FILTER_CHIPS = [['all', 'All'], ['problem', 'Problem'], ['attention', 'Attention'], ['down', 'Down'], ['reboot', 'Reboot'], ['switch', 'Network switch'], ['ap', 'Access point']];
const TYPE_TABS = [['all', 'All'], ['agent', 'Agents'], ['local', 'Agentless'], ['virtual', 'Virtual']];
const listMem = { overview: {}, devices: {} };
const foldMem = {
  get: (page) => new Set(session.folds?.[page] || []),
  save(page, set) {
    session.folds = { ...(session.folds || {}), [page]: [...set] };
    POST('account/folds', { page, folded: [...set] }).catch(fail);
  },
};
const natCmp = (x, y) => x.localeCompare(y, undefined, { numeric: true, sensitivity: 'base' });
const typeTabs = (cur) => TYPE_TABS.map(([k, l]) => html`<button class="${cur === k ? 'on' : ''}" data-act="type" data-t="${k}">${l}</button>`);
function agentMatches(a, f, q, groups, type) {
  const u = a.updates || {};
  if (isVirtual(a) ? (type !== 'all' && type !== 'virtual') || (f !== 'all' && f !== 'switch' && f !== 'ap' && !a.checks?.svc_total) : type === 'virtual') return false;
  if (type === 'agent' && (isLocal(a) || isVirtual(a))) return false;
  if (type === 'local' && !isLocal(a)) return false;
  if (f === 'problem' && a.dev_state?.s !== 'prob') return false;
  if (f === 'attention' && a.dev_state?.s !== 'att') return false;
  if (f === 'reboot' && (!u.reboot_required || a.can_be_off)) return false;
  if ((f === 'switch' || f === 'ap') && !a[f]) return false;
  if (f === 'down' && !isDown(a) && !a.unreach) return false;
  if (q) {
    const g = groups.find((x) => x.id === a.group_id);
    const hay = `${a.name} ${isVirtual(a) ? 'virtual' : isLocal(a) ? 'agentless ping' : osLabel(a.facts)} ${(a.facts.ips || []).join(' ')} ${g ? g.name : ''} ${a.core_version || ''}`.toLowerCase();
    if (!hay.includes(q.toLowerCase())) return false;
  }
  return true;
}
function filterChips(agents, cur, test) {
  const list = FILTER_CHIPS.filter(([k]) => (k !== 'switch' && k !== 'ap') || cur === k || agents.some((a) => a[k]));
  return list.map(([k, l]) => html`<button class="chip ${cur === k ? 'on' : ''}" data-act="filter" data-f="${k}">${l}<span class="n">${agents.filter((a) => test(a, k)).length}</span></button>`);
}
let lastDashSub = '';
const devicesHome = () => (session.devices_home === 'list' ? 'list' : 'cards');
const backSub = () => lastDashSub || devicesHome();

function healthBar(d) {
  const cnt = d.health, total = cnt.total, upd = cnt.updates, sec = cnt.security, reboot = cnt.reboots, reportOnly = cnt.report_only;
  const show = (f, cls, text) => html`<button type="button" class="linkbtn hb-link ${cls}" data-act="show" data-f="${f}" title="Show only these devices">${text}</button>`;
  const notes = [
    cnt.down && show('down', 'c-red', `${cnt.down} down`), cnt.prob && show('problem', 'c-red', `${cnt.prob} problem`), cnt.att && show('attention', 'c-amber', `${cnt.att} attention`),
    ...cnt.behind.map((c) => html`<span class="c-unr" title="Unreachable devices are not counted as failures">${c.n} unreachable behind ${c.name}</span>`),
    cnt.maint && html`<span class="c-blue">${cnt.maint} in maintenance</span>`, cnt.unk && html`<span class="muted" title="Not checked yet, or the result is unknown">${cnt.unk} unknown</span>`,
    cnt.off && html`<span class="muted" title="These can be switched off, so they do not count">${cnt.off} off</span>`,
    reportOnly && html`<span class="muted" title="Report-only devices only report; no checks, installs or reboots">${reportOnly} report only</span>`,
  ].filter(Boolean);
  const parts = [['ok', 'OK'], ['att', 'attention'], ['prob', 'problem'], ['down', 'down'], ['unr', 'unreachable'], ['maint', 'in maintenance'], ['unk', 'unknown']].filter(([k]) => cnt[k]);
  const fact = (ic, body) => html`<span class="hb-fact">${icon(ic)}${body}</span>`;
  return html`<div class="panel hbox">
    <div class="hb-top"><span class="hb-main" title="Devices in maintenance, unreachable, unknown or not checked yet count, but not as OK. Virtual devices count only when they have Passive Pushes.">${!total ? 'No devices to check yet' : cnt.ok === total && total > 1 ? `All ${total} devices OK` : `${cnt.ok} of ${nOf(total, 'device')} OK`}</span>${notes}</div>
    <div class="hb-bar" aria-hidden="true">${parts.map(([k, l]) => html`<span class="${k}" style="flex:${cnt[k]}" title="${cnt[k]} ${l}"></span>`)}</div>
    <div class="hb-facts">
      ${fact('download', upd ? html`<span class="c-amber">${nOf(upd, 'update')}</span>${sec ? html`<span class="c-red">${sec} security</span>` : ''}` : 'No updates')}
      ${fact('refresh', reboot ? show('reboot', 'c-violet', `${nOf(reboot, 'reboot')} required`) : 'No reboots needed')}
      ${upFact(d.upstream, fact)}${infoFact(d, fact)}
    </div></div>`;
}
// How old the oldest information on the page is.
function infoFact(d, fact) {
  let oldest = null, unchecked = false;
  const own = d.agents.filter((a) => a.status === 'active' && !a.below_min && !isLocal(a) && !a.maint && !a.can_be_off);
  for (const a of own) {
    const ts = a.online ? a.updates?.checked_at : a.last_seen;
    if (a.online && !ts && hasUpdates(a)) unchecked = true;
    if (ts && (!oldest || ts < oldest.ts)) oldest = { ts, a };
  }
  const off = own.filter((a) => !a.online && a.last_seen).sort((x, y) => x.last_seen - y.last_seen)[0];
  const anyOff = own.some((a) => !a.online);
  if (anyOff && oldest?.a.online && off) oldest = { ts: off.last_seen, a: off };
  if (!oldest) return '';
  const hours = d.settings?.check_interval_hours || 6, age = now() - oldest.ts, fresh = age <= hours * 3600 + 900;
  if (fresh && !anyOff && !unchecked) return fact('clock', html`<span title="All checked in the last ${hours} hours">Information is current</span>`);
  return fact('clock', html`<button type="button" class="linkbtn hb-link ${fresh || age <= Math.max(86400, hours * 7200) ? 'c-amber' : 'c-red'}" data-act="open-agent" data-id="${oldest.a.id}" title="${fmtDate(oldest.ts, true)}">Oldest information: ${ago(oldest.ts)}</button><span class="hb-more">${oldest.a.name} (${oldest.a.online ? 'last update check' : 'offline'})</span>`);
}
function Dashboard() {
  lastDashSub = 'cards';
  const st = { filter: 'all', type: 'all', q: '', sel: new Set(), data: null, drag: null, arrange: false, ...listMem.overview, folded: foldMem.get('cards'),
    tokens: [], probes: null, addType: 'agent', lastCmd: null, addM: null };
  const adm = deviceAdmin(st);
  const remember = () => { listMem.overview = { filter: st.filter, type: st.type, q: st.q }; };
  const arranging = () => canChange() && st.arrange;
  const filtering = () => st.filter !== 'all' || st.type !== 'all' || st.q !== '';
  const matches = (a) => agentMatches(a, st.filter, st.q, st.data.groups, st.type);
  // One layout for every device: name and state, what it is, what is wrong,
  // address and version, times.
  function tile(a, { accent = '', word = '', cls = '', sub, lines = '', badges = '', addr = '', right = '', up = '', checked = '', virt = false }) {
    const pickable = !virt && !isLocal(a) && canPick(a);
    const S = statLetters(a), stats = a.checks?.stats || [];
    const worst = a.maint || a.can_be_off ? 'unk' : ['down', 'unk'].find((s) => stats.some((x) => x.s === s)) || 'ok';
    return html`
      <div class="card ${virt ? 'virt' : ''} ${accent} ${st.sel.has(a.id) ? 'sel' : ''}" data-act="open-agent" data-id="${a.id}" ${pickable ? raw('data-pick="1"') : ''} ${arranging() ? raw('data-drag="agent" draggable="true"') : ''}>
        <div class="top">${arranging() ? html`<span class="grip" title="Drag to reorder or move to another group">${icon('grip')}</span>` : ''}${agentDot(a)}<div class="name" title="${a.name}">${a.name}</div>${roleIcons(a)}
          ${S ? html`<span class="lframe ${worst}">${S}</span>` : ''}${word ? html`<span class="state ${cls}">${word}</span>` : ''}</div>
        ${sub}${lines}
        ${badges ? html`<div class="crow">${badges}</div>` : ''}
        ${addr || right ? html`<div class="crow"><span class="addr">${addr}</span><span class="spacer"></span>${right}</div>` : ''}
        ${up || checked ? html`<div class="crow times"><span class="uptime">${up}</span><span class="spacer"></span>${checked}</div>` : ''}
      </div>`;
  }
  const subLine = (x, tip = '') => html`<div class="os" title="${tip}">${x}</div>`;
  const noteLine = (x, cls = 'muted', tip = x) => html`<div class="reasons"><div class="${cls}" title="${tip}">${x}</div></div>`;
  const ofState = (ds) => ({ accent: STATE[ds.s][2], word: STATE[ds.s][0], cls: STATE[ds.s][1], lines: stateReasons(ds) });
  // "updates 3h · services now", with the full times as its title.
  function checkedShort(updates, services) {
    const parts = [['updates', 'Updates', updates], ['services', 'Services', services]].filter((x) => x[2]);
    const short = (ts) => ago(ts).replace(' ago', '').replace('just now', 'now');
    return parts.length ? html`<span title="${parts.map(([, l, ts]) => `${l} checked ${ago(ts)} (${fmtDate(ts, true)})`).join('\n')}">${parts.map(([s, , ts]) => `${s} ${short(ts)}`).join(' · ')}</span>` : '';
  }
  function localCard(a) {
    const L = a.local, p = probeOut(a), ds = a.dev_state;
    const state = a.maint ? 'maint' : p ? 'unk' : !L.checked ? 'wait' : L.up ? 'up' : a.unreach ? 'unr' : 'down';
    const look = ds ? ofState(ds) : {
      maint: () => ({ accent: 'a-maint', word: 'Maintenance', cls: 'maint', lines: noteLine(maintUntil(a.maint), 'muted', maintText(a.maint)) }),
      unr: () => ({ accent: 'a-unr', word: 'Unreachable', cls: 'unr', lines: noteLine(`behind ${a.unreach?.name || ''}`) }),
      unk: () => ({ accent: 'a-unk', word: 'Unknown', cls: 'dim', lines: noteLine(p.note.replace(/:.*/, ''), 'muted', p.note) }),
      wait: () => (L.fails ? { accent: 'a-pend', word: 'Waiting', cls: 'some', lines: noteLine(`no answer yet: ${L.fails} of ${L.down_after} checks`) }
        : L.last_error ? { accent: 'a-pend', word: 'Not checked', cls: 'sec', lines: noteLine('the master cannot check it', 'c-red', L.last_error) }
        : { accent: 'a-pend', word: 'Waiting', cls: 'dim', lines: noteLine('waiting for the first check') }),
    }[state]();
    const uptime = L.uptime >= 0 ? html`<span class="badge ${a.can_be_off ? 'mute' : L.uptime >= 0.999 ? 'ok' : L.uptime >= 0.9 ? 'upd' : 'sec'} xs" title="Share of successful checks in the last 24 hours">${pctText(L.uptime)} 24 h</span>` : '';
    return tile(a, { ...look, sub: subLine(html`Agentless${L.probe ? html` · via ${L.probe.name}` : ''}`, L.probe ? `via ${L.probe.name}` : ''),
      addr: html`<span class="ip" title="${L.address}${L.resolved ? `\nLast checked at ${L.resolved}` : ''}">${L.address}</span>`,
      right: html`${state === 'up' && L.ping && L.rtt_us ? html`<span class="tag mono">${rttText(L.rtt_us)}</span>` : ''}${uptime}`,
      up: html`${icon('clock')}${state === 'maint' ? 'no checks now' : state === 'unk' ? 'no results now' : state === 'wait' ? (L.fails ? 'not decided yet' : 'not checked yet') : `${L.up ? 'up' : isOff(a) ? 'off' : state === 'unr' ? 'no answer' : 'down'} ${dur(now() - L.since)}`}`,
      checked: checkedShort(0, L.last_check) });
  }
  function virtualCard(a) {
    const ds = a.dev_state, n = a.checks?.svc_total;
    const look = ds ? ofState(ds) : a.unreach ? { accent: 'a-unr', word: 'Unreachable', cls: 'unr', lines: noteLine(`behind ${a.unreach.name}`) } : {};
    return tile(a, { ...look, virt: true, sub: html`${subLine(ds ? `Virtual · ${n} Passive Push${n === 1 ? '' : 'es'}` : 'Virtual')}${a.via ? subLine(`Connected via ${viaText(a)}`, viaText(a)) : ''}` });
  }
  function card(a) {
    if (isVirtual(a)) return virtualCard(a);
    if (isLocal(a)) return localCard(a);
    const f = a.facts, ds = a.dev_state;
    const ro = a.status === 'report_only' ? roBadge(a) : '';
    let look;
    if (a.status === 'pending') {
      look = { accent: 'a-pend', word: 'Pending', cls: 'some', lines: html`<div class="reasons"><div class="muted">Waiting for approval · enrolled ${when(a.enrolled_at)}</div></div>`,
        badges: ifChange(html`<button class="btn primary sm" data-act="approve" data-id="${a.id}">${icon('check')} Approve</button>`) };
    } else if (a.maint) {
      const b = updBadges(a);
      look = { accent: 'a-maint', word: 'Maintenance', cls: 'maint', lines: noteLine(maintUntil(a.maint), 'muted', maintText(a.maint)), badges: b.length ? b : '' };
    } else if (a.below_min) {
      look = { accent: 'a-upd', word: 'Attention', cls: 'some', lines: noteLine('agent update required', 'c-amber'),
        badges: ifChange(html`<button class="btn primary sm" data-act="agent-update" data-id="${a.id}" ${a.online ? '' : 'disabled'} title="${a.online ? `Update to agent ${a.core_latest}` : 'The device is offline'}">${icon('up')} Update agent</button>`) };
    } else if (ds) {
      look = { ...ofState(ds), badges: ro };
    } else {
      look = { accent: 'a-unr', word: 'Unreachable', cls: 'unr', lines: noteLine(`behind ${a.unreach?.name || ''}`), badges: ro };
    }
    const os = [osLabel(f), f.arch || '?', f.virt || ''].filter(Boolean).join(' · ');
    const low = a.below_min, wait = a.status === 'pending';
    const upText = !a.online ? (a.maint ? 'not connected' : a.unreach ? 'unreachable' : isOff(a) ? 'off' : 'offline') : low ? 'online' : 'up ' + dur(f.uptime_sec);
    return tile(a, { ...look,
      sub: low ? html`${subLine(`agent ${a.core_version} · lowest allowed ${a.min_agent}`)}${subLine('upgrade only, no data shown')}` : subLine(os, os),
      addr: low ? '' : ipLabel(f), right: wait ? '' : html`${a.maint ? '' : healthBadges(a)}${verPill(a)}`,
      up: wait ? '' : html`<span title="${low ? '' : lastReboot(a)}">${icon('clock')}${upText}</span>`,
      checked: a.busy ? html`<span class="spin"></span><span>${a.busy} job${a.busy > 1 ? 's' : ''}</span>` : wait ? '' : a.online ? checkedShort(a.updates?.checked_at, Math.max(a.last_seen || 0, a.checks?.last_check || 0)) : when(a.last_seen, 'seen ') });
  }
  function section(g, agents, showHead, dragOnly = false) {
    const list = agents.filter(matches);
    if (dragOnly) {
      return html`<section class="gsec dragonly" data-gid=""><div class="ghead"><span class="gname">Ungrouped</span></div>
        <div class="gbody" data-gid=""><div class="gempty">Drop here to take a device out of its group</div></div></section>`;
    }
    if (filtering() && !list.length) return '';
    const folded = st.folded.has(g.id);
    const active = agents.filter((a) => a.status !== 'pending' && !a.can_be_off);
    const upd = active.reduce((s, a) => s + (a.updates?.total || 0), 0);
    const sec = active.reduce((s, a) => s + (a.updates?.security || 0), 0);
    const off = active.filter(isDown).length;
    const unr = active.filter((a) => a.unreach && !a.maint).length;
    const selectable = list.filter(canPick);
    const allSel = selectable.length && selectable.every((a) => st.sel.has(a.id));
    const head = showHead ? html`
      <div class="ghead" data-gid="${g.id}" ${g.id && arranging() ? raw('data-drag="group" draggable="true"') : ''}>
        <button class="btn ghost sm iconbtn fold ${folded ? 'shut' : ''}" data-act="fold" data-gid="${g.id}" title="${folded ? 'Unfold' : 'Fold'}">${icon('chev')}</button>
        ${g.id && arranging() ? html`<span class="grip" title="Drag to reorder groups">${icon('grip')}</span>` : ''}
        <span class="gname">${g.name}</span>
        <span class="gsum">${agents.length} device${agents.length === 1 ? '' : 's'}${upd ? html` · <b class="c-amber">${upd} update${upd === 1 ? '' : 's'}</b>` : ''}${sec ? html` · <b class="c-red">${sec} security</b>` : ''}${off ? html` · <b class="c-red">${off} offline</b>` : ''}${unr ? html` · <b class="c-unr">${unr} unreachable</b>` : ''}</span>
        <span class="spacer"></span>
        ${arranging() && agents.length > 1 ? html`<button type="button" class="btn ghost sm" data-act="g-sort" data-gid="${g.id}" title="Sort the devices in ${g.name} by name">Sort A-Z</button>` : ''}
        ${selectable.length ? html`<button type="button" class="btn ghost sm gsel" data-act="sel-group" data-gid="${g.id}" data-on="${allSel ? '' : '1'}" title="${allSel ? 'Deselect' : 'Select'} the devices in this group">${allSel ? 'Deselect' : 'Select all'}</button>` : ''}
      </div>` : '';
    const body = folded ? '' : list.length
      ? html`<div class="cards">${list.map(card)}</div>`
      : html`<div class="gempty">${g.id ? (arranging() ? 'Empty group. Drag devices here.' : 'Empty group') : 'No ungrouped devices'}</div>`;
    return html`<section class="gsec" data-gid="${g.id}">${head}<div class="gbody" data-gid="${g.id}">${body}</div></section>`;
  }
  function render() {
    const d = st.data;
    if (!d || st.drag) return;
    remember();
    const mu = $('#d-mupd'), M = d.master_update;
    if (mu) mu.textContent = M ? `Update available: ${M.version}${M.test ? ' (test build)' : ''}` : '';
    const ab = $('#d-arrange');
    if (ab) setHTML(ab, st.arrange
      ? html`<button class="btn primary" data-act="arrange" title="Lock the layout again">${icon('unlock')} Lock layout</button>`
      : html`<button class="btn" data-act="arrange" title="Unlock the layout to drag devices and groups into another order or group">${icon('lock')} Unlock layout</button>`);
    setHTML($('#d-arrange-note'), arranging() ? html`<div class="notice blue">Layout unlocked: drag a device card to change its order or group, or a group header to reorder the groups. Lock the layout when done.</div>` : '');
    const A = d.agents;
    const pending = A.filter((a) => a.status === 'pending').length;
    setPending(pending);
    setTips(d.via_tips);
    setHTML($('#d-pend'), pending && canChange() ? html`<div class="notice row"><span><b>${pending} device${pending === 1 ? ' is' : 's are'} waiting for approval.</b> ${pending === 1 ? 'It receives' : 'They receive'} no commands until approved.</span><span class="spacer"></span>
      <button class="btn primary sm" data-act="review">${icon('check')} Review</button></div>` : '');
    setHTML($('#d-stats'), healthBar(d));
    const D = [...A, ...d.vdev].sort((x, y) => (x.order ?? 0) - (y.order ?? 0));
    setHTML($('#d-chips'), filterChips(D, st.filter, (a, f) => agentMatches(a, f, st.q, d.groups, st.type)));
    setHTML($('#d-type'), typeTabs(st.type));
    if (!D.length) {
      setHTML($('#d-cards'), html`<div class="panel empty"><div class="big">🛰️</div><div>No devices yet.</div>${ifChange(html`<div style="margin-top:14px"><a class="btn primary" href="#/devices/list/add">${icon('plus')} Add your first device</a></div>`)}</div>`);
    } else {
      const groups = d.groups;
      const showHead = groups.length > 0;
      const secs = [...groups, { id: '', name: 'Ungrouped' }].map((g) => {
        const members = D.filter((a) => (a.group_id || '') === g.id || (g.id === '' && !groups.some((x) => x.id === a.group_id)));
        if (!g.id && showHead && !members.length) return section(g, members, showHead, true);
        return section(g, members, showHead);
      });
      const any = D.some(matches);
      setHTML($('#d-cards'), any ? secs : html`<div class="panel empty">No devices match this filter.</div>`);
    }
    for (const id of [...st.sel]) if (!A.some((a) => a.id === id && canPick(a))) st.sel.delete(id);
    const n = st.sel.size;
    setHTML($('#d-selhint'), A.some(canPick) && !arranging() ? html`<div class="dim small selhint">${touchUI ? 'Press and hold a tile to select it.' : 'Ctrl+click tiles to select several; Shift+click for a range.'}</div>` : '');
    setHTML($('#d-bulk'), n ? html`<div class="bulkbar"><b>${n}</b> selected<span class="spacer"></span>
      <button class="btn sm" data-act="bulk-check">${icon('refresh')} Check selected</button>
      <button class="btn warn sm" data-act="bulk-upgrade">${icon('zap')} Upgrade all packages</button>
      <button class="btn ghost sm" data-act="bulk-clear">Clear</button></div>` : '');
  }

  function pick(id) {
    st.sel.has(id) ? st.sel.delete(id) : st.sel.add(id);
    st.anchor = id;
    render();
  }
  function pickRange(card) {
    const body = card.closest('.gbody');
    const ids = [...body.querySelectorAll('.card[data-pick]')].map((c) => c.dataset.id);
    const to = ids.indexOf(card.dataset.id), from = ids.indexOf(st.anchor);
    if (from < 0) return pick(card.dataset.id);
    ids.slice(Math.min(from, to), Math.max(from, to) + 1).forEach((id) => st.sel.add(id));
    render();
  }
  function clearMarks() { document.querySelectorAll('.drop-before,.drop-after,.drop-into').forEach((e) => e.classList.remove('drop-before', 'drop-after', 'drop-into')); }
  function dropTarget(e) {
    if (st.drag.type === 'agent') {
      const c = e.target.closest('.card[data-id]');
      if (c && c.dataset.id === st.drag.id) return null;
      if (c) {
        for (const l of layoutOf(st.data).values()) {
          const from = l.indexOf(st.drag.id), to = l.indexOf(c.dataset.id);
          if (from >= 0 && to >= 0) return { el: c, kind: 'card', id: c.dataset.id, after: from < to };
        }
        const b = c.getBoundingClientRect();
        return { el: c, kind: 'card', id: c.dataset.id, after: e.clientX > b.left + b.width / 2 };
      }
      const g = e.target.closest('.gsec');
      if (g) return { el: g, kind: 'group', gid: g.dataset.gid };
    } else {
      const g = e.target.closest('.gsec');
      if (g && g.dataset.gid && g.dataset.gid !== st.drag.id) {
        const b = g.getBoundingClientRect();
        return { el: g, kind: 'gsec', gid: g.dataset.gid, after: e.clientY > b.top + b.height / 2 };
      }
    }
    return null;
  }
  function onDragStart(e) {
    const src = e.target.closest('[data-drag]');
    if (!src) return;
    st.drag = src.dataset.drag === 'group' ? { type: 'group', id: src.dataset.gid } : { type: 'agent', id: src.dataset.id };
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', st.drag.id);
    (src.closest('.gsec') && st.drag.type === 'group' ? src.closest('.gsec') : src).classList.add('dragging');
    if (st.drag.type === 'agent') $('#d-cards').classList.add('dnd');
  }
  function onDragOver(e) {
    if (!st.drag) return;
    const t = dropTarget(e);
    clearMarks();
    if (!t) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    t.el.classList.add(t.kind === 'group' ? 'drop-into' : t.after ? 'drop-after' : 'drop-before');
  }
  async function onDrop(e) {
    if (!st.drag) return;
    const t = dropTarget(e);
    const drag = st.drag;
    e.preventDefault();
    clearMarks();
    $('#d-cards').classList.remove('dnd');
    if (!t) return;
    const d = st.data;
    const lists = layoutOf(d);
    let order = d.groups.map((g) => g.id);
    if (drag.type === 'agent') {
      for (const l of lists.values()) { const i = l.indexOf(drag.id); if (i >= 0) l.splice(i, 1); }
      if (t.kind === 'card') {
        const ta = [...d.agents, ...d.vdev].find((a) => a.id === t.id);
        const l = lists.get(ta.group_id) || lists.get('');
        const i = l.indexOf(t.id);
        l.splice(t.after ? i + 1 : i, 0, drag.id);
      } else {
        (lists.get(t.gid) || lists.get('')).push(drag.id);
      }
      for (const [gid, l] of lists) l.forEach((id, i) => { const a = [...d.agents, ...d.vdev].find((x) => x.id === id); a.group_id = gid; a.order = i; });
      const pos = new Map(); [...lists.values()].flat().forEach((id, i) => pos.set(id, i));
      d.agents.sort((a, b) => pos.get(a.id) - pos.get(b.id));
    } else {
      order = order.filter((id) => id !== drag.id);
      const i = order.indexOf(t.gid);
      order.splice(t.after ? i + 1 : i, 0, drag.id);
      d.groups.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
    }
    st.drag = null;
    render();
    try { await saveLayout(order, lists); } catch (err) { fail(err); }
    view?.refresh?.();
  }
  function onDragEnd() { st.drag = null; clearMarks(); $('#d-cards').classList.remove('dnd'); document.querySelectorAll('.dragging').forEach((e) => e.classList.remove('dragging')); render(); }

  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`
        ${subTabs('devices', 'cards')}<div class="page-head"><div><h1>Cards</h1><div class="sub">Overview with detailed cards per device</div></div><span class="spacer"></span>
          ${ifChange(html`<div><div class="row headbtns"><span id="d-arrange"></span><button class="btn" data-act="check-all">${icon('refresh')} Check now</button><button class="btn primary" data-act="add">${icon('plus')} Add device</button></div>
            <div id="d-mupd" class="c-red small" style="text-align:right;margin-top:6px;font-weight:600"></div></div>`)}</div>
        <div id="d-notice"></div><div id="d-pend"></div><div id="d-arrange-note"></div>
        <div id="d-stats"></div>
        <div class="toolbar"><input type="search" class="search" id="d-q" placeholder="Search name, OS, IP, group…"><div class="chips" id="d-chips"></div><div class="tabs typetabs" id="d-type"></div></div>
        <div id="d-selhint"></div>
        <div id="d-cards"></div>
        <div id="d-bulk"></div>`);
      $('#d-q').value = st.q;
      $('#d-q').addEventListener('input', (e) => { st.q = e.target.value; render(); });
      const c = $('#d-cards');
      c.addEventListener('dragstart', onDragStart);
      c.addEventListener('dragover', onDragOver);
      c.addEventListener('drop', onDrop);
      c.addEventListener('dragend', onDragEnd);
      // Ctrl/Shift+click selects: keep the browser from selecting text instead.
      c.addEventListener('mousedown', (e) => { if (e.ctrlKey || e.metaKey || e.shiftKey) { if (e.target.closest('.card[data-pick]')) e.preventDefault(); } });
      c.addEventListener('pointerdown', (e) => {
        if (e.pointerType !== 'touch') return;
        const card = e.target.closest('.card[data-pick]');
        if (!card) return;
        clearTimeout(st.press);
        st.press = setTimeout(() => { st.pressed = card.dataset.id; pick(card.dataset.id); navigator.vibrate?.(20); }, 500);
      });
      for (const ev of ['pointerup', 'pointercancel', 'pointermove']) c.addEventListener(ev, (e) => { if (ev !== 'pointermove' || Math.abs(e.movementX) + Math.abs(e.movementY) > 4) clearTimeout(st.press); });
      c.addEventListener('contextmenu', (e) => { if (st.pressed) e.preventDefault(); });
      st.onKey = (e) => { if (e.key === 'Escape' && !modals.length && !menuEl && st.sel.size) { st.sel.clear(); render(); } };
      document.addEventListener('keydown', st.onKey);
      if (session.initial_password) setHTML($('#d-notice'), html`<div class="notice">You are using the generated initial password. <a href="#/account">Change it in My Account</a>.</div>`);
    },
    unmount() { document.removeEventListener('keydown', st.onKey); clearTimeout(st.press); },
    async refresh() { const d = await GET('overview'); d.groups ||= []; d.vdev = virtualDevs(d); if (!st.drag) { st.data = d; render(); } await adm.refreshTokens(); },
    acts: {
      add: () => adm.openAdd(),
      arrange: () => { st.arrange = !st.arrange; render(); },
      filter: (t) => { st.filter = t.dataset.f; render(); },
      show: (t) => { Object.assign(st, { filter: t.dataset.f, type: 'all', q: '' }); $('#d-q').value = ''; render(); },
      type: (t) => { st.type = t.dataset.t; render(); },
      fold: (t) => { const g = t.dataset.gid; st.folded.has(g) ? st.folded.delete(g) : st.folded.add(g); foldMem.save('cards', st.folded); render(); },
      'g-sort': async (t) => {
        const d = st.data, gid = t.dataset.gid;
        const all = [...d.agents, ...d.vdev], byId = new Map(all.map((a) => [a.id, a]));
        const before = layoutOf(d), order = d.groups.map((g) => g.id);
        const lists = new Map([...before].map(([k, l]) => [k, [...l]]));
        lists.get(gid).sort((x, y) => natCmp(byId.get(x).name, byId.get(y).name));
        const apply = async (ls) => {
          for (const [g, l] of ls) l.forEach((id, i) => { const a = byId.get(id); if (a) { a.group_id = g; a.order = i; } });
          render();
          await saveLayout(order, ls);
          view?.refresh?.();
        };
        await apply(lists);
        const name = gid ? d.groups.find((g) => g.id === gid)?.name : 'Ungrouped';
        toast(`${name} sorted A-Z`, 'ok', false, { label: 'Undo', run: () => apply(before) });
      },
      'open-agent': (t, e) => {
        const id = t.dataset.id;
        if (st.pressed) { st.pressed = null; return; }
        if (e.ctrlKey || e.metaKey) { if (t.dataset.pick) pick(id); return; }
        if (e.shiftKey) { if (t.dataset.pick) pickRange(t); return; }
        if (st.sel.size) { st.sel.clear(); st.anchor = null; render(); return; }
        location.hash = '#/device/' + id;
      },
      'sel-group': (t) => {
        const gid = t.dataset.gid;
        const ids = st.data.agents.filter((a) => (a.group_id || '') === gid && canPick(a) && matches(a)).map((a) => a.id);
        ids.forEach((id) => (t.dataset.on ? st.sel.add(id) : st.sel.delete(id)));
        render();
      },
      approve: (t) => approveModal(st.data.agents.find((a) => a.id === t.dataset.id), st.data.groups),
      review: () => {
        const pend = st.data.agents.filter((a) => a.status === 'pending');
        if (pend.length === 1) approveModal(pend[0], st.data.groups);
        else location.hash = '#/devices/list';
      },
      'bulk-clear': () => { st.sel.clear(); render(); },
      'bulk-check': () => runAction([...st.sel].filter((id) => hasUpdates(st.data.agents.find((a) => a.id === id))), 'updates', 'check', {}, { open: false }),
      'bulk-upgrade': async () => {
        const names = st.data.agents.filter((a) => st.sel.has(a.id)).map((a) => a.name);
        if (await confirmBox('Upgrade all packages?', `This runs a full package upgrade on ${nOf(names.length, 'device')}: ${names.join(', ')}.`, { okText: 'Upgrade all', danger: true })) {
          await runAction([...st.sel], 'updates', 'upgrade_all', {}, { open: false });
          st.sel.clear();
        }
      },
      'check-all': () => {
        const ids = st.data.agents.filter((a) => a.status === 'active' && a.online && hasUpdates(a)).map((a) => a.id);
        if (!ids.length) return toast('No online devices with the update function', 'err');
        return runAction(ids, 'updates', 'check', {}, { open: false });
      },
      'agent-update': async (t) => {
        const a = st.data.agents.find((x) => x.id === t.dataset.id);
        if (!(await confirmBox(`Update the agent on ${a.name}?`, `Agent ${a.core_version} is older than the lowest allowed version ${a.min_agent}. It is updated to ${a.core_latest}; afterwards the device reports normally again.`, { okText: 'Update agent' }))) return;
        let res;
        try { res = await POST(`agents/${a.id}/core`, {}); }
        catch (e) { throw new Error(`${a.name}: agent update not requested: ${e.message || e}`); }
        if (res.job) openJob(res.job); else toast('Update requested. Waiting for device to come online.', 'ok');
        view.refresh();
      },
    },
  };
}

function lastReboot(a) {
  const up = a.facts?.uptime_sec;
  if (!up || !a.last_seen) return '';
  return `Last reboot: ${fmtDate(a.last_seen - up)}${a.online ? '' : ' (as last reported)'}`;
}
const clipText = (s, n) => (s && s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);
const osShort = (f) => (f.os_id && f.os_version ? f.os_id.charAt(0).toUpperCase() + f.os_id.slice(1) + ' ' + f.os_version : osLabel(f));

function DeviceList([, cmd]) {
  lastDashSub = 'list';
  const st = { filter: 'all', type: 'all', q: '', data: null, sort: 'name', dir: 1, ...listMem.devices, tokens: [], probes: null, addType: 'agent', lastCmd: null, addM: null,
    open: new Set(), det: new Map(), hid: foldMem.get('list') };
  const adm = deviceAdmin(st);
  let first = true;
  const byText = (x, y) => String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: 'base' });
  const statusText = (a) => (a.upstream ? { ok: 'online', partial: 'partly online', down: 'offline' }[a.upstream.state] || 'waiting'
    : isVirtual(a) ? (a.unreach ? 'unreachable' : '') : a.maint ? 'maintenance' : a.unreach ? 'unreachable' : isOff(a) ? 'off' : a.can_be_off && a.dev_state ? 'online' : isLocal(a) ? (probeOut(a) ? 'unknown' : !a.local.checked ? 'waiting' : a.local.up ? (a.local.svc_down ? `${a.local.svc_down} service${a.local.svc_down === 1 ? '' : 's'} down` : 'online') : 'down')
    : a.status === 'pending' ? 'pending' : a.below_min ? 'update required' : !a.online ? 'offline' : agentChecksDown(a) ? checksDownShort(agentChecksDown(a)) : a.status === 'report_only' ? (a.report_locked ? 'report locked' : 'report only') : 'online');
  const lastTs = (a) => (a.upstream ? upLast(a.upstream) : isLocal(a) ? a.local.last_check || 0 : a.online ? a.updates?.checked_at || 0 : a.last_seen || 0);
  const COLS = [
    ['status', '●', (a) => statusText(a), 'dotcol'],
    ['name', 'Name', (a) => a.name, ''],
    ['state', 'State', (a) => { const ds = a.dev_state; return ds ? STATE_RANK[ds.s] : -1; }, ''],
    ['ip', 'IP', (a) => firstIP(a.facts.ips), 'opt'],
    ['os', 'OS', (a) => (isVirtual(a) ? '~virtual' : isLocal(a) ? '~local' : osShort(a.facts)), 'opt'],
    ['stats', 'Stats', (a) => (isLocal(a) || isVirtual(a) ? -1 : (a.checks?.stats || []).reduce((n, x) => n + (x.s === 'down' ? 10 : 1), 0)), 'opt statcol'],
    ['updates', 'Updates', (a) => a.updates?.total ?? -1, 'num'],
    ['cve', 'CVE', (a) => a.vulns?.badge ?? -1, 'num'],
    ['reboot', 'Reboot', (a) => (a.updates?.reboot_required ? 1 : 0), ''],
    ['agent', 'Agent', (a) => a.core_version || '', 'opt'],
    ['last', 'Checked', lastTs, ''],
  ];
  function cmp(x, y) {
    const col = COLS.find((c) => c[0] === st.sort) || COLS[1];
    const vx = col[2](x), vy = col[2](y);
    const c = typeof vx === 'number' ? vx - vy : byText(vx, vy);
    return st.dir * (c || byText(x.name, y.name));
  }
  function last(a) {
    if (a.maint) return html`<span class="c-blue">maintenance</span><span class="dim">, ${maintUntil(a.maint)}</span>`;
    if (a.unreach) return html`<span class="c-unr">unreachable</span><span class="dim">, behind ${a.unreach.name}</span>`;
    if (a.upstream) return upLast(a.upstream) ? when(upLast(a.upstream)) : html`<span class="dim">waiting for the first ping</span>`;
    if (isVirtual(a)) return html`<span class="dim">—</span>`;
    if (isOff(a)) return html`<span class="muted">off</span><span class="dim">, seen ${when(isLocal(a) ? a.local.last_up : a.last_seen)}</span>`;
    if (isLocal(a)) {
      const L = a.local, p = probeOut(a);
      if (p) return html`<span class="dim">${unknownText(p)}</span>`;
      if (!L.last_check) return html`<span class="dim">waiting for first check</span>`;
      return L.checked && !L.up ? html`<span class="c-red">down</span><span class="dim">, checked ${when(L.last_check)}</span>` : when(L.last_check);
    }
    if (a.status === 'pending') return html`<span class="dim">enrolled ${when(a.enrolled_at)}</span>`;
    if (a.below_min) return html`<span class="dim">seen ${when(a.last_seen)}</span>`;
    if (!a.online) return html`<span class="c-red">offline</span><span class="dim">, seen ${when(a.last_seen)}</span>`;
    return a.updates?.checked_at ? when(a.updates.checked_at) : html`<span class="dim">waiting for first check</span>`;
  }
  const foldable = (a) => {
    if (a.status === 'pending' || a.upstream) return false;
    if (isVirtual(a)) return !!a.checks?.services?.length;
    const L = chk(a);
    return !!L && (!!L.ping_info || L.svc_total + L.svc_paused > 0);
  };
  const groupDot = (all) => {
    let w = -1;
    for (const a of all) {
      if (a.upstream) continue;
      const ds = a.maint || a.unreach ? null : a.dev_state;
      const k = a.unreach ? 2 : a.maint ? 1 : !ds || ds.s === 'off' ? -1 : ds.s === 'ok' ? 0 : ds.s === 'att' ? 3 : 4;
      w = Math.max(w, k);
    }
    return ['on', 'maint', 'unr', 'att', 'off'][w] || '';
  };
  async function foldList(list) {
    if (list.length && list.every((a) => st.open.has(a.id))) { for (const a of list) st.open.delete(a.id); return render(); }
    for (const a of list) st.open.add(a.id);
    render();
    const need = list.filter((a) => !isVirtual(a) && !st.det.has(a.id)).map((a) => a.id);
    if (need.length) { await foldLoad(need); render(); }
  }
  const foldChecks = (a) => (isVirtual(a) ? a.checks : st.det.get(a.id));
  async function foldLoad(ids) {
    const A = st.data?.agents || [];
    await Promise.all(ids.filter((id) => A.some((a) => a.id === id)).map((id) => GET(`agents/${id}`)
      .then((r) => st.det.set(id, chk(r.agent) || { services: [] }))
      .catch((e) => st.det.set(id, { err: e.message || String(e) }))));
  }
  function foldRows(a) {
    const L = foldChecks(a), n = COLS.length - 1;
    const line = (state, name, type, checked, err) => html`<tr class="foldrow" data-act="fold-go" data-id="${a.id}" title="Open the Services tab of ${a.name}"><td></td><td colspan="${n}"><div class="foldline">
      <span>${state}</span><b>${name}</b><span class="dim small mono">${type}</span><span class="small nowrap">${checked}</span><span class="c-red small" title="${err || ''}">${err || ''}</span></div></td></tr>`;
    if (!L) return html`<tr class="foldrow"><td></td><td colspan="${n}" class="dim small">loading…</td></tr>`;
    if (L.err) return html`<tr class="foldrow"><td></td><td colspan="${n}" class="c-red small">${L.err}</td></tr>`;
    const P = L.ping_info, svcs = L.services || [];
    const off = (s) => s.paused || (s.up && !s.fails);
    return html`${P ? line(pingState(P), 'Ping', 'ICMP', P.last_check ? when(P.last_check) : html`<span class="dim">waiting</span>`, P.mode !== 'paused' && !(P.up && !P.fails) ? P.last_error : '') : ''}
      ${svcs.map((s) => line(svcState(s), s.name, `${svcProto(s)}${svcTarget(s)}`, s.last_check ? when(s.last_check) : html`<span class="dim">${s.method === 'push' ? 'waiting for the first push' : 'waiting'}</span>`, off(s) ? '' : s.last_error))}
      ${!P && !svcs.length ? html`<tr class="foldrow"><td></td><td colspan="${n}" class="dim small">No services</td></tr>` : ''}`;
  }
  function row(a) {
    const u = a.updates, f = a.facts, can = foldable(a), open = can && st.open.has(a.id);
    return html`<tr>
      <td class="nowrap" title="${statusText(a)}${a.below_min ? ` (agent ${a.core_version}, lowest allowed ${a.min_agent})` : ''}">${agentDot(a)}${statusText(a) === 'online' || statusText(a) === '' ? '' : html` <span class="small ${a.maint ? 'c-blue' : a.unreach ? 'c-unr' : statusText(a) === 'unknown' || isOff(a) ? 'dim' : a.status === 'pending' || a.status === 'report_only' || a.below_min || statusText(a) === 'waiting' || statusText(a) === 'partly online' || / (service|check)s? down/.test(statusText(a)) ? 'c-amber' : 'c-red'}">${statusText(a)}</span>`}</td>
      <td class="nowrap">${can ? html`<button type="button" class="foldbtn ${open ? 'open' : ''}" data-act="fold" data-id="${a.id}" title="${open ? 'Hide' : 'Show'} its services">${icon('chev')}</button>` : html`<span class="foldsp"></span>`}<a href="${a.upstream ? '#/settings/upstream' : `#/device/${a.id}`}"><b>${a.name}</b></a>${roleIcons(a)}${a.ip_conflicts?.length ? html` <span class="badge sec xs" title="${a.ip_conflicts.map((c) => `IP ${c.ip} is also used by ${c.name}`).join('\n')}">IP also used</span>` : ''}</td>
      <td class="nowrap">${isVirtual(a) ? html`<span class="dim">—</span>` : stateBadge(a.dev_state)}</td>
      <td class="opt small nowrap">${isVirtual(a) ? html`<span class="dim">—</span>` : (f.ips || []).length ? ipLabel(f) : ''}${a.local?.resolved ? html` <span class="dim" title="The address the last check went to">→ ${a.local.resolved}</span>` : ''}</td>
      <td class="opt nowrap" title="${a.below_min || isLocal(a) || isVirtual(a) ? '' : osLabel(f)}">${a.upstream ? html`<span class="dim" title="The internet connection, pinged by the master (Settings → Upstream)">upstream</span>` : isVirtual(a) ? html`<span class="dim" title="Virtual device: not checked">virtual</span>` : isLocal(a) ? html`<span class="dim" title="Monitored by the master with a ping; no agent">agentless</span>` : a.below_min ? html`<span class="dim">—</span>` : clipText(osShort(f), 14)}</td>
      <td class="opt nowrap statcol">${isVirtual(a) ? html`<span class="dim">—</span>` : statLetters(a)}</td>
      <td class="num"><b class="${u?.security ? 'c-red' : u?.total ? 'c-amber' : 'dim'}">${u ? u.total : '—'}</b></td>
      <td class="num">${!a.vulns ? html`<span class="dim">—</span>` : a.vulns.badge ? html`<b class="c-red" title="${CVE_RED}">${a.vulns.badge}</b>` : html`<span class="dim">0</span>`}</td>
      <td>${!u ? html`<span class="dim">—</span>` : u.reboot_required ? html`<span class="badge reboot xs">required</span>` : html`<span class="badge ok xs">no</span>`}</td>
      <td class="opt mono small">${isLocal(a) || isVirtual(a) ? html`<span class="dim">none</span>` : html`<span class="${!a.core_version ? 'dim' : a.core_is_latest ? 'c-green' : 'c-amber'}" title="${a.core_is_latest ? 'latest agent' : a.core_latest ? 'latest is ' + a.core_latest : ''}">${a.core_version || '—'}</span>`}</td>
      <td class="small nowrap">${last(a)}</td></tr>${open ? foldRows(a) : ''}`;
  }
  function render() {
    const d = st.data;
    if (!d) return;
    listMem.devices = { filter: st.filter, type: st.type, q: st.q, sort: st.sort, dir: st.dir };
    adm.render();
    const A = [...d.agents, ...d.vdev];
    setHTML($('#l-chips'), filterChips(A, st.filter, (a, f) => agentMatches(a, f, st.q, d.groups, st.type)));
    setHTML($('#l-type'), typeTabs(st.type));
    const shown = A.filter((a) => agentMatches(a, st.filter, st.q, d.groups, st.type));
    const groups = d.groups;
    const known = new Set(groups.map((g) => g.id));
    const inSec = (key) => (a) => (key === '' ? !known.has(a.group_id) : a.group_id === key);
    const hidden = (key) => groups.length > 0 && st.hid.has(key);
    const secs = [...groups.map((g) => [g.name, g.id]), ['Ungrouped', '']]
      .map(([name, key]) => [name, shown.filter(inSec(key)), key, A.filter(inSec(key))])
      .filter(([, list]) => list.length);
    st.grpShown = new Map(secs.map(([, list, key]) => [key, hidden(key) ? [] : list.filter(foldable)]));
    st.shown = [...st.grpShown.values()].flat();
    const fb = $('#l-fold');
    if (fb) {
      fb.disabled = !st.shown.length;
      fb.title = st.shown.length ? 'Show or hide the services of every device in the list' : 'Nothing to open in this list';
      fb.textContent = st.shown.length && st.shown.every((a) => st.open.has(a.id)) ? 'Close all' : 'Open all';
    }
    if (!A.length) return setHTML($('#l-table'), html`<div class="panel empty"><div class="big">🛰️</div><div>No devices yet.</div>${ifChange(html`<div style="margin-top:14px"><button class="btn primary" data-act="add">${icon('plus')} Add your first device</button></div>`)}</div>`);
    if (!shown.length) return setHTML($('#l-table'), html`<div class="panel empty">No devices match this filter.</div>`);
    const grpHead = (name, list, key, all) => {
      const fl = st.grpShown.get(key), open = fl.length && fl.every((a) => st.open.has(a.id)), dot = groupDot(all), hid = hidden(key);
      const gi = groups.findIndex((g) => g.id === key);
      const mv = (dir, sym, on) => html`<button type="button" class="btn ghost sm iconbtn grpmove" data-act="grp-move" data-g="${key}" data-dir="${dir}" title="Move ${name} ${dir < 0 ? 'up' : 'down'}" ${on ? '' : raw('disabled style="visibility:hidden"')}>${sym}</button>`;
      const arrows = key && canChange() && groups.length > 1 ? html`<span class="grpmoves">${mv(-1, '▲', gi > 0)}${mv(1, '▼', gi < groups.length - 1)}</span>` : '';
      return html`<tr class="grow"><td colspan="2"><button type="button" class="grpbtn ${hid ? '' : 'open'}" data-act="grp-hide" data-g="${key}" title="${hid ? 'Show' : 'Hide'} the devices in ${name}">${icon('chev')}</button>${name} <span class="dim small">${list.length}</span>${arrows}</td>
        <td>${dot ? html`<span class="dot ${dot}"></span>` : ''}</td>
        <td colspan="${COLS.length - 3}" class="grpacts">${fl.length ? html`<button type="button" class="btn sm" data-act="fold-grp" data-g="${key}" title="${open ? 'Hide' : 'Show'} the services of the devices in ${name}">${open ? 'Hide services' : 'Show services'}</button>` : ''}</td></tr>`;
    };
    const head = COLS.map(([k, t, , cls]) => html`<th class="${cls} sortable ${st.sort === k ? 'on' : ''}" data-act="sort" data-k="${k}" title="Sort by ${k === 'status' ? 'status' : t.toLowerCase()}">${t}${st.sort === k ? (st.dir > 0 ? ' ▲' : ' ▼') : ''}</th>`);
    setHTML($('#l-table'), html`<div class="panel scrollx"><table class="tbl syslist devlist"><thead><tr>${head}</tr></thead>
      ${secs.map(([name, list, key, all]) => html`<tbody>${groups.length ? grpHead(name, list, key, all) : ''}
        ${groups.length && hidden(key) ? '' : [...list].sort(cmp).map(row)}</tbody>`)}</table></div>`);
  }
  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('devices', 'list')}<div class="page-head"><div><h1>List</h1><div class="sub">All devices at a glance${canChange() ? '; add and approve them here' : ''}</div></div><span class="spacer"></span>
          ${ifChange(html`<button class="btn primary" data-act="add">${icon('plus')} Add device</button>`)}</div>
        <div id="l-stats"></div>
        <div id="l-pend"></div>
        <div class="toolbar"><input type="search" class="search" id="l-q" placeholder="Search name, OS, IP, group…"><div class="chips" id="l-chips"></div><div class="tabs typetabs" id="l-type"></div>
          <button class="btn sm" id="l-fold" data-act="fold-all" disabled>Open all</button></div>
        <div id="l-table"></div>`);
      $('#l-q').value = st.q;
      $('#l-q').addEventListener('input', (e) => { st.q = e.target.value; render(); });
    },
    async refresh() {
      const d = await GET('overview');
      d.groups ||= []; d.vdev = virtualDevs(d, true); st.data = d;
      if (st.open.size) await foldLoad([...st.open]);
      setHTML($('#l-stats'), healthBar(d));
      render();
      await adm.refreshTokens();
      if (first) {
        first = false;
        if (cmd === 'add') {
          history.replaceState(null, '', location.pathname + location.search + '#/devices/list');
          routedHash = location.hash;
          if (canChange()) await adm.openAdd();
        }
      }
    },
    acts: {
      ...adm.acts,
      add: () => adm.openAdd(),
      'open-agent': (t) => { location.hash = '#/device/' + t.dataset.id; },
      filter: (t) => { st.filter = t.dataset.f; render(); },
      show: (t) => { Object.assign(st, { filter: t.dataset.f, type: 'all', q: '' }); $('#l-q').value = ''; render(); },
      type: (t) => { st.type = t.dataset.t; render(); },
      fold: async (t) => {
        const id = t.dataset.id;
        if (st.open.has(id)) { st.open.delete(id); return render(); }
        st.open.add(id);
        render();
        if (!st.det.has(id)) { await foldLoad([id]); render(); }
      },
      'fold-all': () => foldList(st.shown || []),
      'fold-grp': (t) => foldList(st.grpShown?.get(t.dataset.g) || []),
      'grp-hide': (t) => { const g = t.dataset.g; if (!st.hid.delete(g)) st.hid.add(g); foldMem.save('list', st.hid); render(); },
      'grp-move': async (t) => {
        const d = st.data, i = d.groups.findIndex((g) => g.id === t.dataset.g), j = i + +t.dataset.dir;
        if (i < 0 || j < 0 || j >= d.groups.length) return;
        [d.groups[i], d.groups[j]] = [d.groups[j], d.groups[i]];
        render();
        await saveLayout(d.groups.map((g) => g.id), layoutOf(d));
        view?.refresh?.();
      },
      'fold-go': (t) => { location.hash = `#/device/${t.dataset.id}/services`; },
      sort: (t) => { const k = t.dataset.k; st.dir = st.sort === k ? -st.dir : 1; st.sort = k; render(); },
    },
  };
}

function MapPage() {
  lastDashSub = 'map';
  const W = 176, H = 40, ROW = 52, GAP = 112, PAD = 8;
  const st = { key: '', data: null, mode: 'network', lines: false, nodes: new Map(), view: null, size: null, hh: 0 };
  const byText = (x, y) => String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: 'base' });
  const VIEWS = [['network', 'Network'], ['monitor', 'Monitoring']];
  function health(a) {
    if (!a) return ['ok', 'the master'];
    if (isVirtual(a)) {
      if (a.special) {
        const u = st.data?.upstream || {}, txt = `${upWord[u.state] || 'waiting'}${u.total ? ` · ${u.answering} of ${u.total} answering` : ''}${u.rtt_us ? ` · ${fmtMs(u.rtt_us)}` : ''}`;
        return u.state === 'ok' ? ['ok', txt] : u.state === 'partial' ? ['part', txt] : u.state === 'down' ? ['bad', txt, true] : ['unk', 'waiting for the first ping'];
      }
      return a.unreach ? ['unr', unrText(a)] : ['virt', 'virtual device, not checked'];
    }
    if (a.maint) return ['unk', maintText(a.maint)];
    if (a.unreach) return ['unr', unrText(a)];
    if (isOff(a)) return ['unk', offText(a), true];
    if (a.can_be_off && a.dev_state) return ['ok', 'on'];
    if (isLocal(a)) {
      const L = a.local, p = probeOut(a);
      if (p) return ['unk', unknownText(p)];
      if (!L.checked) return ['unk', L.fails ? 'no answer yet' : 'waiting for the first check'];
      if (!L.up) return ['bad', `down for ${dur(now() - L.since)}`, true];
      if (L.svc_down) return ['bad', `${L.svc_down} of ${L.svc_total} service${L.svc_total === 1 ? '' : 's'} down`];
      return ['ok', `up for ${dur(now() - L.since)}`];
    }
    if (a.status === 'pending') return ['unk', 'pending approval'];
    if (!a.online) return ['bad', `offline since ${fmtDate(a.last_seen)}`, true];
    const x = agentChecksDown(a);
    if (x) return ['bad', `online · ${checksDownText(x)}${checksFailText(x) ? ` · ${checksFailText(x)}` : ''}`];
    return ['ok', a.status === 'report_only' ? (a.report_locked ? 'online (report locked)' : 'online (report only)') : 'online'];
  }
  const checker = (a) => (a ? (isLocal(a) ? a.local.probe : a.checks?.probe) || null : null);
  function tree(d, mode) {
    const net = mode !== 'monitor';
    const cloud = net && d.upstream?.enabled ? (d.virtuals || []).find((v) => v.special === 'upstream') || null : null;
    const A = [...d.agents, ...(net ? (d.virtuals || []).filter((v) => !v.special) : [])], groups = d.groups || [];
    const gi = (a) => { const i = groups.findIndex((g) => g.id === a.group_id); return i < 0 ? groups.length : i; };
    const rootA = A.find((a) => a.is_master && a.status !== 'pending' && !isLocal(a)) || null;
    const masterID = rootA ? rootA.id : 'root';
    const byID = new Map(A.map((a) => [a.id, a]));
    const aboveMaster = new Set();
    if (cloud) for (let x = rootA?.via && byID.get(rootA.via.id); x && !aboveMaster.has(x.id); x = x.via && byID.get(x.via.id)) aboveMaster.add(x.id);
    const kids = new Map();
    const add = (pid, id, a, remote) => { if (!kids.has(pid)) kids.set(pid, []); kids.get(pid).push({ id, a, remote }); };
    for (const a of A) {
      if (a === rootA) continue;
      let pid = aboveMaster.has(a.id) ? cloud.id : masterID, remote = false;
      if (mode === 'monitor') {
        const p = isLocal(a) ? a.local.probe : null;
        if (p && byID.has(p.id) && p.id !== masterID && !isLocal(byID.get(p.id))) { pid = p.id; remote = true; }
      } else if (a.via && (byID.has(a.via.id) || a.via.id === cloud?.id)) pid = a.via.id;
      add(pid, a.id, a, remote);
    }
    if (cloud) add(rootA?.via && (byID.has(rootA.via.id) || rootA.via.id === cloud.id) ? rootA.via.id : cloud.id, masterID, rootA, false);
    const nm = (k) => (k.a ? k.a.name : '');
    for (const l of kids.values()) l.sort((x, y) => (x.id === masterID) - (y.id === masterID) || (x.a ? gi(x.a) : 0) - (y.a ? gi(y.a) : 0) || byText(nm(x), nm(y)));
    const seen = new Set();
    const node = (id, a, remote, depth) => {
      seen.add(id);
      return { id, a, remote, depth, kids: (kids.get(id) || []).filter((k) => !seen.has(k.id)).map((k) => node(k.id, k.a, k.remote, depth + 1)) };
    };
    const root = cloud ? node(cloud.id, cloud, false, 0) : node(masterID, rootA, false, 0);
    // Anything left (a loop in old data): under the top.
    if (cloud && !seen.has(masterID)) root.kids.push(node(masterID, rootA, false, 1));
    for (const a of A) if (a !== rootA && !seen.has(a.id)) root.kids.push(node(a.id, a, false, 1));
    return root;
  }
  function place(root) {
    let row = 0;
    const top = isVirtual(root.a) ? 20 : 0, bottom = isVirtual(root.a) ? 22 : 0;
    const all = [];
    (function walk(n, parent) {
      n.parent = parent;
      n.x = PAD + n.depth * (W + GAP);
      if (!n.kids.length) { n.y = PAD + top + row * ROW; row++; }
      else { n.kids.forEach((k) => walk(k, n)); n.y = (n.kids[0].y + n.kids[n.kids.length - 1].y) / 2; }
      all.push(n);
    })(root, null);
    const depth = Math.max(...all.map((n) => n.depth));
    if (top && root.y < PAD + top) { const dy = PAD + top - root.y; all.forEach((n) => { n.y += dy; }); row += dy / ROW; }
    return { all, w: PAD * 2 + (depth + 1) * W + depth * GAP, h: PAD * 2 + top + bottom + Math.max(1, row) * ROW - (ROW - H) };
  }
  function lineState(n, k, mode) {
    const cut = mode !== 'monitor' && !!k.a?.unreach;
    const kh = health(k.a), nh = health(n.a), alive = (h) => ['ok', 'bad', 'part', 'virt'].includes(h[0]) && !h[2];
    return { cut, live: !cut && alive(kh) && alive(nh), bad: !cut && !!kh[2] && !(k.a && isOff(k.a)) };
  }
  function lines(all, mode) {
    const out = [];
    for (const n of all) {
      const x1 = n.x + W - (isVirtual(n.a) && n.a.special ? 20 : 0), y1 = n.y + H / 2;
      for (const k of n.kids) {
        const x2 = k.x, y2 = k.y + H / 2, mx = (x1 + x2) / 2;
        const s = lineState(n, k, mode), d = `M${x1} ${y1} C${mx} ${y1} ${mx} ${y2} ${x2} ${y2}`, tk = `t:${n.id}:${k.id}`;
        out.push(html`<path class="mapline ${k.remote ? 'remote' : ''} ${s.cut ? 'cut' : ''} ${s.bad ? 'bad' : ''}" data-k="${tk}" d="${d}"/>`);
        out.push(html`<path class="mappulse ${s.live ? 'live' : ''}" data-p="${tk}" d="${d}" pathLength="100" style="animation-delay:${(k.depth % 2) * 2.5}s"/>`);
        if (mode !== 'monitor' && n.a?.switch && k.a?.via_port && k.a.via?.id === n.id) {
          out.push(html`<text class="mapport" data-k="${tk}" x="${x1 + (x2 - x1) * 0.75}" y="${y1 + (y2 - y1) * 0.9 + 3.5}" text-anchor="middle">${clipText(k.a.via_port, 9)}<title>Port ${k.a.via_port}</title></text>`);
        }
        if (s.cut && !n.a?.unreach) {
          const cx = x1 + 16, cy = y1 + (y2 - y1) * 0.04;
          out.push(html`<path class="mapcut" data-k="${tk}" d="M${cx - 4} ${cy - 4} L${cx + 4} ${cy + 4} M${cx + 4} ${cy - 4} L${cx - 4} ${cy + 4}"/>`);
        }
      }
    }
    return out;
  }
  function checkLines(all) {
    const at = new Map(all.map((n) => [n.id, n]));
    const out = [];
    for (const n of all) {
      const p = checker(n.a), pn = p && at.get(p.id);
      if (!pn || pn === n) continue;
      const x1 = pn.x + W, y1 = pn.y + H / 2, x2 = n.x, y2 = n.y + H / 2, dx = Math.max(60, Math.abs(x2 - x1) / 2);
      out.push(html`<path class="mapline check" data-k="c:${pn.id}:${n.id}" d="M${x1} ${y1} C${x1 + dx} ${y1} ${x2 - dx} ${y2} ${x2} ${y2}"/>`);
    }
    return out;
  }
  let tips = { tips: [], ignored: 0 }, drawTips = null;
  function gotTips(d) {
    tips = d;
    const n = d.tips.filter((x) => x.kind === 'link').length;
    setTips(n);
    setHTML($('#map-tips'), d.tips.length || d.ignored ? html`<div class="notice small row" style="margin-bottom:12px">
      ${d.tips.length ? html`<span>${n ? html`Coremon found <b>${n} possible connection${n === 1 ? '' : 's'}</b> between your devices.` : 'Coremon noticed something about your network.'}</span><button class="btn sm" data-act="tips-open">Review</button>` : ''}
      ${d.ignored ? html`<span class="dim">${d.ignored} ignored</span><button class="btn ghost sm" data-act="tips-restore">Show again</button>` : ''}</div>` : '');
    drawTips?.();
  }
  function tipsModal() {
    const dev = (x) => html`<b>${x.name}</b>`;
    const send = (path, body) => async (t) => {
      t.disabled = true;
      try { await POST(path, body(t)); toast('Saved', 'ok'); } finally { await refresh(); }
    };
    const refresh = async () => { gotTips(await GET('via')); st.view = null; view.refresh().catch(() => {}); };
    const fresh = () => tips.tips.filter((x) => x.kind === 'link' && !x.now && !x.now_port).map((x) => x.key);
    const text = (x) => {
      if (x.kind === 'link') return html`${dev(x.device)} → ${dev(x.to)}${x.port ? `, port ${x.port}` : ''}<div class="dim small">${x.why}${x.now ? html` Now it is set to ${dev(x.now)}.` : x.now_port ? ` Now it is set to port ${x.now_port}.` : ''}${x.marks ? html` Accepting also marks ${dev(x.to)} as a switch.` : ''}</div>`;
      if (x.kind === 'switch') return html`${dev(x.device)} is not marked as a switch<div class="dim small">${x.why}</div>`;
      if (x.kind === 'ap') return html`${dev(x.device)} is not marked as an access point<div class="dim small">${x.why}</div>`;
      if (x.kind === 'new') return html`The switch ${dev(x)}${x.ips?.length ? html` (<span class="mono">${x.ips[0]}</span>)` : ''} is not in Coremon<div class="dim small">Heard by ${x.devices.slice(0, 5).map((d) => d.name).join(', ')}${x.devices.length > 5 ? ` and ${x.devices.length - 5} more` : ''}. Add it ${x.ips?.length ? 'with this address' : 'as a virtual device with this name'} to connect them.</div>`;
      return html`The switch of ${dev(x.device)} is not clear<div class="dim small">${x.why} Set it yourself on its device page.</div>`;
    };
    const m = openModal(html`<h3>Possible connections</h3><div id="tips"></div>
      <div class="actions"><span id="tips-all"></span><button class="btn primary" data-act="close">Close</button></div>`, {
      wide: true, onClose: () => { drawTips = null; }, acts: {
        accept: send('via/accept', (t) => ({ keys: [t.dataset.k] })),
        all: send('via/accept', () => ({ keys: fresh() })),
        ignore: send('via/ignore', (t) => ({ key: t.dataset.k })),
        close: () => closeModal(),
      },
    });
    const table = (l) => html`<div class="tblwrap"><table class="tbl"><tbody>${l.map((x) => html`<tr><td>${text(x)}</td>
        <td class="w1 nowrap" style="text-align:right">${x.kind === 'link' ? html`<button class="btn sm" data-act="accept" data-k="${x.key}">Accept</button> ` : x.kind === 'switch' ? html`<button class="btn sm" data-act="accept" data-k="${x.key}">Mark as switch</button> ` : x.kind === 'ap' ? html`<button class="btn sm" data-act="accept" data-k="${x.key}">Mark as access point</button> ` : ''}<button class="btn ghost sm" data-act="ignore" data-k="${x.key}">Ignore</button></td></tr>`)}</tbody></table></div>`;
    drawTips = () => {
      const links = tips.tips.filter((x) => x.kind === 'link'), other = tips.tips.filter((x) => x.kind !== 'link');
      setHTML($('#tips', m.el), html`${links.length ? table(links) : html`<div class="empty">No possible connections to review.</div>`}
        ${other.length ? html`<h4 style="margin:18px 0 8px">Also noticed</h4>${table(other)}` : ''}`);
      const n = fresh().length;
      setHTML($('#tips-all', m.el), n > 1 ? html`<button class="btn" data-act="all" title="Links you set yourself are not changed">Accept ${n} new links</button>` : '');
    };
    drawTips();
  }
  function tip(n) {
    const a = n.a, p = checker(a);
    return `${a ? a.name : 'Master'}: ${health(a)[1]}${a?.probe_on ? ' · can act as a remote probe' : ''}${p ? ` · checked by ${p.name}` : ''}${a?.via ? ` · connected via ${viaText(a)}` : ''}`;
  }
  const CLOUD = 'M30 58 A20 20 0 0 1 26 18 A26 26 0 0 1 72 -2 A32 32 0 0 1 128 6 A22 22 0 0 1 156 30 A16 16 0 0 1 150 58 Z';
  function cloudSub(u) {
    if (!u || u.state === 'wait') return 'waiting';
    if (u.state === 'down') return 'offline';
    return `${u.rtt_us ? fmtMs(u.rtt_us) : ''}${u.state === 'partial' ? ` · ${u.answering} of ${u.total}` : ''}`;
  }
  function cloudBox(n) {
    const [cls] = health(n.a);
    return html`<g class="mapcloud ${cls} ${canChange() ? 'click' : ''}" id="map-${n.id}" data-id="${n.id}" ${canChange() ? raw('data-act="open-up"') : ''} transform="translate(${n.x} ${n.y})">
      <title>${tip(n)}</title>
      <defs><clipPath id="cloudclip"><path d="${CLOUD}"/></clipPath>
        <linearGradient id="cloudfill" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="cl-s1"/><stop offset="1" class="cl-s2"/></linearGradient>
        <linearGradient id="cloudshine" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#fff" stop-opacity="0"/><stop offset="0.5" stop-color="#fff" stop-opacity="0.22"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></linearGradient></defs>
      <path class="cl-glow" d="${CLOUD}"/>
      <path class="cl-back" d="${CLOUD}" transform="translate(14 -9) scale(0.9)"/>
      <path class="cl-base" d="${CLOUD}"/><path class="cl-tint" d="${CLOUD}" fill="url(#cloudfill)"/>
      <g clip-path="url(#cloudclip)"><rect class="cl-shine" x="-70" y="-30" width="56" height="100" fill="url(#cloudshine)"/></g>
      <path class="cl-flash" d="${CLOUD}"/>
      <text class="cl-name" x="90" y="27" text-anchor="middle">${clipText(n.a.name, 16)}</text>
      <text class="cl-sub" id="cloudsub" x="90" y="44" text-anchor="middle">${cloudSub(st.data?.upstream)}</text></g>`;
  }
  const roles = (a) => ['switch', 'ap'].filter((k) => a?.[k]);
  const roleMarks = (a) => roles(a).map((k, i) => html`<g class="swmark" transform="translate(${W - 23 - 19 * i} 4) scale(0.66)">${raw(ICONS[k === 'ap' ? 'wifi' : k])}</g>`);
  function box(n, mode) {
    if (isVirtual(n.a) && n.a.special) return cloudBox(n);
    const a = n.a, [cls, , gone] = health(a), down = gone && !(a && isOff(a)), name = a ? a.name : 'Master';
    if (isVirtual(a)) {
      return html`<g class="mapbox virt click ${cls === 'unr' ? 'unr' : ''}" id="map-${n.id}" data-id="${n.id}" data-act="open" transform="translate(${n.x} ${n.y})">
        <title>${tip(n)}</title><rect width="${W}" height="${H}" rx="8"/><circle cx="16" cy="${H / 2}" r="4.5"/>
        <text x="30" y="${H / 2 - 2}">${clipText(name, 20 - 3 * roles(a).length)}</text><text class="ip" x="30" y="${H / 2 + 11}">virtual</text>${roleMarks(a)}</g>`;
    }
    const ip = a && !isLocal(a) ? devIP(a) : '';
    const p = mode !== 'monitor' ? checker(a) : null;
    return html`<g class="mapbox ${cls} ${down ? 'down' : ''} ${a?.maint ? 'maint' : ''} ${a ? 'click' : ''}" id="map-${n.id}" data-id="${n.id}" ${a ? raw(`data-act="open"`) : ''} transform="translate(${n.x} ${n.y})">
      <title>${tip(n)}</title><rect width="${W}" height="${H}" rx="8"/><circle cx="16" cy="${H / 2}" r="5"/>
      ${ip || p ? html`<text x="30" y="${H / 2 - 2}">${clipText(name, Math.min(p ? 16 : 20, 20 - 3 * roles(a).length))}</text>${ip ? html`<text class="ip" x="30" y="${H / 2 + 11}">${ip}</text>` : ''}`
        : html`<text x="30" y="${H / 2 + 4.5}">${clipText(name, 20 - 3 * roles(a).length)}</text>`}${roleMarks(a)}
      ${p ? html`<text class="tag" x="${W - 8}" y="${H / 2 + 11}" text-anchor="end">by ${clipText(p.name, 12)}</text>` : ''}
      ${mode === 'monitor' && a?.probe_on ? html`<circle class="probedot" cx="${W - 9}" cy="${H - 9}" r="3.5"/>` : ''}</g>`;
  }
  function focus(id) {
    const svg = $('#map svg');
    if (!svg) return;
    svg.querySelectorAll('.hl').forEach((e) => e.classList.remove('hl'));
    svg.classList.toggle('focus', !!id);
    if (!id) return;
    const n = st.nodes.get(id);
    if (!n) return;
    const keep = [`#map-${CSS.escape(id)}`];
    for (let x = n; x.parent; x = x.parent) keep.push(`#map-${CSS.escape(x.parent.id)}`, `[data-k="t:${x.parent.id}:${x.id}"]`);
    const p = checker(n.a);
    if (p) keep.push(`#map-${CSS.escape(p.id)}`, `[data-k="c:${p.id}:${id}"]`);
    for (const m of st.nodes.values()) if (checker(m.a)?.id === id) keep.push(`#map-${CSS.escape(m.id)}`, `[data-k="c:${id}:${m.id}"]`);
    svg.querySelectorAll(keep.join(',')).forEach((e) => e.classList.add('hl'));
  }
  function render() {
    const d = st.data;
    if (!d) return;
    const root = tree(d, st.mode);
    const { all, w, h } = place(root);
    // Network with remote probes in use: their lines can be switched on ('full').
    const probes = st.mode === 'network' && all.some((n) => checker(n.a));
    const mode = probes && st.lines ? 'full' : st.mode;
    setHTML($('#map-tabs'), VIEWS.map(([k, l]) => html`<button class="${st.mode === k ? 'on' : ''}" data-act="mode" data-m="${k}">${l}</button>`));
    setHTML($('#map-sw'), probes ? html`<label class="minisw" style="width:auto" title="Dotted lines from each remote probe to the devices it checks"><input type="checkbox" data-change="map-lines" ${st.lines ? 'checked' : ''}><span class="track"></span><span class="on">Remote probe lines</span><span class="off">Remote probe lines</span></label>` : '');
    st.nodes = new Map(all.map((n) => [n.id, n]));
    const key = mode + '|' + all.map((n) => `${n.id}@${n.x},${n.y}${n.remote ? 'r' : ''}${n.a?.unreach ? 'u' : ''}/${checker(n.a)?.id || ''}`).join('|') + '|' + all.map((n) => (n.a ? `${n.a.name}/${devIP(n.a)}/${roles(n.a).join('')}${n.a.via_port || ''}` : '')).join(',');
    if (key === st.key) {
      for (const n of all) {
        const g = document.getElementById('map-' + n.id);
        if (!g) continue;
        const [cls, , down] = health(n.a);
        g.classList.remove('ok', 'bad', 'unk', 'unr', 'down', 'maint', 'part');
        if (cls !== 'virt') g.classList.add(cls);
        if (isVirtual(n.a) && n.a.special) { const cs = document.getElementById('cloudsub'); if (cs) cs.textContent = cloudSub(d.upstream); }
        if (down && !(n.a && isOff(n.a))) g.classList.add('down');
        if (n.a?.maint) g.classList.add('maint');
        const t = g.querySelector('title');
        if (t) t.textContent = tip(n);
        if (!n.parent) continue;
        const tk = `t:${n.parent.id}:${n.id}`, s = lineState(n.parent, n, mode);
        document.querySelector(`#map path.mapline[data-k="${CSS.escape(tk)}"]`)?.classList.toggle('bad', s.bad);
        document.querySelector(`#map path.mappulse[data-p="${CSS.escape(tk)}"]`)?.classList.toggle('live', s.live);
      }
      return;
    }
    st.key = key;
    const keep = st.view && st.size && st.size.mode === st.mode ? st.view : null;
    st.size = { w, h, mode: st.mode };
    const legend = mode === 'monitor'
      ? html`<span><svg width="10" height="10"><circle class="probedot" cx="5" cy="5" r="3.5"/></svg> can act as a remote probe</span><span><svg width="28" height="8"><path class="mapline" d="M0 4 H28"/></svg> monitored by the master</span><span><svg width="28" height="8"><path class="mapline remote" d="M0 4 H28"/></svg> checked by a remote probe</span>`
      : html`<span><svg width="28" height="8"><path class="mapline" d="M0 4 H28"/></svg> connected via</span><span><svg width="28" height="8"><path class="mapline cut" d="M0 4 H28"/></svg> cut off</span>
        ${mode === 'full' ? html`<span><svg width="28" height="8"><path class="mapline check" d="M0 4 H28"/></svg> checked by a remote probe</span>` : html`<span><b style="color:var(--cyan);font-weight:500">by …</b> checked by a remote probe</span>`}
        ${(d.virtuals || []).some((v) => !v.special) ? html`<span><i class="lg virt"></i>virtual device</span>` : ''}${d.upstream?.enabled ? html`<span><i class="lg part"></i>${d.upstream.name}: partly answering</span>` : ''}`;
    const gw = d.gateway;
    const hint = mode !== 'monitor' && gw && !gw.done
      ? html`<div class="notice small" style="margin-top:10px">${icon('globe')} <b>${gw.name}</b> (${gw.ip}) is the default gateway of ${gw.count} device${gw.count === 1 ? '' : 's'}: probably your internet router.
          ${d.upstream?.enabled ? html`Set its Connected via to <b>${d.upstream.name}</b> to draw it under the cloud.` : html`Switch on ${canChange() ? html`<a href="#/settings/upstream">Settings → Upstream</a>` : 'Settings → Upstream'} and set its Connected via to it, to show your internet connection on the map.`}</div>`
      : '';
    setHTML($('#map'), html`<div class="panel mapwrap"><div class="mapctl"><button class="btn ghost sm iconbtn" data-act="zoom" data-f="1.25" title="Zoom in">+</button><button class="btn ghost sm iconbtn" data-act="zoom" data-f="0.8" title="Zoom out">−</button><button class="btn ghost sm" data-act="fit" title="Show the whole map">Fit</button></div>
      <svg class="mapsvg" width="100%" height="${st.hh || 320}" role="img" aria-label="${VIEWS.find((v) => v[0] === st.mode)[1]} map"><g id="map-vp">
      ${lines(all, mode)}${mode === 'full' ? checkLines(all) : ''}${all.map((n) => box(n, mode))}</g></svg></div>
      <div class="row dim small" style="margin-top:10px;gap:16px"><span><i class="lg ok"></i>up</span><span><i class="lg bad"></i>down or a service down</span>${mode === 'monitor' ? '' : html`<span><i class="lg unr"></i>unreachable</span>`}<span><i class="lg maint"></i>maintenance</span><span><i class="lg none"></i>unknown, waiting, pending or off</span>
        ${legend}</div>
      <div class="dim small" style="margin-top:6px">Scroll or pinch to zoom, drag to move.${mode === 'full' ? ' Point at a device to see only its own lines.' : ''}</div>${hint}`);
    const svg = $('#map svg');
    if (mode === 'full') {
      svg.addEventListener('mouseover', (e) => { const g = e.target.closest('.mapbox'); focus(g ? g.dataset.id : ''); });
      svg.addEventListener('mouseleave', () => focus(''));
    }
    panZoom(svg);
    if (keep) { st.view = keep; apply(); } else fit();
  }
  function apply() {
    const v = st.view, g = $('#map-vp');
    if (v && g) g.setAttribute('transform', `translate(${v.x.toFixed(1)} ${v.y.toFixed(1)}) scale(${v.k.toFixed(4)})`);
  }
  function fit() {
    const svg = $('#map svg');
    if (!svg || !st.size) return;
    const { w, h } = st.size, cw = svg.clientWidth || w;
    const ch = Math.max(320, window.innerHeight - svg.getBoundingClientRect().top - 90);
    const k = Math.min(cw / w, ch / h, 1);
    st.hh = Math.max(260, Math.ceil(h * k));
    svg.setAttribute('height', st.hh);
    st.view = { k, x: (cw - w * k) / 2, y: (st.hh - h * k) / 2 };
    apply();
  }
  function zoomAt(px, py, f) {
    const v = st.view;
    if (!v) return;
    const k = Math.min(4, Math.max(0.15, v.k * f));
    v.x = px - (px - v.x) * (k / v.k);
    v.y = py - (py - v.y) * (k / v.k);
    v.k = k;
    apply();
  }
  function panZoom(svg) {
    const pts = new Map();
    let drag = null, moved = false, pinch = 0;
    const local = (e) => { const r = svg.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; };
    svg.addEventListener('wheel', (e) => { e.preventDefault(); const [x, y] = local(e); zoomAt(x, y, Math.exp(-e.deltaY * 0.0015)); }, { passive: false });
    svg.addEventListener('pointerdown', (e) => {
      if (e.pointerType === 'mouse' && e.button !== 0) return;
      pts.set(e.pointerId, local(e));
      moved = false;
      if (pts.size === 1) drag = { p: local(e), x: st.view.x, y: st.view.y };
      if (pts.size === 2) { const [a, b] = [...pts.values()]; pinch = Math.hypot(a[0] - b[0], a[1] - b[1]); drag = null; }
    });
    svg.addEventListener('pointermove', (e) => {
      if (!pts.has(e.pointerId)) return;
      const p = local(e);
      pts.set(e.pointerId, p);
      if (pts.size === 2 && pinch) {
        const [a, b] = [...pts.values()], dd = Math.hypot(a[0] - b[0], a[1] - b[1]);
        zoomAt((a[0] + b[0]) / 2, (a[1] + b[1]) / 2, dd / pinch);
        pinch = dd;
        moved = true;
      } else if (drag) {
        const dx = p[0] - drag.p[0], dy = p[1] - drag.p[1];
        if (!moved && Math.abs(dx) + Math.abs(dy) < 5) return;
        if (!moved) { moved = true; svg.setPointerCapture(e.pointerId); svg.classList.add('panning'); }
        st.view.x = drag.x + dx;
        st.view.y = drag.y + dy;
        apply();
      }
    });
    const up = (e) => { pts.delete(e.pointerId); if (pts.size < 2) pinch = 0; if (!pts.size) { drag = null; svg.classList.remove('panning'); } };
    svg.addEventListener('pointerup', up);
    svg.addEventListener('pointercancel', up);
    // A drag is not a click on the device under it.
    svg.addEventListener('click', (e) => { if (moved) { e.stopPropagation(); e.preventDefault(); moved = false; } }, true);
  }
  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('devices', 'map')}<div class="page-head"><div><h1>Map</h1></div></div><div class="row maptabs" style="gap:18px"><div class="tabs" id="map-tabs"></div><span id="map-sw"></span></div><div id="map-tips"></div><div id="map"></div>`);
    },
    async refresh() {
      const [d, tips] = await Promise.all([GET('overview'), canChange() ? GET('via') : null]);
      d.groups ||= [];
      st.data = d;
      if (tips) gotTips(tips);
      render();
    },
    acts: {
      'tips-open': () => tipsModal(),
      'tips-restore': async () => { await POST('via/ignore', { restore: true }); gotTips(await GET('via')); },
      open: (t) => { location.hash = '#/device/' + t.dataset.id; },
      'open-up': () => { location.hash = '#/settings/upstream'; },
      mode: (t) => { st.mode = t.dataset.m; st.key = ''; render(); },
      'map-lines': (t) => { st.lines = t.checked; st.key = ''; render(); },
      zoom: (t) => { const svg = $('#map svg'); if (svg) zoomAt(svg.clientWidth / 2, svg.clientHeight / 2, +t.dataset.f); },
      fit: () => fit(),
    },
  };
}

const COPYRIGHT = '© 2026 Dawnes, the Developer';
function AboutPage() {
  return {
    async mount(el) {
      el.innerHTML = r(html`${subTabs('about', 'about')}<div class="about"><div class="panel about-card"><div class="about-dim">Loading…</div></div></div>`);
      const [ov, set] = await Promise.all([GET('overview').catch(() => null), GET('settings').catch(() => null)]);
      const latest = ov?.repo?.core?.[0]?.version || '';
      const repo = set?.settings?.github_repo || 'Dawnes/coremon';
      setHTML($('.about-card', el), html`
        <img src="favicon.svg" alt="" class="about-logo">
        <div class="about-name">Coremon</div>
        <div class="about-ver">v${session.version}${session.build_date ? html` <span class="about-dim">· released ${ymd(session.build_date)}</span>` : ''}</div>
        <div class="about-rows">
          <div><span class="about-dim">Latest agent</span><span class="mono">${latest || '—'}</span></div>
          <div><span class="about-dim">Project</span><a href="https://github.com/${repo}" target="_blank" rel="noopener noreferrer">github.com/${repo}</a></div>
          <div><span class="about-dim">License</span><a href="#/about/license">PolyForm Noncommercial 1.0.0</a></div>
        </div>
        <div class="about-copy">${COPYRIGHT}</div>`);
    },
  };
}
function LicensePage() {
  return {
    async mount(el) {
      el.innerHTML = r(html`${subTabs('about', 'license')}<div class="page-head"><div><h1>License</h1><div class="sub">How Coremon may be used</div></div></div>
        <div class="stack licpage" style="max-width:860px">
          <div class="notice blue">Coremon is licensed under the <b>PolyForm Noncommercial License 1.0.0</b>: free for personal, hobby,
            educational and non-profit use. Commercial use requires permission from Dawnes, the Developer
            (<a href="https://github.com/Dawnes" target="_blank" rel="noopener noreferrer">github.com/Dawnes</a>).</div>
          <div class="panel panel-pad"><h2>Coremon</h2><div class="legal" id="lic-main">Loading…</div></div>
          <div class="panel panel-pad"><h2>Third-party software</h2><pre class="legal" id="lic-third">Loading…</pre></div>
          <div class="dim small">${COPYRIGHT}</div></div>`);
      const text = (p) => fetch(p, { cache: 'no-cache' }).then((x) => (x.ok ? x.text() : Promise.reject(new Error(x.status)))).catch(() => 'Could not load the license text.');
      const [main, third] = await Promise.all([text('legal/LICENSE.txt'), text('legal/THIRD-PARTY-NOTICES.txt')]);
      const box = $('#lic-main', el);
      box.textContent = '';
      for (const block of main.split(/\n\s*\n/)) {
        const s = block.trim();
        if (!s) continue;
        const m = s.match(/^(#{1,2})\s+(.*)$/);
        const n = document.createElement(m ? (m[1].length === 1 ? 'h3' : 'h4') : 'p');
        n.textContent = (m ? m[2] : s).replace(/\[([^\]]+)\]\([^)]*\)/g, '$1').replace(/^<(https?:[^>]+)>$/, '$1').replace(/\s*\n\s*/g, ' ');
        box.appendChild(n);
      }
      $('#lic-third', el).textContent = third;
    },
  };
}

const shortKey = (p) => (p ? p.slice(0, 5) + '…' : '');
function clockText(ms) {
  const s = Math.abs(ms) / 1000;
  if (s < 2) return html`<span class="badge ok">${icon('check')} in sync</span>`;
  const t = s < 120 ? `${s.toFixed(0)} s` : `${(s / 60).toFixed(0)} min`;
  const cls = s >= 300 ? 'sec' : s >= 30 ? 'upd' : 'mute';
  return html`<span class="badge ${cls}">agent is ${t} ${ms > 0 ? 'ahead' : 'behind'}</span>${s >= 300 ? html`<div class="small dim">More than 10 minutes apart and the agent's messages are refused.</div>` : ''}`;
}
async function pingModal(a) {
  let open = true;
  openModal(html`<h3>Ping ${a.name}</h3><div class="row muted" style="margin-top:12px"><span class="spin"></span>Waiting for the agent (up to 15 s)…</div>
    <div class="actions"><button class="btn ghost" data-act="close">Close</button></div>`, { acts: { close: () => closeModal() }, onClose: () => { open = false; } });
  let p;
  try {
    p = await POST(`agents/${a.id}/ping`);
  } catch (e) {
    if (open) closeModal();
    fail(e);
    return;
  }
  if (!open) return;
  const row = (k, v) => html`<tr><td class="dim" style="padding:6px 16px 6px 0;white-space:nowrap">${k}</td><td style="padding:6px 0">${v}</td></tr>`;
  let body;
  if (p.answered && !p.error) {
    body = html`<div class="notice green" style="margin:12px 0">${icon('check')} <b>The agent answered in ${p.rtt_ms < 1 ? 'under 1' : p.rtt_ms} ms.</b> Network and keys work.</div>
      <table>${row('Agent', p.version)}
      ${row('Connection key', html`<span class="mono small">${shortKey(p.key_used)}</span> ${p.key_current ? html`<span class="badge ok">current</span>` : html`<span class="badge upd">not the current key</span>`}`)}
      ${row('Key slots', html`<span class="mono small">${shortKey(p.slots[0]) || 'empty'} · ${shortKey(p.slots[1]) || 'empty'}</span> ${p.slots_ok ? html`<span class="badge ok">as expected</span>` : html`<span class="badge upd">being updated</span>`}`)}
      ${row('Clock', clockText(p.clock_ms))}</table>`;
  } else if (p.answered) {
    body = html`<div class="notice red" style="margin:12px 0">The agent answered with an error: ${p.error}</div>`;
  } else {
    body = html`<div class="notice red" style="margin:12px 0"><b>No answer within 15 s.</b></div>
      <table>${row('Status', p.online ? 'online (it was heard from recently)' : 'offline')}${row('Last contact', when(p.last_seen))}</table>
      <div class="small dim" style="margin-top:10px">Check that the device is running, can reach this master on the agent port, and that its clock is right.</div>`;
  }
  openModal(html`<h3>Ping ${a.name}</h3>${body}
    <div class="actions"><button class="btn ghost" data-act="job">Show job</button><button class="btn primary" data-act="close" autofocus>Close</button></div>`,
  { acts: { close: () => closeModal(), job: () => openJob(p.job_id) } });
}

function maintButton(a) {
  return ifChange(a.maint
    ? html`<button class="btn primary sm" data-act="maint-end" title="Restore all checks now">${icon('play')} End Maintenance</button>`
    : html`<button class="btn sm" data-act="maint-start" title="Pause all checks.">${icon('pause')} Maintenance</button>`);
}
function maintNotice(a) {
  if (!a.maint) return '';
  const m = a.maint;
  return html`<div class="notice blue"><b>In maintenance</b> since ${hhmm(m.since)} by ${m.by}, ${m.until ? `until ${hhmm(m.until)} (ends by itself)` : 'until ended by hand'}.
    ${isLocal(a) ? '' : html`<span class="small">No automatic jobs run${a.checks ? ', its services are not checked' : ''} and no failures are shown. Actions on the device work only while the agent is connected${a.online ? '' : html` — <b>it is not connected now</b>`}.</span>`}</div>`;
}
async function maintStart(a, done) {
  openModal(html`<h3>Maintenance for ${a.name}</h3>
    <form class="form" data-submit="go">
      <div class="muted small">${isLocal(a)
        ? `The ping and all services stop${a.local.probe ? `, also on ${a.local.probe.name}` : ''}, and no failures are shown.`
        : `No automatic jobs run (waiting ones are cancelled)${a.checks ? `, its services stop${a.checks.probe ? `, also on ${a.checks.probe.name}` : ''},` : ''} and no failures are shown. Your own actions stay possible while the agent is connected.`}</div>
      <label class="field">How long<select name="min">
        <option value="5">5 minutes</option><option value="30">30 minutes</option><option value="60" selected>1 hour</option>
        <option value="240">4 hours</option><option value="0">Manual (until ended)</option></select></label>
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">${icon('pause')} Start maintenance</button></div>
    </form>`, {
    acts: {
      cancel: () => closeModal(),
      go: async (f) => {
        await POST(`devices/${a.id}/maintenance`, { minutes: +f.min.value });
        closeModal();
        toast(`${a.name}: maintenance started`, 'ok');
        done();
      },
    },
  });
}
async function maintEnd(a, done) {
  await POST(`devices/${a.id}/maintenance/end`);
  toast(`${a.name}: maintenance ended — checks run again`, 'ok');
  done();
}

function AgentPage([id, tab]) {
  const st = { tab: ['updates', 'jobs', 'system', 'apps', 'services', 'proxmox'].includes(tab) ? tab : 'system', sel: new Set(), data: null, appsAll: false, pinging: false, checking: new Set() };
  st.hr = histState(id, () => render());
  const upd = () => st.data?.agent?.state?.updates || null;
  const secPkg = (s, p) => (s?.security_from_cve ? !!st.data?.agent?.vulns?.update_fixes?.[p.name]?.length : p.security);
  function header(a, groups, consoleWhy) {
    const f = a.facts, cdown = agentChecksDown(a);
    const g = groups.find((x) => x.id === a.group_id);
    return html`
      ${crumbs(a.name)}
      <div class="page-head syshead">
        <div class="headinfo"><div class="row">${agentDot(a)}<h1>${a.name}</h1>
          ${a.status === 'report_only' ? roBadge(a) : ''}${a.status === 'pending' ? html`<span class="badge upd">pending approval</span>` : ''}
          <span class="tag">${icon('folder')} ${g ? g.name : 'Ungrouped'}</span>${verPill(a)}${roleTags(a)}</div>
          <div class="sub">${a.below_min ? html`agent ${a.core_version} · upgrade only · ${a.online ? 'online' : raw('offline, last seen ' + r(when(a.last_seen)))}` : html`${[osLabel(f), f.kernel, f.arch, f.virt].filter(Boolean).map((x) => html`<span class="nowrap">${x}</span> · `)}<span class="nowrap" title="${lastReboot(a)}">${a.online ? 'online, up ' + dur(f.uptime_sec) : raw(`${isOff(a) ? 'off' : 'offline'}, last seen ` + r(when(a.last_seen)))}</span>`}</div>
          ${a.status !== 'pending' ? html`${viaLine(a)}${ledRow(a, consoleWhy)}` : ''}
          ${cdown ? html`<div class="sub"><a href="#" class="c-red" data-act="tab" data-t="services">${checksDownText(cdown)}</a>${cdown.L.svc_fail ? html` · <span class="c-red">${cdown.L.svc_fail.name}: ${cdown.L.svc_fail.error || 'down'}</span>` : cdown.ping ? html` · <span class="c-red">ping: ${cdown.L.ping_info.last_error || 'no answer'}</span>` : ''}</div>` : ''}</div>
        <span class="spacer"></span>
        ${a.busy ? html`<span class="row muted"><span class="spin"></span>${nOf(a.busy, 'job')} active</span>` : ''}
        ${!a.removing && !a.below_min ? html`<button class="btn sm" data-act="ping" title="Check the connection and keys with the agent now; nothing is done on the device">${icon('pulse')} Ping</button>` : ''}
        ${st.data?.console && a.status === 'active' && !a.removing && !a.below_min ? html`<button class="btn sm" data-act="console" ${a.online && !a.agent_report_only && !a.console_disabled ? '' : 'disabled'}
          title="${a.console_disabled ? 'The console is disabled on this device' : a.online ? 'Type commands that run on this device' : 'The device is offline'}">${icon('terminal')} Console</button>` : ''}
        ${a.status === 'active' && !a.below_min && canChange() ? html`<button class="btn warn sm" data-act="reboot" ${a.online && !a.reboot_disabled ? '' : 'disabled'}
          title="${a.reboot_disabled ? 'Reboot is switched off on the device itself' : a.online ? 'Reboot this device' : maintBlocked(a) ? MAINT_OFF : 'The device is offline'}">${icon('refresh')} Reboot</button>` : ''}
        ${a.maint ? maintButton(a) : ''}
        ${menuButton('agent', agentMenu(a))}
      </div>
      ${maintNotice(a)}${unrNotice(a)}
      ${a.below_min ? html`<div class="notice row"><span><b>Agent update required.</b> Agent ${a.core_version} is older than the lowest allowed version ${a.min_agent}:
        the master stores and shows none of this device's data and runs nothing on it until the agent is updated.</span><span class="spacer"></span>
        ${ifChange(html`<button class="btn primary sm" data-act="agent-update" ${a.online ? '' : 'disabled'}>${icon('up')} Update agent to ${a.core_latest}</button>`)}</div>` : ''}
      ${a.status === 'report_only' && !a.below_min && a.report_locked ? html`<div class="notice blue">${icon('lock')} <b>Report locked:</b> this device only reports. Status is locked on the device itself and can not be changed remote.</div>` : ''}
      ${a.status === 'report_only' && !a.below_min && !a.report_locked ? html`<div class="notice blue"><b>Report only:</b> this device only reports.
        <span class="small">${a.agent_report_only ? html`${icon('check')} Confirmed by the agent.`
          : html`Waiting for the agent to confirm${a.online ? '…' : ' (the device is offline)'}.`}</span></div>` : ''}
      ${a.status === 'active' && a.agent_report_only ? html`<div class="notice blue small">Changes allowed — waiting for the agent to confirm${a.online ? '…' : ' (the device is offline)'}.</div>` : ''}
      ${a.status === 'pending' ? html`<div class="notice blue row">This device enrolled ${when(a.enrolled_at)} and is waiting for approval. Until approved it receives no commands.<span class="spacer"></span>${ifChange(html`<button class="btn primary sm" data-act="approve">${icon('check')} Approve</button>`)}</div>` : ''}
      ${a.removing ? html`<div class="notice red">Uninstall requested — the agent will remove itself.</div>` : ''}
      ${conflictNotice(a)}`;
  }
  function agentMenu(a) {
    if (!canChange() || a.removing) return [];
    if (a.status === 'pending') return [['reject', 'trash', 'Reject', { danger: true }]];
    const items = [['agent-edit', 'edit', 'Edit', { title: 'Name, Connected via, switch, access point and group' }]];
    if (!a.below_min && a.status === 'active') items.push(['report-only', 'pause', 'Report only', { title: 'Only report: no update checks, installs or reboots' }]);
    if (!a.below_min && a.status === 'report_only') items.push(['allow-changes', 'play', 'Allow changes', a.report_locked ? { off: true, title: 'Report only is locked on the device itself; the lock can only be removed there' } : {}]);
    if (!a.maint && !a.is_master) items.push(['maint-start', 'pause', 'Maintenance', { title: 'Pause all checks.' }]);
    items.push(['remove', 'trash', 'Remove…', { danger: true }]);
    return items;
  }
  function updatesTab(a) {
    const s = upd();
    const canAct = a.status === 'active' && a.online;
    const ed = canChange() && a.status === 'active';
    if (!s) {
      return html`<div class="panel empty">${a.status === 'report_only' ? html`<div class="big">⏸</div><div>Report only: no update checks are run on this device.</div>`
        : html`<div class="spin" style="width:26px;height:26px"></div><div style="margin-top:12px">Waiting for the first check…</div>
        ${ed ? html`<div style="margin-top:14px"><button class="btn" data-act="check" ${canAct ? '' : 'disabled'}>${icon('refresh')} Check now</button></div>` : ''}`}</div>`;
    }
    const pk = s.packages || [];
    const isSec = (p) => secPkg(s, p);
    const nSec = s.security_from_cve ? pk.filter((p) => !p.new && isSec(p)).length : s.security;
    const selectable = pk.filter((p) => !p.new);
    for (const n of [...st.sel]) if (!selectable.some((p) => p.name === n)) st.sel.delete(n);
    const nsel = st.sel.size;
    const allOn = selectable.length && selectable.every((p) => st.sel.has(p.name));
    return html`
      <div class="panel panel-pad" style="margin-bottom:16px">
        <div class="row">
          ${s.total ? html`<span class="badge upd">${s.total} update${s.total > 1 ? 's' : ''}</span>` : html`<span class="badge ok">${icon('check')} up to date</span>`}
          ${nSec ? html`<span class="badge sec" title="${s.security_from_cve ? `${distName(a.facts)} does not mark security updates: these fix a known CVE of a tracked application` : ''}">${nSec} security</span>` : ''}
          ${s.reboot_required ? html`<span class="badge reboot" title="${(s.reboot_pkgs || []).join(', ')}">reboot required${s.reboot_pkgs?.length ? ': ' + s.reboot_pkgs.slice(0, 3).join(', ') : ''}</span>` : ''}
          <span class="muted small">${when(s.checked_at, 'checked ')} · ${when(s.refreshed_at, 'package lists refreshed ')} · ${s.backend}</span>
          <span class="spacer"></span>
          ${ed ? html`<button class="btn sm" data-act="check" ${canAct ? '' : 'disabled'}>${icon('refresh')} Refresh &amp; check</button>
          <button class="btn primary sm" data-act="install" ${canAct && nsel ? '' : 'disabled'}>${icon('download')} Install selected${nsel ? ` (${nsel})` : ''}</button>
          <button class="btn warn sm" data-act="upgrade-all" ${canAct && s.total ? '' : 'disabled'}>${icon('zap')} Upgrade all</button>` : ''}
        </div>
      </div>
      ${s.no_sources ? html`<div class="notice red">No package sources are enabled, so no updates can be found: "up to date" means nothing here.${a.facts.os_id === 'sles' ? ' Register the system (SUSEConnect) to get updates.' : ''}</div>` : ''}
      ${s.removals?.length ? html`<div class="notice red">“Upgrade all” would remove: <b>${s.removals.join(', ')}</b></div>` : ''}
      ${a.status === 'report_only' ? html`<div class="notice blue">Report only: this list is from the last check before the device was set to report only, ${when(s.checked_at)}.</div>` : ''}
      ${pk.length ? html`
      <div class="panel">
        ${ed ? html`<div class="row panel-pad" style="padding-bottom:10px">
          <span class="muted small">Quick select:</span>
          <button class="btn ghost sm" data-act="sel-sec">Security only</button>
          <button class="btn ghost sm" data-act="sel-all">All</button>
          <button class="btn ghost sm" data-act="sel-none">None</button>
        </div>` : ''}
        <div class="tbl-wrap" data-keep-scroll="pk"><table class="tbl">
          <thead><tr>${ed ? html`<th class="w1"><input type="checkbox" data-act="sel-toggle-all" ${allOn ? 'checked' : ''}></th>` : ''}<th>Package</th><th>Version</th><th>Origin</th><th class="w1"></th></tr></thead>
          <tbody>${pk.map((p) => html`
            <tr class="${st.sel.has(p.name) ? 'picked' : ''}">
              ${ed ? html`<td class="w1">${p.new ? '' : html`<input type="checkbox" data-act="sel-pkg" data-name="${p.name}" ${st.sel.has(p.name) ? 'checked' : ''}>`}</td>` : ''}
              <td><b>${p.name}</b> <span class="dim small">${p.arch}</span></td>
              <td class="mono">${p.current ? html`<span class="ver">${p.current}</span><span class="arrow">→</span>` : ''}<span class="ver new">${p.available}</span></td>
              <td class="muted small">${p.origin}</td>
              <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">${isSec(p) ? html`<span class="badge sec">security</span>` : ''}${p.new ? html`<span class="badge new" title="Pulled in as a dependency; installed together with its parent">new dependency</span>` : ''}${fixes(p.name)}</div></td>
            </tr>`)}</tbody></table></div>
      </div>` : noUpdates(a)}`;
  }
  function fixes(pkg) {
    const l = st.data?.agent?.vulns?.update_fixes?.[pkg];
    return l?.length ? html`<span class="badge sec" title="${l.join(', ')}">fixes ${l.length} CVE</span>` : '';
  }
  function noUpdates(a) {
    const o = a.os_support, os = osLabel(a.facts || {});
    if (o?.status === 'expired') {
      return html`<div class="notice red"><b>No updates, but ${os} is no longer supported</b> (support ended ${ymd(o.end)}).<br>
        It no longer receives security updates, so an empty list doesn't mean the device is safe. Upgrade to a supported release.</div>`;
    }
    return html`<div class="panel empty"><div class="big">✨</div>Everything is up to date.${o?.status === 'soon'
      ? html`<div class="c-amber small" style="margin-top:10px">Support for ${os} ends on ${ymd(o.end)}.</div>` : ''}</div>`;
  }
  function agentPanel(a) {
    const kv = [['Agent ID', a.id], ['Enrolled', fmtDate(a.enrolled_at)], ['Last seen', fmtDate(a.last_seen, true)]];
    return html`
      <div class="panel panel-pad">
        <h2>Agent</h2>
        <div class="row">${verPill(a)}${a.core_latest ? html`<span class="muted small">latest available: <span class="ver">${a.core_latest}</span></span>` : ''}</div>
        ${a.desired_core ? html`<div class="notice blue" style="margin:14px 0 0">Change to ${a.desired_core} requested${a.online ? ' — the agent downloads the signed binary and restarts.' : ' — applies as soon as the device is online.'}</div>` : ''}
        <div class="facts" style="margin-top:14px">${kv.map(([k, v]) => html`<div><div class="k">${k}</div><div class="v">${v || '—'}</div></div>`)}</div>
        <div class="row" style="margin-top:14px"><span class="muted small">Functions:</span>${[...(a.features || []), ...(a.probe ? ['probe'] : [])].map((n) => html`<span class="tag mono">${n}</span>`)}</div>
      </div>`;
  }
  function jobsTab() {
    const jobs = st.data.jobs;
    if (!jobs.length) return html`<div class="panel empty">No jobs yet.</div>`;
    return html`<div class="panel"><table class="tbl"><thead><tr><th>Job</th><th>Status</th><th>By</th><th>Created</th><th>Duration</th></tr></thead>
      <tbody>${jobs.map((j) => html`<tr class="click" data-act="open-job" data-id="${j.id}"><td><b>${jobTitle(j)}</b><div class="dim small">${jobParams(j)}</div></td><td>${statusBadge(j.status)}</td><td class="muted">${j.actor}</td><td class="muted">${when(j.created)}</td><td class="muted">${j.finished ? jobDur(j.finished - (j.started || j.created)) : '—'}</td></tr>`)}</tbody></table></div>`;
  }
  function appsTab(a) {
    let s = null;
    try { s = a.state?.apps ? (typeof a.state.apps === 'string' ? JSON.parse(a.state.apps) : a.state.apps) : null; } catch { s = null; }
    const busy = (st.data.jobs || []).some((j) => j.feature === 'apps' && (j.status === 'queued' || j.status === 'running'));
    const btn = ifChange(html`<button class="btn sm" data-act="apps-scan" ${a.online && !busy ? '' : 'disabled'} title="${a.online ? 'Scan the installed applications now' : 'The device is offline'}">
      ${busy ? html`<span class="spin"></span>` : icon('refresh')} Refresh now</button>`);
    const vul = a.vulns;
    const all = s?.apps || [], nInst = all.filter((x) => x.installed).length;
    const sw = all.length ? html`<div class="chips"><button class="chip ${st.appsAll ? '' : 'on'}" data-act="apps-view" data-v="0">Installed<span class="n">${nInst}</span></button><button class="chip ${st.appsAll ? 'on' : ''}" data-act="apps-view" data-v="1">All<span class="n">${all.length}</span></button></div>` : '';
    const head = html`<div class="row" style="margin-bottom:12px">${sw}<span class="muted small">${s?.scanned_at ? html`Scanned ${when(s.scanned_at)} · from the package manager` : 'Not scanned yet'}${vul?.checked_at ? html` · CVEs looked up ${when(vul.checked_at)}` : ''}</span><span class="spacer"></span>${btn}</div>
      ${vul?.status === 'unsupported' ? html`<div class="notice">${a.os_support?.status === 'expired'
        ? `${osLabel(a.facts)} is no longer supported: no security data and no fixes are published, so it can't be checked. Upgrade to a supported release.`
        : `OSV.dev has no vulnerability data for ${osLabel(a.facts)}, so the applications cannot be checked for CVEs.`}</div>`
        : !vul && noCVEsNote(a.facts) ? html`<div class="notice">${noCVEsNote(a.facts)}</div>` : ''}`;
    const security = (x) => {
      const v = vul?.apps?.[x.name];
      if (!v || vul.status === 'unsupported') return html`<span class="dim">—</span>`;
      const dist = distName(a.facts);
      switch (v.status) {
        case 'manual': return html`<span class="dim" title="Not installed from a package source, so not checked">not checked</span>`;
        case 'not_distro': return html`<span class="dim" title="From ${v.origin}, not from ${dist}: ${dist}'s security data does not cover it, so not checked">not checked</span>`;
        case 'pending': return html`<span class="dim" title="Being looked up">…</span>`;
        case 'ok': return v.accepted
          ? html`<button type="button" class="linkbtn" data-act="cves" data-app="${x.name}" title="Nothing that counts: ${v.accepted} accepted${v.minor ? `, ${v.minor} minor` : ''} — click for the list"><span class="badge ok xs">ok</span> <span class="dim small">${v.accepted} accepted</span></button>`
          : html`<span class="badge ok xs" title="No known vulnerabilities for this version${v.minor ? ` (${v.minor} minor)` : ''}">ok</span>`;
      }
      const tip = [v.fixable ? `${v.fixable} fixed by an update` : '', v.open ? `${v.open} without a fix yet` : '', v.minor ? `${v.minor} minor` : '', v.accepted ? `${v.accepted} accepted` : '', v.kev ? `${v.kev} actively exploited` : ''].filter(Boolean).join(', ');
      return html`<button type="button" class="linkbtn" data-act="cves" data-app="${x.name}" title="${tip} — click for the list">
        ${v.fixable ? html`<span class="badge ${v.red ? 'sec' : 'upd'} xs">${v.fixable} fixable</span>` : ''}
        ${v.open ? html`<span class="badge ${v.kev && !v.fixable ? 'sec' : 'mute'} xs">${v.open} without fix</span>` : ''}
        ${!v.fixable && !v.open ? html`<span class="badge sec xs">${v.kev} exploited</span>` : ''}</button>`;
    };
    if (!s?.apps?.length) {
      return html`${head}<div class="panel empty"><div>No scan yet — it runs with the next update check${a.status === 'report_only' ? ' (not on report-only devices: use Refresh now)' : ''}.</div></div>`;
    }
    const boot = (x) => (x.boot === 'enabled' ? 'starts at boot' : x.running === 'running' ? 'started manually (does not start at boot)' : 'does not start at boot');
    const running = (x) => (!x.running ? html`<span class="dim">—</span>`
      : x.running === 'running' ? html`<span class="badge ok xs" title="${boot(x)}">running</span>`
        : html`<span class="badge mute xs" title="${boot(x)}">stopped</span>`);
    const ports = (x) => (x.ports?.length
      ? html`<span title="${x.ports.map((p) => `${p.port}/${p.proto} on ${p.addr}`).join('\n')}">${x.ports.map((p, i) => html`${i ? ', ' : ''}${p.port}/${p.proto}${p.local ? html` <span class="dim">(local)</span>` : ''}`)}</span>`
      : html`<span class="dim">—</span>`);
    const rows = st.appsAll ? all : all.filter((x) => x.installed);
    if (!rows.length) {
      return html`${head}<div class="panel empty"><div>None of the ${all.length} monitored applications were found on this device.</div>
        <div style="margin-top:10px"><button type="button" class="linkbtn" data-act="apps-view" data-v="1">Show all</button></div></div>`;
    }
    return html`${head}<div class="panel scrollx"><table class="tbl"><thead><tr><th>Application</th><th>Installed</th><th>Version</th><th title="Known vulnerabilities (CVEs) of the installed version">Security</th><th>Running</th><th>Listening on</th></tr></thead>
      <tbody>${rows.map((x) => x.installed
        ? html`<tr><td><b>${x.name}</b></td><td><span class="badge ok xs">yes</span></td><td class="mono small" title="${x.full}${x.package ? ' (' + x.package + ')' : ''}${x.origin ? ' from ' + x.origin : ''}">${x.version || '—'}</td>
            <td class="nowrap">${security(x)}</td><td>${running(x)}</td><td class="mono small">${ports(x)}</td></tr>`
        : html`<tr class="dimrow"><td>${x.name}</td><td><span class="dim small">not detected</span></td><td></td><td></td><td></td><td></td></tr>`)}</tbody></table></div>`;
  }
  function systemTab(a) {
    const f = a.facts, h = f.health;
    const kv = [
      ['Hostname', f.hostname], ['Operating system', osLabel(f)], ['Kernel', f.kernel], ['Architecture', `${f.os}/${f.arch}`],
      ['Virtualization', f.virt], ['Platform', platformLabel(f)], ['Uptime', a.online ? dur(f.uptime_sec) : a.maint ? html`<span class="c-blue">not connected (maintenance)</span>` : isOff(a) ? 'off' : html`<span class="flash-off">offline</span>`], ['CPUs', f.cpus], ['Memory (assigned)', bytes(f.mem_total)],
      ['OS support', a.os_support ? osSupportText(a.os_support, f.os_id) : '—'],
      ['Failed services', (() => {
        const fu = failedUnits(a);
        if (!fu.known) return '—';
        const ig = fu.ignored.length ? html` <span class="dim small">${fu.ignored.length} ignored</span>` : '';
        return fu.n > 0 ? html`<span class="badge sec xs">${fu.n} failed</span>${ig}` : html`none${ig}`;
      })()],
      ['Automatic updates', ({ on: html`<span class="badge info xs">on</span> ${autoTool(f)}`, off: 'off', not_installed: 'not installed' })[h?.auto_updates] || '—'],
      ['Package manager', PKG_MGR[upd()?.backend] || '—'], ['Network switch', swText(a)], ['Access point', a.ap ? 'Yes' : 'No'], ...(a.is_master ? [] : [['Can be switched off', a.can_be_off ? 'Yes' : 'No']]),
      ['Last upgrade', h?.last_upgrade ? `${fmtDate(h.last_upgrade.time)} (${ago(h.last_upgrade.time)}, ${h.last_upgrade.packages} package${h.last_upgrade.packages === 1 ? '' : 's'}) · by ${upgradedBy(h.last_upgrade.by)}` : h && upd()?.backend === 'apt' ? 'none recorded' : '—'],
    ];
    const o = a.os_support;
    const lts = o?.phase === 'lts' && f.os_id === 'debian' ? html`<div class="notice" style="margin-bottom:16px">${osLabel(f)} is in its LTS phase${o.reg_end ? ` since ${ymd(o.reg_end)}` : ''}: security support is limited, not every package gets fixes. Plan an upgrade to the next Debian release before ${ymd(o.until)}.</div>` : '';
    return html`${lts}<div class="panel panel-pad" style="margin-bottom:16px"><div class="facts">${kv.map(([k, v]) => html`<div><div class="k">${k}</div><div class="v">${v ?? '—'}</div></div>`)}</div></div>${switchPanel(a)}${apPanel(a, st.ap)}${unitsPanel(a)}${networkPanel(f)}${(() => { const ch = checkHistory(a.checks, st.hr, false, a); return html`${ch}${metricGraphs(a, st.hr, !ch)}${upsGraphs(a.checks, st.hr)}`; })()}${portsPanel(a)}${agentPanel(a)}${probePanel(a)}`;
  }
  function unitsPanel(a) {
    const fu = failedUnits(a);
    if (!fu.known || (!fu.active.length && !fu.ignored.length && !fu.quiet.length)) return '';
    const more = fu.n - fu.active.length;
    const row = (u, state) => html`<tr class="${state === 'failed' ? '' : 'dimrow'}">
      <td class="mono small">${u}</td>
      <td>${state === 'failed' ? html`<span class="badge sec xs">failed</span>` : state === 'ignored' ? html`<span class="badge mute xs">failed · ignored</span>` : html`<span class="badge mute xs">ignored · not failing now</span>`}</td>
      <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
        ${state !== 'quiet' ? html`<button class="btn sm" data-act="unit-details" data-u="${u}">Details</button>` : ''}
        ${ifChange(state === 'failed' ? html`<button class="btn ghost sm" data-act="unit-ignore" data-u="${u}" title="Stop counting it: the device is no longer a Problem because of it">Ignore</button>`
          : html`<button class="btn ghost sm" data-act="unit-watch" data-u="${u}" title="Count it again when it fails">Watch again</button>`)}</div></td></tr>`;
    return html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:10px"><h2 style="margin:0">Failed services</h2><span class="spacer"></span>
      <span class="dim small">${fu.n > 0 ? `${fu.n} failed` : 'none failing'}${fu.ignored.length + fu.quiet.length ? ` · ${fu.ignored.length + fu.quiet.length} ignored` : ''}</span></div>
      <table class="tbl"><tbody>${fu.active.map((u) => row(u, 'failed'))}${fu.ignored.map((u) => row(u, 'ignored'))}${fu.quiet.map((u) => row(u, 'quiet'))}</tbody></table>
      ${more > 0 ? html`<div class="dim small" style="margin-top:6px">and ${more} more not listed by the agent.</div>` : ''}</div>`;
  }
  async function consoleModal(a) {
    let ses;
    try { ses = (await POST(`agents/${id}/console/open`)).session; } catch (e) { return fail(e); }
    const hist = [];
    let hpos = 0, run = null, closed = false, timer = null;
    const m = openModal(html`<h3>Console · ${a.name}</h3>
      <div class="dim small" style="margin-bottom:8px">Each command runs for max 15 seconds and gets no interactive input. Type <b>exit</b> to end the session.</div>
      <div class="console"><pre id="con-out"></pre><div class="conline"><span>console&gt;</span><input id="con-in" autocomplete="off" spellcheck="false" autofocus></div><div class="concwd" id="con-cwd" title="Current directory">/root</div></div>
      <div class="actions"><button type="button" class="btn warn" data-act="stop" disabled>Stop</button><button type="button" class="btn ghost" data-act="close">Close</button></div>`, {
      wide: true,
      acts: { close: () => closeModal(), stop: () => stop() },
      onClose: () => { closed = true; clearTimeout(timer); POST(`agents/${id}/console/close`, { session: ses }).catch(() => {}); },
    });
    const out = m.el.querySelector('#con-out'), inp = m.el.querySelector('#con-in'), stopBtn = m.el.querySelector('[data-act=stop]');
    const write = (s, cls) => {
      const atEnd = out.scrollHeight - out.scrollTop - out.clientHeight < 30;
      const n = document.createElement('span');
      if (cls) n.className = cls;
      n.textContent = s;
      out.appendChild(n);
      if (atEnd) out.scrollTop = out.scrollHeight;
    };
    const busy = (on) => { inp.readOnly = on; stopBtn.disabled = !on; if (!on) inp.focus(); };
    const ended = (r) => {
      const last = out.lastChild?.textContent || '';
      if (last && !last.endsWith('\n')) write('\n');
      if (r.denied) write('Not allowed\n', 'con-no');
      else if (r.error) write(r.error + '\n', 'con-no');
      else if (r.timeout) write(`[stopped after 15 seconds]\n`, 'con-note');
      else if (r.stopped) write('[stopped]\n', 'con-note');
      else if (r.code) write(`[exit code ${r.code}]\n`, 'con-note');
      if (r.clipped) write('[output cut off at 64 KB]\n', 'con-note');
      if (r.cwd) m.el.querySelector('#con-cwd').textContent = r.cwd;
      run = null;
      busy(false);
    };
    async function follow(from) {
      if (closed || !run) return;
      let r;
      try { r = await GET(`agents/${id}/console/run/${run}?from=${from}`); } catch (e) { return ended({ error: e.message }); }
      if (closed) return;
      if (r.out) write(r.out);
      if (r.done) return ended(r);
      timer = setTimeout(() => follow(r.next), 400);
    }
    async function send(line) {
      write(`console> ${line}\n`, 'con-cmd');
      if (line.trim() === 'exit') { closeModal(); return; }
      if (!line.trim()) return;
      busy(true);
      try {
        const r = await POST(`agents/${id}/console/run`, { session: ses, line });
        if (r.denied) return ended({ denied: true });
        run = r.run;
        follow(0);
      } catch (e) { ended({ error: e.message }); }
    }
    function stop() { if (run) POST(`agents/${id}/console/stop`, { session: ses }).catch(() => {}); }
    inp.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        if (inp.readOnly) return;
        const line = inp.value;
        inp.value = '';
        if (line.trim() && hist[hist.length - 1] !== line) hist.push(line);
        hpos = hist.length;
        send(line);
      } else if (e.key === 'ArrowUp' && hpos > 0) {
        e.preventDefault(); inp.value = hist[--hpos];
      } else if (e.key === 'ArrowDown' && hpos < hist.length) {
        e.preventDefault(); hpos++; inp.value = hist[hpos] ?? '';
      } else if (e.key === 'c' && e.ctrlKey && run) {
        e.preventDefault(); stop();
      }
    });
    m.el.querySelector('.console').addEventListener('mouseup', () => { if (!getSelection().toString()) inp.focus(); });
    inp.focus();
  }
  function unitModal(u) {
    const a = st.data.agent, ign = (a.ignored_units || []).includes(u);
    openModal(html`<h3>${u}</h3>
      <div class="muted small">A failed systemd service on <b>${a.name}</b>${ign ? ' (ignored: it does not make the device a Problem)' : ''}. Coremon gets only its name with the regular reports.
        ${canChange() ? html`Fetch the status and the last 75 log lines since the last boot from the device: the agent sends them once, for this window only.` : 'Administrators can fetch its status and log lines from the device.'}</div>
      <div id="ul-out" style="margin-top:12px"></div>
      <div class="actions"><button type="button" class="btn ghost" data-act="close">Close</button>${ifChange(html`<button type="button" class="btn primary" data-act="fetch" ${a.online ? '' : raw('disabled title="The agent is not connected"')}>${icon('refresh')} Fetch log from device</button>`)}</div>`, {
      wide: true,
      acts: {
        close: () => closeModal(),
        fetch: async (t) => {
          t.disabled = true;
          setHTML($('#ul-out'), html`<div class="row muted small"><span class="spin"></span> Asking ${a.name}…</div>`);
          try {
            const r = await POST(`agents/${id}/units/log`, { unit: u });
            setHTML($('#ul-out'), html`<div class="dim small" style="margin-bottom:6px">Fetched ${fmtDate(r.at, true)} · last ${r.lines} lines since the last boot</div>
              <div class="k small" style="margin:8px 0 4px"><b>Status</b></div><pre class="unitlog">${r.status || '(none)'}</pre>
              <div class="k small" style="margin:12px 0 4px"><b>Log</b></div><pre class="unitlog">${r.log || '(none)'}</pre>`);
          } catch (e) {
            setHTML($('#ul-out'), html`<div class="notice red small" style="margin:0">${e.message}</div>`);
          } finally { t.disabled = false; }
        },
      },
    });
  }
  function networkPanel(f) {
    const n = f.nic;
    const card = n ? html`<span class="mono">${n.iface}</span>${n.phys ? html` on <span class="mono">${n.phys}</span>` : ''}${n.virtual ? html` <span class="dim small">(virtual card)</span>` : ''}` : null;
    const origin = { static: 'static', dhcp: 'DHCP', slaac: 'SLAAC' };
    const addrs = f.addrs?.length
      ? html`${f.addrs.map((x) => html`<div><span class="mono">${x.ip}${x.prefix ? '/' + x.prefix : ''}</span> <span class="badge ${x.origin === 'static' ? 'mute' : 'info'} xs">${origin[x.origin] || 'unknown'}</span>${x.iface && (!n || x.iface !== n.iface) ? html` <span class="dim small">${x.iface}</span>` : ''}</div>`)}`
      : null;
    const kv = [
      ['Network card', card], ['MAC address', n ? html`<span class="mono">${n.mac}</span>` : null],
      ['IP addresses', addrs],
      ['IPv4 gateway', f.gateway ? f.gateway + (f.gateway_if ? ` (${f.gateway_if})` : '') : null],
      ['DNS servers', f.dns?.length ? f.dns.join(', ') + (f.dns_via ? ` (via ${f.dns_via})` : '') : null],
    ];
    return html`<div class="panel panel-pad" style="margin-bottom:16px"><h2 style="margin:0 0 12px">Network</h2><div class="facts">${kv.map(([k, v]) => html`<div><div class="k">${k}</div><div class="v">${v ?? '—'}</div></div>`)}</div></div>`;
  }
  function proxmoxTab(a) {
    const G = a.guests, list = G?.guests || [];
    const gb = (n) => (n >= 1 << 30 ? (n / (1 << 30)).toFixed(1).replace(/\.0$/, '') + ' GB' : Math.round(n / (1 << 20)) + ' MB');
    const live = (g) => g.status === 'running' || g.status === 'paused';
    const n = (f) => list.filter(f).length;
    const counts = [`${list.length} guest${list.length === 1 ? '' : 's'}`, `${n((g) => g.status === 'running')} running`];
    if (n((g) => g.status === 'paused')) counts.push(`${n((g) => g.status === 'paused')} paused`);
    if (n((g) => g.template)) counts.push(`${n((g) => g.template)} template${n((g) => g.template) === 1 ? '' : 's'}`);
    counts.push(`${n((g) => g.known)} known`);
    const head = html`<div class="row" style="margin-bottom:12px">
      <div><h2 style="margin:0">Containers and VMs</h2><div class="muted small" style="margin-top:2px">${G ? html`${G.node ? html`Node <b>${G.node}</b> · ` : ''}${counts.join(' · ')}` : 'Platform ' + platformLabel(a.facts)}</div></div>
      <span class="spacer"></span>
      ${G?.at ? html`<span class="dim small" title="${fmtDate(G.at, true)}">updated ${when(G.at)}</span>` : ''}
      <button class="btn sm" data-act="guests-refresh" ${st.gBusy || !a.online ? 'disabled' : ''} title="${a.online ? 'Ask the agent for the list now' : 'The device is offline'}">${st.gBusy ? html`<span class="spin" style="width:11px;height:11px"></span>` : icon('refresh')} Refresh</button></div>`;
    if (!G) return html`<div class="panel panel-pad">${head}<div class="empty" style="padding:24px 0">No list yet. ${a.online ? 'Press Refresh, or wait: the agent sends it within a minute' : 'The device is offline'}.</div></div>`;
    const stat = (g) => {
      const c = { running: 'ok', stopped: 'mute', paused: 'upd' }[g.status] || 'mute';
      return html`<span class="gstat ${c}"><span class="gdot"></span>${g.status}</span>`;
    };
    const known = (g) => (g.known
      ? html`<a class="gknown yes" href="#/device/${g.known.id}" title="Same ${g.by === 'mac' ? 'MAC address as its network card' : 'IP address'}">${icon('check')} ${g.known.name}</a>`
      : html`<span class="gknown no">no</span>`);
    const monitor = (g) => {
      if (!canChange()) return g.svc ? html`<span class="badge info xs" title="Watched on the Services tab">monitored</span>` : '';
      if (g.svc) return html`<button class="btn ghost sm" data-act="guest-unmonitor" data-sid="${g.svc}" data-gid="${g.id}" title="Stop watching it on the Services tab">${icon('trash')} Remove</button>`;
      if (g.template) return '';
      return html`<button class="btn sm" data-act="guest-monitor" data-gid="${g.id}" ${st.gMon === g.id ? 'disabled' : ''} title="Watch it on the Services tab: up while it runs">${st.gMon === g.id ? html`<span class="spin" style="width:11px;height:11px"></span>` : icon('pulse')} Monitor</button>`;
    };
    const rows = list.map((g) => html`<tr class="${g.status === 'stopped' || g.template ? 'gdim' : ''}">
      <td class="num mono">${g.id}</td>
      <td class="gname"><b>${g.name || '—'}</b>${g.template ? html` <span class="badge mute xs">template</span>` : ''}${g.ips?.length ? html`<div class="dim small mono gips" title="${g.ips.join(', ')}">${g.ips.slice(0, 2).join(', ')}${g.ips.length > 2 ? ' …' : ''}</div>` : ''}</td>
      <td><span class="gtype ${g.type}">${g.type === 'lxc' ? 'LXC' : 'VM'}</span></td>
      <td>${stat(g)}</td>
      <td class="nowrap">${live(g) && g.started_at ? dur(now() - g.started_at) : html`<span class="dim">—</span>`}</td>
      <td class="num">${g.cpus || '—'}</td>
      <td class="nowrap">${g.max_mem ? (live(g) && g.mem ? html`${gb(g.mem)} <span class="dim">of ${gb(g.max_mem)}</span>` : gb(g.max_mem)) : '—'}</td>
      <td>${known(g)}</td>
      <td class="w1 nowrap">${monitor(g)}</td></tr>`);
    return html`<div class="panel panel-pad">${head}
      ${G.error ? html`<div class="notice red" style="margin-bottom:12px">The list could not be read: ${G.error}</div>` : ''}
      ${list.length ? html`<div class="tblwrap"><table class="tbl guests"><thead><tr><th class="num">ID</th><th class="gname">Name</th><th>Type</th><th>Status</th><th>Uptime</th><th class="num">CPUs</th><th>Memory</th><th>Known</th><th class="w1">Service</th></tr></thead>
        <tbody>${rows}</tbody></table></div>
        <div class="dim small" style="margin-top:10px">Known: also a device in Coremon, with the same MAC address as its network card or else the same IP address. Only this node's guests are listed. Monitor adds a service to this device's Services tab: up while the guest runs, down when it is stopped, paused or gone from this node.</div>`
      : G.error ? '' : html`<div class="empty" style="padding:24px 0">No containers or VMs on this node.</div>`}</div>`;
  }
  function probePanel(a) {
    const p = a.probe;
    if (!p) return '';
    const busy = (st.data.jobs || []).find((j) => (j.type === 'probe.list' || j.type === 'probe.clear') && (j.status === 'queued' || j.status === 'running'));
    const state = p.cleared ? html`<span class="badge mute">cleared</span> <span class="muted small">no check list is sent until you resend it or the checks change</span>`
      : !p.want && !p.running ? html`<span class="muted small">no devices to check</span>`
        : p.running === p.want ? html`<span class="badge ok">${icon('check')} check list confirmed</span> <span class="muted small">${when(p.confirmed_at)}</span>`
          : html`<span class="badge upd">check list not confirmed yet</span>${a.online ? '' : html` <span class="muted small">(the device is offline)</span>`}`;
    const sw = html`<label class="checkrow" style="margin:0"><input type="checkbox" data-act="probe-on" ${p.on ? 'checked' : ''} ${canChange() ? '' : 'disabled'}> Act as remote probe</label>`;
    return html`<div class="panel panel-pad" style="margin-top:16px">
      <div class="row"><h2 style="margin:0">Remote probe</h2><span class="spacer"></span>
        ${ifChange(html`<button class="btn sm" data-act="probe-resend" ${busy ? 'disabled' : ''} title="Send the current check list again, even if the agent has it">${icon('refresh')} Resend check list</button>
        <button class="btn warn sm" data-act="probe-clear" ${busy ? 'disabled' : ''} title="The agent drops its whole check list and waits for a new one">${icon('trash')} Clear probe checks</button>`)}</div>
      <div class="row" style="margin-top:10px">${sw}</div>
      ${p.on ? html`<div class="muted small" style="margin:8px 0 12px">This agent checks devices for the master, for networks the master cannot reach: agentless devices, and the services of other agent devices. Choose it as “Checked by” in a device's Edit window or on a Services tab. It can be switched off once no device is checked by it.</div>
      <div class="row">${state}</div>` : html`<div class="muted small" style="margin-top:8px">Off: this agent is not offered as “Checked by” for agentless devices. Switch it on to let it check devices for networks the master cannot reach.</div>`}
      ${p.on ? html`
      <div class="facts" style="margin-top:14px"><div><div class="k">Devices</div><div class="v">${p.devices}</div></div><div><div class="k">Checks</div><div class="v">${p.checks} of at most ${p.max}</div></div>
        <div><div class="k">List version</div><div class="v mono small">${p.running || '—'}</div></div></div>` : ''}
      ${busy ? html`<div class="dim small" style="margin-top:10px"><span class="spin" style="width:10px;height:10px"></span> ${busy.type === 'probe.clear' ? 'Clear sent, not yet confirmed' : 'Check list sent, not yet confirmed'}…</div>` : ''}
    </div>`;
  }
  function servicesTab(a) {
    const L = a.checks, out = L?.probe && L.probe.state !== 'ok' ? L.probe : null;
    const head = html`<div class="row" style="margin-bottom:12px"><span class="muted small">${L && L.address
      ? html`Checked on <span class="mono">${L.address}</span> ${L.probe ? html`by the agent <a href="#/device/${L.probe.id}"><b>${L.probe.name}</b></a>, on its own schedule` : 'from the master'}.${(L.services || []).some((s) => s.metric && s.method !== 'ups_battery') ? ' Disk, memory and load are measured by the agent itself.' : ''} OS support is decided by the master.`
      : L ? `OS support is decided by the master from the support dates; disk, memory and load are measured by the agent itself, every minute.${(L.services || []).some((s) => s.method === 'pve_guest') ? ' Proxmox guests follow the list on the Proxmox tab.' : ''} Other services are checked from outside, by the master or another agent.`
      : 'Services of this device checked from outside, by the master or another agent, as for an agentless device. The device\'s own status still comes from its agent.'}</span>
      <span class="spacer"></span>${ifChange(html`<button class="btn sm" data-act="checks-edit">${icon('edit')} Address and checker</button><button class="btn primary sm" data-act="svc-add">${icon('plus')} Add service</button>`)}</div>
      ${out && !a.maint ? html`<div class="notice grey"><b>Unknown – ${out.note}.</b> The shown results are the last ones received from <a href="#/device/${out.id}">${out.name}</a>.</div>` : ''}`;
    const hint = a.smart_hint ? ifChange(html`<div class="notice blue small row" style="margin-bottom:12px"><span>This device has ${a.found.disks} disk${a.found.disks === 1 ? '' : 's'}. Install <span class="mono">smartmontools</span> to check ${a.found.disks === 1 ? 'its' : 'their'} health.</span><span class="spacer"></span><button class="btn ghost sm" data-act="smart-hide">Hide</button></div>`) : '';
    return html`${head}${hint}${servicesTable(st, L)}`;
  }
  function render() {
    const d = st.data;
    if (!d || st.hr.drag) return;
    const a = d.agent;
    setHTML($('#a-head'), header(a, d.groups, d.console_why ?? ''));
    const tabs = a.below_min ? [['system', 'System']] : [['system', 'System'], ['updates', 'Updates'], ['jobs', 'Jobs'], ['apps', 'Applications']];
    if (a.status !== 'pending') tabs.push(['services', 'Services']);
    if (!a.below_min && a.facts?.platform?.id === 'pve') tabs.push(['proxmox', 'Proxmox']);
    if (!tabs.some(([k]) => k === st.tab)) st.tab = tabs[0][0];
    const C = a.checks, cdown = agentChecksDown(a), ctotal = C ? (C.services || []).length + (C.ping_info ? 1 : 0) : 0;
    setHTML($('#a-tabs'), tabs.map(([k, l]) => html`<button class="${st.tab === k ? 'on' : ''}" data-act="tab" data-t="${k}">${l}${k === 'updates' && a.updates?.total ? html` <span class="badge upd">${a.updates.total}</span>` : ''}${k === 'system' && !a.core_is_latest && a.core_latest ? html` <span class="badge upd" title="A newer agent version is available">↑</span>` : ''}${k === 'services' ? (cdown ? html` <span class="badge sec">${cdown.n}</span>` : ctotal ? html` <span class="dim small">${ctotal}</span>` : '') : ''}</button>`));
    const body = st.tab === 'services' ? servicesTab(a) : a.below_min ? agentPanel(a) : { updates: updatesTab, jobs: jobsTab, system: systemTab, apps: appsTab, proxmox: proxmoxTab }[st.tab](a);
    setHTML($('#a-body'), body);
  }
  const a = () => st.data.agent;
  const refresh = () => view?.refresh?.();
  const toList = () => { location.hash = '#/devices/' + backSub(); };
  return {
    interval: 4000,
    menu: () => (st.data ? agentMenu(a()) : []),
    mount(el) {
      el.innerHTML = '<div id="a-head"></div><div class="tabs" id="a-tabs"></div><div id="a-body"></div>';
      st.hr.bind(el);
    },
    unmount() { st.hr.unbind(); },
    async refresh() {
      try { st.data = await GET('agents/' + id); } catch (e) { if (/not found/.test(e.message)) { location.hash = '#/'; return; } throw e; }
      const C = st.data.agent.checks;
      st.ap = st.tab === 'system' ? await apLoad(st.data.agent) : null;
      if (st.tab === 'system' && C && (C.ping_info || (C.services || []).length)) await st.hr.load().catch(() => {});
      render();
    },
    acts: {
      ...serviceActs(st, id, render),
      ...histActs(st.hr),
      'unit-details': (t) => unitModal(t.dataset.u),
      'unit-ignore': async (t) => {
        const r = await POST(`agents/${id}/units/ignore`, { unit: t.dataset.u, ignore: true });
        st.data.agent.ignored_units = r.ignored_units; render(); toast(`${t.dataset.u} is ignored`, 'ok');
      },
      'unit-watch': async (t) => {
        const r = await POST(`agents/${id}/units/ignore`, { unit: t.dataset.u, ignore: false });
        st.data.agent.ignored_units = r.ignored_units; render(); toast(`${t.dataset.u} is watched again`, 'ok');
      },
      remove:() => agentRemove(a(), toList),
      reject: () => agentReject(a(), toList),
      'checks-edit': () => checksModal(a(), (v) => { st.data.agent = v; render(); }),
      tab: (t) => { st.tab = t.dataset.t; render(); },
      'guests-refresh': async () => {
        st.gBusy = true; render();
        try { st.data.agent.guests = await POST(`agents/${id}/guests`, {}); toast('Containers and VMs refreshed', 'ok'); } finally { st.gBusy = false; render(); }
      },
      'guest-monitor': async (t) => {
        st.gMon = +t.dataset.gid; render();
        try {
          const a = await POST(`agents/${id}/guests/${t.dataset.gid}/monitor`, {});
          st.data.agent = a;
          const s = (a.checks?.services || []).find((x) => x.guest === +t.dataset.gid);
          toast(`${s ? s.name : 'Guest'} is monitored on the Services tab`, 'ok');
        } finally { st.gMon = null; render(); }
      },
      'guest-unmonitor': async (t) => {
        const s = (st.data.agent.checks?.services || []).find((x) => x.id === t.dataset.sid);
        const name = s ? s.name : `guest ${t.dataset.gid}`;
        if (!(await confirmBox(`Stop monitoring ${name}?`, 'Its service is removed from the Services tab, with its history.', { okText: 'Remove', danger: true }))) return;
        st.data.agent = await POST(`locals/${id}/services/${t.dataset.sid}/delete`);
        toast(`${name} is no longer monitored`, 'ok');
        render();
      },
      'smart-hide': async () => { await POST(`agents/${id}/smarthint/hide`); st.data.agent.smart_hint = false; render(); },
      'apps-view': (t) => { st.appsAll = t.dataset.v === '1'; render(); },
      'agent-update': async () => {
        const res = await POST(`agents/${id}/core`, {});
        if (res.job) openJob(res.job); else toast('Update requested. Waiting for device to come online.', 'ok');
        refresh();
      },
      check: () => runAction([id], 'updates', 'check', {}),
      'apps-scan': async () => { await runAction([id], 'apps', 'scan', {}, { open: false }); refresh(); },
      'ports-scan': () => portsScan(id, refresh),
      cves: (t) => {
        const name = t.dataset.app, v = st.data?.agent?.vulns?.apps?.[name];
        if (v?.cves?.length) openCves(name, v, async () => { await refresh(); return st.data?.agent?.vulns?.apps?.[name]; });
      },
      install: async () => {
        const pk = [...st.sel];
        if (!pk.length) return;
        if (await confirmBox(`Install ${nOf(pk.length, 'update')} on${a().name}?`, pk.join(', '), { okText: 'Install' })) {
          await runAction([id], 'updates', 'install', { packages: pk });
          st.sel.clear();
        }
      },
      'upgrade-all': async () => {
        const s = upd();
        const extra = s?.removals?.length ? ` It will also REMOVE: ${s.removals.join(', ')}.` : '';
        if (await confirmBox(`Upgrade all packages on ${a().name}?`, `${nOf(s?.total || 0, 'package')} will be upgraded.${extra}`, { okText: 'Upgrade all', danger: true })) {
          await runAction([id], 'updates', 'upgrade_all', {});
        }
      },
      'sel-pkg': (t) => { t.checked ? st.sel.add(t.dataset.name) : st.sel.delete(t.dataset.name); render(); },
      'sel-toggle-all': (t) => { const pk = (upd()?.packages || []).filter((p) => !p.new); st.sel = new Set(t.checked ? pk.map((p) => p.name) : []); render(); },
      'sel-all': () => { st.sel = new Set((upd()?.packages || []).filter((p) => !p.new).map((p) => p.name)); render(); },
      'sel-sec': () => { const s = upd(); st.sel = new Set((s?.packages || []).filter((p) => !p.new && secPkg(s, p)).map((p) => p.name)); render(); },
      'sel-none': () => { st.sel.clear(); render(); },
      approve: () => approveModal(a(), st.data.groups),
      'report-only': async () => {
        if (!(await confirmBox(`Set ${a().name} to report only?`, 'The device keeps reporting, but gets no update checks, installs or reboots until you allow changes again. Queued jobs are cancelled; agent version changes stay possible.', { okText: 'Report only' }))) return;
        await POST('agents/' + id, { report_only: true }); toast('Report only', 'ok'); refresh();
      },
      'allow-changes': async () => {
        if (!(await confirmBox(`Allow changes on ${a().name}?`, 'Update checks, installs and reboots become possible again, and the automatic update check resumes.', { okText: 'Allow changes' }))) return;
        await POST('agents/' + id, { report_only: false }); toast('Changes allowed', 'ok'); refresh();
      },
      ping: () => pingModal(a()),
      console: () => consoleModal(a()),
      'agent-edit': async () => agentEditModal(await GET('overview'), a(), refresh),
      'probe-clear': async () => {
        const p = a().probe;
        if (!(await confirmBox(`Clear the probe checks of ${a().name}?`, html`The agent drops its whole check list and any results it has not sent yet, and then waits.
          ${p.devices ? html`Its ${p.devices} device${p.devices === 1 ? '' : 's'} show “unknown” until ` : 'Nothing is checked until '}you press “Resend check list” or the checks of its devices change.`, { okText: 'Clear probe checks', danger: true }))) return;
        await POST(`agents/${id}/probe/clear`); toast('Clear sent to the agent', 'ok'); refresh();
      },
      'maint-start': () => maintStart(a(), refresh),
      'maint-end': () => maintEnd(a(), refresh),
      'probe-on': async (t) => {
        const on = t.checked;
        try {
          await POST(`agents/${id}/probe/enabled`, { on });
          toast(`${a().name}: remote probe ${on ? 'on' : 'off'}`, 'ok');
        } catch (e) {
          t.checked = !on; // refused: back to how it was
          throw e;
        } finally { refresh(); }
      },
      'probe-resend': async () => {
        await POST(`agents/${id}/probe/resend`); toast('Check list sent to the agent', 'ok'); refresh();
      },
      reboot: async () => {
        const ag = a();
        const body = html`The device restarts within a few seconds and shows offline until it is back.
          ${ag.is_master ? html`<div class="notice red" style="margin:14px 0 0"><b>This is the device the Coremon master runs on.</b> The system is unavailable for a minute or two until it has restarted.</div>` : ''}`;
        if (!(await confirmBox(`Reboot ${ag.name} now?`, body, { okText: 'Reboot', danger: true }))) return;
        await runAction([id], 'system', 'reboot', {}, { open: false });
      },
    },
  };
}
// ---- local devices: monitored by the master with a ping ----

function conflictNotice(a) {
  const c = a.ip_conflicts || [];
  if (!c.length) return '';
  return html`<div class="notice red">${c.map((x, i) => html`${i ? html`<br>` : ''}IP ${x.ip} is also used by <a href="#/device/${x.id}"><b>${x.name}</b></a>.`)}
    A device should be monitored once, with one type of monitoring: remove one of them.</div>`;
}
function sevBlock(sv, gid) {
  const evs = (sv?.events || []).filter((e) => e.kinds.includes(sv.kind));
  if (!evs.length) return '';
  const g = sv.groups.find((x) => x.id === gid);
  const line = (e) => {
    const inh = g?.sev[e.key] || e.sev, own = sv.sev?.[e.key] || 0;
    const items = [[0, `Inherit: ${SEV_NAMES[inh]} (${g?.sev[e.key] ? `group ${g.name}` : 'default'})`], ...SEV_NAMES.slice(1).map((n, i) => [i + 1, n])];
    return html`<span class="small">${e.title}</span><select name="sev-${e.key}" aria-label="${e.title}">${items.map(([v, l]) => html`<option value="${v}" ${v === own ? 'selected' : ''}>${l}</option>`)}</select>`;
  };
  return html`<div class="field">Notification severity<div class="sevgrid">${evs.map(line)}</div></div>
    <div class="dim small">Router rules in Settings → Notifications pick messages by severity. Inherit follows the group, or else the event's default.</div>`;
}
async function sevSave(sv, id, f) {
  for (const e of (sv?.events || []).filter((x) => x.kinds.includes(sv.kind))) {
    const el = f[`sev-${e.key}`];
    if (el && +el.value !== (sv.sev?.[e.key] || 0)) await POST('severity', { id, event: e.key, sev: +el.value });
  }
}async function localEditModal(a, groups, done) {  const isNew = !a;
  let pa = { agents: [], max: 200 };
  try { pa = await GET('probe-agents'); } catch { /* only Master can be chosen */ }
  const ov = await GET('overview');
  const cur = a?.local.probe?.id || '';
  const sv = isNew ? null : await GET(`severity?id=${a.id}`).catch(() => null);
  const m = openModal(html`<h3>${isNew ? 'Add an agentless device' : `Edit ${a.name}`}</h3>
    <form class="form" data-submit="save">
      <label class="field">Name<input type="text" name="name" value="${a?.name || ''}" maxlength="64" placeholder="e.g. printer-hall" required ${isNew ? raw('autofocus') : ''}></label>
      <label class="field">IP address or name<input type="text" name="address" value="${a?.local.address || ''}" placeholder="e.g. 192.168.5.20 or nas.example.lan" required spellcheck="false" autocomplete="off"></label>
      <div class="dim small">${ADDR_HINT}${isNew ? '' : ' A new address starts all checks over.'}</div>
      <div class="field">Checked by${pick('probe', probeItems(pa, cur, a?.local.probe?.name), cur)}</div>
      <div class="dim small">Master: the master checks the device itself. An agent: that agent checks it, for a network the master cannot reach; its results come in with the agent's contact. ${isNew ? '' : 'The history is kept when this changes.'}
        Only agents with Remote probe switched on are listed; switch it on on the agent's device page.</div>
      ${viaFields(ov, a)}
      <div class="dim small">${VIA_HINT}</div>
      ${switchFields(a)}
      ${offField(a)}
      ${followField(a)}
      <label class="field">Group<select name="group">${groupOptions(groups, a?.group_id || '')}</select></label>
      ${sevBlock(sv, a?.group_id || '')}
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">${isNew ? html`${icon('plus')} Add device` : 'Save'}</button></div>
    </form>`, {
    acts: {
      cancel: () => closeModal(),
      save: async (f) => {
        const body = { name: f.name.value, address: f.address.value.trim(), group_id: f.group.value, probe: f.probe.value, ...wireBody(f) };
        if (!(await unmarkOK(ov, a, f))) return;
        const res = await POST(isNew ? 'locals' : `locals/${a.id}`, body);
        if (!isNew) await sevSave(sv, a.id, f);
        closeModal();
        toast(isNew ? `${res.name} added` : 'Saved', 'ok');
        done?.(res);
      },
    },
  });
  followShow(m.el.querySelector('form'));
}
async function agentEditModal(ov, ag, done) {
  const sv = await GET(`severity?id=${ag.id}`).catch(() => null);
  openModal(html`<h3>Edit ${ag.name}</h3><form class="form" data-submit="save">
    <label class="field">Display name<input type="text" name="name" value="${ag.name}" maxlength="64" autofocus required></label>
    <div class="dim small">Host name on the device: ${ag.facts?.hostname || '—'}. Only the name shown in Coremon changes.</div>
    ${viaFields(ov, ag)}
    <div class="dim small">${VIA_HINT}</div>
    ${switchFields(ag)}
    ${ag.is_master ? '' : offField(ag)}
    <label class="field">Group<select name="group">${groupOptions(ov.groups || [], ag.group_id || '')}</select></label>
    ${sevBlock(sv, ag.group_id || '')}
    <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
    acts: {
      cancel: () => closeModal(),
      save: async (f) => { if (!(await unmarkOK(ov, ag, f))) return; await POST('agents/' + ag.id, { name: f.name.value, ...wireBody(f), group_id: f.group.value }); await sevSave(sv, ag.id, f); closeModal(); toast('Saved', 'ok'); done?.(); },
    },
  });
}
async function virtualEditModal(ov, v, done) {
  const sv = await GET(`severity?id=${v.id}`).catch(() => null);
  openModal(html`<h3>Edit ${v.name}</h3><form class="form" data-submit="save">
    <label class="field">Name<input type="text" name="name" value="${v.name}" maxlength="64" autofocus required></label>
    ${viaFields(ov, v)}
    <div class="dim small">A virtual device is not checked: it passes on the state of the devices above it.</div>
    ${switchFields(v)}
    <label class="field">Group<select name="group">${groupOptions(ov.groups, v.group_id || '')}</select></label>
    ${sevBlock(sv, v.group_id || '')}
    <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
    acts: {
      cancel: () => closeModal(),
      save: async (f) => { if (!(await unmarkOK(ov, v, f))) return; await POST(`virtuals/${v.id}`, { name: f.name.value, ...wireBody(f), group_id: f.group.value }); await sevSave(sv, v.id, f); closeModal(); toast('Saved', 'ok'); done?.(); },
    },
  });
}
const upWord = { ok: 'Online', partial: 'Partly online', down: 'Offline', wait: 'Waiting for the first ping', off: 'Not set up' };
const upClass = { ok: 'c-green', partial: 'c-amber', down: 'c-red', wait: 'dim', off: 'dim' };
function upText(u) {
  if (!u) return '';
  const ms = u.rtt_us ? ` · ${fmtMs(u.rtt_us)}` : '';
  return html`<span class="${upClass[u.state] || 'dim'}">${upWord[u.state] || u.state}</span>${u.state === 'ok' || u.state === 'partial' || u.state === 'down' ? html`<span class="dim"> · ${u.answering} of ${u.total} answering${ms}</span>` : ''}`;
}
function upFact(u, fact) {
  if (!u || !u.show_tile) return '';
  if (!u.enabled) return fact('globe', html`<a href="#/settings/upstream" title="Monitor the internet connection: Settings → Upstream">${u.name}: not set up</a>`);
  const long = u.since ? ` for ${dur(now() - u.since)}` : '', some = `${u.answering} of ${u.total} answering`;
  const body = {
    ok: html`<span class="hb-ok">${u.name} online</span><span class="hb-more">${u.answering < u.total ? some : ''}${u.rtt_us ? ` ${fmtMs(u.rtt_us)}` : ''}</span>`,
    partial: html`<span class="c-amber">${u.name} partly online${long}</span><span class="hb-more">${some}</span>`,
    down: html`<span class="c-red">${u.name} offline${long}</span>`,
  }[u.state] || `${u.name}: waiting for the first ping`;
  return fact('globe', html`<span class="hb-in" title="${u.addrs.map((a) => `${a.addr}: ${!a.at ? 'waiting' : a.ok ? fmtMs(a.rtt_us) : 'no answer'}`).join('\n')}">${body}</span>`);
}const fmtMs = (us) => (us >= 10000 ? `${Math.round(us / 1000)} ms` : `${(us / 1000).toFixed(1)} ms`);
async function localDelete(a, done) {
  if (!(await confirmBox(`Delete ${a.name}?`, 'It is no longer checked, and its history is removed. This cannot be undone.', { okText: 'Delete device', danger: true }))) return false;
  await POST(`locals/${a.id}/delete`);
  toast(`${a.name} deleted`, 'ok');
  done?.();
  return true;
}
// ---- check history: bars, graphs, range picker and zoom ----

const lastDay = (slot) => { const end = Math.floor(now() / slot) * slot; return { from: end - (86400 / slot - 1) * slot, to: end + slot, bw: slot }; };
const cellsOf = (w) => Math.max(1, Math.round((w.to - w.from) / w.bw));
function cellRange(t, w) {
  const [ad, at] = fmtDate(t).split(' '), [bd, bt] = fmtDate(t + w.bw).split(' ');
  if (w.to - w.from <= 86400 + w.bw) return `${at}–${bt}`;
  const dm = (d) => d.slice(0, 5);
  return ad === bd || bt === '00:00' ? `${dm(ad)} ${at}–${bt}` : `${dm(ad)} ${at} – ${dm(bd)} ${bt}`;
}
const tickCache = new Map();
function timeTicks(from, to) {
  const k = `${from}|${to}|${session.time_zone || ''}`;
  if (tickCache.has(k)) return tickCache.get(k);
  const span = to - from;
  const step = [1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 604800, 1209600].find((s) => span / s <= 13) || 2419200;
  const inc = step < 3600 ? 1800 : 3600, out = [];
  let days = 0;
  for (let t = Math.ceil(from / inc) * inc; t < to; t += inc) {
    const o = zparts(new Date(t * 1000)), mins = +o.hour * 60 + +o.minute;
    if (step < 86400) {
      if (mins % (step / 60) === 0) out.push({ t, label: mins === 0 && span > 86400 ? `${o.day}-${o.month}` : `${o.hour}:${o.minute}` });
    } else if (mins === 0 && days++ % (step / 86400) === 0) out.push({ t, label: `${o.day}-${o.month}` });
  }
  if (tickCache.size > 60) tickCache.clear();
  tickCache.set(k, out);
  return out;
}
const bwText = (bw) => (bw < 3600 ? `${bw / 60}-minute` : bw < 86400 ? `${+(bw / 3600).toFixed(1)}-hour` : `${+(bw / 86400).toFixed(1)}-day`);
const bwPer = (bw) => { const [v, u] = bwText(bw).split('-'); return `${v} ${u}${v === '1' ? '' : 's'}`; };

const plural = (w) => (w === 'push' ? 'pushes' : `${w}s`);
function uptimeBar(hist, { word = 'ping', compact = false, zoom = false, canOff = false } = {}, w = lastDay(900)) {
  const by = new Map((hist || []).map((h) => [h.t, h])), n = cellsOf(w);
  const cells = [];
  for (let i = 0; i < n; i++) {
    const t = w.from + i * w.bw, h = by.get(t);
    const unr = h && h.ok < h.n && (h.u || 0) >= h.n - h.ok;
    const cls = !h ? 'none' : h.ok === h.n ? 'ok' : canOff ? (h.ok ? 'ok' : 'idle') : unr ? 'unr' : h.ok === 0 ? 'bad' : 'part';
    const why = (h && h.f && h.ok < h.n ? `, failed: ${stepLabel(h.f)}` : '') + (h?.u ? `, ${h.u} while unreachable behind a device that was down, off or in maintenance` : '');
    cells.push(html`<span class="${cls}" title="${cellRange(t, w)}: ${!h ? `no ${plural(word)}` : `${h.ok} of ${h.n} ${h.n === 1 ? word : plural(word)} ${word === 'ping' ? 'answered' : word === 'reading' ? 'within the limit' : word === 'push' ? 'on time' : 'up'}${why}`}"></span>`);
  }
  const bar = html`<div class="upbar ${compact ? 'mini' : ''} ${n > 120 ? 'dense' : ''}">${cells}</div>`;
  const zb = zoom ? html`<div class="hbar" data-zf="${w.from}" data-zt="${w.to}">${bar}</div>` : bar;
  if (compact) return zb;
  if (!zoom) return html`${bar}<div class="upaxis"><span>24 hours ago</span><span>now</span></div>`;
  const ticks = timeTicks(w.from, w.to);
  return html`${zb}<div class="upx">${ticks.map((k) => html`<span style="left:${((k.t - w.from) / (w.to - w.from)) * 100}%">${k.label}</span>`)}</div>`;
}
function lineGraph(w, pts, o) {
  const n = cellsOf(w), by = new Map((pts || []).map((r) => [r.t, r]));
  const slots = [];
  for (let i = 0; i < n; i++) { const t = w.from + i * w.bw; slots.push({ i, t, r: by.get(t) }); }
  if (!slots.some((s) => s.r)) return html`<div class="dim small">${o.empty}</div>`;
  const nice = (v) => { const p = 10 ** Math.floor(Math.log10(v)); for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p; return 10 * p; };
  const top0 = Math.max(o.limit ?? 0, ...slots.map((s) => (s.r ? o.top(s.r) : 0)));
  const step = o.pct ? 20 : nice(Math.max(top0, 0.1) / 5), top = o.pct ? 100 : Math.max(step, Math.ceil((top0 * (o.pad || 1)) / step) * step);
  const H = 100, y = (v) => (H - (Math.min(v, top) / top) * H).toFixed(2);
  let line = '', area = '', run = [];
  const flush = () => {
    if (!run.length) return;
    const p = run.map((s) => `${s.i + 0.5},${y(o.val(s.r))}`);
    line += `M${p.join('L')}${run.length === 1 ? 'h0.01' : ''}`;
    area += `M${run[0].i + 0.5},${H}L${p.join('L')}L${run[run.length - 1].i + 0.5},${H}Z`;
    run = [];
  };
  for (const s of slots) { if (s.r && o.val(s.r) != null) run.push(s); else flush(); }
  flush();
  let bands = '', hits = '', grid = '';
  for (const s of slots) {
    if (s.r && o.bad(s.r)) bands += `<rect x="${s.i}" y="0" width="1" height="${H}" class="bad"/>`;
    hits += `<rect x="${s.i}" y="0" width="1" height="${H}" class="hit"><title>${esc(`${cellRange(s.t, w)}: ${o.tip(s.r)}`)}</title></rect>`;
  }
  const ticks = [];
  for (let v = 0; v <= top + 1e-9; v += step) ticks.push(v);
  for (const v of ticks) grid += `<line x1="0" x2="${n}" y1="${y(v)}" y2="${y(v)}"/>`;
  const xl = timeTicks(w.from, w.to), xi = (t) => (t - w.from) / w.bw;
  for (const k of xl) grid += `<line x1="${xi(k.t)}" x2="${xi(k.t)}" y1="0" y2="${H}"/>`;
  const lim = o.limit != null ? `<line class="limit" x1="0" x2="${n}" y1="${y(o.limit)}" y2="${y(o.limit)}"/>` : '';
  const fmtV = (v) => (step < 1 ? v.toFixed(step < 0.5 ? 2 : 1).replace(/\.?0+$/, '') || '0' : String(+v.toFixed(1)));
  return html`<div class="rttg">
    <div class="rttg-y">${ticks.map((v) => html`<span style="top:${100 - (v / top) * 100}%">${fmtV(v)}</span>`)}</div>
    <div class="rttg-plot hplot" ${o.zoom ? raw(`data-zf="${w.from}" data-zt="${w.to}"`) : ''}>${raw(`<svg viewBox="0 0 ${n} ${H}" preserveAspectRatio="none"><g class="grid">${grid}</g><g class="bands">${bands}</g><path class="area" d="${area}"/><path class="line" d="${line}"/>${lim}<g>${hits}</g></svg>`)}
      <div class="rttg-x">${xl.map((k) => html`<span style="left:${((k.t - w.from) / (w.to - w.from)) * 100}%">${k.label}</span>`)}</div></div>
    <div class="rttg-unit">${o.unit}</div></div>`;
}
function rttGraph(rtt, w = lastDay(300), zoom = false, canOff = false) {
  return lineGraph(w, rtt, {
    zoom, unit: 'ms', empty: zoom ? 'No round-trip times in this period.' : 'No round-trip times yet: the graph fills as pings are answered.',
    top: (r) => (r.n ? r.avg / 1000 : 0), val: (r) => (r.n ? r.avg / 1000 : null), bad: (r) => !canOff && !r.n && r.fail,
    tip: (r) => (!r ? 'no pings' : !r.n ? `no answer (${r.fail} ping${r.fail === 1 ? '' : 's'})`
      : `average ${rttText(r.avg)}, lowest ${rttText(r.min)}, highest ${rttText(r.max)} · ${r.n} answered${r.fail ? `, ${r.fail} unanswered` : ''}`),
  });
}

const MIN_ZOOM = 3600;
function histState(id, rerender) {
  const h = { range: 86400, zoom: null, data: null, key: '', at: 0, days: 7, drag: false, ac: null };
  h.win = () => (h.zoom ? { ...h.zoom } : { from: now() - h.range, to: now() });
  h.load = async (force = false) => {
    const w0 = (sel) => [...document.querySelectorAll(`#a-body ${sel}`)].map((e) => e.clientWidth).filter((x) => x > 50);
    const g = w0('.hplot'), b = w0('.hbar');
    const px = Math.round(g.length ? Math.min(...g) : b.length ? Math.max(...b) : 900);
    const key = `${h.range}|${h.zoom ? `${h.zoom.from}-${h.zoom.to}` : ''}|${px}`;
    if (!force && key === h.key && (h.zoom || now() - h.at < 60)) return;
    const w = h.win();
    h.data = await GET(`history/${id}?from=${Math.floor(w.from)}&to=${Math.ceil(w.to)}&px=${px}`);
    h.key = key; h.at = now(); h.days = h.data.days;
  };
  h.apply = async (z) => { h.zoom = z; try { await h.load(true); } finally { rerender(); } };
  h.reset = () => h.apply(null);
  h.pick = (days) => { h.range = days * 86400; return h.apply(null); };
  h.zoomTo = (a, b) => {
    if (b - a < MIN_ZOOM) { const c = (a + b) / 2; a = c - MIN_ZOOM / 2; b = c + MIN_ZOOM / 2; }
    if (b - a >= h.range * 0.999) return h.reset();
    const lo = now() - h.range, hi = now();
    if (a < lo) { b += lo - a; a = lo; }
    if (b > hi) { a -= b - hi; b = hi; }
    return h.apply({ from: Math.round(a), to: Math.round(b) });
  };
  h.zoomAt = (t, f) => { const w = h.win(), span = (w.to - w.from) * f; return h.zoomTo(t - span / 2, t + span / 2); };
  h.label = () => (h.zoom ? `${fmtDate(h.zoom.from)} – ${fmtDate(h.zoom.to)}` : h.range === 86400 ? 'last 24 hours' : `last ${h.range / 86400} days`);
  h.bind = (root) => {
    h.ac?.abort();
    h.ac = new AbortController();
    const o = { signal: h.ac.signal };
    let drag = null;
    const at = (z, x) => { const r = z.getBoundingClientRect(), f = Math.min(1, Math.max(0, (x - r.left) / r.width)); return +z.dataset.zf + f * (+z.dataset.zt - +z.dataset.zf); };
    root.addEventListener('mousedown', (e) => {
      const z = e.button === 0 && e.target.closest?.('[data-zf]');
      if (!z) return;
      e.preventDefault();
      drag = { z, x0: e.clientX, sel: null };
      h.drag = true;
    }, o);
    window.addEventListener('mousemove', (e) => {
      if (!drag || (!drag.sel && Math.abs(e.clientX - drag.x0) < 5)) return;
      const r = drag.z.getBoundingClientRect();
      if (!drag.sel) { drag.sel = document.createElement('div'); drag.sel.className = 'zsel'; drag.z.appendChild(drag.sel); }
      const a = Math.max(r.left, Math.min(drag.x0, e.clientX)), b = Math.min(r.right, Math.max(drag.x0, e.clientX));
      drag.sel.style.left = `${a - r.left}px`;
      drag.sel.style.width = `${b - a}px`;
    }, o);
    window.addEventListener('mouseup', (e) => {
      if (!drag) return;
      const d = drag;
      drag = null;
      h.drag = false;
      d.sel?.remove();
      const t0 = at(d.z, d.x0), t1 = at(d.z, e.clientX);
      if (d.sel) h.zoomTo(Math.min(t0, t1), Math.max(t0, t1));
      else h.zoomAt(t0, 0.5);
    }, o);
    root.addEventListener('contextmenu', (e) => {
      const z = e.target.closest?.('[data-zf]');
      if (!z) return;
      e.preventDefault();
      h.zoomAt(at(z, e.clientX), 2);
    }, o);
  };
  h.unbind = () => h.ac?.abort();
  return h;
}
function histTools(h) {
  const opts = [1, 7, 30, 90].filter((d) => d <= h.days);
  if (!opts.includes(h.days)) opts.push(h.days);
  return html`<div class="panel panel-pad histtools"><div class="row" style="gap:12px">
    <h2 style="margin:0">History</h2>
    <div class="tabs" style="margin:0">${opts.map((d) => html`<button class="${!h.zoom && h.range === d * 86400 ? 'on' : h.range === d * 86400 ? 'part' : ''}" data-act="hist-range" data-d="${d}">${d === 1 ? '24 hours' : `${d} days`}</button>`)}</div>
    ${h.zoom ? html`<span class="small"><span class="dim">zoomed in:</span> ${h.label()}</span>` : ''}
    <span class="spacer"></span>
    <button class="btn sm" data-act="hist-reset" ${h.zoom ? '' : 'disabled'} title="Show the whole range again">${icon('refresh')} Reset</button></div>
    <div class="dim small" style="margin-top:6px">Drag across a graph or bar to zoom into that part, click to zoom in, right-click to zoom out. Kept ${h.days} days (Settings → General).</div></div>`;
}
const histActs = (h) => ({
  'hist-range': (t) => h.pick(+t.dataset.d),
  'hist-reset': () => h.reset(),
});
const ADDR_HINT = 'IPv4 or IPv6, or a name: the system that checks the device (Checked by) looks it up in DNS before every check, IPv4 first; IPv6 only when the name has no IPv4 address and that system has IPv6 connectivity. An IP address can belong to one device only, per checking system; several devices may use the same name.';
const addrText = (L) => html`<span class="mono">${L.address}</span>${L.resolved ? html` <span class="dim small mono" title="The address the last check went to">→ ${L.resolved}</span>` : ''}`;
const STEP_LABEL = { lookup: 'Name lookup', connect: 'Connect', greeting: 'Greeting', tls: 'TLS handshake', cert: 'Certificate valid', cert_time: 'Valid in time', cert_days: 'Certificate days', http: 'HTTP status',
  query: 'Query', rcode: 'Server status', records: 'Records', expect: 'Expected value', time: 'Response time', ups: 'UPS', alarm: 'Battery and load', mains: 'Mains power' };
const stepLabel = (k) => STEP_LABEL[k] || k;
const svcProto = (s) => (isHealth(s) ? HEALTH[s.method].proto : s.method === 'os_support' ? 'OS SUPPORT' : s.method === 'push' ? 'PASSIVE PUSH' : s.method === 'pve_guest' ? `PROXMOX GUEST ${s.guest}` : s.metric ? { disk: `DISK ${s.mount}`, memory: 'MEMORY', load: 'CPU', ups_battery: 'UPS BATTERY' }[s.method] || '' : s.method === 'nut' ? `UPS ${s.ups}` : `${(s.method || 'tcp').toUpperCase()} ${s.port}`);
// The load of a container is its own CPU use, in percent.
const perCore = (s) => s.method === 'load' && s.limit_kind !== 'cpu';
const metricLimit = (s) => (s.method === 'ups_battery' ? `< ${s.limit}%` : s.method === 'disk' && s.limit_kind === 'free' ? `< ${s.limit} GB free` : perCore(s) ? `> ${s.limit} per core` : `> ${s.limit}% used`);
const metricTotal = (s) => (s.method === 'load' ? '' : (/ of (\S+ [KMGT]?B)$/.exec(s.banner || '') || [])[1] || '');
const metricVal = (s, v) => (perCore(s) ? v.toFixed(2) : s.limit_kind === 'free' ? `${v.toFixed(1)} GB` : `${Math.round(v)}%`);
const svcTarget = (s) => (s.method === 'https' ? ` · ${s.host}${s.path !== '/' ? s.path : ''}` : s.method === 'dns' ? ` · ${s.rtype} ${s.host}`
  : s.method === 'cert' ? ` · ${s.host}` : '');
const certAddr = (s) => (s.port && s.port !== 443 ? `${s.host.includes(':') ? `[${s.host}]` : s.host}:${s.port}` : s.host || '');
function svcSteps(s) {
  if (!s.steps || s.steps.length < 2 || !s.last_check || s.paused || s.reverse) return '';
  const at = s.last_error ? s.steps.indexOf(s.failed) : -1;
  if (s.last_error && at < 0) return '';
  return html`<div class="steps">${s.steps.map((k, i) => {
    const st = at < 0 || i < at ? 'ok' : i === at ? 'bad' : 'skip';
    const label = s.method === 'cert' && k === 'cert' ? 'Valid chain' : s.method === 'cert' && k === 'cert_days' ? 'Not expiring soon' : stepLabel(k);
    return html`<span class="step ${st}" title="${st === 'bad' ? s.last_error : st === 'skip' ? 'Not reached: an earlier step failed' : 'Passed'}">${st === 'ok' ? '✓' : st === 'bad' ? '✗' : '–'} ${label}</span>`;
  })}</div>`;
}
function svcState(s) {
  if (s.paused) return html`<span class="badge mute xs">paused</span>`;
  if (s.stale) return html`<span class="badge mute xs" title="${s.method === 'ups_battery' ? 'The UPS reports no percentage now.' : 'The agent is offline.'}">unknown</span>`;
  if (isHealth(s)) {
    if (!s.checked) return s.last_check ? html`<span class="badge mute xs" title="${s.banner || ''}">unknown</span>` : html`<span class="badge mute xs">waiting</span>`;
    return !s.up ? html`<span class="badge sec xs" title="${s.last_error || ''}">down</span>` : s.warn ? html`<span class="badge upd xs" title="${s.warn}">attention</span>` : html`<span class="badge ok xs">ok</span>`;
  }
  const tries = s.metric ? (n) => `${n} of ${s.readings} past the limit` : s.method === 'pve_guest' ? (n) => `${n} of ${s.readings} not running` : s.method === 'nut' ? (n) => `${n} of ${s.readings} checks` : (n) => `retry ${n} of ${s.retries}`;
  if (!s.checked) return s.fails ? html`<span class="badge upd xs" title="${s.last_error || ''}">${tries(s.fails)}</span>` : html`<span class="badge mute xs">waiting</span>`;
  const up = s.metric ? 'ok' : 'up';
  if (s.up) return s.fails ? html`<span class="badge upd xs" title="${s.last_error || ''}">${up} · ${tries(s.fails)}</span>` : html`<span class="badge ok xs">${up}</span>`;
  return html`<span class="badge sec xs" title="${s.last_error || ''}">down</span>`;
}
function pingState(P) {
  if (P.mode === 'paused') return html`<span class="badge mute xs">paused</span>`;
  if (!P.checked) return P.fails ? html`<span class="badge upd xs" title="${P.last_error || ''}">no answer ${P.fails} of ${P.down_after}</span>` : html`<span class="badge mute xs">waiting</span>`;
  if (P.up) return P.fails ? html`<span class="badge upd xs" title="${P.last_error || ''}">up · no answer ${P.fails} of ${P.down_after}</span>` : html`<span class="badge ok xs">up</span>`;
  return html`<span class="badge sec xs" title="${P.last_error || ''}">down</span>`;
}
function methodFields(m, vals, fixed = {}) {
  const v = (fd) => (fixed[fd.key] !== undefined ? fixed[fd.key] : vals && vals[fd.key] !== undefined && vals[fd.key] !== '' ? vals[fd.key] : fd.default ?? (fd.type === 'bool' ? false : ''));
  const hint = (fd) => (fd.hint ? html`<div class="dim small">${fd.hint}</div>` : '');
  return m.fields.map((fd) => {
    const val = v(fd), dis = fixed[fd.key] !== undefined ? 'disabled' : '';
    if (fd.type === 'bool') return html`<label class="checkrow"><input type="checkbox" name="f_${fd.key}" ${val ? 'checked' : ''} ${dis}> ${fd.label}</label>${hint(fd)}`;
    if (fd.type === 'limit') {
      const on = vals ? +val > 0 : true, n = +val > 0 ? +val : fd.default;
      return html`<label class="checkrow"><input type="checkbox" name="f_${fd.key}_on" ${on ? 'checked' : ''}> ${fd.label}
        <input type="number" name="f_${fd.key}" min="1" max="${fd.max}" value="${n}" style="width:${fd.max > 9999 ? 90 : 76}px;margin:0 6px"> ${fd.unit || ''}</label>${hint(fd)}`;
    }
    if (fd.type === 'select') {
      return html`<label class="field">${fd.label}<select name="f_${fd.key}">${fd.options.map((o) => html`<option value="${o}" ${o === val ? 'selected' : ''}>${o}</option>`)}</select></label>${hint(fd)}`;
    }
    if (fd.type === 'switch') {
      return html`<div class="field">${fd.label}<div class="segsw">${fd.choices.map(([k, l]) => html`<label><input type="radio" name="f_${fd.key}" value="${k}" ${k === val ? 'checked' : ''}><span>${l}</span></label>`)}</div></div>${hint(fd)}`;
    }
    return html`<label class="field">${fd.label}<input type="text" name="f_${fd.key}" value="${val}" placeholder="${fd.placeholder || ''}" maxlength="253" ${fd.key === 'host' ? 'required' : ''}></label>${hint(fd)}`;
  });
}
function methodValues(m, f) {
  const out = {};
  for (const fd of m.fields) {
    const el = f[`f_${fd.key}`];
    if (fd.type === 'bool') out[fd.key] = el.checked;
    else if (fd.type === 'limit') out[fd.key] = f[`f_${fd.key}_on`].checked ? +el.value : 0;
    else out[fd.key] = el.value.trim();
  }
  return out;
}
const ownWindow = (m) => m === 'cert' || m === 'nut' || m === 'ups_battery';
const upsOf = (dev) => (chk(dev)?.services || []).find((s) => s.method === 'nut');
function serviceModal(dev, svc, presets0, lim, methods, done) {
  const isNew = !svc;
  const presets = presets0.filter((p) => (p.method === 'ups_battery' ? upsOf(dev) : HEALTH[p.method] ? !isLocal(dev) && healthOffer(dev, p.method) && !(chk(dev)?.services || []).some((x) => x.method === p.method) : !p.agent || !isLocal(dev)));
  const canPing = isNew && (chk(dev)?.ping_mode ?? 'removed') === 'removed';
  const pingFirst = canPing && isLocal(dev);
  const p0 = presets[0];
  const s = svc || (pingFirst ?{ preset: 'ping', name: 'Ping', port: '', method: 'tcp', greeting: false, interval: lim.interval, retries: lim.retries, timeout: lim.timeout, reverse: false }
    : { preset: p0.key, name: p0.name, port: p0.port || '', method: p0.agent ? 'tcp' : p0.method || 'tcp', greeting: p0.greeting, interval: lim.interval, retries: lim.retries, timeout: lim.timeout, reverse: false });
  const groups = [...new Set(presets.map((p) => p.group))];
  const method = (k) => methods.find((m) => m.key === (k || 'tcp')) || methods[0];
  let lastPresetName = s.preset === 'ping' ? '' : (presets.find((p) => p.key === s.preset) || {}).name || '';
  const drawFields = (f, keep) => {
    const m = method(f.method.value), p = presets.find((x) => x.key === f.preset.value);
    let vals = keep ? s : null;
    if (vals && m.key === 'cert') vals = { ...vals, host: certAddr(vals) };
    if (!vals && p && m.key === 'https') vals = { cert_valid: !!p.cert_valid, cert_days: 14 };
    const fixed = p && m.key === 'tcp' ? { greeting: p.greeting } : {};
    setHTML($('#svc-fields'), html`${methodFields(m, vals, fixed)}`);
  };
  const metricDef = { disk: [90, 3], memory: [90, 5], load: [dev.own_cpu ? 90 : 1.5, 5] };
  const drawMetric = (f, p) => {
    if (HEALTH[p.method]) return setHTML($('#svc-metric'), healthFields(dev, p.method, null, p.name));
    const keep = svc && svc.preset === p.key, m = p.method;
    const kind = keep ? svc.limit_kind || 'used' : 'used';
    const disks = dev.disks || [];
    const mount = keep ? svc.mount : '/';
    const mounts = disks.some((d) => d.mount === mount) ? disks : [{ mount, fs: '', size: 0 }, ...disks];
    setHTML($('#svc-metric'), html`
      <label class="field">Name<input type="text" name="mname" value="${keep ? svc.name : p.name}" maxlength="48" required></label>
      ${m === 'disk' ? html`<label class="field">Filesystem<select name="mount">${mounts.map((d) => html`<option value="${d.mount}" ${d.mount === mount ? 'selected' : ''}>${d.mount}${d.fs ? ` — ${d.dev ? `${d.dev}, ` : ''}${d.fs}, ${bytes(d.size)}` : ''}</option>`)}</select></label>` : ''}
      <div class="row" style="gap:12px;align-items:flex-end">
        ${m === 'disk' ? html`<label class="field" style="flex:1">Limit on<select name="kind" data-change="mkind"><option value="used" ${kind === 'used' ? 'selected' : ''}>Percent used</option><option value="free" ${kind === 'free' ? 'selected' : ''}>GB free</option></select></label>` : ''}
        <label class="field" style="flex:1"><span id="m-lim-lbl"></span><input type="number" name="limit" step="any" min="0" value="${keep ? svc.limit : metricDef[m][0]}" required></label>
        <label class="field" style="flex:1">Readings in a row<input type="number" name="readings" min="1" max="30" value="${keep ? svc.readings : metricDef[m][1]}" required></label></div>
      <div class="dim small">${m === 'load' && dev.own_cpu
        ? 'The CPU time the container itself uses, over the past minute; 100% is all its cores busy.'
        : m === 'load' ? 'The 1-minute load average divided by the number of CPU cores.'
        : m === 'memory' ? 'Used memory is the total minus what the system can still give out without swapping; swap is not looked at. Above 90% for 5 minutes is the usual alarm.'
          : 'As df: the space reserved for root counts as used. Percent used suits most disks; GB free suits large ones.'}
        Measured by the agent on the device every minute and sent with its regular contact: the service is down after this many readings in a row past the limit, and up again at the first reading within it.</div>`);
    metricLabel(f);
  };
  const metricLabel = (f) => {
    const m = presets.find((x) => x.key === f.preset.value)?.method, free = f.kind?.value === 'free';
    $('#m-lim-lbl').textContent = m === 'load' && !dev.own_cpu ? 'Down above (load per core)' : free ? 'Down below (GB free)' : 'Down above (% used)';
  };
  // UPS (NUT): the names come from the NUT server on the device's address.
  let upsAsk = 0, upsList = [];
  const drawUPS = (f, p) => {
    const cur = svc && svc.preset === p.key ? svc : null;
    setHTML($('#svc-metric'), html`
      <div class="row" style="gap:12px;align-items:flex-end">
        <label class="field" style="flex:2">Name<input type="text" name="mname" value="${cur ? cur.name : 'UPS'}" maxlength="48" required></label>
        <label class="field" style="flex:1">Port<input type="number" name="uport" min="1" max="65535" value="${cur ? cur.port : p.port}" required data-change="uport"></label></div>
      <label class="field">UPS<select name="ups" required data-change="ups"></select></label>
      <div id="ups-info"></div>
      <div class="dim small">Reads the UPS from the NUT server on this device, every minute. Down at once when the battery is low or must be replaced, on overload, or when the UPS does not answer; down after 3 checks in a row on battery. Only reads: nothing is changed on the UPS.</div>`);
    loadUPS(f, cur?.ups || '');
  };
  const drawBattery = (f, p) => {
    const cur = svc && svc.preset === p.key ? svc : null;
    setHTML($('#svc-metric'), html`
      <div class="row" style="gap:12px;align-items:flex-end">
        <label class="field" style="flex:2">Name<input type="text" name="mname" value="${cur ? cur.name : p.name}" maxlength="48" required></label>
        <label class="field" style="flex:1">Down below (%)<input type="number" name="limit" min="1" max="99" value="${cur ? cur.limit : 50}" required data-change="battery"></label></div>
      <div id="bat-info"></div>
      <div class="dim small">Read together with the UPS service of this device, every minute. Down at the first reading below the limit.</div>`);
    showBattery(f);
  };
  const showBattery = (f) => {
    const now = upsOf(dev)?.ups_now?.charge;
    setHTML($('#bat-info'), now == null ? html`<div class="c-amber small">The UPS reports no battery percentage now.</div>`
      : html`<div class="small">Now: ${Math.round(now)}%</div>${now < +f.limit.value ? html`<div class="c-amber small">The battery is already below ${f.limit.value}%: it would be down right away.</div>` : ''}`);
  };
  const loadUPS = async (f, keep) => {
    const n = ++upsAsk, box = () => (n === upsAsk && f.isConnected && f.ups ? $('#ups-info') : null);
    const names = (l) => setHTML(f.ups, html`${l.map((u) => html`<option value="${u.name}" ${u.name === keep ? 'selected' : ''}>${u.name}${u.desc ? ` — ${u.desc}` : ''}</option>`)}`);
    upsList = [];
    names(keep ? [{ name: keep }] : []);
    setHTML($('#ups-info'), html`<div class="row dim small"><span class="spin"></span> Asking the NUT server for its UPSes…</div>`);
    try {
      const { list } = await POST(`locals/${dev.id}/ups`, { port: +f.uport.value });
      if (!box()) return;
      upsList = list;
      names(keep && !list.some((u) => u.name === keep) ? [{ name: keep }, ...list] : list);
      if (list.length) showUPS(f);
      else setHTML(box(), html`<div class="notice red small" style="margin:0">The NUT server has no UPS.</div>`);
    } catch (e) {
      if (box()) setHTML(box(), html`<div class="notice red small" style="margin:0">${e.message} <a href="#" data-act="ups-again">Try again</a></div>`);
    }
  };
  const showUPS = (f) => {
    const u = upsList.find((x) => x.name === f.ups.value);
    if (!upsList.length) return;
    setHTML($('#ups-info'), !u ? html`<div class="notice red small" style="margin:0">The NUT server does not know ${f.ups.value}.</div>`
      : u.error ? html`<div class="notice red small" style="margin:0">${u.error}</div>`
        : html`<div class="small">Now: ${u.text}</div>`);
  };
  let lastPreset = s.preset || ''; // the service the Check list was last built for
  const fill = (f) => {
    if (f.preset.value === 'push') { closeModal(); pushModal(dev, null, done); return; }
    const ping = f.preset.value === 'ping';
    const p = presets.find((x) => x.key === f.preset.value), ups = p?.method === 'nut', bat = p?.method === 'ups_battery', met = !!p?.agent || ups || bat;
    for (const n of ['name', 'port', 'method', 'interval', 'retries', 'timeout']) f[n].disabled = ping || met;
    $('#svc-tcp').style.display = ping || met ? 'none' : '';
    $('#svc-ping').style.display = ping ? '' : 'none';
    $('#svc-metric').style.display = met ? '' : 'none';
    const cert = p?.method === 'cert';
    $('#svc-title').textContent = isNew ? `Add a service to ${dev.name}${addr && (!met || ups) && !ping && !cert ? ` on ${addr}` : ''}` : `Edit ${s.name}`;
    $('#svc-port').style.display = cert ? 'none' : '';
    if (isNew && cert && +f.interval.value === lim.interval) f.interval.value = 3600;
    if (isNew && !cert && +f.interval.value === 3600) f.interval.value = lim.interval;
    if (!met) setHTML($('#svc-metric'), '');
    if (ping) return setHTML($('#svc-fields'), '');
    if (met) {
      lastPreset = f.preset.value;
      setHTML($('#svc-fields'), '');
      return ups ? drawUPS(f, p) : bat ? drawBattery(f, p) : drawMetric(f, p);
    }
    f.port.disabled = !!p;
    const allowed = p ? methods.filter((m) => (p.methods || ['tcp']).includes(m.key)) : methods.filter((m) => m.key !== 'cert' && m.key !== 'nut');
    let cur = f.method.value;
    if (f.preset.value !== lastPreset) cur = p ? (p.methods || ['tcp'])[0] : 'tcp';
    if (!allowed.some((m) => m.key === cur)) cur = allowed[0].key;
    lastPreset = f.preset.value;
    setHTML(f.method, html`${allowed.map((m) => html`<option value="${m.key}">${m.name}</option>`)}`);
    f.method.value = cur;
    f.method.disabled = allowed.length < 2;
    f.method.title = allowed.length < 2 ? `The only check that suits ${p.name}` : '';
    if (p) {
      f.port.value = p.port;
      if (!f.name.value || f.name.value === lastPresetName || f.name.value === 'Ping') f.name.value = p.name;
      lastPresetName = p.name;
    } else if (lastPresetName || f.name.value === 'Ping') {
      if (f.name.value === lastPresetName || f.name.value === 'Ping') f.name.value = '';
      f.port.value = ''; lastPresetName = '';
    }
    drawFields(f, f.preset.value === (s.preset || '') && f.method.value === (s.method || 'tcp'));
  };
  const addr = chk(dev)?.address || (dev.check_addrs || [])[0] || '';
  openModal(html`<h3 id="svc-title">${isNew ? `Add a service to ${dev.name}` : `Edit ${s.name}`}</h3>
    <form class="form" data-submit="save">
      <label class="field">Service<select name="preset" data-change="preset">
        ${presets.filter((p) => p.agent).map((p) => html`<option value="${p.key}" ${s.preset === p.key ? 'selected' : ''}>${p.name}</option>`)}
        ${canPing ? html`<option value="ping" ${pingFirst ? 'selected' : ''}>Ping (ICMP)</option>` : ''}
        ${isNew ? html`<option value="push">Passive Push (the device or a job calls Coremon)</option>` : ''}
        ${presets.filter((p) => ownWindow(p.method)).map((p) => html`<option value="${p.key}" ${s.preset === p.key ? 'selected' : ''}>${p.name}</option>`)}
        ${groups.map((g) => presets.filter((p) => p.group === g && !p.agent && !ownWindow(p.method)).map((p) => html`<option value="${p.key}" ${s.preset === p.key ? 'selected' : ''}>${p.name} (${p.port})</option>`))}
        <option value="" ${!s.preset ? 'selected' : ''}>Custom port…</option></select></label>
      <div class="notice blue" id="svc-ping" style="margin:0;display:none">The ping uses the same settings for every device: every ${lim.ping_interval} s, down after ${lim.ping_down_after} unanswered pings (Settings → General → Ping).${isLocal(dev) ? '' : ' It shows whether the address answers; the device\'s own status still comes from its agent.'}</div>
      <div id="svc-metric" class="stack" style="gap:12px;display:none"></div>
      <div id="svc-tcp" class="stack" style="gap:12px">
      <div class="row" style="gap:12px;align-items:flex-end">
        <label class="field" style="flex:2">Name<input type="text" name="name" value="${s.name}" maxlength="48" required></label>
        <label class="field" style="flex:1" id="svc-port">Port<input type="number" name="port" min="1" max="65535" value="${s.port}" required></label>
        <label class="field" style="flex:1">Check<select name="method" data-change="method">${methods.map((m) => html`<option value="${m.key}" ${(s.method || 'tcp') === m.key ? 'selected' : ''}>${m.name}</option>`)}</select></label></div>
      <div id="svc-fields" class="stack" style="gap:10px"></div>
      <div class="row" style="gap:12px">
        <label class="field" style="flex:1">Heartbeat interval (s)<input type="number" name="interval" min="${lim.interval_min}" max="${lim.interval_max}" value="${s.interval}" required></label>
        <label class="field" style="flex:1">Retries<input type="number" name="retries" min="0" max="${lim.retries_max}" value="${s.retries}" required></label>
        <label class="field" style="flex:1">Request timeout (s)<input type="number" name="timeout" min="${lim.timeout_min}" max="${lim.timeout_max}" value="${s.timeout}" required></label></div>
      <div class="dim small">Checked every ${lim.interval_min}–${lim.interval_max} s (default ${lim.interval}). After a failed check up to ${lim.retries_max} retries follow, 30 s apart, before the service is marked down. The timeout limits each step: connecting, waiting for the greeting, the TLS handshake, the HTTP answer and the DNS answer.</div>
      </div>
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">${isNew ? html`${icon('plus')} Add service` : 'Save'}</button></div>
    </form>`, {
    wide: true,
    acts: {
      cancel: () => closeModal(),
      preset: (t) => fill(t.form),
      method: (t) => drawFields(t.form, t.form.preset.value === (s.preset || '') && t.form.method.value === (s.method || 'tcp')),
      uport: (t) => loadUPS(t.form, t.form.ups.value),
      ups: (t) => showUPS(t.form),
      battery: (t) => showBattery(t.form),
      'ups-again': () => { const f = $('.modal form'); loadUPS(f, f.ups.value); },
      mkind: (t) => { t.form.limit.value = t.value === 'free' ? 10 : 90; metricLabel(t.form); },
      save: async (f) => {
        if (f.preset.value === 'ping') {
          const res = await POST(`locals/${dev.id}/pingstate`, { state: 'on' });
          closeModal();
          toast('Ping added — the first ping follows within seconds', 'ok');
          return done?.(res);
        }
        const p = presets.find((x) => x.key === f.preset.value);
        if (p?.method === 'nut') {
          const body = { preset: p.key, name: f.mname.value, port: +f.uport.value, ups: f.ups.value };
          const res = await POST(isNew ? `locals/${dev.id}/services` : `locals/${dev.id}/services/${svc.id}`, body);
          closeModal();
          toast(isNew ? `${body.name} added — the first check follows within seconds` : 'Saved', 'ok');
          return done?.(res);
        }
        if (p?.method === 'ups_battery') {
          const body = { preset: p.key, name: f.mname.value, limit: +f.limit.value };
          const res = await POST(isNew ? `locals/${dev.id}/services` : `locals/${dev.id}/services/${svc.id}`, body);
          closeModal();
          toast(isNew ? `${body.name} added` : 'Saved', 'ok');
          return done?.(res);
        }
        if (HEALTH[p?.method]) {
          const res = await POST(`locals/${dev.id}/services`, { preset: p.key, ...healthBody(dev, p.method, f) });
          closeModal();
          toast(`${f.mname.value} added: the agent reads it now, the result follows within a minute or two`, 'ok');
          return done?.(res);
        }
        if (p?.agent) {
          const body = { preset: p.key, name: f.mname.value, limit: +f.limit.value, readings: +f.readings.value };
          if (p.method === 'disk') Object.assign(body, { mount: f.mount.value, limit_kind: f.kind.value });
          const res = await POST(isNew ? `locals/${dev.id}/services` : `locals/${dev.id}/services/${svc.id}`, body);
          closeModal();
          toast(isNew ? `${body.name} added — the agent sends its first reading within a minute` : 'Saved', 'ok');
          return done?.(res);
        }
        const m = method(f.method.value);
        const body = { preset: f.preset.value, name: f.name.value, method: m.key, interval: +f.interval.value, retries: +f.retries.value, timeout: +f.timeout.value,
          reverse: false, ...methodValues(m, f) };
        if (!f.preset.value) body.port = +f.port.value;
        const res = await POST(isNew ? `locals/${dev.id}/services` : `locals/${dev.id}/services/${svc.id}`, body);
        closeModal();
        toast(isNew ? `${body.name} added — the first check follows within seconds` : 'Saved', 'ok');
        done?.(res);
      },
    },
  });
  fill($('.modal form'));
}
function certModal(s) {
  const c = s?.cert;
  if (!c) return;
  const days = (t) => Math.floor((t - now()) / 86400);
  const until = (t) => {
    const d = days(t);
    return html`${fmtDate(t)} <span class="${d < 0 ? 'c-red' : d < (s.cert_days || 10) ? 'c-amber' : 'dim'}">(${d < 0 ? `expired ${-d} day${d === -1 ? '' : 's'} ago` : `${d} day${d === 1 ? '' : 's'} left`})</span>`;
  };
  const row = (k, v) => html`<tr><th>${k}</th><td>${v}</td></tr>`;
  const entry = (e, i) => html`<div class="panel panel-pad certbox">
    <div class="row" style="margin-bottom:8px"><b>${i === 0 ? 'Server certificate' : e.ca ? `Certificate authority ${i}` : `Intermediate ${i}`}</b></div>
    <table class="certtbl">
      ${row('Subject', html`<span class="mono small">${e.subject}</span>`)}
      ${e.names?.length ? row(`Valid names (${e.names.length})`, html`<div class="certnames">${e.names.map((n) => html`<span class="mono small">${n}</span>`)}</div>`) : ''}
      ${row('Issued by', html`<span class="mono small">${e.issuer}</span>`)}
      ${row('Valid from', fmtDate(e.not_before))}
      ${row('Valid until', until(e.not_after))}
      ${row('Key', e.key)}
      ${row('Signature', e.sigalg)}
      ${row('Serial number', html`<span class="mono small">${e.serial}</span>`)}
      ${row('SHA-256 fingerprint', html`<span class="mono small certfp">${e.sha256}</span>`)}
    </table></div>`;
  openModal(html`<h3>${s.name}: ${certAddr(s)}</h3>
    <div class="dim small" style="margin:-6px 0 12px">As seen by the last check${s.last_check ? html`, ${when(s.last_check)}` : ''}.</div>
    ${s.last_error ? html`<div class="notice red" style="margin-bottom:12px">${s.last_error}</div>` : ''}
    <table class="certtbl" style="margin-bottom:12px">
      ${row('Connected to', html`<span class="mono small">${c.addr}</span> <span class="dim small">(this device's address)</span>`)}
      ${row('Protocol', `${c.tls}${c.cipher ? ` · ${c.cipher}` : ''}`)}
    </table>
    <div class="stack" style="gap:12px">${(c.chain || []).map(entry)}</div>
    <div class="actions"><button type="button" class="btn primary" data-act="close">Close</button></div>`, {
    wide: true,
    acts: { close: () => closeModal() },
  });
}
async function checksModal(a, done) {
  let pa = { agents: [], max: 200 };
  try { pa = await GET('probe-agents'); } catch { /* only Master can be chosen */ }
  const addrs = a.check_addrs || [];
  const L = a.checks || { address: addrs[0] || '', probe: null }, cur = L.probe?.id || '';
  const other = !addrs.includes(L.address);
  openModal(html`<h3>Checks of ${a.name}</h3>
    <form class="form" data-submit="save">
      <label class="field">Address<select name="addr" data-change="addr">
        ${addrs.map((ip) => html`<option value="${ip}" ${ip === L.address ? 'selected' : ''}>${ip}</option>`)}
        <option value="" ${other ? 'selected' : ''}>Other address…</option></select></label>
      <label class="field" id="ck-other" style="${other ? '' : 'display:none'}">Other address<input type="text" name="other" value="${other ? L.address : ''}" placeholder="e.g. 192.168.5.20" spellcheck="false" autocomplete="off"></label>
      <div class="dim small">One of the addresses the agent reports, or another one such as a virtual IP. IPv4 or IPv6, no host names: Coremon does not rely on DNS (an HTTPS check has its own hostname). A new address starts all checks over.</div>
      <div class="field">Checked by${pick('probe', probeItems(pa, cur, L.probe?.name, a.id), cur)}</div>
      <div class="dim small">Master: the master checks the services itself. An agent: that agent checks them, for example from another network. Never the device's own agent: a check from outside also notices when the device is unreachable. The history is kept when this changes.</div>
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div>
    </form>`, {
    acts: {
      cancel: () => closeModal(),
      addr: (t) => { $('#ck-other').style.display = t.value ? 'none' : ''; },
      save: async (f) => {
        const address = f.addr.value || f.other.value.trim();
        const res = await POST(`agents/${a.id}/checks`, { address, probe: f.probe.value });
        closeModal();
        toast('Saved', 'ok');
        done?.(res);
      },
    },
  });
}
function VirtualPage([id]) {
  const st = { d: null };
  const sst = { data: { agent: null }, checking: new Set(), pinging: false };
  function pushes(v) {
    sst.data.agent = v;
    const L = v.checks;
    return html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:10px"><h2 style="margin:0">Passive Pushes</h2><span class="spacer"></span>
        ${ifChange(html`<button class="btn primary sm" data-act="hb-add">${icon('plus')} Add Passive Push</button>`)}</div>
      <div class="dim small" style="margin-bottom:10px">Devices or jobs elsewhere, such as a backup in the cloud, report here by calling an address. A missed push makes ${v.name} a Problem.</div>
      ${L?.services?.length ? servicesTable(sst, L) : html`<div class="dim small">No Passive Pushes</div>`}</div>`;
  }
  function render() {
    const d = st.d, v = (d.virtuals || []).find((x) => x.id === id);
    if (!v) { location.hash = '#/devices/' + backSub(); return; }
    if (v.special) { location.hash = '#/settings/upstream'; return; }
    const g = d.groups.find((x) => x.id === v.group_id);
    const below = [...d.agents, ...virtualDevs(d)].filter((a) => a.via?.id === id).sort(byName);
    const kind = (a) => (isVirtual(a) ? 'virtual' : isLocal(a) ? 'agentless' : 'agent');
    setHTML($('#v-page'), html`
      ${crumbs(v.name)}
      <div class="page-head syshead">
        <div class="headinfo"><div class="row">${agentDot(v)}<h1>${v.name}</h1>
          <span class="tag">${icon('folder')} ${g ? g.name : 'Ungrouped'}</span><span class="verpill loc" title="Not checked: it passes on the state of the devices above it">virtual</span>${roleTags(v)}</div>
          ${viaLine(v)}${ledRow(v)}</div>
        <span class="spacer"></span>
        ${menuButton('virtual', vmenu())}
      </div>
      ${v.unreach ? html`<div class="notice unr"><b>Unreachable</b> — <a href="#/device/${v.unreach.id}"><b>${v.unreach.name}</b></a>, which it is connected via, is down or in maintenance. The devices connected via this one are cut off too.</div>` : ''}
      ${pushes(v)}
      ${v.switch ? switchPanel(v) : html`<div class="panel panel-pad"><h2 style="margin:0 0 8px">Connected via this device</h2>
        ${below.length ? html`<table class="tbl"><tbody>${below.map((a) => html`<tr><td class="nowrap">${agentDot(a)} <a href="#/device/${a.id}"><b>${a.name}</b></a></td><td class="muted">${kind(a)}</td><td class="mono small">${devIP(a) || html`<span class="dim">—</span>`}</td></tr>`)}</tbody></table>`
          : html`<div class="dim small">No devices are connected via it.</div>`}</div>`}`);
  }
  const refresh = () => view?.refresh?.();
  const vmenu = () => (canChange() ? [['edit', 'edit', 'Edit', { title: 'Name, Connected via, switch, access point and group' }], ['delete', 'trash', 'Delete…', { danger: true }]] : []);
  const sacts = serviceActs(sst, id, refresh);
  return {
    interval: 5000,
    menu: vmenu,
    mount(el) { el.innerHTML = '<div id="v-page"></div>'; },
    async refresh() { const d = await GET('overview'); d.groups ||= []; st.d = d; render(); },
    acts: {
      'svc-edit': sacts['svc-edit'],
      'svc-pause': sacts['svc-pause'],
      'svc-delete': sacts['svc-delete'],
      'hb-add': () => pushModal(sst.data.agent, null, refresh),
      edit: () => virtualEditModal(st.d, st.d.virtuals.find((x) => x.id === id), refresh),
      delete: async () => {
        const v = st.d.virtuals.find((x) => x.id === id);
        if (!(await confirmBox(`Delete ${v.name}?`, 'Devices connected via it are then connected via nothing. This cannot be undone.', { okText: 'Delete device', danger: true }))) return;
        await POST(`virtuals/${id}/delete`);
        toast(`${v.name} deleted`, 'ok');
        location.hash = '#/devices/' + backSub();
      },
    },
  };
}

// Detailed scan (device page): only what answered; nothing is good or bad.
function portsPanel(a) {
  const p = a.ports;
  if (!p) return '';
  const last = Math.max(0, ...p.hosts.map((h) => h.at));
  const why = p.off ? 'The detailed scan is switched off (Settings → Network scan)' : p.outside ? 'This device is not in a scanned subnet' : p.by_down ? `${p.by.name} is unavailable` : p.scanning ? 'Scanning…' : 'Try the well-known ports of this device now';
  const can = !p.off && !p.outside && !p.scanning && !p.by_down;
  const btn = ifChange(html`<button class="btn sm" data-act="ports-scan" ${can ? '' : 'disabled'} title="${why}">${p.scanning ? html`<span class="spin"></span>` : icon('refresh')} Scan now</button>`);
  const info = [last ? `Last scan ${r(when(last))}` : '', p.by ? `by ${r(html`<a href="#/device/${p.by.id}">${p.by.name}</a>`)}` : '', p.by_down ? `${r(html`${p.by.name}`)} is unavailable` : '', p.off ? 'switched off' : ''].filter(Boolean).join(' · ');
  const host = (h) => (h.error ? html`<div class="dim small">Could not scan: ${h.error}</div>`
    : !h.at ? html`<div class="dim small">Not scanned yet</div>`
      : !h.open.length ? html`<div class="dim small">No open ports found</div>`
        : html`<div class="portlist">${h.open.map((o) => html`<div>Port ${o.port}${o.name ? html` <span class="dim">(${o.name})</span>` : ''}</div>`)}</div>`);
  const body = p.outside ? html`<div class="dim small">Not in a scanned subnet</div>`
    : p.hosts.length > 1 ? p.hosts.map((h, i) => html`<div style="${i ? 'margin-top:12px' : ''}"><div class="mono small" style="margin-bottom:6px">${h.ip}</div>${host(h)}</div>`)
      : host(p.hosts[0]);
  return html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:12px"><h2 style="margin:0">Detailed scan</h2><span class="spacer"></span><span class="muted small">${raw(info)}</span>${btn}</div>${body}</div>`;
}
async function portsScan(id, refresh) {
  const res = await POST(`devices/${id}/ports/scan`);
  toast(res.started ? 'Detailed scan started' : 'A scan is already running', 'ok');
  setTimeout(refresh, 800);
}

function checkHistory(L, h, agentless, dev) {
  const canOff = !!dev?.can_be_off;
  if (!L) return '';
  const P = L.ping_info, on = L.ping, svcs = L.services || [];
  const H = h.data, bw = H ? H.bar : lastDay(900), gw = H ? H.graph : lastDay(300);
  const pingH = H ? H.ping : P, svcH = (s) => (H ? H.services?.[s.id] || { hist: [], uptime: -1 } : s);
  const showPing = agentless || P || (pingH?.hist || []).length;
  if (!showPing && !svcs.length) return '';
  const title = h.label();
  const word = (s) => (s.metric || isHealth(s) || s.method === 'pve_guest' ? 'reading' : s.method === 'push' ? 'push' : 'check');
  const ping = html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:12px"><h2 style="margin:0">Ping, ${title}</h2><span class="spacer"></span>
      ${!P ? html`<span class="dim small">not pinged</span>` : pingH.uptime >= 0 ? html`<span class="muted small">${pctText(pingH.uptime)} of the pings answered${on ? '' : ' (paused)'}</span>` : html`<span class="dim small">${on ? (H ? 'no pings in this period' : 'no pings yet') : 'paused'}</span>`}</div>
      ${uptimeBar(pingH ? pingH.hist : [], { zoom: true, canOff }, bw)}
      <div class="row dim small" style="margin-top:10px;gap:14px">${canOff ? html`<span><i class="lg ok"></i>on</span><span><i class="lg idle"></i>off</span>` : html`<span><i class="lg ok"></i>all answered</span><span><i class="lg part"></i>some answered</span><span><i class="lg bad"></i>none answered</span><span><i class="lg unr"></i>unreachable</span>`}<span><i class="lg none"></i>no pings</span></div>
      ${pingH ? html`<div class="row" style="margin:22px 0 10px"><h3 style="margin:0">Round-trip time</h3><span class="spacer"></span><span class="dim small">average per ${bwPer(gw.bw)} · point at the graph for lowest and highest</span></div>${rttGraph(pingH.rtt, gw, true, canOff)}` : ''}</div>`;
  const services = html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:12px"><h2 style="margin:0">Services, ${title}</h2><span class="spacer"></span>
      <button class="btn sm" data-act="tab" data-t="services">${canChange() ? 'Configure' : 'Details'}</button></div>
      ${svcs.length ? html`<div class="svcsum">${svcs.map((s) => html`
        <div class="svcsum-row ${s.paused ? 'paused' : ''}"><div class="svcsum-name">${svcState(s)} <b>${s.name}</b> <span class="dim small mono">${svcProto(s)}</span>${s.reverse ? html` <span class="badge info xs" title="Reverse mode: reachable counts as down">reverse</span>` : ''}
          ${s.last_error && !s.paused && !(s.up && !s.fails) ? html`<span class="svcsum-why c-red" title="${s.last_error}">${s.failed ? `${stepLabel(s.failed)}: ` : ''}${s.last_error}</span>` : s.warn ? html`<span class="svcsum-why c-amber" title="${s.warn}">${s.warn}</span>` : ''}</div>
          ${s.method === 'os_support' ? html`<div class="svcsum-bar">${supportLine(dev?.os_support, s, dev?.enrolled_at)}</div><div class="svcsum-pct"></div></div>` : html`
          <div class="svcsum-bar">${uptimeBar(svcH(s).hist, { word: word(s), compact: true, zoom: true, canOff }, bw)}</div>
          <div class="svcsum-pct dim small">${svcH(s).uptime >= 0 ? `${pctText(svcH(s).uptime)} ${word(s) === 'reading' ? 'ok' : word(s) === 'push' ? 'pushes on time' : 'up'}` : H ? `no ${plural(word(s))} in this period` : `no ${plural(word(s))} yet`}</div></div>`}`)}</div>`
        : html`<div class="dim small">No services</div>`}</div>`;
  return html`${histTools(h)}${showPing ? ping : ''}${agentless || svcs.length ? services : ''}`;
}

function LocalPage([id, tab]) {
  const st = { data: null, pinging: false, tab: tab === 'services' ? 'services' : 'system', checking: new Set(), snmp: null, openPorts: new Set() };
  st.hr = histState(id, () => render());
  const pingNote = (L) => (L.ping_mode === 'paused' ? 'Ping is paused for this device.' : 'This device is not pinged.');
  function systemTab(a, L) {
    const P = L.ping_info, on = L.ping, out = probeOut(a), fcls = a.can_be_off ? 'muted' : L.checked && !L.up ? 'c-red' : 'c-amber';
    const status = a.maint ? html`<span class="badge info xs">maintenance</span>` : out ? html`<span class="badge mute xs" title="${out.note}">unknown</span>` : !L.checked ? html`<span class="badge mute xs">waiting</span>` : L.up ? html`<span class="badge ok xs">up</span>` : a.unreach ? html`<span class="badge unr xs" title="${unrText(a)}">unreachable</span>` : isOff(a) ? html`<span class="badge mute xs">off</span>` : html`<span class="badge sec xs">down</span>`;
    const svcs = L.services || [];
    const kv = [
      ['Status', html`${status} ${L.checked ? `since ${fmtDate(L.since)}` : ''}`],
      ['Address', html`${addrText(L)}${L.points_to ? html` <span class="dim small">(<a href="#/device/${L.points_to.id}">${L.points_to.name}</a>)</span>` : ''}`],
      ['Brand', L.brand || '—'], ['Model', L.model || '—'], ['Software version', L.software || '—'],
      ['Ping', on ? 'on' : html`<span class="badge mute xs">${L.ping_mode === 'paused' ? 'paused' : 'not pinged'}</span>`],
      ['Round-trip time', on && L.up && L.rtt_us ? rttText(L.rtt_us) : '—'],
      ['Last ping', P?.last_check ? html`${fmtDate(P.last_check, true)}` : '—'],
      ['Last answer', !P ? '—' : P.last_up ? html`${fmtDate(P.last_up, true)}` : 'never'],
      ['Unanswered in a row', !on ? '—' : L.fails ? html`<span class="${fcls}">${L.checked && !L.up ? L.fails : `${L.fails} of ${L.down_after}`}</span>` : '0'],
      ['Last error', on && L.last_error ? html`<span class="${fcls}">${errText(L.last_error)}</span>` : '—'],
      ['Services', svcs.length ? html`<a href="#" data-act="tab" data-t="services">${svcs.length} service${svcs.length === 1 ? '' : 's'}</a>${L.svc_down ? html` · <span class="c-red">${L.svc_down} down</span>` : ''}${L.svc_paused ? html` · <span class="dim">${L.svc_paused} paused</span>` : ''}` : html`<span class="dim">none</span>`],
      ['Monitoring', 'Agentless'], ['Network switch', swText(a)], ['Access point', a.ap ? 'Yes' : 'No'], ['Can be switched off', a.can_be_off ? 'Yes' : 'No'],
      ['Follow MAC address', L.follow_mac ? html`<span class="mono">${L.follow_mac}</span>` : 'No'],
      ['Checked by', L.probe ? html`<a href="#/device/${L.probe.id}">${L.probe.name}</a> <span class="dim small">(remote probe)</span>` : 'Master'],
    ];
    return html`
      ${on ? '' : html`<div class="notice blue">${pingNote(L)} Its status comes from its running services: up while at least one is up.${canChange() ? html` ${L.ping_mode === 'paused' ? 'Resume' : 'Add'} the ping on the <a href="#" data-act="tab" data-t="services">Services</a> tab.` : ''}</div>`}
      ${L.taken ? html`<div class="notice">Its MAC address was seen on <span class="mono">${L.taken.ip}</span>, but that address belongs to <a href="#/device/${L.taken.id}">${L.taken.name}</a>. Nothing was changed.</div>` : ''}
      <div class="panel panel-pad" style="margin-bottom:16px"><div class="facts">${kv.map(([k, v]) => html`<div><div class="k">${k}</div><div class="v">${v}</div></div>`)}</div></div>
      ${switchPanel(a, st.snmp, st.openPorts)}${connPanel(a, st.conn)}${apPanel(a, st.ap)}${checkHistory(L, st.hr, true, a)}${upsGraphs(L, st.hr)}${portsPanel(a)}`;
  }
  function servicesTab(a, L) {
    const head = html`<div class="row" style="margin-bottom:12px"><span class="muted small">The ping and the services are checked ${L.probe ? html`by the agent <b>${L.probe.name}</b>, on its own schedule` : 'from the master'}.</span>
      <span class="spacer"></span>${ifChange(html`<button class="btn primary sm" data-act="svc-add">${icon('plus')} Add service</button>`)}</div>`;
    return html`${head}${servicesTable(st, L)}`;
  }
  function render() {
    const d = st.data;
    if (!d || st.hr.drag) return;
    const a = d.agent, L = a.local;
    const g = d.groups.find((x) => x.id === a.group_id);
    const out = probeOut(a);
    const state = a.maint ? 'in maintenance' : out ? unknownText(out) : !L.checked ? (L.fails ? `no answer yet (${L.fails} of ${L.down_after} checks before down)` : 'waiting for the first check') : L.up ? `up for ${dur(now() - L.since)}` : a.unreach ? `${unrText(a)}, no answer for ${dur(now() - L.since)}` : `${isOff(a) ? 'off' : 'down'} for ${dur(now() - L.since)}`;
    const total = (L.services || []).length + (L.ping_info ? 1 : 0);
    setHTML($('#a-head'), html`
      ${crumbs(a.name)}
      <div class="page-head syshead">
        <div class="headinfo"><div class="row">${agentDot(a)}<h1>${a.name}</h1>
          <span class="tag">${icon('folder')} ${g ? g.name : 'Ungrouped'}</span><span class="verpill loc" title="${L.probe ? `Checked by the agent ${L.probe.name}` : 'Monitored by the master itself'}; no agent is installed on it">agentless${L.probe ? ` · via ${L.probe.name}` : ''}</span>${roleTags(a)}</div>
          <div class="sub">${L.address}${L.resolved ? ` (${L.resolved})` : ''} · ${state}${!a.maint && !out && L.up && L.svc_down ? html` · ${L.svc_down} of ${L.svc_total} services down${L.svc_fail ? html` · <span class="c-red">${L.svc_fail.name}: ${L.svc_fail.error || 'down'}</span>` : ''}` : ''}</div>
          ${viaLine(a)}${ledRow(a)}</div>
        <span class="spacer"></span>
        <button class="btn sm" data-act="ping" ${st.pinging || !L.ping || L.probe ? 'disabled' : ''} title="${L.probe ? `Checked by ${L.probe.name} on its own schedule` : L.ping ? 'Ping the device now' : pingNote(L)}">${st.pinging ? html`<span class="spin"></span>` : icon('pulse')} Ping now</button>
        ${a.maint ? maintButton(a) : ''}
        ${menuButton('local', lmenu(a))}
      </div>
      ${maintNotice(a)}${unrNotice(a)}
      ${out && !a.maint ? html`<div class="notice grey"><b>Unknown – ${out.note}.</b> ${{
        offline: html`The agent <a href="#/device/${out.id}">${out.name}</a> that checks this device has no contact with the master. The master does not take over: the shown results are the last ones received.`,
        cleared: html`An administrator cleared the check list of <a href="#/device/${out.id}">${out.name}</a>. Checks resume after “Resend check list” on that agent's page, or when the checks change.`,
        waiting: html`<a href="#/device/${out.id}">${out.name}</a> has not confirmed its check list yet.`,
      }[out.state] || html`Choose another agent, or the master, with Edit.`}</div>` : ''}
      ${conflictNotice(a)}`);
    setHTML($('#a-tabs'), html`<button class="${st.tab === 'system' ? 'on' : ''}" data-act="tab" data-t="system">System</button><button class="${st.tab === 'services' ? 'on' : ''}" data-act="tab" data-t="services">Services${L.svc_down ? html` <span class="badge sec">${L.svc_down}</span>` : total ? html` <span class="dim small">${total}</span>` : ''}</button>`);
    setHTML($('#a-body'), st.tab === 'services' ? servicesTab(a, L) : systemTab(a, L));
  }
  const refresh = () => view?.refresh?.();
  const sacts = serviceActs(st, id, render);
  function lmenu(a) {
    if (!canChange()) return [];
    return [['edit', 'edit', 'Edit', { title: 'Name, address, Checked by, Connected via and group' }],
      ...(a.maint ? [] : [['maint-start', 'pause', 'Maintenance', { title: 'Pause all checks.' }]]),
      ['delete', 'trash', 'Delete…', { danger: true }]];
  }
  return {
    interval: 5000,
    menu: () => (st.data ? lmenu(st.data.agent) : []),
    mount(el) { el.innerHTML = '<div id="a-head"></div><div class="tabs" id="a-tabs"></div><div id="a-body"></div>'; st.hr.bind(el); },
    unmount() { st.hr.unbind(); },
    async refresh() {
      try { st.data = await GET('agents/' + id); } catch (e) { if (/not found/.test(e.message)) { location.hash = '#/'; return; } throw e; }
      const ask = st.tab === 'system' && st.data.agent.switch && canChange();
      [st.snmp, st.ap] = await Promise.all([ask ? GET(`locals/${id}/snmp`).catch(() => null) : null, st.tab === 'system' ? apLoad(st.data.agent) : null, st.tab === 'system' ? st.hr.load().catch(() => {}) : null]);
      st.conn = st.tab === 'system' && st.data.agent.switch ? await GET(`connectivity?switch=${id}`).catch(() => null) : null;
      render();
    },
    acts: {
      ...sacts,
      ...histActs(st.hr),
      'conn-all': () => { saveFilters('coremon.log.connectivity', { switch: id }); location.hash = '#/activity/connectivity'; },
      'snmp-set': () => snmpModal(st.data.agent, st.snmp, refresh),
      'snmp-read': async () => { await POST(`locals/${id}/snmp/read`); st.snmp.reading = true; render(); setTimeout(refresh, 1500); },
      'snmp-more': (t) => { const p = t.dataset.p; if (!st.openPorts.delete(p)) st.openPorts.add(p); render(); },
      ping: sacts['svc-ping'],
      tab: (t) => { st.tab = t.dataset.t; render(); },
      'ports-scan': () => portsScan(id, refresh),
      'maint-start': () => maintStart(st.data.agent, refresh),
      'maint-end': () => maintEnd(st.data.agent, refresh),
      edit: () => localEditModal(st.data.agent, st.data.groups, refresh),
      delete: () => localDelete(st.data.agent, () => { location.hash = '#/devices/' + backSub(); }),
    },
  };
}

// ---- the Services tab: ping and services, of agentless and agent devices ----

function pauseBtn(paused, act, extra) {
  return html`<button class="btn ghost sm iconbtn" data-act="${act}" ${raw(extra)} title="${paused ? 'Resume: check it again' : 'Pause: stop checking it for now'}">${icon(paused ? 'play' : 'pause')}</button>`;
}
function servicesTable(st, L) {
  const svcs = L?.services || [], P = L?.ping_info;
  if (!svcs.length && !P) return html`<div class="panel empty">No services</div>`;
  const pingRow = P ? html`<tr class="${P.mode === 'paused' ? 'dimrow' : ''}">
        <td class="nowrap">${pingState(P)}${P.checked && P.mode !== 'paused' ? html`<div class="dim small">${dur(now() - P.since)}</div>` : ''}</td>
        <td class="nowrap"><b>Ping</b><div class="dim small mono">ICMP</div></td>
        <td class="small"><span class="dim">—</span></td>
        <td class="small nowrap">${P.up && P.rtt_us && P.mode !== 'paused' ? rttText(P.rtt_us) : html`<span class="dim">—</span>`}</td>
        <td class="small nowrap">${P.last_check ? when(P.last_check) : html`<span class="dim">waiting</span>`}${P.last_error && P.mode !== 'paused' && !(P.up && !P.fails) ? html`<div class="c-red small" style="font-weight:400">${errText(P.last_error)}</div>` : ''}</td>
        <td style="min-width:150px">${uptimeBar(P.hist, { compact: true })}<div class="dim small">${P.uptime >= 0 ? `${pctText(P.uptime)} answered` : 'no pings yet'}</div></td>
        <td class="dim small nowrap" title="The same for every device: Settings → General → Ping">every ${P.interval} s<br>down after ${P.down_after} · ${P.timeout} s</td>
        <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
          <button class="btn ghost sm iconbtn" data-act="svc-ping"title="${L.probe ? 'Checked by a remote probe on its own schedule' : 'Ping now'}" ${st.pinging || P.mode === 'paused' || L.probe ? 'disabled' : ''}>${st.pinging ? html`<span class="spin"></span>` : icon('refresh')}</button>
          ${ifChange(html`${pauseBtn(P.mode === 'paused', 'ping-pause', '')}<button class="btn danger sm iconbtn" data-act="ping-remove" title="Delete">${icon('trash')}</button>`)}</div></td>
      </tr>` : '';
    return html`<div class="panel scrollx"><table class="tbl svctbl"><thead><tr><th>Status</th><th>Service</th><th>Answer</th><th>Response</th><th>Checked</th><th>Last 24 hours</th><th>Check</th><th class="w1"></th></tr></thead>
      <tbody>${pingRow}${svcs.map((s) => (s.method === 'os_support' ? osSupportRow(st, s) : s.method === 'pve_guest' ? guestRow(st, s) : isHealth(s) ? healthRow(st, s) : s.metric ? metricRow(st, s) : s.method === 'push' ? pushRow(st, s, st.data?.agent?.id, st.render) : html`<tr class="${s.paused ? 'dimrow' : ''}">
        <td class="nowrap">${svcState(s)}${s.checked && !s.paused ? html`<div class="dim small">${dur(now() - s.since)}</div>` : ''}</td>
        <td class="nowrap"><b>${s.name}</b> ${s.reverse ? html`<span class="badge info xs" title="Reverse mode: reachable counts as down">reverse</span>` : ''}<div class="dim small mono">${svcProto(s)}${svcTarget(s)}</div>${svcSteps(s)}</td>
        <td class="small ${s.method === 'nut' ? '' : 'mono banner'}">${s.banner && (s.method !== 'nut' || s.ups_now) ? html`<span title="${s.banner}">${s.banner}</span>` : html`<span class="dim">${s.greeting || s.method === 'nut' || s.method === 'https' || s.method === 'dns' ? '—' : 'not waited for'}</span>`}</td>
        <td class="small nowrap">${s.rtt_us && s.up && !s.reverse && !s.paused ? rttText(s.rtt_us) : html`<span class="dim">—</span>`}</td>
        <td class="small nowrap">${s.last_check ? when(s.last_check) : html`<span class="dim">waiting</span>`}${s.last_error && !s.paused && !(s.up && !s.fails) ? html`<div class="c-red small" style="font-weight:400">${errText(s.last_error)}</div>` : ''}</td>
        <td style="min-width:150px">${uptimeBar(s.hist, { word: 'check', compact: true })}<div class="dim small">${s.uptime >= 0 ? `${pctText(s.uptime)} up` : 'no checks yet'}</div></td>
        <td class="dim small nowrap">every ${s.interval} s<br>${s.method === 'nut' ? `on battery: ${s.readings} checks` : html`${s.retries} retr${s.retries === 1 ? 'y' : 'ies'} · ${s.timeout} s${s.greeting ? html`<br>greeting` : ''}${s.method === 'https' ? html`<br>status ${s.codes}${s.cert_days ? ` · cert ≥ ${s.cert_days} d` : ''}` : ''}${s.method === 'dns' && s.max_ms ? html`<br>answer ≤ ${s.max_ms} ms` : ''}`}</td>
        <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
          ${s.method === 'cert' ? html`<button class="btn ghost sm" data-act="svc-cert" data-sid="${s.id}" title="${s.cert ? 'The certificate the last check saw' : 'No certificate seen yet'}" ${s.cert ? '' : 'disabled'}>Show</button>` : ''}
          <button class="btn ghost sm iconbtn" data-act="svc-check" data-sid="${s.id}" title="${L.probe ? 'Checked by a remote probe on its own schedule' : 'Check now'}" ${st.checking.has(s.id) || s.paused || L.probe ? 'disabled' : ''}>${st.checking.has(s.id) ? html`<span class="spin"></span>` : icon('refresh')}</button>
          ${ifChange(html`${pauseBtn(s.paused, 'svc-pause', `data-sid="${esc(s.id)}"`)}<button class="btn ghost sm iconbtn" data-act="svc-edit" data-sid="${s.id}" title="Edit">${icon('edit')}</button><button class="btn danger sm iconbtn" data-act="svc-delete" data-sid="${s.id}" title="Delete">${icon('trash')}</button>`)}</div></td>
      </tr>`))}</tbody></table></div>`;
}
function supportLine(o, s, since) {
  if (!o) return html`<span class="dim small">no support dates known</span>`;
  if (!o.end) return html`<span class="small c-green">Supported, no end date announced</span>`;
  const dayT = (d) => Date.parse(`${d}T00:00:00Z`) / 1000, dmy = (d) => d.split('-').reverse().join('-');
  const end = dayT(o.end) + 86400, t = now(), start = Math.min(o.released ? dayT(o.released) : since || t, end - 86400);
  const span = end - start, pos = Math.min(1, Math.max(0, (t - start) / span));
  const left = Math.floor((end - t) / 86400), ended = t >= end, inWarn = !ended && s.days > 0 && left < s.days;
  const warn = s.days > 0 ? Math.min(1, (s.days * 86400) / span) : 0;
  const cls = ended ? 'bad' : inWarn ? 'warn' : 'ok';
  const tip = [o.released ? `Released ${dmy(o.released)}` : since ? `First seen ${fmtDate(since).split(' ')[0]} (release date unknown)` : '',
    o.maint_until ? `Full support until ${dmy(o.until)}, maintenance until ${dmy(o.maint_until)}` : o.lts_until ? `Security support until ${dmy(o.until)}, LTS until ${dmy(o.lts_until)}` : `Supported until ${dmy(o.end)}`,
    o.esm_until ? `Paid extended support (ESM) until ${dmy(o.esm_until)}` : '',
    s.days > 0 ? `Down ${s.days} days before the end (amber part)` : 'Down once support has ended'].filter(Boolean).join('\n');
  const ago = Math.floor((t - end) / 86400) + 1;
  return html`<div class="supl ${cls}" title="${tip}"><div class="supl-bar"><span class="supl-past" style="width:${pos * 100}%"></span>${warn ? html`<span class="supl-warn" style="width:${warn * 100}%"></span>` : ''}<i style="left:${pos * 100}%"></i></div>
    <div class="supl-txt small"><span class="${ended ? 'c-red' : inWarn ? 'c-amber' : 'c-green'}">${ended ? `ended ${dmy(o.end)} (${ago} day${ago === 1 ? '' : 's'} ago)` : `${left} day${left === 1 ? '' : 's'} left`}</span><span class="dim">${ended ? '' : `ends ${dmy(o.end)}`}</span></div></div>`;
}
function osSupportRow(st, s) {
  const a = st.data?.agent;
  return html`<tr class="${s.paused ? 'dimrow' : ''}">
    <td class="nowrap">${s.checked || s.paused ? svcState(s) : html`<span class="badge mute xs" title="${s.banner || ''}">unknown</span>`}${s.checked && !s.paused ? html`<div class="dim small">${dur(now() - s.since)}</div>` : ''}</td>
    <td class="nowrap"><b>${s.name}</b><div class="dim small mono">OS SUPPORT</div></td>
    <td class="small banner">${s.banner ? html`<span title="${s.banner}">${s.banner}</span>` : html`<span class="dim">—</span>`}</td>
    <td class="small nowrap"><span class="dim">—</span></td>
    <td class="small nowrap">${s.last_check ? when(s.last_check) : html`<span class="dim">waiting</span>`}${s.last_error && !s.paused && !s.up ? html`<div class="c-red small" style="font-weight:400">${errText(s.last_error)}</div>` : ''}</td>
    <td style="min-width:150px">${supportLine(a?.os_support, s, a?.enrolled_at)}</td>
    <td class="dim small nowrap" title="Decided by the master from the OS support dates (Settings → Updates)">every 24 h<br>${s.days ? `down ${s.days} days before the end` : 'down once support ended'}</td>
    <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
      <button class="btn ghost sm iconbtn" data-act="svc-check" data-sid="${s.id}" title="Check now" ${st.checking.has(s.id) || s.paused ? 'disabled' : ''}>${st.checking.has(s.id) ? html`<span class="spin"></span>` : icon('refresh')}</button>
      ${ifChange(html`${pauseBtn(s.paused, 'svc-pause', `data-sid="${esc(s.id)}"`)}<button class="btn ghost sm iconbtn" data-act="svc-edit" data-sid="${s.id}" title="Edit">${icon('edit')}</button><button class="btn danger sm iconbtn" disabled title="Part of every agent device: pause it to ignore it">${icon('trash')}</button>`)}</div></td>
  </tr>`;
}
function osSupportModal(dev, s, done) {
  openModal(html`<h3>Edit ${s.name}</h3><form class="form" data-submit="save">
    <div class="muted small">Down once the OS release of ${dev.name} no longer gets security support, or the set number of days before. Decided by the master from the support dates it keeps (Settings → Updates); nothing runs on the device. Part of every agent device: pause it to mute it.</div>
    <label class="field">Name<input type="text" name="name" value="${s.name}" maxlength="48" required></label>
    <label class="field">Down this many days before support ends<input type="number" name="days" min="0" max="365" value="${s.days || 0}" required></label>
    <div class="dim small">0: only once support has ended. At most 365.</div>
    <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
    acts: {
      cancel: () => closeModal(),
      save: async (f) => { const v = await POST(`locals/${dev.id}/services/${s.id}`, { name: f.name.value, days: +f.days.value }); closeModal(); toast('Saved', 'ok'); done(v); },
    },
  });
}
function guestRow(st, s) {
  return html`<tr class="${s.paused ? 'dimrow' : ''}">
    <td class="nowrap">${svcState(s)}${s.checked && !s.paused && !s.stale ? html`<div class="dim small">${dur(now() - s.since)}</div>` : ''}</td>
    <td class="nowrap"><b>${s.name}</b><div class="dim small mono">${svcProto(s)}</div></td>
    <td class="small banner">${s.banner && !s.stale ? html`<span title="${s.banner}">${s.banner}</span>` : html`<span class="dim">${s.stale ? 'no list now' : '—'}</span>`}</td>
    <td class="small nowrap"><span class="dim">—</span></td>
    <td class="small nowrap">${s.last_check ? when(s.last_check) : html`<span class="dim">waiting for the agent</span>`}${s.last_error && !s.paused && !s.stale && !(s.up && !s.fails) ? html`<div class="c-red small" style="font-weight:400">${errText(s.last_error)}</div>` : ''}</td>
    <td style="min-width:150px">${uptimeBar(s.hist, { word: 'reading', compact: true })}<div class="dim small">${s.uptime >= 0 ? `${pctText(s.uptime)} running` : 'no readings yet'}</div></td>
    <td class="dim small nowrap" title="From the guest list the agent sends: on every change, and at least every 15 minutes">on change<br>down after ${s.readings} reading${s.readings === 1 ? '' : 's'}</td>
    <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
      <button class="btn ghost sm iconbtn" disabled title="From the guest list the agent sends: use Refresh on the Proxmox tab">${icon('refresh')}</button>
      ${ifChange(html`${pauseBtn(s.paused, 'svc-pause', `data-sid="${esc(s.id)}"`)}<button class="btn ghost sm iconbtn" data-act="svc-edit" data-sid="${s.id}" title="Edit">${icon('edit')}</button><button class="btn danger sm iconbtn" data-act="svc-delete" data-sid="${s.id}" title="Delete">${icon('trash')}</button>`)}</div></td>
  </tr>`;
}
function guestSvcModal(dev, s, done) {
  openModal(html`<h3>Edit ${s.name}</h3><form class="form" data-submit="save">
    <div class="muted small">Up while guest ${s.guest} runs on ${dev.name}; down when it is stopped, paused or no longer on this node. Decided from the guest list the agent sends, on every change and at least every 15 minutes. The name follows the guest's name in Proxmox.</div>
    <label class="field">Down after this many readings in a row<input type="number" name="readings" min="1" max="30" value="${s.readings || 1}" required></label>
    <div class="dim small">1: as soon as it is not running. At most 30.</div>
    <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
    acts: {
      cancel: () => closeModal(),
      save: async (f) => { const v = await POST(`locals/${dev.id}/services/${s.id}`, { readings: +f.readings.value }); closeModal(); toast('Saved', 'ok'); done(v); },
    },
  });
}
// ---- disk health, pools and guest backups (diskhealth.go) ----
const HEALTH = {
  disk_health: { proto: 'SMART', every: 'every hour', about: 'The agent reads what each disk says about itself with smartctl, every hour. Down when a disk reports that it is failing or has unreadable sectors; attention for replaced sectors and for an SSD that is almost worn out. Sleeping disks are not woken up, and nothing is changed on the disks.' },
  pools: { proto: 'ZFS AND RAID', every: 'every 5 min', about: 'The agent reads the state of the ZFS pools and Linux software RAID on this device, every 5 minutes. Down when a pool or array is degraded, has read or write errors, or when the last scrub found errors it could not repair.' },
  guest_backup: { proto: 'PROXMOX BACKUPS', every: 'every hour', about: 'The agent looks every hour for the newest backup of each guest on all backup storages of this node, including Proxmox Backup Server. Templates are left out. When a storage cannot be reached, a missing backup counts as unknown.' },
};
const dayCount = (n) => `${n} day${n === 1 ? '' : 's'}`;
const isHealth = (s) => !!HEALTH[s?.method];
const healthOffer = (dev, m) => (m === 'disk_health' ? dev.found?.disks > 0 : m === 'pools' ? dev.found?.pools > 0 : dev.facts?.platform?.id === 'pve');
const guestLabel = (g) => `${g.type === 'lxc' ? 'LXC' : 'VM'} ${g.id}${g.name ? ` ${g.name}` : ''}`;
function healthFields(dev, m, cur, name) {
  const own = cur?.own_days || {}, days = cur?.days || 2;
  const guests = (dev.guests?.guests || []).filter((g) => !g.template);
  return html`
    <label class="field">Name<input type="text" name="mname" value="${cur ? cur.name : name}" maxlength="48" required></label>
    ${m === 'disk_health' && dev.found && !dev.found.smart ? html`<div class="notice" style="margin:0">This check needs the package <span class="mono">smartmontools</span> (version 7 or newer) on ${dev.name}. Until it is installed, the state stays unknown.</div>` : ''}
    ${m === 'guest_backup' ? html`<label class="field">Too old after (days)<input type="number" name="days" min="1" max="365" value="${days}" required></label>
      ${guests.length ? html`<div class="field">Guests that differ<div class="hguests"><table class="tbl"><thead><tr><th>Guest</th><th>Own days</th><th>Exclude</th></tr></thead><tbody>${guests.map((g) => html`<tr>
        <td>${guestLabel(g)}</td><td><input type="number" name="own_${g.id}" min="1" max="365" value="${own[g.id] || ''}" placeholder="${days}" aria-label="Own days of ${guestLabel(g)}"></td>
        <td><input type="checkbox" name="skip_${g.id}" ${own[g.id] === 0 ? 'checked' : ''} aria-label="Exclude ${guestLabel(g)}"></td></tr>`)}</tbody></table></div></div>` : ''}` : ''}
    <div class="dim small">${HEALTH[m].about}</div>`;
}
function healthBody(dev, m, f, cur) {
  const body = { name: f.mname.value };
  if (m !== 'guest_backup') return body;
  const own = { ...(cur?.own_days || {}) };
  for (const g of (dev.guests?.guests || []).filter((x) => !x.template)) {
    delete own[g.id];
    if (f[`skip_${g.id}`].checked) own[g.id] = 0;
    else if (+f[`own_${g.id}`].value) own[g.id] = +f[`own_${g.id}`].value;
  }
  return { ...body, days: +f.days.value, own_days: own };
}
function healthSvcModal(dev, s, done) {
  openModal(html`<h3>Edit ${s.name}</h3><form class="form" data-submit="save">${healthFields(dev, s.method, s)}
    <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
    wide: s.method === 'guest_backup',
    acts: {
      cancel: () => closeModal(),
      save: async (f) => { const v = await POST(`locals/${dev.id}/services/${s.id}`, healthBody(dev, s.method, f, s)); closeModal(); toast('Saved', 'ok'); done(v); },
    },
  });
}
function healthDetails(dev, s) {
  const h = s.health || {}, items = h.items || [];
  const badge = (it, ok = 'ok') => (it ? html`<span class="badge ${it.warn ? 'upd' : 'sec'} xs">${it.warn ? 'attention' : 'problem'}</span>` : html`<span class="badge ok xs">${ok}</span>`);
  const why = (it) => (it ? html`<div class="${it.warn ? 'c-amber' : 'c-red'} small">${it.why}</div>` : '');
  const none = html`<span class="dim">—</span>`;
  let table = '';
  if (h.disks?.length) {
    table = html`<table class="tbl"><thead><tr><th>State</th><th>Disk</th><th class="num">Size</th><th class="num">Temperature</th><th class="num">In use</th><th class="num">Life used</th></tr></thead><tbody>${h.disks.map((d) => {
      const it = items.find((x) => x.key === (d.serial || d.name)), told = d.passed != null || it;
      return html`<tr><td class="nowrap">${told ? badge(it) : html`<span class="badge mute xs">unknown</span>`}${d.asleep ? html`<div class="dim small">asleep</div>` : ''}</td>
        <td><b class="mono">${d.name.replace('/dev/', '')}</b> ${d.model || ''}${d.serial ? html`<div class="dim small mono">${d.serial}</div>` : ''}${why(it && { ...it, why: it.why.replace(`, ${d.model}`, '') })}</td>
        <td class="num nowrap">${d.size ? bytes(d.size) : none}</td><td class="num nowrap">${d.temp ? `${d.temp} \u00b0C` : none}</td>
        <td class="num nowrap">${d.hours ? dayCount(Math.max(1, Math.round(d.hours / 24))) : none}</td><td class="num nowrap">${d.worn != null ? `${d.worn}%` : none}</td></tr>`;
    })}</tbody></table>`;
  } else if (h.pools?.length) {
    table = html`<table class="tbl"><thead><tr><th>State</th><th>Name</th><th>Type</th><th>Reported as</th></tr></thead><tbody>${h.pools.map((p) => {
      const it = items.find((x) => x.key === `${p.kind} ${p.name}`);
      return html`<tr><td>${badge(it)}</td><td><b>${p.name}</b>${why(it)}</td><td class="nowrap">${p.kind === 'zfs' ? 'ZFS' : 'RAID'}</td><td>${p.state.toLowerCase()}${p.note ? html`<div class="dim small">${p.note}</div>` : ''}</td></tr>`;
    })}</tbody></table>`;
  } else if (h.guests?.length) {
    const st = { ok: ['ok', 'ok'], old: ['sec', 'too old'], none: ['sec', 'no backup'], new: ['info', 'new guest'], skip: ['mute', 'excluded'], unknown: ['mute', 'unknown'] };
    const G = new Map((dev.guests?.guests || []).map((g) => [g.id, g])), limit = (id) => s.own_days?.[id] ?? s.days;
    const away = (h.stores || []).filter((x) => x.error);
    table = html`${away.map((x) => html`<div class="notice" style="margin-bottom:12px">Storage <b>${x.name}</b>: ${x.error}</div>`)}
      <table class="tbl"><thead><tr><th>State</th><th>Guest</th><th>Last backup</th><th>Storage</th><th class="num">Too old after</th></tr></thead><tbody>${h.guests.map((g) => html`<tr class="${g.state === 'skip' ? 'dimrow' : ''}">
        <td class="nowrap"><span class="badge ${st[g.state]?.[0] || 'mute'} xs">${st[g.state]?.[1] || g.state}</span></td><td>${G.has(g.id) ? guestLabel(G.get(g.id)) : g.id}</td>
        <td class="nowrap">${g.at ? html`${fmtDate(g.at)} <span class="dim small">(${dur(now() - g.at)} ago)</span>` : none}</td><td>${g.store || none}</td>
        <td class="num nowrap">${limit(g.id) ? dayCount(limit(g.id)) : none}</td></tr>`)}</tbody></table>`;
  }
  openModal(html`<h3>${s.name} of ${dev.name}</h3>
    <div class="dim small" style="margin:-6px 0 12px">As read by the agent${s.last_check ? html`, ${when(s.last_check)}` : ''}.</div>
    ${!s.checked && s.banner ? html`<div class="notice grey" style="margin-bottom:12px"><b>Unknown:</b> ${s.banner}.</div>` : ''}
    <div class="tblwrap scrollx">${table || html`<div class="empty">Nothing read yet.</div>`}</div>
    <div class="actions"><button type="button" class="btn primary" data-act="close">Close</button></div>`, { wide: true, acts: { close: () => closeModal() } });
}
function healthRow(st, s) {
  const said = !s.paused && !s.stale;
  return html`<tr class="${s.paused ? 'dimrow' : ''}">
    <td class="nowrap">${svcState(s)}${s.checked && said ? html`<div class="dim small">${dur(now() - s.since)}</div>` : ''}</td>
    <td class="nowrap"><b>${s.name}</b><div class="dim small mono">${svcProto(s)}</div></td>
    <td class="small">${s.banner && !s.stale ? s.banner : html`<span class="dim">${s.stale ? 'no readings now' : '—'}</span>`}</td>
    <td class="small nowrap"><span class="dim">—</span></td>
    <td class="small">${s.last_check ? when(s.last_check) : html`<span class="dim">waiting for the agent</span>`}${said && s.last_error ? html`<div class="c-red small" style="font-weight:400">${errText(s.last_error)}</div>` : ''}${said && s.warn ? html`<div class="c-amber small" style="font-weight:400">${s.warn}</div>` : ''}</td>
    <td style="min-width:150px">${uptimeBar(s.hist, { word: 'reading', compact: true })}<div class="dim small">${s.uptime >= 0 ? `${pctText(s.uptime)} ok` : 'no readings yet'}</div></td>
    <td class="dim small nowrap">${HEALTH[s.method].every}${s.method === 'guest_backup' ? html`<br>down after ${dayCount(s.days)}` : ''}</td>
    <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
      <button class="btn ghost sm" data-act="svc-health" data-sid="${s.id}" title="What the agent read last" ${s.health ? '' : 'disabled'}>Show</button>
      <button class="btn ghost sm iconbtn" data-act="svc-check" data-sid="${s.id}" title="Read again now" ${st.checking.has(s.id) || s.paused || s.stale ? 'disabled' : ''}>${st.checking.has(s.id) ? html`<span class="spin"></span>` : icon('refresh')}</button>
      ${ifChange(html`${pauseBtn(s.paused, 'svc-pause', `data-sid="${esc(s.id)}"`)}<button class="btn ghost sm iconbtn" data-act="svc-edit" data-sid="${s.id}" title="Edit">${icon('edit')}</button><button class="btn danger sm iconbtn" data-act="svc-delete" data-sid="${s.id}" title="Delete">${icon('trash')}</button>`)}</div></td>
  </tr>`;
}
// ---- Passive Pushes (push.go) ----
// The addresses are for administrators only: fetched once per page load.
const pushAddrs = new Map();
const pushURL = (r) => `${r.base || location.origin}${r.path}`;
function pushAddr(devId, sid, redraw) {
  const k = `${devId}/${sid}`;
  if (!pushAddrs.has(k) && canChange()) {
    pushAddrs.set(k, '');
    GET(`locals/${devId}/services/${sid}/push`).then((r) => { pushAddrs.set(k, pushURL(r)); redraw?.(); }).catch(() => {});
  }
  return pushAddrs.get(k) || '';
}
function durWords(sec) {
  const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
  const u = (n, w) => `${n} ${w}${n === 1 ? '' : 's'}`;
  const parts = [d ? u(d, 'day') : '', h ? u(h, 'hour') : '', m || (!d && !h) ? u(m, 'minute') : ''].filter(Boolean);
  return parts.join(' ');
}
const graceSec = (iv, pct) => (pct < 0 ? -pct * 60 : Math.max(60, Math.floor((iv * pct) / 100)));
const graceText = (iv, pct) => (pct < 0 ? `${-pct} minutes` : pct ? `${pct}% (${durWords(graceSec(iv, pct))})` : '1 minute');
const copyRow = (label, url) => html`<div class="pushaddr"><span class="dim small">${label}</span><code class="mono small">${url || '…'}</code>
  <button type="button" class="btn ghost sm iconbtn" data-copy="${url}" title="Copy" ${url ? '' : 'disabled'}>${icon('copy')}</button></div>`;
function pushRow(st, s, devId, redraw) {
  const P = s.push || {}, url = canChange() ? pushAddr(devId, s.id, redraw) : '';
  return html`<tr class="${s.paused ? 'dimrow' : ''}">
    <td class="nowrap">${svcState(s)}${s.checked && !s.paused ? html`<div class="dim small">${dur(now() - s.since)}</div>` : ''}</td>
    <td class="nowrap"><b>${s.name}</b><div class="dim small mono">PASSIVE PUSH</div></td>
    <td class="small">${canChange() ? html`<div class="pushaddrs">${copyRow('Push', url)}${copyRow('Fail', url && `${url}/fail`)}</div>` : html`<span class="dim">—</span>`}
      ${P.refused && P.only_ip ? html`<div class="c-amber small" title="Only calls from the device's own addresses count">refused: ${P.refused}, ${when(P.refused_at)}</div>` : ''}</td>
    <td class="small nowrap"><span class="dim">—</span></td>
    <td class="small nowrap">${s.last_ok ? html`<span title="The last push">${when(s.last_ok)}</span>` : html`<span class="dim">waiting for the first push</span>`}${s.last_error && !s.paused && !s.up ? html`<div class="c-red small" style="font-weight:400">${errText(s.last_error)}</div>` : ''}</td>
    <td style="min-width:150px">${uptimeBar(s.hist, { word: 'push', compact: true })}<div class="dim small">${s.uptime >= 0 ? `${pctText(s.uptime)} pushes on time` : 'no pushes yet'}</div></td>
    <td class="dim small nowrap" title="Down when no push comes within the interval plus the grace">every ${durWords(s.interval)}<br>grace ${durWords(P.grace || 60)}${P.only_ip ? html`<br>only from its address` : ''}</td>
    <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
      <button class="btn ghost sm iconbtn" disabled title="Not checked: it waits for calls to its address">${icon('refresh')}</button>
      ${ifChange(html`${pauseBtn(s.paused, 'svc-pause', `data-sid="${esc(s.id)}"`)}<button class="btn ghost sm iconbtn" data-act="svc-edit" data-sid="${s.id}" title="Edit">${icon('edit')}</button><button class="btn danger sm iconbtn" data-act="svc-delete" data-sid="${s.id}" title="Delete">${icon('trash')}</button>`)}</div></td>
  </tr>`;
}
function pushModal(dev, s, done) {
  const isNew = !s, P = s?.push || { grace_pct: 10, only_ip: false, ips: [] };
  const iv0 = s?.interval || 3600, u0 = iv0 % 86400 === 0 ? 86400 : iv0 % 3600 === 0 ? 3600 : 60;
  const L = chk(dev);
  const named = isLocal(dev) && !/^[\d.]+$|:/.test(L?.address || '');
  const needIPs = isVirtual(dev) || named;
  const own = isLocal(dev) ? [L.address] : isVirtual(dev) ? [] : dev.check_addrs || [];
  const graces = [0, -10, 5, 10, 15, 20, 25, 30, 40, 50, 100];
  const drawGrace = (f) => {
    const iv = (+f.every.value || 0) * +f.unit.value;
    let cur = f.grace.value === '' ? P.grace_pct : +f.grace.value;
    const fits = (g) => g >= 0 || iv >= -g * 60;
    const moved = !fits(cur);
    if (moved) cur = 10;
    setHTML(f.grace, html`${graces.filter(fits).map((g) => html`<option value="${g}" ${g === cur ? 'selected' : ''}>${graceText(iv, g)}</option>`)}`);
    const note = f.querySelector('#hb-grace-note');
    if (note) note.textContent = moved ? 'Grace set to 10%: 10 minutes is only for intervals of 10 minutes or more.' : '';
  };
  const drawIP = (f) => {
    $('#hb-ips').style.display = needIPs && f.onlyip.checked ? '' : 'none';
    f.ips.required = needIPs && f.onlyip.checked;
  };
  const fillAddrs = (r) => {
    const url = pushURL(r);
    pushAddrs.set(`${dev.id}/${s.id}`, url);
    setHTML($('#hb-addrs'), html`${copyRow('Push', url)}${copyRow('Fail', `${url}/fail`)}
      ${r.base ? '' : html`<div class="c-amber small">Settings → General has no agent URL: this website's own address is shown. Set it there if devices reach the master by another address.</div>`}`);
  };
  openModal(html`<h3>${isNew ? `Add a Passive Push to ${dev.name}` : `Edit ${s.name}`}</h3>
    <form class="form" data-submit="save">
      <div class="muted small">A device or job reports to Coremon by calling the Passive Push's address, for example with curl at the end of a script. Up after a call; down when the next call does not come in time (the interval plus the grace), or at once when the fail address is called. Until the first call it is waiting.</div>
      <label class="field">Name<input type="text" name="name" value="${s?.name || 'Passive Push'}" maxlength="48" required></label>
      <div class="row" style="gap:12px;align-items:flex-end">
        <label class="field" style="flex:1">Expected every<input type="number" name="every" min="1" value="${iv0 / u0}" required data-change="hb-grace"></label>
        <label class="field" style="flex:1"><span>&nbsp;</span><select name="unit" data-change="hb-grace">${[[60, 'minutes'], [3600, 'hours'], [86400, 'days']].map(([v, l]) => html`<option value="${v}" ${v === u0 ? 'selected' : ''}>${l}</option>`)}</select></label>
        <label class="field" style="flex:1.4">Grace<select name="grace"></select></label></div>
      <div class="dim small">From 5 minutes to 7 days. The grace is extra time after the expected moment, never less than 1 minute.</div>
      <div class="c-amber small" id="hb-grace-note"></div>
      <label class="checkrow"><input type="checkbox" name="onlyip" ${P.only_ip ? 'checked' : ''} data-change="hb-ip"> Only accept calls from this device's IP address</label>
      <div class="dim small">${needIPs ? `${isVirtual(dev) ? 'A virtual device' : `${dev.name} is known by a name, so it`} has no IP address to compare with: enter the addresses calls come from.`
        : `Calls from ${own.length ? own.join(', ') : 'the addresses its agent reports'}. A device behind NAT or a VPN arrives with another address and is refused.`} Other calls are answered with 403.</div>
      <label class="field" id="hb-ips">Allowed addresses<textarea name="ips" rows="3" placeholder="192.168.5.20&#10;10.0.0.0/24" spellcheck="false">${(P.ips || []).join('\n')}</textarea>
        <span class="dim small" style="font-weight:400">At most 5 IP addresses or ranges, one per line.</span></label>
      ${!isNew && canChange() ? html`<div class="field">Addresses<div id="hb-addrs" class="pushaddrs"><span class="dim small">loading…</span></div></div>
        <div class="dim small">GET or POST, without sign-in or data, for example <code>curl -fsS --retry 3 &lt;address&gt;</code>. The secret in it is the only key: keep it out of shared scripts and screenshots.
          <button type="button" class="btn ghost sm" data-act="hb-new">New address…</button></div>
        ${P.refused ? html`<div class="notice small" style="margin:0">Last refused call: from <b>${P.refused}</b>, ${fmtDate(P.refused_at, true)}.</div>` : ''}` : ''}
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">${isNew ? html`${icon('plus')} Add Passive Push` : 'Save'}</button></div>
    </form>`, {
    wide: true,
    acts: {
      cancel: () => closeModal(),
      'hb-grace': (t) => drawGrace(t.form),
      'hb-ip': (t) => drawIP(t.form),
      'hb-new': async () => {
        if (!(await confirmBox('Make a new address?', 'The current address and its fail address stop working right away; every script that uses them must be changed.', { okText: 'New address', danger: true }))) return;
        fillAddrs(await POST(`locals/${dev.id}/services/${s.id}/secret`));
        toast('New address made — the old one no longer works', 'ok');
      },
      save: async (f) => {
        const body = { method: 'push', name: f.name.value, interval: +f.every.value * +f.unit.value, grace_pct: +f.grace.value, only_ip: f.onlyip.checked,
          ips: needIPs ? f.ips.value.split(/[\s,]+/).filter(Boolean) : [] };
        const res = await POST(isNew ? `locals/${dev.id}/services` : `locals/${dev.id}/services/${s.id}`, body);
        closeModal();
        done?.(res);
        if (!isNew) return toast('Saved', 'ok');
        const list = (chk(res) || {}).services || [];
        const n = list.filter((x) => x.method === 'push').pop();
        toast(`${body.name} added — call its address to start`, 'ok');
        if (n) pushModal(res, n, done);
      },
    },
  });
  const f = $('.modal form');
  drawGrace(f);
  drawIP(f);
  if (!isNew && canChange()) GET(`locals/${dev.id}/services/${s.id}/push`).then(fillAddrs).catch((e) => setHTML($('#hb-addrs'), html`<span class="c-red small">${e.message}</span>`));
}
function metricRow(st, s) {
  const bat = s.method === 'ups_battery';
  return html`<tr class="${s.paused ? 'dimrow' : ''}">
    <td class="nowrap">${svcState(s)}${s.checked && !s.paused ? html`<div class="dim small">${dur(now() - s.since)}</div>` : ''}</td>
    <td class="nowrap"><b>${s.name}</b><div class="dim small mono">${svcProto(s)}</div></td>
    <td class="small banner">${s.banner && !s.stale ? html`<span title="${s.banner}">${s.banner}</span>` : html`<span class="dim">${s.stale ? 'no readings now' : '—'}</span>`}</td>
    <td class="small nowrap"><span class="dim">—</span></td>
    <td class="small nowrap">${s.last_check ? when(s.last_check) : html`<span class="dim">waiting for the ${bat ? 'UPS' : 'agent'}</span>`}${s.last_error && !s.paused && !s.stale && !(s.up && !s.fails) ? html`<div class="c-red small" style="font-weight:400">${errText(s.last_error)}</div>` : ''}</td>
    <td style="min-width:150px">${uptimeBar(s.hist, { word: 'reading', compact: true })}<div class="dim small">${s.uptime >= 0 ? `${pctText(s.uptime)} within the limit` : 'no readings yet'}</div></td>
    <td class="dim small nowrap" title="${bat ? 'Read together with the UPS service' : 'Measured by the agent on the device'}">every 60 s<br>down: ${metricLimit(s)}${bat ? '' : html`<br>${s.readings} reading${s.readings === 1 ? '' : 's'} in a row`}</td>
    <td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">
      <button class="btn ghost sm iconbtn" disabled title="${bat ? 'Read together with the UPS service' : 'Measured by the agent every minute, sent with its regular contact'}">${icon('refresh')}</button>
      ${ifChange(html`${pauseBtn(s.paused, 'svc-pause', `data-sid="${esc(s.id)}"`)}<button class="btn ghost sm iconbtn" data-act="svc-edit" data-sid="${s.id}" title="Edit">${icon('edit')}</button><button class="btn danger sm iconbtn" data-act="svc-delete" data-sid="${s.id}" title="Delete">${icon('trash')}</button>`)}</div></td>
  </tr>`;
}
function valGraph(s, vals = s.vals, w = lastDay(300), zoom = false) {
  const pct = !perCore(s) && s.limit_kind !== 'free';
  const past = (v) => (s.limit_kind === 'free' || s.method === 'ups_battery' ? v < s.limit : v > s.limit);
  return lineGraph(w, vals, {
    zoom, pct, pad: 1.05, limit: s.limit, unit: perCore(s) ? 'per core' : pct ? '%' : 'GB',
    empty: zoom ? 'No readings in this period.' : 'No readings yet: the graph fills with a reading every minute.',
    top: (r) => r.max, val: (r) => r.avg, bad: (r) => past(r.avg),
    tip: (r) => (!r ? 'no readings' : `average ${metricVal(s, r.avg)}, lowest ${metricVal(s, r.min)}, highest ${metricVal(s, r.max)} · ${r.n} reading${r.n === 1 ? '' : 's'}`),
  });
}
function metricGraphs(a, h, tools) {
  const list = (a.checks?.services || []).filter((s) => s.metric && s.method !== 'ups_battery' && !s.paused);
  if (!list.length) return '';
  const H = h?.data, w = H ? H.graph : lastDay(300);
  return html`${tools ? histTools(h) : ''}<div class="setgrid" style="margin-bottom:16px">${list.map((s) => html`<div class="panel panel-pad">
    <div class="row" style="margin-bottom:14px"><h2 style="margin:0">${s.name}</h2><span class="dim small mono">${svcProto(s)}</span><span class="spacer"></span>
      ${svcState(s)}${s.last_check && !s.stale ? html` <span class="small"><b>${metricVal(s, s.value)}</b>${perCore(s) ? ' per core' : s.limit_kind === 'free' ? ' free' : ' used'}${metricTotal(s) ? html` <span class="dim">of ${metricTotal(s)}</span>` : ''}</span>` : ''}</div>
    ${valGraph(s, H ? H.services?.[s.id]?.vals : s.vals, w, true)}
    <div class="dim small" style="margin-top:4px">${h.label()[0].toUpperCase() + h.label().slice(1)}, ${bwText(w.bw)} averages; the dashed line is the limit (down ${metricLimit(s)} for ${s.readings} reading${s.readings === 1 ? '' : 's'} in a row).</div></div>`)}</div>`;
}
const upsNow = (s) => {
  const u = s.ups_now || {};
  return { runtime: u.runtime == null ? undefined : u.runtime / 60, load: u.load };
};
function upsGraphs(L, h) {
  const list = (L?.services || []).filter((s) => s.method === 'nut' && !s.paused);
  const bats = (L?.services || []).filter((s) => s.method === 'ups_battery' && !s.paused);
  if (!list.length && !bats.length) return '';
  const H = h.data, w = H ? H.graph : lastDay(300);
  const one = (s, key, title) => {
    const pts = (H ? H.services?.[s.id]?.series : s.series)?.[key], cur = upsNow(s)[key], min = key === 'runtime';
    if (cur == null && !(pts || []).length) return '';
    const val = (v) => (min ? `${Math.round(v)} min` : `${Math.round(v)}%`);
    return html`<div class="panel panel-pad">
      <div class="row" style="margin-bottom:14px"><h2 style="margin:0">${title}</h2><span class="dim small">${s.name}</span><span class="spacer"></span>${cur == null ? '' : html`<b class="small">${val(cur)}</b>`}</div>
      ${lineGraph(w, pts, { zoom: true, pct: !min, pad: 1.05, unit: min ? 'min' : '%', empty: 'No readings in this period.',
        top: (r) => r.max, val: (r) => r.avg, bad: () => false,
        tip: (r) => (!r ? 'no readings' : `average ${val(r.avg)}, lowest ${val(r.min)}, highest ${val(r.max)} · ${r.n} reading${r.n === 1 ? '' : 's'}`) })}
      <div class="dim small" style="margin-top:4px">${h.label()[0].toUpperCase() + h.label().slice(1)}, ${bwText(w.bw)} averages.</div></div>`;
  };
  const battery = (s) => html`<div class="panel panel-pad">
      <div class="row" style="margin-bottom:14px"><h2 style="margin:0">${s.name}</h2><span class="spacer"></span>${svcState(s)}${s.last_check && !s.stale ? html` <b class="small">${metricVal(s, s.value)}</b>` : ''}</div>
      ${valGraph(s, H ? H.services?.[s.id]?.vals : s.vals, w, true)}
      <div class="dim small" style="margin-top:4px">${h.label()[0].toUpperCase() + h.label().slice(1)}, ${bwText(w.bw)} averages; the dashed line is the limit (down below ${s.limit}%).</div></div>`;
  return html`<div class="setgrid" style="margin-bottom:16px">${bats.map(battery)}${list.map((s) => [one(s, 'runtime', 'Battery runtime'), one(s, 'load', 'UPS load')])}</div>`;
}
function serviceActs(st, id, render) {
  const L = () => chk(st.data.agent) || {};
  const svc = (sid) => (L().services || []).find((s) => s.id === sid);
  const setAgent = (a) => { st.data.agent = a; render(); };
  st.render = render; // the Passive Push addresses arrive later (pushRow)
  return {
    'svc-ping': async () => {
      st.pinging = true; render();
      try {
        const a = await POST(`locals/${id}/ping`);
        st.data.agent = a;
        const P = chk(a).ping_info;
        toast(!P.last_error ? `${a.name} answered in ${rttText(P.rtt_us)}` : `${a.name}: ${P.last_error}`, !P.last_error ? 'ok' : 'err');
      } finally { st.pinging = false; render(); }
    },
    'ping-pause': async () => {
      const paused = L().ping_mode === 'paused';
      setAgent(await POST(`locals/${id}/pingstate`, { state: paused ? 'on' : 'paused' }));
      toast(paused ? 'Ping resumed' : 'Ping paused', 'ok');
    },
    'ping-remove': async () => {
      if (!(await confirmBox('Delete the ping?', 'The device is no longer pinged and its history is removed. You can add the ping again with Add service.', { okText: 'Delete ping', danger: true }))) return;
      setAgent(await POST(`locals/${id}/pingstate`, { state: 'removed' }));
      toast('Ping deleted', 'ok');
    },
    'svc-add': () => serviceModal(st.data.agent, null, st.data.presets, st.data.svc_limits, st.data.svc_methods, setAgent),
    'svc-edit': (t) => (svc(t.dataset.sid)?.method === 'os_support' ? osSupportModal(st.data.agent, svc(t.dataset.sid), setAgent)
      : svc(t.dataset.sid)?.method === 'push' ? pushModal(st.data.agent, svc(t.dataset.sid), setAgent)
      : isHealth(svc(t.dataset.sid)) ? healthSvcModal(st.data.agent, svc(t.dataset.sid), setAgent)
      : svc(t.dataset.sid)?.method === 'pve_guest' ? guestSvcModal(st.data.agent, svc(t.dataset.sid), setAgent) : serviceModal(st.data.agent, svc(t.dataset.sid), st.data.presets, st.data.svc_limits, st.data.svc_methods, setAgent)),
    'svc-health': (t) => healthDetails(st.data.agent, svc(t.dataset.sid)),
    'svc-cert': (t) => certModal(svc(t.dataset.sid)),
    'svc-pause': async (t) => {
      const s = svc(t.dataset.sid);
      setAgent(await POST(`locals/${id}/services/${s.id}/pause`, { paused: !s.paused }));
      toast(`${s.name} ${s.paused ? 'resumed' : 'paused'}`, 'ok');
    },
    'svc-delete': async (t) => {
      const s = svc(t.dataset.sid);
      if (!(await confirmBox(`Delete ${s.name}${s.metric || isHealth(s) || s.method === 'pve_guest' || s.method === 'push' ? '' : ` (port ${s.port})`}?`, s.method === 'push' ? 'Its addresses stop working, and its history is removed.' : s.method === 'nut' && L().services.some((x) => x.method === 'ups_battery') ? 'It is no longer checked, and its history is removed. The UPS battery metric is deleted with it.' : 'It is no longer checked, and its history is removed.', { okText: 'Delete service', danger: true }))) return;
      setAgent(await POST(`locals/${id}/services/${s.id}/delete`));
      toast(`${s.name} deleted`, 'ok');
    },
    'svc-check': async (t) => {
      const sid = t.dataset.sid;
      st.checking.add(sid); render();
      try {
        st.data.agent = await POST(`locals/${id}/services/${sid}/check`);
        const s = svc(sid);
        if (isHealth(s)) toast(`The agent reads ${s.name} again: the result follows within a minute or two`, 'ok');
        else if (s) toast(s.up && !s.fails ? `${s.name} is up` : `${s.name}: ${s.last_error || 'not up'}`, s.up && !s.fails ? 'ok' : 'err');
      } finally { st.checking.delete(sid); render(); }
    },
  };
}

function versionLess(a, b) {
  const pa = String(a).match(/\d+|\D+/g) || [], pb = String(b).match(/\d+|\D+/g) || [];
  for (let i = 0; i < Math.min(pa.length, pb.length); i++) {
    if (pa[i] === pb[i]) continue;
    const na = /^\d+$/.test(pa[i]), nb = /^\d+$/.test(pb[i]);
    return na && nb ? +pa[i] < +pb[i] : pa[i] < pb[i];
  }
  return pa.length < pb.length;
}

function deviceAdmin(st) {
  function render() {
    const d = st.data;
    if (!d) return;
    const pend = d.agents.filter((a) => a.status === 'pending').sort(byName);
    setPending(pend.length);
    setHTML($('#l-pend'), pend.length ? html`<div class="panel panel-pad"><h2>Waiting for approval <span class="badge upd">${pend.length}</span></h2>
      <table class="tbl"><tbody>${pend.map((a) => html`<tr><td>${agentDot(a)} <b>${a.name}</b></td><td class="muted">${osLabel(a.facts)} · ${a.facts.arch}</td><td class="muted">${(a.facts.ips || []).join(', ')}</td><td class="muted">${when(a.enrolled_at)}</td>
        ${ifChange(html`<td class="w1"><div class="row" style="flex-wrap:nowrap"><button class="btn primary sm" data-act="approve" data-id="${a.id}">${icon('check')} Approve</button><button class="btn danger sm" data-act="reject" data-id="${a.id}">Reject</button></div></td>`)}</tr>`)}</tbody></table></div>` : '');
    renderTokens();
  }
  function addPanel() {
    const box = $('#s-add');
    if (!box || !canChange()) return;
    const groups = st.data?.groups || [];
    setHTML(box, html`
      <div class="tabs" style="margin:12px 0 4px"><button type="button" class="${st.addType === 'agent' ? 'on' : ''}" data-act="add-type" data-t="agent">Agent</button><button type="button" class="${st.addType === 'local' ? 'on' : ''}" data-act="add-type" data-t="local">Agentless</button><button type="button" class="${st.addType === 'virtual' ? 'on' : ''}" data-act="add-type" data-t="virtual">Virtual</button></div>
      ${st.addType === 'virtual' ? html`
        <div class="muted small">A place in the network that Coremon cannot check, such as an unmanaged switch: it has no address and no services. Other devices can be connected via it, and it is shown on the network map. It passes on the state of the devices above it.</div>
        <form class="row" style="margin-top:14px" data-submit="v-add">
          <input type="text" name="name" placeholder="Name, e.g. switch-attic" maxlength="64" style="width:220px" required>
          <select name="group" title="Group">${groupOptions(groups, '')}</select>
          <span title="Connected via: the device it sits behind on the network">${pick('via', viaItems(st.data, '').map((x) => ({ ...x, label: `Connected via: ${x.label}`, find: `${x.find || ''} ${x.label}` })), '', { style: 'width:250px' })}</span>${portField(st.data, null, true)}
          ${switchFields(null, true)}
          <button class="btn primary">${icon('plus')} Add device</button>
        </form>` : st.addType === 'agent' ? html`
        <div class="muted small">An agent on the device does all checks: updates, applications, CVEs and system details. Generates a single-use install command. Run it as <b>root</b> on the device (VM, container, bare metal). The agent connects out to the master. No SSH or open ports needed.</div>
        ${st.data?.agent_max && st.data.agents.filter((a) => !isLocal(a)).length >= st.data.agent_max ? html`<div class="notice red" style="margin-top:14px">The limit of ${st.data.agent_max} agent devices is reached.</div>` : html`
        <form class="row" style="margin-top:14px" data-submit="gen">
          <input type="text" name="note" placeholder="Note (optional), e.g. web-01" maxlength="64" style="width:240px">
          <select name="ttl"><option value="1" selected>valid 1 hour</option><option value="3">valid 3 hours</option></select>
          <button class="btn primary">${icon('plus')} Generate install command</button>
        </form>`}
        <div id="s-cmd"></div>
        <div id="s-tokens"></div>` : html`
        <div class="muted small">The master checks the device itself; nothing is installed on it.</div>
        <form class="row" style="margin-top:14px" data-submit="l-add">
          <input type="text" name="name" placeholder="Name, e.g. printer-hall" maxlength="64" style="width:220px" required>
          <input type="text" name="address" placeholder="IP address or name, e.g. nas.example.lan" style="width:240px" required spellcheck="false" autocomplete="off">
          <select name="group" title="Group">${groupOptions(groups, '')}</select>
          <span title="Checked by: the master itself, or an agent for a network the master cannot reach">${pick('probe', probeItems(st.probes || { agents: [], max: 200 }, '').map((x) => ({ ...x, label: `Checked by: ${x.label}` })), '', { style: 'width:230px' })}</span>
          <span title="Connected via: the device it sits behind on the network">${pick('via', viaItems(st.data, '').map((x) => ({ ...x, label: `Connected via: ${x.label}`, find: `${x.find || ''} ${x.label}` })), '', { style: 'width:250px' })}</span>${portField(st.data, null, true)}
          ${switchFields(null, true)}${offField(null, true)}${followField(null, true)}
          <button class="btn primary">${icon('plus')} Add device</button>
        </form>
        <div class="dim small" style="margin-top:8px">${ADDR_HINT} Devices checked by different agents may share an IP address (separate networks). Only agents with Remote probe switched on (on the agent's device page) can check devices.
          Connected via: the device it sits behind on the network, such as a switch; when that device is down, this one shows as unreachable instead of down.</div>`}`);
    if (st.addType === 'agent') renderTokens();
  }
  function renderTokens() {
    const box = $('#s-tokens');
    if (!box) return;
    setHTML(box, st.tokens.length ? html`<table class="tbl" style="margin-top:14px"><thead><tr><th>Open token</th><th>Note</th><th>Expires</th><th class="w1"></th></tr></thead>
      <tbody>${st.tokens.map((t) => html`<tr><td class="mono">${t.prefix}…</td><td class="muted">${t.note || '—'}</td><td class="muted">${fmtDate(t.expires)}</td><td class="w1"><button class="btn ghost sm" data-act="revoke" data-hash="${t.hash}">Revoke</button></td></tr>`)}</tbody></table>` : '');
  }
  async function openAdd() {
    [st.tokens, st.probes] = await Promise.all([GET('tokens'), GET('probe-agents').catch(() => null)]);
    st.lastCmd = null;
    const pre = addPrefill;
    addPrefill = null;
    if (pre) st.addType = 'local';
    st.addM = openModal(html`<h3>Add a device</h3><div class="muted small">Choose how the device is monitored. A device has one type of monitoring.</div>
      <div id="s-add"></div>
      <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Close</button></div>`, { wide: true, acts, onClose: () => { st.addM = null; } });
    addPanel();
    const f = pre && $('#s-add form');
    if (f) { f.name.value = pre.name || ''; f.address.value = pre.address; }
  }
  async function refreshTokens() { if (st.addM) { st.tokens = await GET('tokens'); renderTokens(); } }
  const acts = {
      cancel: () => closeModal(),
      gen: async (f) => {
        const res = await POST('tokens', { note: f.note.value, ttl_hours: +f.ttl.value });
        st.lastCmd = res.command;
        setHTML($('#s-cmd'), html`
          ${res.has_core ? '' : html`<div class="notice red" style="margin-top:14px">No agent version is on the master yet — the install will fail until the master has downloaded one (see Settings → Updates).</div>`}
          <div class="cmdbox"><code id="s-cmdtext">${res.command}</code><button class="btn" data-act="copy">${icon('copy')} Copy</button></div>
          <div class="dim small" style="margin-top:8px">Valid until ${fmtDate(res.expires)} · single use · requires curl and systemd · installs the latest agent version.</div>`);
        f.note.value = '';
        view.refresh();
      },
      copy: async () => {
        try { await navigator.clipboard.writeText(st.lastCmd); toast('Copied', 'ok'); }
        catch { const rng = document.createRange(); rng.selectNode($('#s-cmdtext')); getSelection().removeAllRanges(); getSelection().addRange(rng); toast('Press Ctrl+C to copy'); }
      },
      revoke: async (t) => { await POST(`tokens/${t.dataset.hash}/delete`); view.refresh(); },
      approve: (t) => approveModal(st.data.agents.find((a) => a.id === t.dataset.id), st.data.groups),
      reject: (t) => agentReject(st.data.agents.find((a) => a.id === t.dataset.id), () => view.refresh()),
      'add-type': (t) => { st.addType = t.dataset.t; addPanel(); },
      'l-add': async (f) => {
        const res = await POST('locals', { name: f.name.value, address: f.address.value.trim(), group_id: f.group.value, probe: f.probe.value, ...wireBody(f) });
        closeModal();
        toast(`${res.name} added — the first ping follows within seconds`, 'ok');
        view.refresh();
      },
      'v-add': async (f) => {
        const res = await POST('virtuals', { name: f.name.value, group_id: f.group.value, ...wireBody(f) });
        closeModal();
        toast(`${res.name} added`, 'ok');
        view.refresh();
      },
  };
  return { render, openAdd, refreshTokens, acts };
}

function GroupingPage() {
  const st = { data: null, sev: null };
  const groupName = (gid) => st.data.groups.find((g) => g.id === gid)?.name || '';
  const devices = (d) => [...d.agents, ...(d.virtuals || []).filter((v) => !v.special).map((v) => ({ ...v, monitor: 'virtual' }))];
  function render() {
    const d = st.data;
    if (!d) return;
    const known = new Set(d.groups.map((g) => g.id));
    const all = devices(d);
    const counts = (gid) => {
      const list = all.filter((a) => (gid === '' ? !known.has(a.group_id) : a.group_id === gid));
      const virt = list.filter(isVirtual).length, loc = list.filter(isLocal).length;
      return [list.length - virt - loc, loc, virt, list.length];
    };
    const nums = (c) => c.map((n, i) => html`<td class="num ${i === 3 ? '' : n ? '' : 'dim'}">${i === 3 ? html`<b>${n}</b>` : n}</td>`);
    const last = d.groups.length - 1;
    const own = (gid) => Object.keys(st.sev?.groups.find((x) => x.id === gid)?.sev || {}).length;
    const sevCell = (gid) => html`<td class="small">${own(gid) ? html`<span title="This group has its own notification severities">${icon('bell')} own</span>` : html`<span class="dim">default</span>`}</td>`;    setHTML($('#g-table'), html`<div class="panel scrollx"><table class="tbl"><thead><tr><th>Group</th><th class="num">Agent</th><th class="num">Agentless</th><th class="num">Virtual</th><th class="num">Total</th><th class="small" title="Notification severity of the group's devices">Severity</th>${ifChange(html`<th class="w1"></th>`)}</tr></thead><tbody>
      ${d.groups.map((g, i) => html`<tr><td><b>${g.name}</b></td>${nums(counts(g.id))}${sevCell(g.id)}
        ${ifChange(html`<td class="w1"><div class="row" style="flex-wrap:nowrap;gap:4px">
          <button class="btn ghost sm iconbtn" data-act="g-move" data-gid="${g.id}" data-dir="-1" ${i === 0 ? 'disabled' : ''} title="Move up">${icon('up')}</button><button class="btn ghost sm iconbtn" data-act="g-move" data-gid="${g.id}" data-dir="1" ${i === last ? 'disabled' : ''} title="Move down">${icon('down')}</button>
          <button class="btn ghost sm" data-act="g-sev" data-gid="${g.id}">${icon('bell')} Severity…</button><button class="btn ghost sm" data-act="g-rename" data-gid="${g.id}">${icon('edit')} Rename</button><button class="btn danger sm" data-act="g-delete" data-gid="${g.id}" title="Delete group">${icon('trash')}</button></div></td>`)}</tr>`)}
      <tr><td class="dim">Ungrouped</td>${nums(counts(''))}<td class="small dim">default</td>${ifChange(html`<td class="dim small w1">always last</td>`)}</tr></tbody></table></div>
      ${d.groups.length ? '' : html`<div class="muted small" style="margin-top:10px">No groups yet. All devices are shown together.</div>`}`);
  }
  return {
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('devices', 'grouping')}<div class="page-head"><div><h1>Grouping</h1><div class="sub">Groups keep devices together on Cards and List, in this order</div></div></div>
        ${ifChange(html`<form class="row" style="margin-bottom:14px" data-submit="g-create">
          <input type="text" name="name" placeholder="New group name, e.g. Production" maxlength="48" style="width:260px" required>
          <button class="btn primary">${icon('plus')} Create group</button></form>`)}
        <div id="g-table"></div>
        <div class="dim small" style="margin-top:10px">A device belongs to at most one group; choose it with Edit on the device's page, or drag it on Devices → Cards with the layout unlocked.</div>
        <div class="dim small">Severity: the notification severity of the group's devices, for the router in Settings → Notifications. A device can set its own with Edit.</div>`);
    },
    async refresh() {
      const [d, sv] = await Promise.all([GET('overview'), GET('severity').catch(() => null)]);
      d.groups ||= [];
      st.data = d;
      st.sev = sv;
      render();
    },
    acts: {
      'g-sev': (t) => {
        const gid = t.dataset.gid, g = st.sev.groups.find((x) => x.id === gid);
        const line = (e) => html`<span class="small">${e.title}</span><select name="sev-${e.key}" aria-label="${e.title}">${[[0, `Default (${SEV_NAMES[e.sev]})`], ...SEV_NAMES.slice(1).map((n, j) => [j + 1, n])].map(([o, l]) => html`<option value="${o}" ${o === (g.sev[e.key] || 0) ? 'selected' : ''}>${l}</option>`)}</select>`;
        openModal(html`<h3>Notification severity · ${g.name}</h3><form class="form" data-submit="save">
          <div class="sevgrid">${st.sev.events.map(line)}</div>
          <div class="dim small">For the devices in this group, for the router in Settings → Notifications. A device can set its own with Edit.</div>
          <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
          acts: {
            cancel: () => closeModal(),
            save: async (f) => {
              for (const e of st.sev.events) if (+f[`sev-${e.key}`].value !== (g.sev[e.key] || 0)) await POST('severity', { id: gid, event: e.key, sev: +f[`sev-${e.key}`].value });
              closeModal(); toast('Saved', 'ok'); view.refresh();
            },
          },
        });
      },
      'g-create': async (f) => { await POST('groups', { name: f.name.value }); toast(`Group ${f.name.value} created`, 'ok'); f.reset(); view.refresh(); },
      'g-rename': (t) => {
        const gid = t.dataset.gid;
        openModal(html`<h3>Rename group</h3><form class="form" data-submit="save">
          <label class="field">Name<input type="text" name="name" value="${groupName(gid)}" maxlength="48" autofocus required></label>
          <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
          acts: { cancel: () => closeModal(), save: async (f) => { await POST(`groups/${gid}`, { name: f.name.value }); closeModal(); view.refresh(); } },
        });
      },
      'g-delete': async (t) => {
        const gid = t.dataset.gid;
        const n = devices(st.data).filter((a) => a.group_id === gid).length;
        if (!(await confirmBox(`Delete group ${groupName(gid)}?`, n ? `Its ${nOf(n, 'device')} ${n === 1 ? 'moves' : 'move'} to Ungrouped.` : 'The group is empty.', { okText: 'Delete group', danger: true }))) return;
        await POST(`groups/${gid}/delete`); view.refresh();
      },
      'g-move': async (t) => {
        const d = st.data;
        const order = d.groups.map((g) => g.id);
        const i = order.indexOf(t.dataset.gid), j = i + +t.dataset.dir;
        if (j < 0 || j >= order.length) return;
        [order[i], order[j]] = [order[j], order[i]];
        await saveLayout(order, layoutOf(d));
        view.refresh();
      },
    },
  };
}

function agentRemove(ag, done) {
  openModal(html`<h3>Remove ${ag.name}?</h3>
    <div class="muted" style="margin-top:8px">Choose how to remove this device from Coremon.</div>
    <div class="stack" style="margin-top:16px;gap:10px">
      <button class="btn danger" data-act="uninstall" ${ag.online ? '' : 'disabled'}>${icon('trash')} Uninstall the agent from the device and remove it</button>
      <button class="btn" data-act="forget">Only forget it here (the agent stays installed and is refused from now on)</button>
    </div>
    ${ag.online ? '' : html`<div class="dim small" style="margin-top:8px">Uninstalling needs the device to be online.</div>`}
    <div class="actions"><button class="btn ghost" data-act="cancel">Cancel</button></div>`, {
    acts: {
      cancel: () => closeModal(),
      uninstall: async () => { const res = await POST(`agents/${ag.id}/remove`, { uninstall: true }); closeModal(); if (res.job) openJob(res.job); toast('Uninstall queued', 'ok'); view?.refresh?.(); },
      forget: async () => { await POST(`agents/${ag.id}/remove`, { uninstall: false }); closeModal(); toast(`${ag.name} removed`, 'ok'); done?.(); },
    },
  });
}
async function agentReject(a, done) {
  if (!(await confirmBox(`Reject ${a.name}?`, 'It is removed from the master. Its agent will be refused from now on.', { okText: 'Reject', danger: true }))) return;
  await POST(`agents/${a.id}/remove`, { uninstall: false });
  toast(`${a.name} rejected`, 'ok');
  done?.();
}

function vulnBadges(v, missing) {
  const why = { unsupported: 'No security data for this OS release', pending: 'Being looked up' };
  if (!v) return html`<span class="dim" title="${why[missing] || 'Not checked'}">—</span>`;
  switch (v.status) {
    case 'ok': return html`<span class="badge ok xs">ok</span>`;
    case 'pending': return html`<span class="dim">…</span>`;
    case 'not_distro': return html`<span class="dim" title="From ${v.origin}: not covered by the distribution's security data">not checked</span>`;
    case 'manual': return html`<span class="dim" title="Not installed from a package source">not checked</span>`;
  }
  return html`${v.fixable ? html`<span class="badge ${v.red ? 'sec' : 'upd'} xs">${v.fixable} fixable</span> ` : ''}${v.open ? html`<span class="badge ${v.kev && !v.fixable ? 'sec' : 'mute'} xs">${v.open} without fix</span>` : ''}${!v.fixable && !v.open && v.kev ? html`<span class="badge sec xs">${v.kev} exploited</span>` : ''}`;
}
function worstVulns(systems) {
  const found = systems.map((s) => s.vulns).filter((v) => v && v.status === 'found');
  if (found.length) {
    return { status: 'found', fixable: Math.max(...found.map((v) => v.fixable)), open: Math.max(...found.map((v) => v.open)),
      kev: Math.max(...found.map((v) => v.kev)), red: found.some((v) => v.red) };
  }
  return systems.map((s) => s.vulns).find((v) => v && v.status === 'ok') || systems.map((s) => s.vulns).find(Boolean) || null;
}
const hasCVE = (v) => v && v.status === 'found';

function AppList() {
  lastDashSub = 'apps';
  const st = { d: null, q: '', f: 'all', g: '', view: [] };
  const verKey = (app, full) => app + '|' + full;
  function groupMenu() {
    const groups = st.d.groups || [];
    const ungrouped = st.d.apps.some((a) => a.versions.some((v) => v.systems.some((s) => !s.group_id)));
    if (st.g && !(st.g === '-' ? ungrouped : groups.some((g) => g.id === st.g))) st.g = '';
    setHTML($('#al-g'), html`<option value="">All devices</option>${groups.map((g) => html`<option value="${g.id}" ${st.g === g.id ? raw('selected') : ''}>${g.name}</option>`)}${ungrouped ? html`<option value="-" ${st.g === '-' ? raw('selected') : ''}>Ungrouped</option>` : ''}`);
    $('#al-g').value = st.g;
  }
  function render() {
    if (!st.d) return;
    const q = st.q.trim().toLowerCase();
    const inGroup = (s) => !st.g || (st.g === '-' ? !s.group_id : s.group_id === st.g);
    st.view = st.d.apps.map((a) => ({ ...a, versions: a.versions.map((v) => ({ ...v, systems: v.systems.filter(inGroup) })).filter((v) => v.systems.length) }))
      .filter((a) => a.versions.length);
    const keep = (v) => st.f === 'all' || (st.f === 'upd' ? v.systems.some((s) => s.update) : hasCVE(worstVulns(v.systems)));
    const apps = st.view.filter((a) => !q || a.name.toLowerCase().includes(q))
      .map((a) => ({ ...a, versions: a.versions.filter(keep) })).filter((a) => a.versions.length);
    const count = (f) => st.view.reduce((n, a) => n + a.versions.filter(f).length, 0);
    setHTML($('#al-chips'), html`${[['all', 'All', () => true], ['upd', 'With updates', (v) => v.systems.some((s) => s.update)], ['cve', 'With CVEs', (v) => hasCVE(worstVulns(v.systems))]]
      .map(([k, l, f]) => html`<button class="chip ${st.f === k ? 'on' : ''}" data-act="f" data-v="${k}">${l}<span class="n">${count(f)}</span></button>`)}`);
    if (!st.d.apps.length) return setHTML($('#al-list'), html`<div class="panel empty">No application data yet. It arrives with the devices' next update check.</div>`);
    if (!st.view.length) return setHTML($('#al-list'), html`<div class="panel empty">No applications found on the devices in this group.</div>`);
    if (!apps.length) return setHTML($('#al-list'), html`<div class="panel empty">Nothing matches.</div>`);
    setHTML($('#al-list'), html`<div class="stack">${apps.map((a) => html`<div class="panel"><div class="panel-pad" style="padding-bottom:6px"><h2 style="margin:0">${a.name}</h2></div>
      <table class="tbl apptbl"><colgroup><col><col class="c-sys"><col class="c-upd"><col class="c-sec"></colgroup>
      <thead><tr><th>Version</th><th>Devices</th><th>Updates</th><th>Security</th></tr></thead>
      <tbody>${a.versions.map((v) => {
        const n = v.systems.filter((s) => s.update).length;
        return html`<tr class="click" data-act="ver" data-k="${verKey(a.name, v.full)}" title="Show the devices running this version">
          <td><b class="mono">${v.version || v.full}</b> <span class="dim small mono">${v.full}</span></td>
          <td class="num"><b>${v.systems.length}</b></td>
          <td>${n ? html`<span class="badge upd xs">update on ${n} of ${v.systems.length}</span>` : html`<span class="dim small">no update</span>`}</td>
          <td class="nowrap">${vulnBadges(worstVulns(v.systems))}</td></tr>`;
      })}</tbody></table></div>`)}</div>`);
  }
  function openVersion(app, v) {
    openModal(html`<h3>${app} ${v.version}</h3><div class="muted small mono">${v.full} · ${v.systems.length} device${v.systems.length === 1 ? '' : 's'}</div>
      <div class="tbl-wrap" style="margin-top:12px;max-height:60vh"><table class="tbl"><thead><tr><th>Device</th><th>OS</th><th>Update</th><th>Security</th></tr></thead>
      <tbody>${v.systems.map((s) => html`<tr class="click" data-act="go" data-id="${s.id}" title="Open ${s.name}">
        <td class="nowrap"><span class="dot ${s.online ? 'on' : 'off'}"></span> <b>${s.name}</b>${s.online ? '' : html` <span class="small c-red">offline</span>`}${s.status === 'report_only' ? html` <span class="badge info xs">${s.report_locked ? 'report locked' : 'report only'}</span>` : ''}</td>
        <td class="small muted">${s.os}</td>
        <td class="mono small">${s.update ? html`<span class="badge upd xs">${s.update}</span>` : html`<span class="dim">—</span>`}</td>
        <td class="nowrap">${vulnBadges(s.vulns, s.vuln_status)}</td></tr>`)}</tbody></table></div>
      <div class="actions"><button class="btn" data-act="cancel">Close</button></div>`, {
      wide: true,
      acts: { cancel: () => closeModal(), go: (t) => { closeModal(); location.hash = `#/device/${t.dataset.id}/apps`; } },
    });
  }
  return {
    interval: 15000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('devices', 'apps')}<div class="page-head"><div><h1>Applications</h1><div class="sub">Common applications and their detected versions</div></div></div>
        <div class="toolbar"><input type="search" class="search" id="al-q" placeholder="Search applications…"><select id="al-g" class="grpsel" title="Show the applications of one group"><option value="">All devices</option></select><div class="chips" id="al-chips"></div></div>
        <div id="al-list"></div>`);
      $('#al-q').addEventListener('input', (e) => { st.q = e.target.value; render(); });
      $('#al-g').addEventListener('change', (e) => { st.g = e.target.value; render(); });
    },
    async refresh() { st.d = await GET('apps'); groupMenu(); render(); },
    acts: {
      f: (t) => { st.f = t.dataset.v; render(); },
      ver: (t) => {
        const i = t.dataset.k.indexOf('|'), app = t.dataset.k.slice(0, i), full = t.dataset.k.slice(i + 1);
        const v = st.view.find((a) => a.name === app)?.versions.find((x) => x.full === full);
        if (v) openVersion(app, v);
      },
    },
  };
}

function endlessList({ load, keyOf, size = 50 }) {
  const p = { items: [], pending: [], more: true, busy: false, gap: false, data: null, obs: null };
  const atTop = () => window.scrollY < 150;
  p.reset = () => { p.items = []; p.pending = []; p.more = true; p.gap = false; };
  p.next = async () => {
    if (p.busy || !p.more) return false;
    p.busy = true;
    try {
      const d = await load(p.items[p.items.length - 1], p.items, size);
      const seen = new Set(p.items.map(keyOf));
      p.items.push(...d.items.filter((x) => !seen.has(keyOf(x))));
      p.more = d.more;
      p.data = d;
    } finally { p.busy = false; }
    return true;
  };
  p.refresh = async () => {
    if (!p.items.length) { p.more = true; await p.next(); return; }
    const d = await load(null, [], size);
    p.data = d;
    const known = new Map([...p.pending, ...p.items].map((x) => [keyOf(x), x]));
    const fresh = [];
    for (const x of d.items) {
      const k = keyOf(x);
      if (known.has(k)) Object.assign(known.get(k), x); else fresh.push(x);
    }
    const full = fresh.length >= size;
    if (atTop()) {
      if (full || p.gap) { p.reset(); p.items = d.items; p.more = d.more; } else p.items.unshift(...fresh, ...p.pending.splice(0));
      p.pending = [];
    } else if (fresh.length) {
      p.pending.unshift(...fresh);
      p.gap ||= full;
    }
  };
  p.toTop = async () => {
    if (p.gap) { p.reset(); await p.next(); } else { p.items.unshift(...p.pending); p.pending = []; }
    window.scrollTo({ top: 0 });
  };
  p.watch = (el, rerender) => {
    p.obs?.disconnect();
    p.check = async () => {
      if (p.more && !p.busy && el.getBoundingClientRect().top < innerHeight + 400 && (await p.next())) { rerender(); p.check(); }
    };
    p.obs = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting)) p.check(); }, { rootMargin: '400px' });
    p.obs.observe(el);
  };
  p.stop = () => p.obs?.disconnect();
  p.banner = () => (p.pending.length ? html`<div class="newbar"><button class="btn sm primary" data-act="to-top">${icon('up')} ${p.gap ? size + '+' : p.pending.length} new — back to top</button></div>` : '');
  p.footer = (days) => (p.busy ? html`<div class="endline"><span class="spin"></span> Loading…</div>`
    : !p.more && p.items.length ? html`<div class="endline"><span>End of history: older entries are removed after ${days} day${days === 1 ? '' : 's'} (<a href="#/settings/general">Settings → General</a>).</span></div>` : '');
  return p;
}

function inText(ts) {
  const s = Math.floor(ts - now());
  if (s <= 0) return 'now';
  if (s < 60) return `in ${s} s`;
  if (s < 3600) return `in ${Math.round(s / 60)} min`;
  return 'in ' + dur(s);
}
function Jobs() {
  const st = { active: false, agent: '', user: '', tab: 'jobs', up: null };
  const list = endlessList({
    keyOf: (j) => j.id,
    load: async (last, _, size) => {
      const q = new URLSearchParams({ limit: String(size) });
      if (st.active) q.set('active', '1');
      if (st.user) q.set('user', st.user);
      if (st.agent) q.set('agent', st.agent);
      if (last) {
        const oldest = last.batch ? last.batch[last.batch.length - 1] : last;
        q.set('before', oldest.id); q.set('before_t', String(oldest.created));
      }
      const d = await GET('jobs?' + q);
      return { ...d, items: d.jobs };
    },
  });
  const open = new Set();
  const isActive = (j) => j.status === 'queued' || j.status === 'running';
  function batchStatus(b) {
    const n = (s) => b.filter((j) => j.status === s).length;
    const busy = b.filter(isActive).length, bad = n('failed') + n('timeout'), off = n('cancelled');
    if (st.active) return html`<span class="badge info"><span class="spin" style="width:10px;height:10px"></span>${busy} of ${b.length} still running</span>`;
    return html`${busy ? html`<span class="badge info"><span class="spin" style="width:10px;height:10px"></span>${busy} running</span> ` : ''}${n('success') ? html`<span class="badge ok">${n('success')} succeeded</span> ` : ''}${bad ? html`<span class="badge sec">${bad} failed</span> ` : ''}${off ? html`<span class="badge mute">${off} cancelled</span>` : ''}`;
  }
  function render() {
    const d = list.data;
    if (!d) return;
    const names = d.names || {};
    const sysCell = (j) => (names[j.agent_id] ? html`<a href="#/device/${j.agent_id}">${names[j.agent_id]}</a>` : html`<span class="dim">${(isLookup(j) && lookupOf(j).name) || j.agent_id}</span>`);
    const isLookup = (j) => j.type === 'switch.lookup';
    const jobRow = (j, sub) => html`<tr class="${isLookup(j) ? '' : 'click'} ${sub ? 'subrow' : ''}" ${isLookup(j) ? '' : html`data-act="open-job" data-id="${j.id}"`}><td><b>${jobTitle(j)}</b><div class="dim small">${isLookup(j) ? j.result : jobParams(j)}${j.error ? html` <span style="color:var(--red)">${j.error}</span>` : ''}</div></td>
        <td>${sysCell(j)}</td>
        <td>${statusBadge(j.status, isLookup(j) && { queued: 'waiting', success: 'done' }[j.status])}</td><td class="muted">${j.actor}</td><td class="muted">${when(j.created)}</td>
        <td class="muted">${j.finished ? jobDur(j.finished - (j.started || j.created)) : '—'}</td></tr>`;
    const batchRow = (j) => {
      const b = j.batch, shut = !open.has(j.id);
      const end = b.every((x) => x.finished) ? Math.max(...b.map((x) => x.finished)) : 0;
      const start = Math.min(...b.map((x) => x.created));
      return html`<tr class="click batchrow" data-act="batch" data-id="${j.id}"><td><span class="fold ${shut ? 'shut' : ''}">${icon('down')}</span> <b>${j.actor === 'scheduler' ? 'Scheduled ' : ''}${jobTitle(j)}</b></td>
        <td><b>${b.length} devices</b></td><td class="nowrap">${batchStatus(b)}</td><td class="muted">${j.actor}</td><td class="muted">${when(start)}</td>
        <td class="muted">${end ? jobDur(end - start) : '—'}</td></tr>
        ${shut ? '' : b.filter((x) => !st.active || isActive(x)).map((x) => jobRow(x, true))}`;
    };
    const actors = [...(d.users || []), 'scheduler'];
    setHTML($('#j-user'), html`<option value="">All users</option>${actors.map((n) => html`<option value="${n}" ${st.user === n ? 'selected' : ''}>${n === 'scheduler' ? 'scheduler (automatic)' : n}</option>`)}`);
    const sysOpts = Object.entries(names).sort((a, b) => a[1].localeCompare(b[1]));
    setHTML($('#j-sys'), html`<option value="">All devices</option>${sysOpts.map(([id, n]) => html`<option value="${id}" ${st.agent === id ? 'selected' : ''}>${n}</option>`)}`);
    setHTML($('#j-list'), list.items.length ? html`${list.banner()}<div class="panel"><table class="tbl"><thead><tr><th>Job</th><th>Device</th><th>Status</th><th>By</th><th>Created</th><th>Duration</th></tr></thead>
      <tbody>${list.items.map((j) => (j.batch ? batchRow(j) : jobRow(j)))}</tbody></table></div>${list.footer(d.retention_days)}`
      : html`<div class="panel empty">${st.agent || st.user || st.active ? 'No jobs for this filter.' : 'No jobs.'}</div>`);
  }
  function renderUpcoming() {
    const u = st.up;
    if (!u) return;
    const at = (ts) => html`<span class="when" title="${fmtDate(ts, true)}">${inText(ts)}</span>`;
    setHTML($('#j-up'), html`
      <div class="panel" style="margin-bottom:16px"><div class="panel-pad" style="padding-bottom:0"><h2 style="margin:0">Master tasks</h2></div>
        <table class="tbl"><thead><tr><th>Task</th><th>Next run</th><th>Time</th></tr></thead><tbody>
        ${u.tasks.map((t) => html`<tr><td><b>${t.title}</b>${t.detail ? html`<div class="dim small">${t.detail}</div>` : ''}</td>
          <td class="nowrap">${at(t.at)}</td><td class="muted nowrap">${fmtDate(t.at)}</td></tr>`)}</tbody></table></div>
      <div class="panel"><div class="panel-pad" style="padding-bottom:0"><h2 style="margin:0">Agentless checks</h2><div class="dim small" style="margin-top:4px">The next ${u.checks.length || ''} ping and service checks</div></div>
        ${u.checks.length ? html`<table class="tbl"><thead><tr><th>Device</th><th>Check</th><th>Next run</th></tr></thead><tbody>
        ${u.checks.map((c) => html`<tr><td><a href="#/device/${c.device_id}">${c.device}</a></td><td><b>${c.check}</b>${c.detail ? html` <span class="dim small">${c.detail}</span>` : ''}</td>
          <td class="nowrap">${c.running ? html`<span class="row small"><span class="spin" style="width:10px;height:10px"></span>running</span>` : at(c.at)}</td></tr>`)}</tbody></table>`
          : html`<div class="panel-pad dim small">No agentless checks: add an agentless device with Add device on Devices → List.</div>`}</div>`);
  }
  function showTab() {
    setHTML($('#j-tabs'), html`<button class="${st.tab === 'jobs' ? 'on' : ''}" data-act="jtab" data-t="jobs">Jobs</button><button class="${st.tab === 'upcoming' ? 'on' : ''}" data-act="jtab" data-t="upcoming">Upcoming tasks</button>`);
    $('#j-jobs').style.display = st.tab === 'jobs' ? '' : 'none';
    $('#j-up').style.display = st.tab === 'upcoming' ? '' : 'none';
  }
  const restart = () => { list.reset(); window.scrollTo({ top: 0 }); view.refresh(); };
  return {
    interval: 3000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('activity', 'jobs')}<div class="page-head"><div><h1>Jobs</h1><div class="sub">Tasks of your agents, and device lookups on your switches</div></div></div>
        <div class="tabs" id="j-tabs"></div>
        <div id="j-jobs"><div class="row" style="margin-bottom:14px;gap:14px;flex-wrap:wrap">
        <div class="chips"><button class="chip on" data-act="f" data-v="0">All</button><button class="chip" data-act="f" data-v="1">Active</button></div>
        <label class="row small muted">User <select id="j-user"><option value="">All users</option></select></label>
        <label class="row small muted">Device <select id="j-sys"><option value="">All devices</option></select></label></div><div id="j-list"></div><div id="j-end"></div></div>
        <div id="j-up"></div>`);
      $('#j-user').addEventListener('change', (e) => { st.user = e.target.value; restart(); });
      $('#j-sys').addEventListener('change', (e) => { st.agent = e.target.value; restart(); });
      showTab();
      list.watch($('#j-end'), render);
    },
    unmount() { list.stop(); },
    async refresh() {
      if (st.tab === 'upcoming') {
        st.up = await GET('upcoming');
        renderUpcoming();
        return;
      }
      if (st.active) list.reset();
      await list.refresh();
      render();
      list.check();
    },
    acts: {
      jtab: (t) => { st.tab = t.dataset.t; showTab(); view.refresh(); },
      f: (t) => { st.active = t.dataset.v === '1'; document.querySelectorAll('#j-jobs .chips .chip').forEach((c) => c.classList.toggle('on', c === t)); restart(); },
      'to-top': async () => { await list.toTop(); render(); },
      batch: (t) => { const id = t.dataset.id; if (open.has(id)) open.delete(id); else open.add(id); render(); },
    },
  };
}

function RemoteProbes() {
  const st = { d: null };
  const secs = (s) => (s < 60 ? `${s} s` : s < 3600 ? `${Math.floor(s / 60)} min ${s % 60} s` : dur(s));
  const stateBadge = (p) => ({
    waiting: html`<span class="badge mute">waiting</span>`,
    running: html`<span class="badge info"><span class="spin" style="width:10px;height:10px"></span>running</span>`,
    overdue: html`<span class="badge sec" title="${p.note || ''}">not answered in time</span>`,
    offline: html`<span class="badge upd" title="${p.note || ''}">agent offline</span>`,
    maintenance: html`<span class="badge info" title="${p.note || ''}">${icon('pause')} maintenance</span>`,
    gave_up: html`<span class="badge mute" title="${p.note || ''}">gave up</span>`,
    answered: html`<span class="badge ok">${icon('check')} answered</span>`,
    failed: html`<span class="badge sec" title="${p.note || ''}">failed</span>`,
    received: html`<span class="badge ok">${icon('check')} received</span>${p.failed ? html` <span class="badge sec">${p.failed} failed</span>` : ''}`,
  }[p.state] || p.state);
  const done = (p) => p.state === 'answered' || p.state === 'failed' || p.state === 'received';
  const itemsTip = (p) => (p.items || []).join('\n') + (p.checks > (p.items || []).length ? `\n… and ${p.checks - p.items.length} more` : '');
  function render() {
    const d = st.d;
    if (!d) return;
    const open = d.requests.filter((p) => p.state !== 'gave_up' && !done(p)).length;
    setHTML($('#p-list'), d.requests.length ? html`<div class="panel"><table class="tbl"><thead><tr><th>Request</th><th>Agent</th><th>Waiting for</th><th>Status</th></tr></thead><tbody>
      ${d.requests.map((p) => p.kind === 'results' ? html`<tr class="dimrow" title="${itemsTip(p)}">
        <td><b>results received</b> · ${p.checks} check${p.checks === 1 ? '' : 's'}<div class="dim small">hover to see the checks and their outcome</div></td>
        <td><a href="#/device/${p.agent_id}">${p.agent}</a></td>
        <td class="nowrap muted" title="received ${fmtDate(p.since, true)}">received ${secs(Math.max(0, d.now - p.since))} ago</td>
        <td class="nowrap">${stateBadge(p)}</td></tr>` : html`${p.kind === 'check' ? html`<tr>
        <td><a href="#/device/${p.device_id}"><b>${p.title}</b></a><div class="dim small">check result · <span class="c-red">${p.note}</span></div></td>` : html`<tr class="click ${p.state === 'gave_up' || done(p) ? 'dimrow' : ''}" data-act="open-job" data-id="${p.id}">
        <td><b>${jobTitle(p)}</b><div class="dim small">${jobParams(p)}${p.state === 'overdue' || p.state === 'gave_up' || p.state === 'failed' || ((p.type || '').startsWith('probe.') && p.note) ? html` <span class="${p.state === 'overdue' || p.state === 'failed' ? 'c-red' : ''}">${p.note}</span>` : ''}</div></td>`}
        <td><a href="#/device/${p.agent_id}">${p.agent}</a></td>
        <td class="nowrap ${p.state === 'overdue' ? 'c-red' : 'muted'}" title="requested ${fmtDate(p.since, true)}">${p.state === 'gave_up' ? html`gave up ${ago(p.finished)}` : done(p) ? `answered in ${secs(Math.max(0, p.finished - p.since))}` : secs(Math.max(0, d.now - p.since))}</td>
        <td class="nowrap">${stateBadge(p)}</td></tr>`)}</tbody></table></div>
      <div class="dim small" style="margin-top:10px">${open} open · answered requests${d.results_shown ? ' and received results' : ''} stay 20 seconds; requests that gave up stay 10 minutes.</div>`
      : html`<div class="panel empty">Empty queue</div>`);
  }
  return {
    interval: 2000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('activity', 'probes')}<div class="page-head"><div><h1>Remote Probes</h1><div class="sub">Requests to agents on other systems that are not answered yet, and those just answered</div></div></div><div id="p-list"></div>`);
    },
    async refresh() { st.d = await GET('probes'); render(); },
  };
}

const outdatedIn = (list) => list.filter((a) => a.status === 'active' && !a.core_is_latest);
function masterUpdateDialog(m) {
  const STEPS = [
    ['Download', m.test ? 'Take the test build that is already on this system.' : 'Download the new version from GitHub.'],
    ['Verify', 'Check the release signature, so only a genuine Coremon release is installed.'],
    ['Install', 'Install it and restart the master. This page then reconnects.'],
  ];
  const ui = { j: null, phase: 'ready', timer: null }; // ready, running, installing, back, end
  const mb = (n) => (n / 1e6).toFixed(1);
  const stepIcon = (s, i) => (s === 'running' ? html`<span class="spin"></span>`
    : s === 'done' ? icon('check') : s === 'failed' ? html`<b>✗</b>` : s === 'cancelled' ? html`<b>–</b>` : html`${i + 1}`);
  function body() {
    const j = ui.j;
    return html`<h3>Update the master to ${m.latest}${m.test ? html` <span class="badge info">test build</span>` : ''}</h3>
      <div class="muted small" style="margin-top:4px">Now running ${m.version}${m.size ? ` · ${m.test ? '' : 'download '}${mb(m.size)} MB` : ''}</div>
      <ol class="updsteps">${STEPS.map(([title, desc], i) => {
        let s = j ? j.steps[i].state : 'waiting', detail = j?.steps[i].detail || desc;
        if (i === 2 && ui.phase === 'back') { s = 'done'; detail = 'The master restarted. Sign in again to continue.'; }
        else if (i === 2 && ui.phase === 'installing') detail = 'Installing and restarting… the website is away for a moment.';
        const bar = i === 0 && s === 'running' && j ? html`<div class="updbar"><span style="width:${j.total ? Math.min(100, (j.got / j.total) * 100) : 0}%"></span></div>
          <div class="dim small">${mb(j.got)}${j.total ? ` of ${mb(j.total)}` : ''} MB</div>` : '';
        return html`<li class="${s}"><span class="updnum">${stepIcon(s, i)}</span><div><b>${title}</b><div class="small ${s === 'failed' ? 'c-red' : 'muted'}">${detail}</div>${bar}</div></li>`;
      })}</ol>
      <div class="actions">${ui.phase === 'ready' ? html`<button class="btn ghost" data-act="no">Do not update</button><button class="btn primary" data-act="start" autofocus>Start</button>`
        : ui.phase === 'running' ? html`<button class="btn ghost" data-act="stop">Do not update</button>`
        : ui.phase === 'back' ? html`<button class="btn primary" data-act="reload" autofocus>Sign in</button>`
        : ui.phase === 'end' ? html`<button class="btn" data-act="no" autofocus>Close</button>` : ''}</div>`;
  }
  const draw = () => { if (modal === dlg) dlg.el.querySelector('.modal').innerHTML = r(body()); };
  const stop = () => { clearTimeout(ui.timer); ui.timer = null; };
  // The dialog reads the status itself: when the master has restarted, the
  // session is gone (401), which must not send the page to the sign-in page.
  async function status() {
    const res = await fetch('/api/ui/master/update', { headers: { 'X-Coremon': '1' }, cache: 'no-store' });
    if (res.status === 401) return { gone: true };
    if (!res.ok) throw new Error(res.statusText);
    return res.json();
  }
  const installing = () => { ui.phase = 'installing'; draw(); waitBack(); };
  async function poll() {
    try {
      const j = await status();
      if (j.gone) { ui.phase = 'back'; draw(); return; } // already restarted
      ui.j = j;
      if (j.end === 'installing') return installing();
      if (j.end) { ui.phase = 'end'; pauseRefresh = false; draw(); return; }
      draw();
    } catch (e) {
      if (ui.j?.step === 2) return installing();
    }
    ui.timer = setTimeout(poll, 300);
  }
  async function waitBack() {
    try {
      const res = await fetch('/api/ui/session', { headers: { 'X-Coremon': '1' }, cache: 'no-store' });
      if (res.ok) {
        const s = await res.json();
        if (!s.authenticated || s.version === m.latest) { ui.phase = 'back'; draw(); return; }
      }
    } catch (e) { /* restarting */ }
    ui.timer = setTimeout(waitBack, 1000);
  }
  const dlg = openModal(body(), {
    acts: {
      no: () => closeModal(),
      start: async () => {
        // The page itself stops refreshing: after the restart its requests
        // would find no session and jump to the sign-in page.
        ui.phase = 'running'; pauseRefresh = true;
        try { ui.j = await POST('master/update'); } catch (e) { ui.phase = 'ready'; pauseRefresh = false; draw(); throw e; }
        draw(); poll();
      },
      stop: async () => { stop(); ui.j = await POST('master/update/cancel'); ui.phase = 'end'; pauseRefresh = false; draw(); },
      reload: () => location.reload(),
    },
    onClose: () => { if (ui.phase === 'running') POST('master/update/cancel').catch(() => {}); stop(); pauseRefresh = false; },
  });
}

function SettingsUpdates() {
  const st = { rel: null, data: null, checking: false };
  function render() {
    const R = st.rel, d = st.data;
    if (!R || !d) return;
    const ix = R.index, m = R.master, repo = R.repo;
    const published = new Map((ix.agents || []).map((v) => [v.version, v.published]));
    const agents = d.agents.filter((a) => a.status !== 'pending' && !isLocal(a));
    const minAgent = R.min_agent || '';
    setHTML($('#r-index'), html`<div class="panel panel-pad">
      <div class="row"><h2 style="margin:0">Version index</h2><span class="spacer"></span>
        ${ix.syncing || st.checking ? html`<span class="row muted small"><span class="spin"></span>checking…</span>` : html`<span class="muted small">${ix.checked_at ? when(ix.checked_at, 'checked ') : 'not checked yet'} · every 6 hours</span>`}
        ${ifChange(html`<button class="btn sm" data-act="check" ${ix.syncing || st.checking ? 'disabled' : ''}>${icon('refresh')} Check now</button>`)}</div>
      <div class="dim small mono" style="margin-top:6px;word-break:break-all">${ix.url || 'no GitHub repository configured — see Settings'}</div>
      ${ix.error ? html`<div class="notice red" style="margin:12px 0 0">${ix.error}</div>` : ''}
      ${repo.errors.length ? html`<div class="notice red" style="margin:12px 0 0"><b>Rejected files</b>${repo.errors.map((e) => html`<div class="mono small">${e}</div>`)}</div>` : ''}
      ${!repo.signing_key ? html`<div class="notice red" style="margin:12px 0 0">The master has no release signing key (/etc/coremon-master/signing.pub). Re-run the installer.</div>` : ''}
      <div class="dim small" style="margin-top:10px">The master downloads only this one signed file, verifies it, then downloads and verifies the listed agent versions. Nothing is installed until you choose to.</div>
    </div>`);
    setHTML($('#r-master'), html`<div class="panel panel-pad"><h2>Master (this website)</h2>
      <div class="row"><span class="muted">Installed</span><span class="ver">${m.version}</span>
        ${m.update ? html`<span class="badge upd">${m.latest} available</span>${m.test ? html`<span class="badge info" title="Built and signed for testing; not published on GitHub">test build</span>` : ''}${ifChange(html`<button class="btn primary sm" data-act="master-update">${icon('up')} Update master to ${m.latest}</button>`)}` : html`<span class="badge ok">${icon('check')} latest</span>`}</div>
      ${releasedLabel() ? html`<div class="row" style="margin-top:8px"><span class="muted">Released</span><span>${releasedLabel().replace('Released: ', '')}</span></div>` : ''}
      <div class="row" style="margin-top:14px;padding-top:12px;border-top:1px solid var(--line)"><span class="muted">Coremon Receiver</span>
        ${ix.receiver_latest ? html`<span class="ver">${ix.receiver_latest}</span><a class="btn sm" href="${ix.receiver_url}" rel="noopener">${icon('down')} Download</a>` : html`<span class="dim small">not published yet</span>`}</div>
      <div class="dim small" style="margin-top:4px">The Windows tray app for notifications (Settings → Notifications → Receiver). Paired apps update themselves from Check for updates.</div></div>`);
    const onVer = (v) => agents.filter((a) => a.core_version === v).length;
    setHTML($('#r-agents'), html`<div class="panel panel-pad"><h2>Agent versions <span class="muted small">— last ${repo.core.length || 0} kept on the master</span></h2>
      ${repo.core.length ? html`<table class="tbl"><thead><tr><th>Version</th><th>Published</th><th>Platforms</th><th>Devices</th></tr></thead>
        <tbody>${repo.core.map((v, i) => html`<tr><td><div class="vlabels"><span class="verpill ${i === 0 ? 'ok' : 'old'}">${v.version}</span> ${i === 0 ? html`<span class="badge ok">latest</span>` : ''}${v.test ? html` <span class="badge info" title="Built and signed for testing; not published on GitHub">test build</span>` : ''}</div></td>
          <td class="muted">${v.test ? '—' : fmtDate(published.get(v.version))}</td><td><div class="vlabels">${v.platforms.map((p) => html`<span class="tag mono">${p}</span>`)}</div></td><td class="muted">${onVer(v.version)}</td></tr>`)}</tbody></table>`
        : html`<div class="muted">No agent versions downloaded yet.</div>`}</div>`);
    const groups = d.groups || [];
    const known = new Set(groups.map((g) => g.id));
    const secs = [...groups.map((g) => [g.id, g.name, agents.filter((a) => a.group_id === g.id)]), ['', 'Ungrouped', agents.filter((a) => !known.has(a.group_id))]]
      .filter(([, , list]) => list.length);
    const row = (a) => html`<tr><td>${agentDot(a)} <a href="#/device/${a.id}"><b>${a.name}</b></a></td><td>${verPill(a)}</td>
        ${ifChange(html`<td>${((up) => (up.length ? html`<form class="row" style="flex-wrap:nowrap" data-submit="set" data-id="${a.id}"><select name="v">${versionOptions({ core: up }, '')}</select><button class="btn sm" ${a.status === 'active' ? '' : 'disabled'}>Apply</button></form>` : html`<span class="dim small">No newer version</span>`))(
          // Agents only go up: only versions higher than the one it runs.
          repo.core.filter((v) => v.platforms.includes(`${a.facts.os}-${a.facts.arch}`) && !(minAgent && versionLess(v.version, minAgent)) && (!a.core_version || versionLess(a.core_version, v.version))))}</td>`)}</tr>`;
    const groupBtn = (gid, name, list) => {
      const n = outdatedIn(list).length;
      return n && canChange() && repo.core_latest
        ? html`<button class="btn sm" data-act="group-latest" data-gid="${gid}">${icon('up')} Update ${n} agent${n === 1 ? '' : 's'} in ${name} to ${repo.core_latest}</button>`
        : html`<span class="dim small">${repo.core_latest && list.every((a) => a.core_is_latest) ? 'all on the latest version' : ''}</span>`;
    };
    setHTML($('#r-rollout'), agents.length ? html`
      <div class="panel"><div class="panel-pad" style="padding-bottom:8px"><h2 style="margin:0">Agents per device</h2></div>
      <table class="tbl syslist"><thead><tr><th>Device</th><th>Agent</th>${ifChange(html`<th>Change to</th>`)}</tr></thead>
      ${secs.map(([gid, name, list]) => html`<tbody><tr class="grow"><td colspan="${canChange() ? 3 : 2}"><div class="row" style="flex-wrap:nowrap">${name} <span class="dim small">${list.length}</span><span class="spacer"></span>${groupBtn(gid, name, list)}</div></td></tr>
        ${[...list].sort(byName).map(row)}</tbody>`)}</table></div>` : '');
    renderQueue();
  }
  function renderQueue() {
    const Q = st.queue;
    if (!Q) return;
    const today = (ts) => fmtDate(ts).split(' ')[0] === fmtDate(Date.now() / 1000).split(' ')[0];
    const at = (ts) => (today(ts) ? fmtDate(ts).split(' ')[1] : fmtDate(ts));
    const status = (i) => ({
      now: html`<span class="row" style="gap:6px;flex-wrap:nowrap"><span class="spin"></span>looking up now</span>`,
      ratelimit: 'waiting, NVD rate-limit reached',
      noscore: `waiting, NVD had no score yet; next try ${fmtDate(i.at)}`,
      nvd_error: `waiting, NVD answered with an error; retrying at ${at(i.at)}`,
      next: `waiting, next lookup at ${at(i.at)}`,
      failed: `waiting, the last check failed; retrying at ${at(i.at)}`,
    })[i.status] || i.status;
    setHTML($('#r-vulns'), html`
      <div class="panel panel-pad"><h2>Detected OS releases</h2>
        ${Q.releases.length ? html`<ul class="plainlist">${Q.releases.map((n) => html`<li>${n}</li>`)}</ul>` : html`<div class="muted">No devices yet.</div>`}</div>
      <div class="panel" style="margin-top:16px"><div class="panel-pad" style="padding-bottom:8px"><h2 style="margin:0">Vulnerability lookups</h2>
        <div class="dim small" style="margin-top:4px">CVE lookups at OSV.dev and severity lookups at NVD that run now or are waiting.</div></div>
        ${Q.items.length ? html`<div class="tbl-wrap" data-keep-scroll="vq"><table class="tbl"><thead><tr><th>Lookup</th><th>Where</th><th>Status</th></tr></thead>
          <tbody>${Q.items.map((i) => html`<tr><td class="mono small">${i.what}</td><td><span class="tag">${i.where}</span></td><td class="small ${i.status === 'now' ? '' : 'muted'}">${status(i)}</td></tr>`)}</tbody></table></div>
          ${Q.more ? html`<div class="dim small panel-pad" style="padding-top:8px">…and ${Q.more} more.</div>` : ''}`
        : html`<div class="muted panel-pad" style="padding-top:0">Nothing outstanding: all lookups are done.</div>`}</div>`);
  }
  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`${settingsTabs('updates')}<div class="page-head"><div><h1>Updates</h1><div class="sub">Versions and releases</div></div></div>
        <div class="stack"><div id="r-index"></div><div class="grid2"><div id="r-master"></div><div id="r-agents"></div></div><div id="r-rollout"></div><div id="r-vulns"></div></div>`);
    },
    async refresh() { [st.rel, st.data, st.queue] = await Promise.all([GET('releases'), GET('overview'), GET('vulns/queue')]); render(); },
    acts: {
      check: async () => {
        st.checking = true; render();
        try { st.rel = await POST('releases/check'); toast(st.rel.index.error ? 'Check finished with errors' : 'Version index checked', st.rel.index.error ? 'err' : 'ok'); }
        finally { st.checking = false; render(); }
      },
      'master-update': () => masterUpdateDialog(st.rel.master),
      set: async (f) => {
        const a = st.data.agents.find((x) => x.id === f.dataset.id);
        const v = f.v.value, cur = a.core_version;
        if (v === cur) return toast(`${a.name} already runs agent ${v}`);
        if (!(await confirmBox(`Upgrade the agent on ${a.name}?`, `${cur} → ${v}. The agent downloads the signed binary, verifies it and restarts.`, { okText: 'Upgrade' }))) return;
        await setAgentVersion(a, v);
      },
      'group-latest': async (t) => {
        const l = st.rel.repo.core_latest, gid = t.dataset.gid;
        const groups = st.data.groups || [];
        const known = new Set(groups.map((g) => g.id));
        const name = groups.find((g) => g.id === gid)?.name || 'Ungrouped';
        const list = outdatedIn(st.data.agents.filter((a) => a.status !== 'pending' && !isLocal(a) &&
          (gid ? a.group_id === gid : !known.has(a.group_id)))).sort(byName);
        if (!list.length) return;
        if (!(await confirmBox(`Update ${list.length} agent${list.length === 1 ? '' : 's'} in ${name} to ${l}?`,
          html`${list.map((a) => html`<div>${a.name} <span class="dim">(${a.core_version}${a.online ? '' : ', offline: updates when it is online'})</span></div>`)}`,
          { okText: 'Update agents' }))) return;
        // One failing device does not stop the others; the failures are named at the end.
        const ok = [], bad = [];
        for (const a of list) {
          try { await POST(`agents/${a.id}/core`, { version: l }); ok.push(a.name); }
          catch (e) { bad.push(`${a.name}: ${e.message || e}`); }
        }
        const n = (k) => `${k} device${k === 1 ? '' : 's'}`;
        if (!bad.length) toast(`Update to ${l} requested for ${n(ok.length)}`, 'ok');
        else toast(`Update to ${l} requested for ${ok.length} of ${n(list.length)}${ok.length ? ` (${ok.join(', ')})` : ''}.\nFailed:\n${bad.map((b) => '• ' + b).join('\n')}`, 'err', true);
        view.refresh();
      },
    },
  };
}

// ---- The logs under Activity: pages, one search box and filters ----

const LOG_PERIODS = [['1', 'Last 24 hours'], ['7', 'Last 7 days'], ['30', 'Last 30 days']];
// The filters stay until the browser tab is closed.
function savedFilters(key) {
  try { return JSON.parse(sessionStorage.getItem(key)) || {}; } catch { return {}; }
}
function saveFilters(key, f) {
  try { sessionStorage.setItem(key, JSON.stringify(f)); } catch {}
}
// selects: [[key, 'All …', (data) => [[value, name], …]], …]
function logView({ tab, title, sub, ph, path, selects, table, note = () => '', head = () => '', acts = {} }) {
  const key = `coremon.log.${tab}`;
  const st = { f: savedFilters(key), page: 1, until: 0, d: null, seq: 0, timer: 0 };
  const active = () => Object.values(st.f).some(Boolean);
  async function load() {
    const q = new URLSearchParams({ page: String(st.page) });
    for (const [k, v] of Object.entries(st.f)) if (v) q.set(k, v);
    if (st.page > 1 && st.until) q.set('until', String(st.until));
    const seq = ++st.seq;
    const d = await GET(`${path}?${q}`);
    if (seq !== st.seq || !$('#lg')) return;
    if (st.page === 1) st.until = d.at;
    st.page = d.page;
    st.d = d;
    render();
  }
  function pager(d) {
    const from = (d.page - 1) * d.size;
    const nums = [];
    for (let i = 1; i <= d.pages; i++) if (i === 1 || i === d.pages || Math.abs(i - d.page) <= 1) nums.push(i);
    const btn = (p, label, off, on) => html`<button class="btn sm ${on ? 'on' : 'ghost'}" data-act="lg-go" data-p="${p}" ${off ? 'disabled' : ''} ${on ? raw('aria-current="page"') : ''}>${label}</button>`;
    return html`<div class="pager"><span class="muted small">${from + 1}–${from + d.entries.length} of ${d.total}</span>
      ${d.pages > 1 ? html`<span class="pages">${btn(d.page - 1, 'Previous', d.page === 1)}${nums.map((n, i) => html`${i && n - nums[i - 1] > 1 ? html`<span class="dim">…</span>` : ''}${btn(n, n, false, n === d.page)}`)}${btn(d.page + 1, 'Next', d.page === d.pages)}</span>` : ''}</div>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    for (const [k, all, items] of selects) {
      const list = items(d);
      const cur = st.f[k] || '';
      if (cur && !list.some(([v]) => v === cur)) list.push([cur, 'Deleted']);
      setHTML($(`#lg-${k}`), html`<option value="">${all}</option>${list.map(([v, n]) => html`<option value="${v}">${n}</option>`)}`);
      $(`#lg-${k}`).value = cur;
      $(`#lg-${k}`).classList.toggle('on', !!cur);
    }
    $('#lg-clear').hidden = !active();
    setHTML($('#lg-head'), head(d));
    setHTML($('#lg'), html`${note(d)}${d.page > 1 && d.fresh ? html`<div class="newbar"><button class="btn sm primary" data-act="lg-go" data-p="1">${icon('up')} ${d.fresh} new — to the first page</button></div>` : ''}
      ${d.entries.length ? html`<div class="panel">${table(d)}</div>${pager(d)}` : html`<div class="panel empty">${d.any && active() ? 'Nothing matches these filters.' : 'Nothing here yet.'}</div>`}`);
  }
  const changed = () => { st.page = 1; st.until = 0; saveFilters(key, st.f); return load(); };
  return {
    st,
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('activity', tab)}<div class="page-head"><div><h1>${title}</h1><div class="sub">${sub}</div></div><span class="spacer"></span><div id="lg-head"></div></div>
        <div class="toolbar logbar"><input type="search" class="search" id="lg-q" placeholder="${ph}" maxlength="100">
          ${selects.map(([k, all]) => html`<select class="grpsel" id="lg-${k}" aria-label="${all}"><option value="">${all}</option></select>`)}
          <button class="btn ghost sm" id="lg-clear" data-act="lg-clear" hidden>Clear filters</button></div><div id="lg"></div>`);
      $('#lg-q').value = st.f.q || '';
      $('#lg-q').addEventListener('input', (e) => {
        st.f.q = e.target.value.trim();
        clearTimeout(st.timer);
        st.timer = setTimeout(() => changed().catch(() => {}), 300);
      });
      for (const [k] of selects) $(`#lg-${k}`).addEventListener('change', (e) => { st.f[k] = e.target.value; changed().catch(() => {}); });
    },
    unmount() { clearTimeout(st.timer); },
    refresh: load,
    acts: {
      'lg-go': async (t) => { st.page = +t.dataset.p; await load(); window.scrollTo({ top: 0 }); },
      'lg-clear': async () => { st.f = {}; $('#lg-q').value = ''; await changed(); },
      ...acts,
    },
  };
}
const namesSorted = (names) => Object.entries(names || {}).sort((a, b) => a[1].localeCompare(b[1]));

const AUDIT_GROUPS = [['signin', 'Sign-ins'], ['users', 'Users'], ['devices', 'Devices'], ['jobs', 'Updates and jobs'], ['network', 'Network'], ['cves', 'CVEs'], ['backups', 'Backups'], ['settings', 'Settings'], ['master', 'Master']];
const AUTO_ACTORS = ['agent', 'scheduler', 'master'];
function Audit() {
  return logView({
    tab: 'audit', title: 'Audit log', sub: 'Who did what, and when', ph: 'Search the audit log…', path: 'audit',
    selects: [
      ['user', 'All users', (d) => [...d.users.map((n) => [n, n]), ...AUTO_ACTORS.map((n) => [n, `${n} (automatic)`]), ['root', 'root (command line)']]],
      ['agent', 'All devices', (d) => namesSorted(d.names)],
      ['group', 'All actions', () => [...AUDIT_GROUPS]],
      ['days', 'All dates', () => [...LOG_PERIODS]],
    ],
    table: (d) => {
      const names = d.names || {};
      const sys = (e) => (e.agent ? names[e.agent] || e.target || e.agent : names[e.target] || '');
      return html`<table class="tbl logtbl"><thead><tr><th>Time</th><th>Actor</th><th>Action</th><th>Device</th><th>Target</th><th>Detail</th><th>IP</th></tr></thead>
        <tbody>${d.entries.map((e) => html`<tr><td class="muted mono small nowrap">${fmtDate(e.time, true)}</td><td>${e.actor}</td><td><span class="tag mono">${e.action}</span></td>
          <td>${sys(e)}</td><td class="mono small">${e.agent || names[e.target] ? '' : e.target || ''}</td><td class="muted small full">${e.detail || ''}${e.job ? html` <button class="btn ghost sm" data-act="open-job" data-id="${e.job}" title="Show the output of the job this action started">${icon('jobs')} Show output</button>` : ''}</td><td class="dim small">${e.ip || ''}</td></tr>`)}</tbody></table>
        ${d.page === d.pages ? html`<div class="endline" style="padding:12px">Older entries are removed after ${d.retention_days} day${d.retention_days === 1 ? '' : 's'}&nbsp;(<a href="#/settings/general">Settings → General</a>).</div>` : ''}`;
    },
  });
}

const CONN_KINDS = [['down', 'Down'], ['up', 'Up'], ['brief', 'Short interruptions'], ['speed', 'Speed changed'], ['off', 'Turned off or on'], ['restart', 'Switch restarted'], ['software', 'Software version']];
const CONN_COLOR = { down: 'red', up: 'green', brief: 'amber', brief_up: 'amber', speed: 'amber' };
const connRows = (d, one) => d.entries.map((e) => {
  const link = (id, name) => (d.names[id] ? html`<a href="#/device/${id}">${d.names[id]}</a>` : name);
  return html`<tr><td class="muted mono small nowrap">${fmtDate(e.time, true)}</td>${one ? '' : html`<td class="nowrap">${link(e.switch, e.name)}</td>`}
    <td class="nowrap">${e.port ? html`<span class="plbl">port </span><span class="mono">${e.port}</span>${e.alias ? html` <span class="dim small">${e.alias}</span>` : ''}` : ''}</td>
    <td class="full"><span class="cdot ${CONN_COLOR[e.kind] || ''}"></span>${e.text}</td><td>${e.dev || e.dev_name ? link(e.dev, e.dev_name) : e.mac ? html`<span class="mono small">${e.mac}</span>` : ''}</td></tr>`;
});
const connHead = (one) => html`<thead><tr><th>Time</th>${one ? '' : html`<th>Switch</th>`}<th>Port</th><th>Change</th><th>Device</th></tr></thead>`;
function Connectivity() {
  const v = logView({
    tab: 'connectivity', title: 'Connectivity', sub: 'Changes on the ports of your switches', ph: 'Search port, device, switch…', path: 'connectivity',
    selects: [
      ['switch', 'All switches', (d) => namesSorted(d.switches)],
      ['kind', 'All changes', () => [...CONN_KINDS]],
      ['days', 'All dates', () => [...LOG_PERIODS]],
    ],
    note: (d) => html`<div class="notice blue small" style="margin-bottom:14px">${d.off ? html`SNMP is switched off, so no changes are logged. <a href="#/settings/general">Settings → General</a>`
      : d.read ? `Quick scan interval is ${d.interval}.`
        : html`This page needs SNMP. Open a switch and choose <b>Set up SNMP</b>.`}</div>`,
    head: (d) => (d.off || !d.read ? '' : ifChange(html`<button class="btn" data-act="conn-check">${icon('refresh')} Check now</button>`)),
    acts: {
      'conn-check': async (t) => {
        t.disabled = true;
        try {
          const x = await POST('connectivity/check');
          await v.refresh();
          if (x.failed.length) toast(`No answer from ${x.failed.join(', ')}`, 'err');
          else toast(x.checked ? 'Ports checked' : 'All switches are in maintenance', x.checked ? 'ok' : '');
        } finally { t.disabled = false; }
      },
    },
    table: (d) => html`<table class="tbl logtbl">${connHead()}<tbody>${connRows(d)}</tbody></table>
      ${d.page === d.pages ? html`<div class="endline" style="padding:12px">Older entries are removed after ${d.retention_days} day${d.retention_days === 1 ? '' : 's'}&nbsp;(<a href="#/settings/general">Settings → General</a>).</div>` : ''}`,
  });
  return v;
}
function connPanel(a, d) {
  if (!a.switch || !d || !(d.entries.length || (d.switches[a.id] && !d.off))) return '';
  return html`<div class="panel panel-pad" style="margin-bottom:16px"><div class="row" style="margin-bottom:12px"><h2 style="margin:0">Latest port changes</h2><span class="spacer"></span>
      ${d.entries.length ? html`<button class="btn sm" data-act="conn-all">Show all</button>` : ''}</div>
    ${d.entries.length ? html`<table class="tbl logtbl">${connHead(true)}<tbody>${connRows({ ...d, entries: d.entries.slice(0, 10) }, true)}</tbody></table>` : html`<div class="dim small">No changes yet. The ports are checked ${d.every}.</div>`}</div>`;
}

const scanDone = (what, failed) => toast(failed.length ? `No answer from ${failed.join(', ')}` : `${what} done`, failed.length ? 'err' : 'ok');
function settingsHead(sub, title, desc) {
  return html`${sub === 'account' ? '' : settingsTabs(sub)}<div class="page-head"><div><h1>${title}</h1><div class="sub">${desc}</div></div></div>
    ${session.initial_password && sub !== 'account' ? html`<div class="notice">You are still using the generated initial password — <a href="#/account">change it under My Account</a>.</div>` : ''}`;
}

const NET_IV = { 5: '5 minutes', 15: '15 minutes', 30: '30 minutes', 60: '1 hour', 120: '2 hours', 180: '3 hours', 360: '6 hours', 540: '9 hours', 720: '12 hours', 1440: '24 hours' };
const KEEP_STEPS = [...Array.from({ length: 48 }, (_, i) => (i + 1) * 30), ...Array.from({ length: 144 }, (_, i) => 1440 + (i + 1) * 60)];
const keepText = (m) => {
  const part = (n, w) => (n ? `${n} ${w}${n === 1 ? '' : 's'}` : '');
  return [part(Math.floor(m / 1440), 'day'), part(Math.floor((m % 1440) / 60), 'hour'), part(m % 60, 'minute')].filter(Boolean).join(' ');
};
const ipNum = (s) => s.split('.').reduce((n, x) => n * 256 + +x, 0);
const numIP = (n) => [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');
const NAME_FROM = { device: 'Coremon device', master: 'this master', known: 'known MAC address', note: 'named here', dns: 'reverse DNS', local: 'mDNS / NetBIOS', vendor: 'MAC address vendor' };
const dhcpPct = (d, cidr) => { const u = d.dhcp_use?.[cidr]; return u && u.size ? `${Math.round((u.up * 100) / u.size)}% in use` : ''; };
let addPrefill = null; // Network → List "Add as device": the Add dialog opens with these
function netStatusLine(d) {
  const s = d.status, on = d.settings.on;
  if (!on) return html`<span class="dim">Switched off: nothing is scanned.</span>`;
  return html`${s.scanning ? html`<span class="spin"></span> <b>Scanning…</b>` : s.last_scan ? html`Last scan ${when(s.last_scan)}${s.took_ms ? ` in ${Math.max(1, Math.round(s.took_ms / 1000))} s` : ''}: <b>${s.found}</b> answered` : html`<span class="dim">The first scan starts within a minute.</span>`}
    ${s.next_scan && !s.scanning ? html` · next ${inText(s.next_scan)}` : ''}${s.error ? html`<div class="c-red small">${s.error}</div>` : ''}`;
}

function NetScanPage() {
  const st = { d: null, built: false };
  const keepShow = (f) => {
    const min = KEEP_STEPS.findIndex((m) => m >= +f.iv.value);
    f.keep.min = min;
    if (+f.keep.value < min) f.keep.value = min;
    $('#ns-keepv').textContent = keepText(KEEP_STEPS[+f.keep.value]);
  };
  const keepIndex = (m) => { const i = KEEP_STEPS.findIndex((x) => x >= m); return i < 0 ? KEEP_STEPS.length - 1 : i; };
  function build() {
    const s = st.d.settings, L = st.d.limits, subs = [...s.subnets];
    while (subs.length < L.subnets_max) subs.push({ cidr: '', on: false });
    setHTML($('#ns-form'), html`<form class="nsform" data-submit="save">
      <section>
        <label class="bigswitch ${s.on ? 'on' : ''}" style="align-self:flex-start"><input type="checkbox" name="on" data-change="ns-on" ${s.on ? 'checked' : ''}><span class="track"><span class="knob"></span></span><span class="state">${s.on ? 'On' : 'Off'}</span></label>
        <div class="nhint">Enable this feature.</div>
      </section>
      <section>
        <label class="ntitle" for="ns-iv">Ping sweep</label>
        <select id="ns-iv" name="iv" data-change="ns-iv" style="width:220px">${st.d.intervals.map((v) => html`<option value="${v}" ${v === s.interval_min ? 'selected' : ''}>${NET_IV[v]}</option>`)}</select>
        <div class="nhint">Every address gets a ping.</div>
      </section>
      <section>
        <label class="ntitle" for="ns-dh">Detailed scan</label>
        <div class="row" style="gap:14px"><label class="minisw"><input type="checkbox" name="detail" ${s.detail_off ? '' : 'checked'}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label>
          <select id="ns-dh" name="dh" style="width:220px">${st.d.detail_hours.map((v) => html`<option value="${v}" ${v === s.detail_hours ? 'selected' : ''}>every ${v} hours</option>`)}</select></div>
        <div class="nhint">Scans devices for open ports to show what they may run.</div>
      </section>
      <section>
        <div class="ntitle">Also count ARP answers</div>
        <label class="minisw" style="align-self:flex-start"><input type="checkbox" name="arp" ${s.use_arp ? 'checked' : ''}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label>
        <div class="nhint">On the master's own subnets, an address that misses both pings still counts when the device just answered ARP. This finds devices whose firewall drops pings, but a router that answers ARP for other addresses (proxy ARP) makes empty addresses look present.</div>
      </section>
      <section>
        <div class="ntitle">Subnets</div>
        <div class="nsubgrid">
          <span class="nsub-head">Scan / Pause</span><span class="nsub-head">Subnet</span><span class="nsub-head" style="grid-column:span 3">DHCP range (optional)</span><span></span>
          ${subs.map((x, i) => html`<label class="minisw" title="Scan: scanned. Pause: kept, but not scanned and not listed."><input type="checkbox" name="son${i}" ${x.cidr && x.on ? 'checked' : ''} ${x.cidr ? '' : 'disabled'}><span class="track"></span><span class="on">Scan</span><span class="off">Pause</span></label>
            <input type="text" name="sub${i}" value="${x.cidr}" placeholder="${i ? '' : 'e.g. 192.168.1.0/24'}" spellcheck="false" autocomplete="off">
            <input type="text" name="dfrom${i}" value="${x.dhcp_from || ''}" placeholder="${i ? '' : 'from, e.g. 192.168.1.100'}" spellcheck="false" autocomplete="off"><span class="dim">–</span><input type="text" name="dto${i}" value="${x.dhcp_to || ''}" placeholder="${i ? '' : 'to, e.g. 192.168.1.199'}" spellcheck="false" autocomplete="off">
            ${x.cidr ? html`<span class="row nsub-acts" style="gap:8px;flex-wrap:nowrap"><button type="button" class="btn sm" data-act="ns-forget" data-cidr="${x.cidr}" ${s.on && x.on ? '' : 'disabled'} title="${s.on && x.on ? 'Forget everything found in this subnet and scan it again' : 'Only while the scan is on and this subnet is set to Scan'}">${icon('refresh')} Forget and rescan</button>
              <button type="button" class="btn danger sm" data-act="ns-remove" data-cidr="${x.cidr}" data-i="${i}" title="Remove this subnet and forget everything found in it">${icon('trash')} Remove</button></span>` : html`<span></span>`}`)}
        </div>
        <div class="nhint">Up to ${L.subnets_max} private IPv4 subnets (10.x, 172.16–31.x or 192.168.x), /${L.prefix_min} to /${L.prefix_max}. A /24 is 254 pings. Pause a subnet to keep it without scanning it. Removing a subnet forgets everything found in it. The DHCP range is marked on the List and the Matrix.</div>
      </section>
      <section>
        <label class="ntitle" for="ns-keep">Keep recently offline devices</label>
        <div class="row" style="gap:14px"><input type="range" id="ns-keep" name="keep" min="0" max="${KEEP_STEPS.length - 1}" step="1" value="${keepIndex(s.keep_min)}" style="width:320px"><b id="ns-keepv"></b></div>
        <div class="nhint">A device that stops answering stays listed (red) this long after it was last seen, then it is forgotten.</div>
      </section>
      <section>
        <label class="ntitle" for="ns-forget">Forget MAC addresses not seen for</label>
        <div class="row" style="gap:14px"><input type="range" id="ns-forget" name="forget" min="1" max="31" step="1" value="${s.forget_days}" style="width:320px"><b id="ns-forgetv"></b></div>
        <div class="nhint">On Network → MAC Addresses. Those of Coremon devices are kept.</div>
      </section>
      <div><button class="btn primary">Save</button></div>
    </form>`);
    const f = $('#ns-form form');
    f.keep.addEventListener('input', () => keepShow(f));
    keepShow(f);
    const forgetShow = () => { $('#ns-forgetv').textContent = `${f.forget.value} day${f.forget.value === '1' ? '' : 's'}`; };
    f.forget.addEventListener('input', forgetShow);
    forgetShow();
    for (let i = 0; i < L.subnets_max; i++) {
      const t = f[`sub${i}`], sw = f[`son${i}`];
      t.addEventListener('input', () => {
        const has = !!t.value.trim();
        if (has && sw.disabled) sw.checked = true;
        if (!has) sw.checked = false;
        sw.disabled = !has;
      });
    }
    st.built = true;
  }
  function status() {
    const d = st.d, s = d.status, D = d.detail || {}, detailOn = d.settings.on && !d.settings.detail_off;
    setHTML($('#ns-status'), html`<div class="row" style="gap:12px;align-items:baseline"><div>${netStatusLine(d)}</div><span class="spacer"></span>
        <button class="btn sm" data-act="ns-now" ${d.settings.on && !s.scanning ? '' : 'disabled'} title="${d.settings.on ? 'Ping the subnets now' : 'Switch the scan on first'}">${icon('refresh')} Ping sweep now</button>
        <button class="btn sm" data-act="ns-ports" ${detailOn && !D.running ? '' : 'disabled'} title="${detailOn ? 'Scan the open ports of every device now' : 'Switch the scan and the detailed scan on first'}">${D.running ? html`<span class="spin"></span>` : icon('refresh')} Detailed scan now</button></div>
      <div style="margin-top:8px">${!detailOn ? html`<span class="dim">Detailed scan switched off.</span>` : D.running ? html`<span class="spin"></span> <b>Detailed scan running…</b>` : D.last ? html`Last detailed scan ${when(D.last)}` : html`<span class="dim">No detailed scan yet.</span>`}</div>
      <div class="dim small" style="margin-top:10px">Vendor list: ${s.oui_off ? 'switched off (Settings → General → Lookups)' : s.oui_at ? `${s.oui_count.toLocaleString()} vendors, downloaded ${fmtDate(s.oui_at)} from the IEEE` : s.oui_error ? html`<span class="c-red">${s.oui_error}</span>` : 'downloaded from the IEEE once the scan is on'}${s.oui_at && s.oui_error ? html` · <span class="c-red">last try failed: ${s.oui_error}</span>` : ''}.</div>`);
  }
  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`${settingsHead('network', 'Network scan', 'A periodic ping sweep of the networks the master can reach; the results are under Network')}
        <div class="stack">
          <div class="panel panel-pad"><h2 style="margin:0 0 8px">Status</h2><div id="ns-status"></div></div>
          <div class="panel panel-pad"><h2 style="margin:0 0 12px">Settings</h2><div id="ns-form"></div></div>
        </div>`);
    },
    async refresh() {
      st.d = await GET('network');
      if (!st.built) build();
      status();
    },
    acts: {
      'ns-on': (t) => { const l = t.closest('.bigswitch'); l.classList.toggle('on', t.checked); l.querySelector('.state').textContent = t.checked ? 'On' : 'Off'; },
      'ns-iv': (t) => keepShow(t.form),
      'ns-now': async () => { await POST('network/scan/now', {}); toast('Ping sweep started', 'ok'); setTimeout(() => view.refresh(), 800); },
      'ns-ports': async () => {
        const res = await POST('network/ports/now', {});
        toast(res.started ? 'Detailed scan started' : 'A detailed scan is already running', 'ok');
        setTimeout(() => view.refresh(), 800);
      },
      'ns-remove': async (t) => {
        const cidr = t.dataset.cidr, i = +t.dataset.i, f = t.form;
        if (!(await confirmBox(`Remove ${cidr} and forget everything found in it?`, 'This includes names you gave addresses and its MAC addresses. This cannot be undone.', { okText: 'Remove subnet', danger: true }))) return;
        const res = await POST('network/subnets/remove', { cidr });
        // Only this row is emptied: other unsaved changes stay in the form.
        for (const n of [`sub${i}`, `dfrom${i}`, `dto${i}`]) f[n].value = '';
        f[`son${i}`].checked = false;
        f[`son${i}`].disabled = true;
        t.closest('.nsub-acts').replaceWith(document.createElement('span'));
        if (res.scan_off) {
          f.on.checked = false;
          const l = f.on.closest('.bigswitch');
          l.classList.remove('on');
          l.querySelector('.state').textContent = 'Off';
        }
        toast(`${cidr} removed`, 'ok');
        view.refresh();
      },
      'ns-forget': async (t) => {
        const cidr = t.dataset.cidr;
        if (!(await confirmBox(`Forget everything found in ${cidr} and scan it again?`, 'Its addresses, their resolved names, open ports and its log are forgotten. Names you gave addresses and the MAC Addresses list stay. A fresh ping sweep starts right away.', { okText: 'Forget and rescan', danger: true }))) return;
        const res = await POST('network/forget', { cidr });
        toast(`${cidr}: ${res.forgot === 1 ? '1 address' : `${res.forgot} addresses`} forgotten, scanning again`, 'ok');
        setTimeout(() => view.refresh(), 800);
      },
      save: async (f) => {
        const subnets = [];
        for (let i = 0; i < st.d.limits.subnets_max; i++) if (f[`sub${i}`].value.trim()) subnets.push({ cidr: f[`sub${i}`].value.trim(), on: f[`son${i}`].checked, dhcp_from: f[`dfrom${i}`].value.trim(), dhcp_to: f[`dto${i}`].value.trim() });
        const res = await POST('network/scan', { on: f.on.checked, interval_min: +f.iv.value, keep_min: KEEP_STEPS[+f.keep.value], forget_days: +f.forget.value, use_arp: f.arp.checked, detail_off: !f.detail.checked, detail_hours: +f.dh.value, subnets });
        toast(!res.settings.on ? 'Saved — switched off' : res.sweep ? 'Saved — a ping sweep starts now' : 'Saved', 'ok');
        st.built = false;
        view.refresh();
      },
    },
  };
}

function NetListPage([, pick]) {
  const st = { d: null, q: '', pick: pick || '', closed: new Set() };
  function row(h) {
    const known = h.device || h.master;
    return html`<tr class="${h.ip === st.pick ? 'picked' : ''}" id="nh-${h.ip.replace(/\./g, '-')}">
      <td class="dotcol"><span class="dot ${h.up ? 'on' : 'off'}" title="${h.up ? 'answered in the last scan' : 'not found in the last scan'}"></span></td>
      <td class="nowrap">${h.device ? html`<a href="#/device/${h.device.id}"><b>${h.name}</b></a>` : h.name ? html`<b>${h.name}</b>` : html`<span class="dim">unknown</span>`}${h.name_from ? html`<div class="dim small">${NAME_FROM[h.name_from]}${h.name_from !== 'dns' && h.dns ? ` · ${h.dns}` : ''}</div>` : ''}</td>
      <td class="mono nowrap">${h.ip}${h.dhcp ? html`<div class="dim small" style="font-family:inherit">DHCP</div>` : ''}</td>
      <td class="nowrap">${h.routed ? html`<span class="dim">(routed)</span>` : h.mac ? html`<span class="mono small">${h.mac}</span>${h.vendor ? html`<div class="dim small">${h.vendor}</div>` : ''}` : html`<span class="dim">—</span>`}</td>
      <td class="small nowrap">${fmtDate(h.first)}</td>
      <td class="small nowrap">${h.up ? when(h.last) : html`<span class="c-red">${when(h.last)}</span><div class="dim small">removed ${inText(h.remove_at)}</div>`}</td>
      ${ifChange(html`<td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">${known ? '' : html`<button class="btn ghost sm iconbtn" data-act="nl-name" data-ip="${h.ip}" title="Give it a name">${icon('edit')}</button><button class="btn sm" data-act="nl-add" data-ip="${h.ip}" title="Add it as an agentless device">${icon('plus')} Add as device</button>`}</div></td>`)}
    </tr>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    setHTML($('#nl-status'), netStatusLine(d));
    const q = st.q.toLowerCase();
    const match = (h) => !q || [h.ip, h.name, h.mac, h.vendor, h.dns, h.local].some((x) => (x || '').toLowerCase().includes(q));
    const groups = d.settings.subnets.filter((s) => s.on).map((s) => {
      const [ip, p] = s.cidr.split('/'), from = ipNum(ip), size = 2 ** (32 - +p);
      const hosts = d.hosts.filter((h) => { const n = ipNum(h.ip); return n > from && n < from + size - 1; });
      return { cidr: s.cidr, addrs: size - 2, hosts, shown: hosts.filter(match) };
    });
    const all = groups.flatMap((g) => g.hosts), up = all.filter((h) => h.up).length;
    $('#nl-count').textContent = all.length ? `${up} online, ${all.length - up} recently offline` : '';
    if (!groups.length) return setHTML($('#nl-table'), html`<div class="panel empty">The network scan is switched off.${canChange() ? html` <a href="#/settings/network">Set it up</a>.` : ''}</div>`);
    if (st.pick && !st.opened) { st.opened = true; groups.forEach((g) => { if (g.hosts.some((h) => h.ip === st.pick)) st.closed.delete(g.cidr); }); }
    const cols = canChange() ? 7 : 6;
    const shown = groups.filter((g) => !q || g.shown.length);
    const head = (g) => {
      const open = q || !st.closed.has(g.cidr), on = g.hosts.filter((h) => h.up).length, dark = g.hosts.length - on;
      return html`<tr class="grow"><td colspan="${cols}"><button type="button" class="grpbtn ${open ? 'open' : ''}" data-act="nl-fold" data-g="${g.cidr}" title="${open ? 'Fold' : 'Unfold'} ${g.cidr}">${icon('chev')}</button><span class="mono">${g.cidr}</span>
        <span class="dim small">· ${g.addrs.toLocaleString()} addresses · ${on} responding${dark ? ` · ${dark} recently offline` : ''}${dhcpPct(d, g.cidr) ? ` · DHCP ${dhcpPct(d, g.cidr)}` : ''}</span></td></tr>`;
    };
    setHTML($('#nl-table'), html`<div class="panel scrollx"><table class="tbl syslist devlist"><thead><tr><th class="dotcol">●</th><th>Name</th><th>IP</th><th>MAC / vendor</th><th>First seen</th><th>Last seen</th>${ifChange(html`<th class="w1"></th>`)}</tr></thead>
      ${shown.length ? shown.map((g) => html`<tbody>${head(g)}${q || !st.closed.has(g.cidr) ? (g.shown.length ? g.shown.map(row) : html`<tr><td colspan="${cols}" class="dim">${d.settings.on ? 'No answers yet.' : 'Not scanned: the network scan is switched off.'}</td></tr>`) : ''}</tbody>`) : html`<tbody><tr><td colspan="${cols}" class="dim">No address matches the search.</td></tr></tbody>`}</table></div>`);
    if (st.pick && !st.scrolled) { st.scrolled = true; document.getElementById(`nh-${st.pick.replace(/\./g, '-')}`)?.scrollIntoView({ block: 'center' }); }
  }
  return {
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('network', 'list')}
        <div class="page-head"><div><h1>List</h1><div class="sub">Every device that answered the network scan <span class="dim" id="nl-count"></span></div></div></div>
        <div class="toolbar"><input type="search" class="search" id="nl-q" placeholder="Search name, IP, MAC, vendor…"><div class="small" id="nl-status"></div></div>
        <div id="nl-table"></div>`);
      $('#nl-q').addEventListener('input', (e) => { st.q = e.target.value; render(); });
    },
    async refresh() { st.d = await GET('network'); render(); },
    acts: {
      'nl-fold': (t) => {
        const g = t.dataset.g;
        if (st.closed.has(g)) st.closed.delete(g); else st.closed.add(g);
        render();
      },
      'nl-add': (t) => {
        const h = st.d.hosts.find((x) => x.ip === t.dataset.ip);
        addPrefill = { address: h.ip, name: h.name_from === 'note' ? h.name : (h.dns || '').split('.')[0] };
        location.hash = '#/devices/list/add';
      },
      'nl-name': (t) => {
        const h = st.d.hosts.find((x) => x.ip === t.dataset.ip);
        openModal(html`<h3>Name ${h.ip}</h3><form class="form" data-submit="save">
          <label class="field">Name<input type="text" name="name" value="${h.note || ''}" maxlength="48" placeholder="e.g. kitchen speaker" autofocus></label>
          <div class="dim small">Kept until the address is forgotten. Empty: no name of its own.</div>
          <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Save</button></div></form>`, {
          acts: {
            cancel: () => closeModal(),
            save: async (f) => { await POST(`network/hosts/${h.ip}/name`, { note: f.name.value }); closeModal(); toast('Saved', 'ok'); view.refresh(); },
          },
        });
      },
    },
  };
}

const MAC_STATUS = { device: ['ok', 'Coremon device'], known: ['info', 'Known'], unknown: ['upd', 'Unknown'] };
function ipScope(s) {
  s = (s || '').trim();
  const v4 = s.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/);
  if (v4) {
    const b = v4.slice(1).map(Number);
    if (b.some((x) => x > 255)) return null;
    if (b[0] === 127) return 'loopback';
    if (b[0] === 0) return 'special';
    if (b[0] === 10 || (b[0] === 172 && b[1] >= 16 && b[1] <= 31) || (b[0] === 192 && b[1] === 168)) return 'private';
    if (b[0] === 100 && b[1] >= 64 && b[1] <= 127) return 'carrier-grade NAT';
    if (b[0] === 169 && b[1] === 254) return 'link-local';
    if (b[0] >= 224) return 'special';
    return 'internet';
  }
  if (s.includes(':')) {
    if (!/^[0-9a-f:.]+$/i.test(s) || (s.match(/::/g) || []).length > 1) return null;
    const l = s.toLowerCase();
    if (l === '::1') return 'loopback';
    if (l === '::') return 'special';
    if (/^fe[89ab]/.test(l)) return 'link-local';
    if (/^f[cd]/.test(l)) return 'ULA';
    if (/^ff/.test(l)) return 'special';
    return 'internet';
  }
  return /^(?=.{1,253}$)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*\.?$/i.test(s) && !/^localhost\.?$/i.test(s) && !/^[\d.]+$/.test(s) ? 'host' : s && /^localhost\.?$/i.test(s) ? 'loopback' : null;
}
function scopeBadge(sc) {
  if (!sc) return '';
  if (sc === 'internet') return html`<span class="badge upd xs">internet</span>`;
  if (sc === 'loopback') return html`<span class="badge sec xs">loopback: not allowed</span>`;
  if (sc === 'host') return html`<span class="badge info xs">host name, resolved on the source</span>`;
  if (sc === 'special') return html`<span class="badge sec xs">not a host address</span>`;
  return html`<span class="badge ok xs">internal · ${sc}</span>`;
}
function ReachPage() {
  const N = 5;
  const st = { d: null, src: 'master', srcAddr: '', dest: '', destAddr: '', typed: '', busy: false, res: [], addr: '', scope: '', err: '', sug: [], hi: -1, rdns: [], rdnsFor: '', run: 0 };
  const srcOf = () => st.d?.sources.find((x) => x.id === st.src);
  const destOf = () => st.d?.destinations.find((x) => x.id === st.dest);
  const target = () => (st.dest ? st.destAddr : st.typed.trim());
  const targetScope = () => ipScope(target());
  const blocked = () => { const sc = targetScope(); return !target() || !sc || sc === 'loopback' || sc === 'special'; };
  const label = () => { const d = destOf(); return d ? d.name : target(); };
  const fam = (a) => { const sc = ipScope(a); return !sc || sc === 'host' ? '' : a.includes(':') ? 6 : 4; };
  function srcAddrs() {
    const all = srcOf()?.addrs || [], f = fam(target());
    const list = f ? all.filter((a) => fam(a) === f) : all;
    if (st.srcAddr && !list.includes(st.srcAddr)) st.srcAddr = '';
    return all.length < 2 ? [] : list;
  }
  function srcAddrSel() {
    const list = srcAddrs();
    if (!list.length) return '';
    return html`<label class="field" style="margin:0;min-width:170px">Source address<select data-change="rc-saddr" ${st.busy ? 'disabled' : ''}>
      <option value="" ${st.srcAddr === '' ? 'selected' : ''}>Automatic</option>${list.map((a) => html`<option value="${a}" ${a === st.srcAddr ? 'selected' : ''}>${a}</option>`)}</select></label>`;
  }
  function suggestions(q) {
    q = q.trim().toLowerCase();
    const out = [];
    for (const d of st.d?.destinations || []) {
      const nameHit = !q || d.name.toLowerCase().includes(q);
      for (const a of d.addrs) if (nameHit || a.toLowerCase().includes(q)) out.push({ id: d.id, name: d.name, addr: a });
      if (out.length >= 12) break;
    }
    return out.slice(0, 12);
  }
  function drawSug() {
    const box = $('#rc-sug');
    if (!box) return;
    box.hidden = !st.sug.length;
    setHTML(box, html`${st.sug.map((x, i) => html`<div class="rc-opt ${i === st.hi ? 'hi' : ''}" data-i="${i}" role="option"><b>${x.name}</b><span class="mono dim">${x.addr}</span></div>`)}`);
  }
  function drawScope() {
    setHTML($('#rc-scope'), html`${st.dest && st.destAddr ? html`<span class="mono rc-daddr">${st.destAddr}</span> ` : ''}${scopeBadge(targetScope())}`);
    const sb = $('#rc-saddr-box');
    if (sb) setHTML(sb, srcAddrSel());
    const g = $('#rc-go');
    if (g) g.disabled = st.busy || blocked();
  }
  function pick(x) {
    st.dest = x.id; st.destAddr = x.addr; st.typed = x.name; st.sug = []; st.hi = -1;
    const inp = $('#rc-dest');
    if (inp) inp.value = x.name;
    drawSug(); drawScope();
    setHTML($('#rc-stage'), stage());
  }
  function stage() {
    const s = srcOf(), n = st.res.length;
    const sName = s ? s.name : '—', dName = label() || 'destination';
    return html`<svg class="rc-stage ${st.busy ? 'live' : ''}" viewBox="0 0 640 190" role="img" aria-label="Ping from ${sName} to ${dName}">
      <defs><radialGradient id="rcglow"><stop offset="0" stop-color="#60a5fa" stop-opacity=".55"/><stop offset="1" stop-color="#60a5fa" stop-opacity="0"/></radialGradient>
        <linearGradient id="rcline" x1="0" x2="1"><stop offset="0" stop-color="#60a5fa"/><stop offset="1" stop-color="#a78bfa"/></linearGradient></defs>
      <line x1="110" y1="88" x2="530" y2="88" class="rc-track"/>
      <line x1="110" y1="88" x2="530" y2="88" class="rc-flow" id="rc-flow"/>
      <g class="rc-node" transform="translate(110 88)"><circle r="54" fill="url(#rcglow)" class="rc-halo"/><circle r="30" class="rc-core"/><text y="5" class="rc-ico">⇢</text></g>
      <g class="rc-node dst" id="rc-dst" transform="translate(530 88)"><circle r="54" fill="url(#rcglow)" class="rc-halo"/><circle r="30" class="rc-core"/><text y="5" class="rc-ico">◎</text></g>
      <circle r="30" cx="530" cy="88" class="rc-ripple" id="rc-ripple"/>
      <circle r="7" cx="110" cy="88" class="rc-pulse" id="rc-pulse"/>
      <text x="320" y="72" class="rc-ms" id="rc-ms"></text>
      <text x="110" y="166" class="rc-name">${sName}</text><text x="530" y="166" class="rc-name">${dName}</text>
      ${Array.from({ length: N }, (_, k) => html`<circle cx="${320 + (k - (N - 1) / 2) * 12}" cy="120" r="4" class="rc-step ${k < n ? (st.res[k].reply ? 'ok' : 'bad') : ''}"/>`)}
    </svg>`;
  }
  function results() {
    const ok = st.res.filter((x) => x.reply).map((x) => x.ms);
    const f = (v) => `${v.toFixed(1)} ms`;
    return html`${st.err ? html`<div class="notice red small">${st.err}</div>` : ''}
      ${st.res.length ? html`<table class="kv small rc-res"><tbody>${st.res.map((x, i) => html`<tr><td class="muted">Attempt ${i + 1}</td><td>${x.reply ? html`<span class="c-green">${f(x.ms)}</span>` : html`<span class="c-red" title="${x.error || ''}">unreachable</span>`}</td></tr>`)}</tbody></table>` : ''}
      ${st.res.length === N ? html`<div class="small" style="margin-top:8px"><b>${ok.length} of ${N} replies</b>${ok.length ? html` · min ${f(Math.min(...ok))} · avg ${f(ok.reduce((a, b) => a + b, 0) / ok.length)} · max ${f(Math.max(...ok))}` : ''}</div>` : ''}
      ${st.addr ? html`<div class="small muted" style="margin-top:4px">Address pinged: <span class="mono">${st.addr}</span>${st.rdnsFor === st.addr && st.rdns.length ? html` · <span class="mono" title="${st.rdns.join('\n')}">${st.rdns[0]}</span>` : ''} ${scopeBadge(st.scope)}</div>` : ''}`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    setHTML($('#rc'), html`<div class="panel panel-pad">
      <div class="row" style="gap:12px;align-items:flex-start;flex-wrap:wrap">
        <label class="field" style="margin:0;min-width:200px">Source<select data-change="rc-src" ${st.busy ? 'disabled' : ''}>
          ${d.sources.map((x) => html`<option value="${x.id}" ${x.id === st.src ? 'selected' : ''} ${x.online ? '' : 'disabled'}>${x.name}${x.online ? '' : ' (not connected)'}</option>`)}</select></label>
        <span id="rc-saddr-box" style="display:contents">${srcAddrSel()}</span>
        <span class="rc-arrow">→</span>
        <div class="field" style="margin:0;min-width:320px;flex:1;max-width:420px"><label for="rc-dest">Destination</label>
          <div class="rc-combo"><input type="text" id="rc-dest" value="${st.typed}" placeholder="Device name, IP address or host name" maxlength="253" ${st.busy ? 'disabled' : ''}
            autocomplete="off" spellcheck="false" role="combobox" aria-autocomplete="list" aria-controls="rc-sug">
            <div class="rc-sug" id="rc-sug" role="listbox" hidden></div></div>
          <div class="small" style="margin-top:6px;min-height:20px" id="rc-scope"></div></div>
        <button class="btn primary rc-gobtn" data-act="rc-go" id="rc-go" ${st.busy || blocked() ? 'disabled' : ''}>${st.busy ? html`<span class="spin"></span> Pinging…` : html`${icon('pulse')} Start`}</button>
      </div>
      <div class="rc-wrap" id="rc-stage">${stage()}</div>
      <div id="rc-out">${results()}</div></div>`);
    drawScope();
    const inp = $('#rc-dest'), box = $('#rc-sug');
    if (!inp) return;
    const open = () => { st.sug = suggestions(st.dest ? '' : inp.value); st.hi = -1; drawSug(); };
    inp.addEventListener('focus', open);
    inp.addEventListener('input', () => {
      st.dest = ''; st.destAddr = ''; st.typed = inp.value;
      open(); drawScope();
      setHTML($('#rc-stage'), stage());
    });
    inp.addEventListener('keydown', (e) => {
      const n = st.sug.length;
      if (e.key === 'ArrowDown' && n) { e.preventDefault(); st.hi = (st.hi + 1) % n; drawSug(); }
      else if (e.key === 'ArrowUp' && n) { e.preventDefault(); st.hi = (st.hi - 1 + n) % n; drawSug(); }
      else if (e.key === 'Escape') { st.sug = []; drawSug(); }
      else if (e.key === 'Enter') {
        e.preventDefault();
        if (n && st.hi >= 0) pick(st.sug[st.hi]);
        else { st.sug = []; drawSug(); go(); }
      }
    });
    inp.addEventListener('blur', () => setTimeout(() => { st.sug = []; drawSug(); }, 120));
    box.addEventListener('mousedown', (e) => {
      const o = e.target.closest('.rc-opt');
      if (!o) return;
      e.preventDefault();
      pick(st.sug[+o.dataset.i]);
    });
  }
  const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));
  const anim = (el, frames, opt) => {
    try { el?.animate?.(frames, { fill: 'forwards', ...opt }); } catch {}
    return sleep(opt.duration);
  };
  async function attempt(i) {
    const pulse = $('#rc-pulse'), ms = $('#rc-ms');
    if (ms) ms.textContent = '';
    const out = anim(pulse, [{ transform: 'translateX(0)', opacity: 1 }, { transform: 'translateX(420px)', opacity: 1 }], { duration: 650, easing: 'cubic-bezier(.5,0,.5,1)' });
    const req = POST('reach/ping', { attempt: i, source: st.src, src_addr: srcOf() && st.srcAddr ? st.srcAddr : '', dest: st.dest, addr: target() });
    const [res] = await Promise.all([req, out]);
    st.res.push(res);
    st.addr = res.addr || st.addr;
    if (st.addr) lookup(st.addr);
    st.scope = res.scope || st.scope;
    if (res.reply) {
      if (ms) ms.textContent = `${res.ms.toFixed(1)} ms`;
      anim($('#rc-ripple'), [{ r: 30, opacity: 0.9 }, { r: 70, opacity: 0 }], { duration: 700, easing: 'ease-out' });
      anim($('#rc-dst'), [{ filter: 'drop-shadow(0 0 0 #4ade80)' }, { filter: 'drop-shadow(0 0 16px #4ade80)' }, { filter: 'drop-shadow(0 0 0 #4ade80)' }], { duration: 700 });
      await anim(pulse, [{ transform: 'translateX(420px)', fill: '#4ade80' }, { transform: 'translateX(0)', fill: '#4ade80' }], { duration: 500, easing: 'cubic-bezier(.5,0,.5,1)' });
    } else {
      if (ms) ms.textContent = 'no reply';
      anim($('#rc-flow'), [{ stroke: '#f87171', opacity: 1 }, { stroke: '#f87171', opacity: 0.2 }, { stroke: '#f87171', opacity: 1 }, { stroke: '#f87171', opacity: 0.2 }], { duration: 600 });
      await anim(pulse, [{ transform: 'translateX(420px)', opacity: 1, fill: '#f87171' }, { transform: 'translateX(210px)', opacity: 0, fill: '#f87171' }], { duration: 500 });
    }
    setHTML($('#rc-out'), results());
    for (const [k, c] of $('#rc-stage').querySelectorAll('.rc-step').entries()) if (k < st.res.length) c.classList.add(st.res[k].reply ? 'ok' : 'bad');
  }
  function lookup(ip) {
    if (st.rdnsAsked === ip) return;
    st.rdnsAsked = ip;
    const run = st.run;
    POST('reach/rdns', { addr: ip }).then((x) => {
      if (run !== st.run) return;
      st.rdns = x.names || []; st.rdnsFor = x.addr;
      if ($('#rc-out')) setHTML($('#rc-out'), results());
    }).catch(() => {});
  }
  async function go() {
    if (st.busy || blocked()) return;
    st.busy = true; st.res = []; st.addr = ''; st.scope = ''; st.err = '';
    st.run++; st.rdns = []; st.rdnsFor = ''; st.rdnsAsked = '';
    render();
    const sc = targetScope();
    if (sc && sc !== 'host') lookup(target());
    try {
      for (let i = 1; i <= N; i++) {
        const t0 = Date.now();
        await attempt(i);
        if (i < N) await sleep(Math.max(0, 1000 - (Date.now() - t0)) + 150);
        if (!$('#rc')) return;
      }
    } catch (e) {
      st.err = e.message || String(e);
    } finally {
      st.busy = false;
      if ($('#rc')) render();
    }
  }
  return {
    async mount(el) {
      el.innerHTML = r(html`${subTabs('network', 'reach')}<div class="page-head"><div><h1>Reachabilitizer</h1><div class="sub">Can this device reach that one? Ping from the master or an agent device</div></div></div><div class="stack" style="max-width:980px" id="rc"><div class="dim">Loading…</div></div>`);
      st.d = await GET('reach');
      const s0 = st.d.sources.find((x) => x.id === 'master');
      st.src = s0 ? s0.id : st.d.sources[0]?.id || '';
      render();
    },
    acts: {
      'rc-src': (t) => { st.src = t.value; st.srcAddr = ''; render(); },
      'rc-saddr': (t) => { st.srcAddr = t.value; render(); },
      'rc-go': () => go(),
    },
  };
}
const topoHead = (cur, sub) => html`${subTabs('network', 'topology')}<div class="page-head"><div><h1>Topology</h1><div class="sub">${sub}</div></div></div>
  <div class="tabs">${[['lldp', 'LLDP'], ['ports', 'Switchports']].map(([k, l]) => html`<button class="${cur === k ? 'on' : ''}" data-act="topo-tab" data-t="${k}">${l}</button>`)}</div>`;
const topoTab = (t) => { location.hash = t.dataset.t === 'ports' ? '#/network/topology/ports' : '#/network/topology'; };
function SwitchPortsPage() {
  const st = { d: null, q: '', f: 'all', unfolded: new Set(), open: new Map() };
  const openOf = (id) => st.open.get(id) || st.open.set(id, new Set()).get(id);
  const allOpen = () => st.d.switches.every((x) => st.unfolded.has(x.dev.id));
  // A search shows only what matches: the whole port by its name, else the devices on it.
  function find(p) {
    const q = st.q.toLowerCase(), hit = (...v) => v.some((s) => String(s || '').toLowerCase().includes(q));
    const num = /^\d{1,3}$/.test(q); // a port, or the end of an IP address
    if (num ? p.name === q : hit(p.name, p.full, p.alias)) return p;
    if (p.uplink) p.devices[0].above = true;
    const devices = p.devices.filter((d) => (num ? hit(d.name, d.on) || d.ip?.endsWith('.' + q) : hit(d.name, d.on, d.mac, d.ip, d.vendor)));
    return devices.length ? { ...p, devices, more: 0, hits: true } : null;
  }
  function block(x) {
    const s = x.snmp, id = x.dev.id, shut = !st.q && !st.unfolded.has(id);
    const ports = s.ports || [], up = ports.filter((p) => p.up).length;
    return html`<div class="panel panel-pad" style="margin-bottom:16px" data-sw="${id}"><div class="row" ${shut ? '' : raw('style="margin-bottom:12px"')}>
      ${st.q ? '' : html`<button class="btn ghost sm iconbtn fold ${shut ? 'shut' : ''}" data-act="sw-fold" title="${shut ? 'Unfold' : 'Fold'}">${icon('chev')}</button>`}
      <h2 style="margin:0"><a href="#/device/${id}">${x.dev.name}</a></h2>
      <span class="muted small">${s.ports ? html`${nOf(ports.length, 'port')}, ${up} connected · read ${when(s.read_at)}` : s.reading ? 'Reading the switch…' : ''}</span></div>
      ${s.can ? '' : html`<div class="notice small">Not read: ${s.why}.</div>`}
      ${s.error ? html`<div class="notice small" style="margin-bottom:12px"><b>The switch could not be read.</b> ${s.error}${s.read_at ? ' The ports are from the last time it worked.' : ''}</div>` : s.partial ? html`<div class="notice small" style="margin-bottom:12px">Not everything could be read: ${s.partial} may be missing. A port that looks empty may not be.</div>` : ''}
      ${shut || !s.ports ? '' : x.rows.length ? snmpPanel(x.dev, { ports: x.rows, elsewhere: st.q || st.f !== 'all' ? null : s.elsewhere }, openOf(id)) : html`<div class="dim small">No such ports.</div>`}</div>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    $('#sp-tools').style.display = d.switches.length && !d.off ? '' : 'none';
    $('#sp-note').hidden = !!d.off;
    $('#sp-note').textContent = `The switches report this information over SNMP at ${d.every_min < 60 ? `${d.every_min}-minute` : `${d.every_min / 60}-hour`} intervals.`;
    if (d.off) return setHTML($('#sp-list'), html`<div class="panel empty">SNMP is switched off. <a href="#/settings/general">Settings → General</a></div>`);
    if (!d.switches.length) {
      return setHTML($('#sp-list'), html`<div class="panel empty"><b>No switch is read over SNMP yet.</b><div style="margin-top:6px">This page needs SNMP. Open a switch and choose <b>Set up SNMP</b>. If a device isn't marked as a switch yet, do that first with <b>More → Edit</b>.</div>
        ${d.without.length ? html`<div style="margin-top:10px">Your switches: ${names(d.without)}</div>` : ''}</div>`);
    }
    $('#sp-fold').textContent = allOpen() ? 'Close all' : 'Open all';
    $('#sp-fold').disabled = !!st.q;
    let list = d.switches.map((x) => {
      let rows = (x.snmp.ports || []).filter((p) => st.f === 'all' || (st.f === 'up') === !!p.up);
      if (st.q) rows = rows.map(find).filter(Boolean).sort((a, b) => !!a.uplink - !!b.uplink);
      return { ...x, rows };
    });
    if (st.q) list = list.filter((x) => x.rows.length).sort((a, b) => a.rows.every((p) => p.uplink) - b.rows.every((p) => p.uplink));
    setHTML($('#sp-list'), html`${list.length ? list.map(block) : html`<div class="panel empty">Nothing matches.</div>`}
      ${d.without.length && !st.q ? html`<div class="dim small">Without SNMP: ${names(d.without)}</div>` : ''}`);
  }
  const names = (l) => l.map((x, i) => html`${i ? ', ' : ''}<a href="#/device/${x.id}">${x.name}</a>`);
  const swOf = (t) => t.closest('[data-sw]').dataset.sw;
  return {
    interval: 15000,
    mount(el) {
      el.innerHTML = r(html`${topoHead('ports', 'The ports of your switches and what is connected to them')}
        <div class="notice blue small" id="sp-note" style="margin-bottom:14px" hidden></div>
        <div class="toolbar" id="sp-tools" style="display:none"><input type="search" class="search" id="sp-q" placeholder="Search device, MAC, IP, port…">
          <div class="chips">${[['all', 'All'], ['up', 'Connected'], ['down', 'Not connected']].map(([k, l]) => html`<button class="chip ${k === 'all' ? 'on' : ''}" data-act="sp-f" data-v="${k}">${l}</button>`)}</div>
          <button class="btn sm" id="sp-fold" data-act="sw-fold-all">Open all</button></div>
        <div id="sp-list"><div class="dim">Loading…</div></div>`);
      $('#sp-q').addEventListener('input', (e) => { st.q = e.target.value.trim(); render(); });
    },
    async refresh() { st.d = await GET('network/switches'); render(); },
    acts: {
      'topo-tab': topoTab,
      'sp-f': (t) => { st.f = t.dataset.v; for (const b of document.querySelectorAll('[data-act=sp-f]')) b.classList.toggle('on', b === t); render(); },
      'sw-fold': (t) => { const id = swOf(t); if (!st.unfolded.delete(id)) st.unfolded.add(id); render(); },
      'sw-fold-all': () => { st.unfolded = new Set(allOpen() ? [] : st.d.switches.map((x) => x.dev.id)); render(); },
      'snmp-more': (t) => { const o = openOf(swOf(t)), p = t.dataset.p; if (!o.delete(p)) o.add(p); render(); },
    },
  };
}
function NetLLDPPage() {
  const st = { d: null, q: '' };
  const name = (x) => x.name || x.ips?.[0] || x.chassis;
  const types = (x) => (x.types || []).join(', ');
  const port = (x) => html`${x.port}${x.port_desc && x.port_desc !== x.port ? html` <span class="dim">(${x.port_desc})</span>` : ''}`;
  const by = (x) => html`<a href="#/device/${x.by.id}"><b>${x.by.name}</b></a>`;
  const off = (x) => (x.online ? '' : html` <span class="badge mute xs" title="The device is offline: this is what it heard before">offline</span>`);
  const hit = (...v) => !st.q || v.some((s) => String(s || '').toLowerCase().includes(st.q.toLowerCase()));
  const key = (x) => [x.by.id, x.iface, x.chassis, x.port].join('|');
  function why(c) {
    if (c.state === 'nolink') return 'No network connection on this card';
    if (c.state === 'off') return 'This card is switched off';
    if (c.state === 'error') return html`<span class="c-red">Cannot listen: ${c.error}</span>`;
    const t = dur(now() - c.since);
    return c.last ? html`Listening, nothing received since ${fmtDate(c.last)}` : `Listening for ${t}, nothing received`;
  }
  const names = (l) => l.map((x, i) => html`${i ? ', ' : ''}<a href="#/device/${x.id}">${x.name}</a>`);
  function render() {
    const d = st.d;
    if (!d) return;
    if (d.off) {
      setHTML($('#lldp-silent'), '');
      return setHTML($('#lldp-rows'), html`<div class="panel empty">LLDP is switched off. <a href="#/settings/general">Settings → General</a></div>`);
    }
    const rows = d.rows.filter((x) => hit(x.by.name, x.iface, x.name, x.chassis, x.port, x.port_desc, x.known?.name, types(x), ...(x.ips || [])));
    const silent = d.silent.filter((c) => hit(c.by.name, c.name));
    setHTML($('#lldp-rows'), html`<div class="panel scrollx"><table class="tbl lldp"><thead><tr><th>Received by</th><th>From</th><th>Port</th><th>Address</th><th>Type</th><th>Last received</th></tr></thead>
      <tbody>${rows.length ? rows.map((x) => html`<tr class="click ${x.gone ? 'gdim' : ''}" data-act="lldp-show" data-k="${key(x)}">
        <td class="nowrap">${by(x)} <span class="dim mono small">${x.iface}</span>${off(x)}</td>
        <td><b>${name(x)}</b><div class="dim small">${x.known ? html`${icon('check')} <a href="#/device/${x.known.id}">${x.known.name}</a>` : 'not in Coremon'}</div></td>
        <td>${port(x)}</td><td class="mono nowrap">${x.ips?.[0] || '—'}</td><td>${types(x) || '—'}</td>
        <td class="nowrap">${when(x.last)}${x.gone ? html` <span class="badge mute xs">gone</span>` : ''}</td></tr>`)
        : html`<tr><td colspan="6" class="dim">${d.rows.length ? 'Nothing matches.' : 'Nothing received yet.'}</td></tr>`}</tbody></table></div>`);
    setHTML($('#lldp-silent'), html`${silent.length ? html`<h2 style="margin:22px 0 10px">Nothing received</h2><div class="panel scrollx"><table class="tbl"><thead><tr><th>Device</th><th>Network card</th><th>Status</th></tr></thead>
      <tbody>${silent.map((c) => html`<tr><td class="nowrap">${by(c)}${off(c)}</td><td class="mono">${c.name}</td><td>${why(c)}</td></tr>`)}</tbody></table></div>` : ''}
      <div class="dim small" style="margin-top:14px">${d.waiting.length ? html`<div>No information from the agent yet: ${names(d.waiting)}.</div>` : ''}</div>`);
  }
  function show(x) {
    const kv = [['Name', x.name], ['In Coremon', x.known ? html`<a href="#/device/${x.known.id}">${x.known.name}</a>` : 'no'], ['ID', html`<span class="mono">${x.chassis}</span>`],
      ['Type', types(x)], ['Port', port(x)], ['VLAN', x.vlan], ['Addresses', x.ips?.length ? html`${x.ips.map((i) => html`<div class="mono">${i}</div>`)}` : ''],
      ['Manufacturer', x.maker], ['Model', x.model], ['Firmware', x.firmware], ['Serial number', x.serial],
      ['Received by', html`${x.by.name} <span class="mono">${x.iface}</span>`], ['Last received', fmtDate(x.last, true)]].filter(([, v]) => v);
    openModal(html`<h3>${name(x)}</h3>${x.gone ? html`<div class="notice small" style="margin-bottom:14px">It no longer announces itself. This is what it sent before.</div>` : ''}
      <div class="facts">${kv.map(([k, v]) => html`<div><div class="k">${k}</div><div class="v">${v}</div></div>`)}</div>
      ${x.desc ? html`<div class="facts" style="margin-top:14px;display:block"><div class="k">Description</div><div class="v">${x.desc}</div></div>` : ''}
      <div class="actions"><button class="btn primary" data-act="close">Close</button></div>`, { wide: true, acts: { close: () => closeModal() } });
  }
  return {
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${topoHead('lldp', 'Switches and other devices that announce themselves to your agents')}
        <div class="notice blue small" style="margin-bottom:14px">A switch sends a separate LLDP message out of each of its ports, and only the device at the other end of that cable receives it. A normal switch doesn't pass the message on to its other ports.</div>
        <div class="toolbar"><input type="search" class="search" id="lldp-q" placeholder="Search device, switch, port…"></div>
        <div id="lldp-rows"></div><div id="lldp-silent"></div>`);
      $('#lldp-q').addEventListener('input', (e) => { st.q = e.target.value.trim(); render(); });
    },
    async refresh() { st.d = await GET('network/lldp'); render(); },
    acts: { 'topo-tab': topoTab, 'lldp-show': (t, e) => { const l = e.target.closest('a'); if (l) { location.hash = l.getAttribute('href'); return; } const x = st.d.rows.find((y) => key(y) === t.dataset.k); if (x) show(x); } },
  };
}
function NetMacPage() {
  const st = { d: null, q: '', f: 'all', on: 'all', priv: false, sel: new Set(), sort: 'ip', dir: 1 };
  const SORTS = {
    status: (m) => ['unknown', 'known', 'device'].indexOf(m.status),
    mac: (m) => m.mac,
    ip: (m) => ipNum(m.ip),
    name: (m) => (m.name || '').toLowerCase(),
    last: (m) => (m.online ? Infinity : m.last),
  };
  const shownMacs = () => {
    const q = st.q.toLowerCase(), key = SORTS[st.sort];
    const byText = (x, y) => x.localeCompare(y, undefined, { numeric: true, sensitivity: 'base' });
    return (st.d?.macs || []).filter((m) => (st.priv || !m.private)
      && (st.f === 'all' || m.status === st.f)
      && (st.on === 'all' || (st.on === 'online') === m.online)
      && (!q || [m.mac, m.ip, m.name, m.vendor].some((x) => (x || '').toLowerCase().includes(q))))
      .sort((a, b) => {
        const x = key(a), y = key(b);
        const c = typeof x === 'string' ? byText(x, y) : x === y ? 0 : x < y ? -1 : 1;
        return c * st.dir || ipNum(a.ip) - ipNum(b.ip);
      });
  };
  const th = (k, t) => html`<th class="sortable ${st.sort === k ? 'on' : ''}" data-act="mac-sort" data-k="${k}" title="Sort by ${t.toLowerCase()}">${t}${st.sort === k ? (st.dir > 0 ? ' ▲' : ' ▼') : ''}</th>`;
  function row(m) {
    const [cls, label] = MAC_STATUS[m.status];
    const can = canChange() && m.status !== 'device';
    return html`<tr>
      ${ifChange(html`<td class="w1">${can ? html`<input type="checkbox" data-act="mac-sel" data-mac="${m.mac}" ${st.sel.has(m.mac) ? 'checked' : ''} aria-label="Select ${m.mac}">` : ''}</td>`)}
      <td class="nowrap"><span class="badge ${cls} xs">${label}</span></td>
      <td class="nowrap"><span class="mono">${m.mac}</span>${m.private ? html` <span class="badge xs" title="A private (randomised) address, as phones and laptops use instead of their own; it may change">private</span>` : ''}</td>
      <td class="mono nowrap">${m.ip}</td>
      <td>${m.device ? html`<a href="#/device/${m.device.id}"><b>${m.name}</b></a>` : m.name ? html`<b>${m.name}</b>` : html`<span class="dim">unknown</span>`}${m.name_from ? html`<div class="dim small">${m.name_from === 'known' ? 'named when marked as known' : NAME_FROM[m.name_from]}${m.vendor && m.vendor !== m.name ? ` · ${m.vendor}` : ''}</div>` : ''}</td>
      <td class="small nowrap">${m.online ? html`<span class="dot on"></span> online` : html`<span class="dot off"></span> ${when(m.last)}`}</td>
      ${ifChange(html`<td class="w1"><div class="row" style="flex-wrap:nowrap;gap:6px">${m.status === 'unknown' ? html`<button class="btn sm" data-act="mac-known" data-mac="${m.mac}">${icon('check')} Mark as known</button>` : m.status === 'known' ? html`<button class="btn ghost sm iconbtn" data-act="mac-known" data-mac="${m.mac}" title="Change its name">${icon('edit')}</button><button class="btn ghost sm" data-act="mac-unknown" data-mac="${m.mac}">Mark as unknown</button>` : ''}</div></td>`)}
    </tr>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    const all = (d.macs || []).filter((m) => st.priv || !m.private), list = shownMacs();
    const n = (k) => all.filter((m) => k === 'all' || m.status === k).length;
    setHTML($('#mac-chips'), html`${[['all', 'All'], ['unknown', 'Unknown'], ['known', 'Known'], ['device', 'Coremon devices']].map(([k, l]) => html`<button class="chip ${st.f === k ? 'on' : ''}" data-act="mac-f" data-v="${k}">${l}<span class="n">${n(k)}</span></button>`)}`);
    setHTML($('#mac-on'), html`${[['all', 'All'], ['online', 'Online'], ['offline', 'Offline']].map(([k, l]) => html`<button class="${st.on === k ? 'on' : ''}" data-act="mac-on" data-v="${k}">${l}</button>`)}`);
    const nPriv = (d.macs || []).filter((m) => m.private).length;
    $('#mac-privn').textContent = nPriv ? `(${nPriv})` : '';
    for (const m of [...st.sel]) if (!list.some((x) => x.mac === m)) st.sel.delete(m);
    const cols = canChange() ? 7 : 5;
    if (!d.settings.on && !(d.macs || []).length) return setHTML($('#mac-table'), html`<div class="panel empty">The network scan is switched off.${canChange() ? html` <a href="#/settings/network">Set it up</a>.` : ''}</div>`);
    setHTML($('#mac-table'), html`${canChange() && st.sel.size ? html`<div class="row" style="gap:10px;margin-bottom:10px"><span class="small">${st.sel.size} selected</span><button class="btn sm primary" data-act="mac-bulk" data-v="1">${icon('check')} Mark selected as known</button><button class="btn sm ghost" data-act="mac-bulk" data-v="0">Mark selected as unknown</button><button class="btn sm ghost" data-act="mac-none">Clear selection</button></div>` : ''}
      <div class="panel scrollx"><table class="tbl syslist devlist"><thead><tr>${ifChange(html`<th class="w1"><input type="checkbox" data-act="mac-all" aria-label="Select all shown" ${list.some((m) => m.status !== 'device') && list.filter((m) => m.status !== 'device').every((m) => st.sel.has(m.mac)) ? 'checked' : ''}></th>`)}${th('status', 'Status')}${th('mac', 'MAC address')}${th('ip', 'IP address')}${th('name', 'Name / vendor')}${th('last', 'Last seen')}${ifChange(html`<th class="w1"></th>`)}</tr></thead>
      <tbody>${list.length ? list.map(row) : html`<tr><td colspan="${cols}" class="dim">${(d.macs || []).length ? 'No MAC address matches.' : 'No MAC addresses yet: they appear after the next scan.'}</td></tr>`}</tbody></table></div>
      <div class="dim small" style="margin-top:10px">Only subnets the master is in itself: routers do not pass on the MAC addresses of other subnets. Addresses not seen for ${d.settings.forget_days} days are forgotten (Settings → Network scan), except those of Coremon devices.</div>`);
  }
  const mark = async (macs, known, name) => {
    await POST('network/macs', name === undefined ? { macs, known } : { macs, known, name });
    st.sel.clear();
    toast(known ? 'Marked as known' : 'Marked as unknown', 'ok');
    view.refresh();
  };
  return {
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('network', 'macs')}
        <div class="page-head"><div><h1>MAC Addresses</h1><div class="sub">Every network card the scan has seen, and which of them you know</div></div></div>
        <div class="toolbar"><input type="search" class="search" id="mac-q" placeholder="Search MAC, IP, name, vendor…"><div class="chips" id="mac-chips"></div><div class="tabs typetabs" id="mac-on"></div>
          <label class="checkrow small" style="margin-left:auto"><input type="checkbox" id="mac-priv"> Show private addresses <span class="dim" id="mac-privn"></span></label></div>
        <div id="mac-table"></div>`);
      $('#mac-q').addEventListener('input', (e) => { st.q = e.target.value; render(); });
      $('#mac-priv').addEventListener('change', (e) => { st.priv = e.target.checked; render(); });
    },
    async refresh() { st.d = await GET('network'); render(); },
    acts: {
      'mac-f': (t) => { st.f = t.dataset.v; render(); },
      'mac-sort': (t) => { const k = t.dataset.k; st.dir = st.sort === k ? -st.dir : 1; st.sort = k; render(); },
      'mac-on': (t) => { st.on = t.dataset.v; render(); },
      'mac-sel': (t) => { if (t.checked) st.sel.add(t.dataset.mac); else st.sel.delete(t.dataset.mac); render(); },
      'mac-all': (t) => { shownMacs().filter((m) => m.status !== 'device').forEach((m) => (t.checked ? st.sel.add(m.mac) : st.sel.delete(m.mac))); render(); },
      'mac-none': () => { st.sel.clear(); render(); },
      'mac-bulk': (t) => mark([...st.sel], t.dataset.v === '1'),
      'mac-unknown': (t) => mark([t.dataset.mac], false),
      'mac-known': (t) => {
        const m = st.d.macs.find((x) => x.mac === t.dataset.mac);
        openModal(html`<h3>${m.status === 'known' ? 'Name of' : 'Mark as known:'} ${m.mac}</h3><form class="form" data-submit="save">
          <label class="field">Name (optional)<input type="text" name="name" value="${m.name_from === 'known' ? m.name : ''}" maxlength="48" placeholder="e.g. Santa's iPhone" autofocus></label>
          <div class="dim small">Last at ${m.ip}${m.vendor ? ` · ${m.vendor}` : ''}. The name is shown on the List, the Matrix and in its log.</div>
          <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">${m.status === 'known' ? 'Save' : 'Mark as known'}</button></div></form>`, {
          acts: {
            cancel: () => closeModal(),
            save: async (f) => { closeModal(); await mark([m.mac], true, f.name.value); },
          },
        });
      },
    },
  };
}

function NetMapPage() {
  const st = { d: null, seen: {} }; // seen: per subnet the last log line shown
  const stamp = (ts) => {
    const d = fmtDate(ts).slice(0, 10);
    const pre = d === fmtDate(now()).slice(0, 10) ? '' : d === fmtDate(now() - 86400).slice(0, 10) ? 'yesterday ' : `${d.slice(0, 5)} `;
    return pre + hhmm(ts);
  };
  const logName = (n) => ([...n].length > 20 ? [...n].slice(0, 19).join('') + '…' : n);
  function logText(e) {
    const nm = e.name ? ` (${logName(e.name)})` : e.vendor ? html` <span class="dim">(${logName(e.vendor)})</span>` : '';
    switch (e.kind) {
      case 'first': return !e.count ? 'First scan: no addresses found' : `First scan: ${e.count} address${e.count === 1 ? '' : 'es'} found`;
      case 'found': return html`Discovered ${e.ip}${nm}`;
      case 'lost': return html`Lost ${e.ip}${nm}`;
      case 'back': return html`Back online ${e.ip}${nm}`;
      case 'moved': return html`Forgotten ${e.ip}${nm}: moved to ${e.to}`;
      default: return html`Forgotten ${e.ip}${nm}`;
    }
  }
  function logBox(cidr) {
    const l = st.d.log?.[cidr] || [], key = (e) => `${e.at}|${e.kind}|${e.ip || ''}`;
    let fresh = 0;
    if (cidr in st.seen) {
      const i = l.findIndex((e) => key(e) === st.seen[cidr]);
      fresh = i >= 0 ? l.length - 1 - i : Math.min(l.length, 1);
    }
    st.seen[cidr] = l.length ? key(l[l.length - 1]) : '';
    return html`<div class="nlog" aria-live="polite"><div class="nlines ${l.length >= 6 ? 'full' : ''}">${l.length ? l.map((e, i) => {
      const n = i - (l.length - fresh);
      return html`<div class="${n >= 0 ? 'new' : ''}" ${n > 0 ? raw(`style="animation-delay:${n * 90}ms"`) : ''} title="${[...(e.name || e.vendor || '')].length > 20 ? e.name || e.vendor : ''}"><span class="nltime">${stamp(e.at)}</span> ${logText(e)}</div>`;
    }) : html`<div class="empty">No changes yet.</div>`}</div></div>`;
  }
  function blocks(cidr) {
    const [ip, p] = cidr.split('/'), base = ipNum(ip), size = 2 ** (32 - +p);
    if (size >= 256) return Array.from({ length: size / 256 }, (_, i) => ({ base: base + i * 256, from: base + i * 256, to: base + i * 256 + 255 }));
    return [{ base: base - (base % 256), from: base, to: base + size - 1 }];
  }
  const offColor = (h) => {
    const span = h.remove_at - h.last, f = span > 0 ? Math.min(1, Math.max(0, (now() - h.last) / span)) : 1;
    const mix = (a, b) => Math.round(a + (b - a) * f);
    return `background:rgba(${mix(248, 92)},${mix(113, 12)},${mix(113, 12)},${(0.8 + 0.15 * f).toFixed(2)});color:${f > 0.5 ? 'rgba(255,255,255,0.5)' : 'rgba(0,0,0,0.55)'}`;
  };
  function grid(b, byIP, first, last, label, dhcp) {
    const cells = [];
    for (let i = 0; i < 256; i++) {
      const n = b.base + i, ip = numIP(n), h = byIP.get(ip);
      const out = n < b.from || n > b.to || n === first || n === last;
      const dh = !out && dhcp && n >= dhcp[0] && n <= dhcp[1];
      const cls = out ? 'out' : !h ? '' : h.up ? 'on' : 'off';
      const tip = out ? '' : (h ? `${ip}${h.name ? ` · ${h.name}` : ''}${h.vendor && h.vendor !== h.name ? ` · ${h.vendor}` : ''}\n${h.up ? (h.arp ? 'online (found by ARP only, no ping answer)' : 'online') : `recently offline, last seen ${fmtDate(h.last)}\nforgotten ${inText(h.remove_at)}`}${h.ports?.length ? `\nOpen ports: ${h.ports.join(', ')}` : ''}` : `${ip} · free`) + (dh ? '\nDHCP' : '');
      cells.push(html`<span class="${cls} ${dh ? 'dh' : ''} ${h?.up && h.arp && !out ? 'arp' : ''} ${h?.device ? 'dev' : ''} ${h?.master ? 'me' : ''}" title="${tip}" ${h ? raw(`data-act="nm-go" data-ip="${ip}"`) : ''} ${h && !h.up && !out ? raw(`style="${offColor(h)}"`) : ''}>${out ? '' : i}</span>`);
    }
    const inBlock = [...byIP.values()].filter((h) => { const n = ipNum(h.ip); return n >= b.from && n <= b.to; });
    return html`<div class="nmap"><div class="row" style="gap:10px;margin-bottom:8px">${label ? html`<b class="mono">${numIP(b.base)}/24</b>` : ''}<span class="dim small">${inBlock.filter((h) => h.up).length} online · ${inBlock.filter((h) => !h.up).length} recently offline</span></div><div class="ngrid">${cells}</div></div>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    const subs = d.settings.subnets.filter((x) => x.on);
    if (!d.settings.on || !subs.length) return setHTML($('#nm-body'), html`<div class="panel empty">The network scan is switched off.${canChange() ? html` <a href="#/settings/network">Set it up</a>.` : ''}</div>`);
    const byIP = new Map(d.hosts.map((h) => [h.ip, h]));
    setHTML($('#nm-body'), html`<div class="row dim small" style="gap:16px;margin-bottom:14px"><span><i class="lg ok"></i>online</span><span title="Darker the longer ago it was last seen, until it is forgotten"><i class="lg fade"></i>recently offline</span><span><i class="lg none"></i>free</span><span><i class="lg ring"></i>Coremon device</span><span><i class="lg me"></i>this master</span>${subs.some((s) => s.dhcp_from) ? html`<span><i class="lg dh"></i>DHCP range</span>` : ''}${d.hosts.some((h) => h.up && h.arp) ? html`<span title="Answered ARP but not ping"><i class="lg arp"></i>ARP only</span>` : ''}<span>${netStatusLine(d)}</span></div>
      ${subs.map((s) => {
        const [ip, p] = s.cidr.split('/'), base = ipNum(ip), size = 2 ** (32 - +p), bl = blocks(s.cidr);
        const dhcp = s.dhcp_from ? [ipNum(s.dhcp_from), ipNum(s.dhcp_to)] : null;
        return html`<div class="panel panel-pad" style="margin-bottom:16px"><h2 style="margin:0 0 12px">${s.cidr}${dhcp ? html` <span class="dim small" style="font-weight:400">· DHCP ${s.dhcp_from} – ${s.dhcp_to}${dhcpPct(d, s.cidr) ? ` (${dhcpPct(d, s.cidr)})` : ''}</span>` : ''}</h2><div class="nsplit ${bl.length > 1 ? 'multi' : ''}"><div class="nmaps">${bl.map((b) => grid(b, byIP, base, base + size - 1, bl.length > 1, dhcp))}</div>${logBox(s.cidr)}</div></div>`;
      })}`);
  }
  return {
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('network', 'matrix')}
        <div class="page-head"><div><h1>Matrix</h1><div class="sub">Which addresses of the scanned subnets are in use</div></div></div><div id="nm-body"></div>`);
    },
    async refresh() { st.d = await GET('network'); render(); },
    acts: {
      'nm-go': (t) => {
        const h = st.d.hosts.find((x) => x.ip === t.dataset.ip);
        location.hash = h?.device ? `#/device/${h.device.id}` : `#/network/list/${t.dataset.ip}`;
      },
    },
  };
}

function SettingsUpstream() {
  const st = { d: null, built: false };
  const DNS = { '9.9.9.9': 'Quad9, Switzerland', '86.54.11.100': 'DNS4EU unfiltered, EU', '1.1.1.1': 'Cloudflare' };
  function results() {
    const u = st.d?.upstream;
    const box = $('#up-live');
    if (!box || !u) return;
    if (!u.enabled) { setHTML(box, html`<div class="dim small">Switched off: nothing is pinged.</div>`); return; }
    setHTML(box, html`<div class="row" style="gap:10px;align-items:baseline"><b>${u.name}</b> ${upText(u)}${u.since && u.state !== 'wait' ? html`<span class="dim small">since ${fmtDate(u.since)}</span>` : ''}</div>
      <table class="tbl" style="margin-top:8px;max-width:680px"><tbody>${u.addrs.map((a) => html`<tr><td class="w1"><span class="dot ${!a.at ? 'unk' : a.ok ? 'on' : 'off'}"></span></td>
        <td class="mono">${a.addr}</td><td class="muted small">${DNS[a.addr] || ''}</td>
        <td class="nowrap">${!a.at ? html`<span class="dim">waiting</span>` : a.ok ? html`<span class="c-green">${fmtMs(a.rtt_us)}</span>` : html`<span class="c-red">no answer</span> <span class="dim small">${a.error || ''}</span>`}</td>
        <td class="dim small nowrap">${a.at ? when(a.at) : ''}</td></tr>`)}</tbody></table>`);
  }
  function build() {
    const d = st.d, u = d.upstream, addrs = d.addrs || [];
    setHTML($('#up-form'), html`<form class="form" data-submit="save"><fieldset class="plain" ${canChange() ? '' : 'disabled'}>
      <label class="checkrow"><input type="checkbox" name="enabled" ${u.enabled ? 'checked' : ''}> Monitor the internet connection as a virtual device</label>
      <div class="dim small">Adds a special virtual device that other devices can be connected via, usually your internet router. It is the top of the network map, drawn as a cloud.</div>
      <label class="field">Name<input type="text" name="name" value="${u.name}" maxlength="64" placeholder="${d.default_name}" style="max-width:320px"></label>
      <div class="dim small">Used for the cloud on the map, the summary on Cards and List, and the "Connected via" choice.</div>
      <div class="field">Addresses to ping<div class="stack" style="gap:6px;max-width:320px">${[0, 1, 2].map((i) => html`<input type="text" name="addr${i}" value="${addrs[i] || ''}" placeholder="${d.defaults[i]}" spellcheck="false" autocomplete="off">`)}</div></div>
      <div class="dim small">IP addresses only, pinged by the master.</div>
      <label class="field">Ping every<div class="row" style="gap:8px"><input type="number" name="interval" value="${u.interval_sec}" min="${d.interval.min}" max="${d.interval.max}" step="1" required style="width:110px"><span class="muted">seconds</span></div></label>
      <div class="dim small">${d.interval.min} to ${d.interval.max} seconds, default ${d.interval.default}.</div>
      <label class="checkrow"><input type="checkbox" name="tile" ${u.show_tile ? 'checked' : ''}> Show ${u.name} at the top of Devices → Cards and Devices → List</label>
      ${ifChange(html`<div class="row"><button class="btn primary">Save</button><button type="button" class="btn ghost" data-act="defaults">Default addresses</button></div>`)}
    </fieldset></form>`);
    st.built = true;
  }
  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`${settingsTabs('upstream')}
        <div class="page-head"><div><h1>Upstream</h1><div class="sub">The internet connection, as a virtual device on the network map</div></div></div>
        <div class="stack">
          <div class="panel panel-pad"><h2 style="margin:0 0 8px">Settings</h2><div id="up-form"></div></div>
          <div class="panel panel-pad"><h2 style="margin:0 0 8px">Live result</h2><div id="up-live"></div></div>
        </div>`);
    },
    async refresh() {
      st.d = await GET('upstream');
      if (!st.built) build();
      results();
    },
    acts: {
      defaults: () => { const f = $('#up-form form'); st.d.defaults.forEach((a, i) => { f[`addr${i}`].value = a; }); },
      save: async (f) => {
        const body = { enabled: f.enabled.checked, name: f.name.value, addrs: [0, 1, 2].map((i) => f[`addr${i}`].value.trim()), show_tile: f.tile.checked, interval_sec: +f.interval.value };
        const res = await POST('upstream', body);
        toast(res.upstream.enabled ? `${res.upstream.name} saved — the first ping follows within seconds` : 'Saved — switched off', 'ok');
        st.built = false;
        setTimeout(() => view.refresh(), 2500);
        view.refresh();
      },
    },
  };
}

const NOTIFY_PRIO = [[1, 'Min'], [2, 'Low'], [3, 'Default'], [4, 'High'], [5, 'Urgent']];
const NOTIFY_EVENT = { agent: 'Agent disconnected', ping: 'Ping timeout', service: 'Service down', ups: 'UPS alert', resource: 'Disk or memory alert', storage: 'Disk or pool failing', backup: 'Backup too old', updates: 'Updates available', security: 'Critical updates available', reboot: 'Reboot required', report: 'Daily report', test: 'Test message', outage: 'Delay note' };
const NOTIFIER = { ntfy: 'ntfy', pushover: 'Pushover', receiver: 'Receiver', log: 'Notification log' };
const SEV_NAMES = ['', 'Info', 'Warning', 'Critical', 'Emergency'];
// When each event happens, for the Severity list in Settings > Notifications.
const SEV_WHEN = {
  agent: 'The master lost contact with the agent', ping: 'An agentless device does not answer several pings in a row', service: 'A service check fails',
  ups: 'The UPS has a problem or does not answer. Always Emergency when its battery is low or it shuts down', storage: 'A disk or storage pool reports a problem',
  resource: 'Disk or memory use is over its limit', backup: 'The last backup is older than allowed', security: 'Security updates are waiting',
  reboot: 'The device needs a reboot', updates: 'Updates are waiting',
};
const NT_DAYS = [[1, 'Mon'], [2, 'Tue'], [3, 'Wed'], [4, 'Thu'], [5, 'Fri'], [6, 'Sat'], [0, 'Sun']];
const ntMinutes = (m) => (m < 60 ? `${m} min` : `${m / 60} hour${m === 60 ? '' : 's'}`);
function SettingsNotify() {
  const st = { d: null, test: {}, tab: '', pane: 'router', rules: [], quiet: [], tried: null, rc: null };
  const target = (id) => st.d.targets.find((t) => t.id === id);
  const form = () => $('#nt form');
  const fld = (id, name) => form()?.elements[`${id}-${name}`];
  const tName = (t) => (t.type === 'webhook' ? t.name || 'Webhook' : NOTIFIER[t.type]);
  const tById = (id) => { const t = st.d.targets.find((x) => x.id === id); return t ? tName(t) : id; };
  const dirty = () => { const f = form(); if (f) dirtyForms.add(f); };
  const randTopic = () => {
    const a = new Uint8Array(14);
    crypto.getRandomValues(a);
    return 'coremon-' + [...a].map((x) => 'abcdefghijkmnpqrstuvwxyz23456789'[x % 32]).join('');
  };
  const sw = (id, on) => html`<label class="bigswitch ${on ? 'on' : ''}"><input type="checkbox" name="${id}-on" data-change="onoff" data-id="${id}" ${on ? 'checked' : ''}><span class="track"><span class="knob"></span></span><span class="state">${on ? 'On' : 'Off'}</span></label>`;
  const secret = (id, name, label, set, ph) => html`<label class="field">${label}<input type="password" name="${id}-${name}" autocomplete="off" spellcheck="false" placeholder="${set ? 'set — enter a new one to replace it' : ph}"></label>`;
  function authFields(auth, t) {
    if (auth === 'token') return secret('ntfy', 'token', 'Access token', t.token_set, 'tk_…');
    if (auth === 'basic') {
      return html`<div class="grid2" style="gap:12px"><label class="field">Username<input type="text" name="ntfy-user" value="${t.user || ''}" autocomplete="off" spellcheck="false" maxlength="128"></label>
        ${secret('ntfy', 'password', 'Password', t.password_set, '')}</div>`;
    }
    return '';
  }
  function status(id) {
    const t = target(id), box = $(`#st-${id}`);
    if (!box) return;
    const name = t.type === 'webhook' ? `webhook ${tName(t)}` : `${tName(t)} server`, parts = [], test = st.test[id];
    if (t.outage) parts.push(html`<div class="notice red small" style="margin:0">The ${name} can't be reached since ${fmtDate(t.outage.from)}. ${t.waiting} message${t.waiting === 1 ? '' : 's'} waiting; retried every minute for up to 24 hours.</div>`);
    else if (t.waiting) parts.push(html`<div class="dim small">${t.waiting} message${t.waiting === 1 ? '' : 's'} waiting to be sent.</div>`);
    if (test) parts.push(test.ok ? html`<span class="c-green small">${icon('check')} Test message delivered ${fmtDate(test.at, true)}</span>` : html`<div class="notice red small" style="margin:0">Test failed: ${test.error}</div>`);
    const on = fld(id, 'on')?.checked ?? t.on;
    if (!on && !parts.length) parts.push(html`<span class="dim small">Off: nothing is sent and nothing is kept for later.</span>`);
    setHTML(box, html`${parts}`);
  }
  function dot(id) {
    const t = target(id), el = $(`#nt-tabs [data-id="${id}"] .nt-dot`);
    if (!el) return;
    const on = fld(id, 'on')?.checked ?? t.on, bad = on && (t.outage || t.waiting || st.test[id]?.ok === false);
    el.className = `nt-dot ${bad ? 'bad' : on ? 'on' : ''}`;
    el.title = bad ? 'Problem: see the panel' : on ? 'On' : 'Off';
  }
  const statusAll = () => st.d.targets.forEach((t) => { status(t.id); dot(t.id); });
  function showTab(id) {
    st.tab = id;
    const i = st.d.targets.findIndex((t) => t.id === id);
    $('#nt-tabs')?.style.setProperty('--i', i);
    document.querySelectorAll('#nt-tabs .nt-tab').forEach((b) => { const on = b.dataset.id === id; b.classList.toggle('on', on); b.setAttribute('aria-selected', on); });
    document.querySelectorAll('#nt .nt-target').forEach((p) => { p.hidden = p.dataset.id !== id; });
  }
  const PANES = [['router', 'Router'], ['endpoints', 'Endpoints'], ['options', 'Options']];
  function showPane(id) {
    st.pane = id;
    $('#nt-top')?.style.setProperty('--i', PANES.findIndex(([p]) => p === id));
    document.querySelectorAll('#nt-top .nt-tab').forEach((b) => { const on = b.dataset.id === id; b.classList.toggle('on', on); b.setAttribute('aria-selected', on); });
    document.querySelectorAll('#nt .nt-pane').forEach((p) => { p.hidden = p.dataset.pane !== id; });
  }
  const testRow = (id) => html`<div class="row" style="gap:10px;align-items:center;margin-top:4px"><button type="button" class="btn" data-act="test" data-id="${id}">${icon('send')} Send test message</button><span id="st-${id}" style="flex:1"></span></div>`;
  const linkBox = (t) => html`<label class="checkrow" style="margin-top:6px"><input type="checkbox" name="${t.id}-link" ${t.no_link ? '' : 'checked'}> Show a link to Coremon in the message</label>`;
  const head = (t, sub) => html`<div class="row" style="justify-content:space-between;align-items:center;gap:12px;margin-bottom:6px">
    <div><h2 style="margin:0">${tName(t)}</h2><div class="muted small">${sub}</div></div>${sw(t.id, t.on)}</div>`;
  function ntfyPanel(t) {
    return html`<div class="panel panel-pad nt-target ${t.on ? 'is-on' : ''}" data-id="${t.id}" role="tabpanel">
      ${head(t, 'Push messages to the ntfy app on your phone or desktop')}
      <div class="grid2" style="gap:12px">
        <label class="field">Server<input type="text" name="ntfy-server" value="${t.server}" placeholder="https://ntfy.sh" spellcheck="false" autocomplete="off"></label>
        <label class="field">Topic<div class="row" style="gap:6px"><input type="text" name="ntfy-topic" value="${t.topic || ''}" class="mono" style="flex:1;min-width:0" maxlength="64" spellcheck="false" autocomplete="off" placeholder="coremon-…"><button type="button" class="btn sm" data-act="gen-topic">Generate</button></div></label>
      </div>
      <div class="dim small">Subscribe to the topic in the ntfy app. On the public ntfy.sh server anyone who knows the topic can read the messages: use a long, random one (Generate), or your own server with sign-in.</div>
      <label class="field" style="max-width:320px">Sign in to the server<select name="ntfy-auth" data-change="auth">
        ${[['none', 'Not needed'], ['token', 'Access token'], ['basic', 'Username and password']].map(([v, l]) => html`<option value="${v}" ${t.auth === v ? 'selected' : ''}>${l}</option>`)}</select></label>
      <div id="nt-auth">${authFields(t.auth, t)}</div>
      <div class="dim small">Secrets are kept on the master and never shown again.</div>
      ${linkBox(t)}
      ${testRow(t.id)}
    </div>`;
  }
  function pushoverPanel(t) {
    return html`<div class="panel panel-pad nt-target ${t.on ? 'is-on' : ''}" data-id="${t.id}" role="tabpanel">
      ${head(t, 'Push messages to the Pushover app (pushover.net)')}
      <div class="grid2" style="gap:12px">
        ${secret('pushover', 'app_token', 'Application token', t.app_token_set, '30 letters and digits')}
        ${secret('pushover', 'user_key', 'User or group key', t.user_key_set, '30 letters and digits')}
      </div>
      <div class="dim small">Create an application (for example "Coremon") on pushover.net for the token; the user key is on your Pushover dashboard, a group key reaches several people. Both are kept on the master and never shown again, and are checked with Pushover when you save.</div>
      <label class="field" style="max-width:420px">Devices (optional)<input type="text" name="pushover-devices" value="${t.devices || ''}" placeholder="all devices" spellcheck="false" autocomplete="off"></label>
      <div class="dim small">Device names separated by commas; empty sends to all your devices. Urgent messages arrive as High: they do not repeat until acknowledged.</div>
      ${linkBox(t)}
      ${testRow(t.id)}
    </div>`;
  }

  function logPanel(t) {
    return html`<div class="panel panel-pad nt-target ${t.on ? 'is-on' : ''}" data-id="${t.id}" role="tabpanel">
      ${head(t, 'Writes to Activity → Notifications only; nothing leaves the master')}
      <div class="dim small">Acts like a real endpoint, quiet hours and the limit included, so the log shows what a phone would have received and when. Handy for trying rules, or to keep a record of minor events.</div>
      ${testRow(t.id)}
    </div>`;
  }

  function receiverPanel(t) {
    return html`<div class="panel panel-pad nt-target ${t.on ? 'is-on' : ''}" data-id="${t.id}" role="tabpanel">
      ${head(t, 'Coremon Receiver: the Windows tray app that shows messages on your PC')}
      <div class="dim small rc-intro">Every paired PC gets every message sent here. A PC that is off or asleep gets what it missed when it connects again, for up to 24 hours (at most 100 messages). High and Urgent show red in the tray, the others amber.</div>
      <div id="rc-apps" class="rc-apps"></div>
      <div class="rc-sep"></div>
      ${testRow(t.id)}
    </div>`;
  }
  function renderReceivers() {
    const box = $('#rc-apps'), d = st.rc;
    if (!box || !d) return;
    const code = d.code && d.code_until * 1000 > Date.now() ? d.code : '';
    const left = code ? Math.max(0, Math.ceil((d.code_until * 1000 - Date.now()) / 60000)) : 0;
    setHTML(box, html`
      ${d.apps.length ? html`<table class="tbl"><thead><tr><th>PC</th><th>Windows user</th><th>Paired</th><th>Last seen</th><th>Version</th><th></th></tr></thead>
        <tbody>${d.apps.map((a) => html`<tr><td><span class="dot ${a.connected ? 'on' : 'unk'}" title="${a.connected ? 'Connected' : 'Not connected'}"></span> <b>${a.host}</b>${a.waiting ? html` <span class="dim small">(${a.waiting} waiting)</span>` : ''}</td>
          <td>${a.user}</td><td class="muted small">${fmtDate(a.paired)}<div class="dim">by ${a.paired_by}</div></td>
          <td class="muted small">${a.connected ? html`<span class="c-green">connected</span>` : a.seen ? when(a.seen, '') : '—'}${a.ip ? html`<div class="dim mono">${a.ip}</div>` : ''}</td>
          <td class="mono small">${a.version || '—'}</td>
          <td style="text-align:right"><button type="button" class="btn sm danger ghost" data-act="rc-del" data-id="${a.id}" data-name="${a.host}">${icon('trash')} Remove</button></td></tr>`)}</tbody></table>`
        : html`<div class="muted">No Receiver is paired yet.</div>`}
      <div class="row" style="gap:10px;align-items:center;margin-top:12px;flex-wrap:wrap">
        ${d.apps.length >= d.max ? html`<span class="dim small">${d.max} Receivers are paired: remove one to pair another.</span>`
          : code ? html`<span class="muted small">Pairing code</span><span class="mono rc-code">${code}</span><span class="dim small">valid ${left} more minute${left === 1 ? '' : 's'}, once</span><button type="button" class="btn sm ghost" data-act="rc-cancel">Cancel</button>`
          : html`<button type="button" class="btn" data-act="rc-code">${icon('plus')} Pair app</button>`}
        ${d.latest ? html`<a class="btn ghost sm" href="${d.latest.url}" rel="noopener">${icon('down')} Download Receiver ${d.latest.version}</a>` : ''}</div>
      ${code ? html`<div class="dim small" style="margin-top:8px">In the Receiver on your PC, enter the master address <span class="mono">${d.address}</span> and this code.</div>` : ''}`);
  }
  async function loadReceivers() {
    try { st.rc = await GET('receivers'); } catch { st.rc = null; }
    renderReceivers();
  }

  const whRow = (id, h) => html`<div class="row wh-h" data-id="${id}" style="gap:8px">
    <input type="text" data-k="n" value="${h?.name || ''}" placeholder="Header name, e.g. Authorization" spellcheck="false" autocomplete="off" maxlength="64" style="width:240px" aria-label="Header name">
    <input type="password" data-k="v" placeholder="${h?.set ? 'set — enter a new one to replace it' : 'Value'}" autocomplete="off" spellcheck="false" maxlength="1024" style="flex:1;min-width:180px" aria-label="Header value"></div>`;
  function webhookPanel(t) {
    const hs = t.headers || [];
    return html`<div class="panel panel-pad nt-target ${t.on ? 'is-on' : ''}" data-id="${t.id}" role="tabpanel">
      ${head(t, 'A JSON message posted to an address: Home Assistant, Node-RED, n8n or your own script')}
      <div class="grid2" style="gap:12px">
        <label class="field">Name<input type="text" name="${t.id}-name" value="${t.name || ''}" maxlength="32" required spellcheck="false" autocomplete="off"></label>
        <label class="field">Address<input type="text" name="${t.id}-url" value="${t.url || ''}" placeholder="http://homeassistant.local:8123/api/webhook/…" spellcheck="false" autocomplete="off"></label>
      </div>
      <label class="checkrow"><input type="checkbox" name="${t.id}-insecure" ${t.insecure ? 'checked' : ''}> Accept a self-signed certificate</label>
      <div class="field" style="margin-top:8px">Extra headers (optional)<div class="stack" style="gap:6px" id="wh-hs-${t.id}">${hs.map((h) => whRow(t.id, h))}${hs.length < 5 ? whRow(t.id) : ''}</div>
        ${hs.length < 4 ? html`<div><button type="button" class="btn sm ghost" data-act="wh-hrow" data-id="${t.id}" style="margin-top:4px">${icon('plus')} Header</button></div>` : ''}</div>
      <div class="dim small">For example <span class="mono">Authorization: Bearer …</span>. Values are kept on the master and never shown again; leave a value empty to keep it. Clear the name to remove a header.</div>
      <div class="grid2" style="gap:12px;margin-top:8px">${secret(t.id, 'secret', 'Signing secret (optional)', t.secret_set, '8 to 128 characters')}
        ${t.secret_set ? html`<label class="checkrow" style="align-self:end"><input type="checkbox" name="${t.id}-secret_clear"> Remove the signing secret</label>` : ''}</div>
      <div class="dim small">With a secret, every message carries <span class="mono">X-Coremon-Signature: sha256=…</span>, the HMAC-SHA256 of the body, so the receiver can check it comes from this master.</div>
      ${linkBox(t)}
      <details class="small" style="margin-top:8px"><summary>How to use it</summary><div class="stack" style="gap:6px;margin-top:6px">
        <div><b>Home Assistant:</b> make an automation with the trigger <i>Webhook</i>, copy its address here (the webhook ID in it is the secret) and keep <i>Only accessible from the local network</i> on when the master is on your network. The message is in <span class="mono">trigger.json</span>; a condition such as <span class="mono">{{ trigger.json.kind == 'down' and trigger.json.severity == 'critical' }}</span> picks what matters.</div>
        <div><b>Node-RED:</b> an <i>http in</i> node (POST) with an <i>http response</i> node; the message is in <span class="mono">msg.payload</span>. <b>n8n:</b> a <i>Webhook</i> node (POST); use its production address. The same works with Zapier, Make, IFTTT and anything else that takes an HTTP POST with JSON.</div>
        <div>The body: <span class="mono">source, kind</span> (down, also, remind, up, report, test, note), <span class="mono">event, event_name, severity, priority, priority_name, device {id, name, group}, title, body, since, at, rule, link</span>. A 2xx answer counts as delivered; 5xx and network errors are retried every minute for up to 24 hours; other answers fail at once.</div>
      </div></details>
      ${testRow(t.id)}
      <div class="row" style="justify-content:flex-end;margin-top:6px"><button type="button" class="btn sm danger ghost" data-act="wh-del" data-id="${t.id}">${icon('trash')} Delete webhook</button></div>
    </div>`;
  }

  // ---- router ----
  const evName = (k) => st.d.events.find((e) => e.key === k)?.title || k;
  const opts = (list, cur) => list.map(([v, l]) => html`<option value="${v}" ${String(v) === String(cur) ? 'selected' : ''}>${l}</option>`);
  const chip = (cls, label, act, data, extra = '') => html`<span class="nt-chip ${cls}">${label}${extra}<button type="button" data-act="${act}" ${raw(data)} title="Remove" aria-label="Remove">×</button></span>`;
  const addSel = (change, ph, items) => (items.length ? html`<select class="nt-add" data-change="${change}"><option value="">${ph}</option>${opts(items, '')}</select>` : '');
  const scopeOf = (r) => (r.groups?.length || r.devices?.length || r._scope === 'only' ? 'only' : 'all');
  const evDef = (k) => st.d.events.find((e) => e.key === k);
  const fitsRule = (r, x) => r.events.some((e) => evDef(e)?.kinds.includes(x.kind));
  function ruleCard(r, i) {
    const d = st.d, last = st.rules.length - 1;
    const scope = scopeOf(r);
    const devs = d.devices.filter((x) => fitsRule(r, x));
    const gName = (id) => (id === '' ? 'Ungrouped' : d.groups.find((g) => g.id === id)?.name || 'removed group');
    const dName = (id) => d.devices.find((x) => x.id === id)?.name || 'removed device';
    const timed = !!r.from;
    const days = r.days?.length ? r.days : NT_DAYS.map(([v]) => v);
    return html`<div class="panel nt-rule ${r.on ? 'is-on' : ''}" data-i="${i}">
      <div class="nt-rule-head">
        <span class="nt-grip" draggable="true" data-drag="rule" data-i="${i}" title="Drag to change the order">${icon('grip')}</span>
        <span class="muted small" style="width:18px">${i + 1}</span>
        <input type="text" class="nt-name" value="${r.name}" maxlength="48" data-change="r-name" aria-label="Rule name">
        <label class="minisw" style="width:auto"><input type="checkbox" data-change="r-on" ${r.on ? 'checked' : ''}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label>
        <span style="flex:1"></span>
        <button type="button" class="btn ghost sm iconbtn" data-act="r-move" data-dir="-1" ${i === 0 ? 'disabled' : ''} title="Move up">${icon('up')}</button>
        <button type="button" class="btn ghost sm iconbtn" data-act="r-move" data-dir="1" ${i === last ? 'disabled' : ''} title="Move down">${icon('down')}</button>
        <button type="button" class="btn danger sm iconbtn" data-act="r-del" title="Delete rule">${icon('trash')}</button>
      </div>
      <div class="nt-cap">If</div>
      <div class="nt-row"><span class="k">When</span><div class="nt-chips">
        ${r.events.map((e) => chip('ev', evName(e), 'r-ev-del', `data-v="${e}"`))}
        ${addSel('r-ev-add', '+ Event', d.events.filter((e) => !r.events.includes(e.key)).map((e) => [e.key, e.title]))}
        ${r.events.length ? '' : html`<span class="c-red small">add an event</span>`}</div></div>
      <div class="nt-row"><span class="k">Severity</span><div><select data-change="r-sev">${opts(SEV_NAMES.slice(1).map((s, j) => [j + 1, j === 3 ? 'Emergency' : `${s} or higher`]), r.min_sev)}</select></div></div>
      <div class="nt-row"><span class="k">Devices</span><div class="nt-chips">
        <select data-change="r-scope">${opts([['all', 'All devices'], ['only', 'Only these']], scope)}</select>
        ${scope === 'only' ? html`${r.groups.map((g) => chip('grp', html`${icon('group')}${gName(g)}`, 'r-g-del', `data-v="${g}"`))}
          ${r.devices.map((x) => chip('', dName(x), 'r-d-del', `data-v="${x}"`))}
          ${addSel('r-g-add', '+ Group', [...d.groups.map((g) => [g.id, g.name]), ['~', 'Ungrouped']].filter(([v]) => !r.groups.includes(v === '~' ? '' : v)))}
          ${addSel('r-d-add', '+ Device', devs.filter((x) => !r.devices.includes(x.id)).map((x) => [x.id, x.name]))}
          ${r.groups.length || r.devices.length ? '' : html`<span class="c-red small">add a group or device</span>`}` : ''}</div></div>
      <div class="nt-row"><span class="k">Time</span><div class="nt-chips">
        <select data-change="r-timed">${opts([['', 'All day'], ['1', 'Between']], timed ? '1' : '')}</select>
        ${timed ? html`<input type="time" value="${r.from}" data-change="r-from" style="width:120px" aria-label="From"><span class="muted small">and</span><input type="time" value="${r.to}" data-change="r-to" style="width:120px" aria-label="To">` : ''}
        <span class="nt-days">${NT_DAYS.map(([v, l]) => html`<label><input type="checkbox" data-change="r-day" data-v="${v}" ${days.includes(v) ? 'checked' : ''}><span>${l}</span></label>`)}</span></div></div>
      <div class="nt-cap then">Then</div>
      <div class="nt-row"><span class="k">Wait</span><div class="nt-chips">
        <select data-change="r-wait">${opts([...d.waits.map((m) => [String(m), m ? `still down after ${ntMinutes(m)}` : 'Send right away']), ['daily', 'Add to daily report']], r.daily ? 'daily' : String(r.wait))}</select>
        ${r.daily ? (st.repOn ? html`<span class="muted small">Listed in the daily report while still open at ${st.repAt}.</span>` : html`<span class="c-amber small">The daily report is off</span>`) : html`<span class="muted small">Back within the wait: nothing is sent.</span>`}</div></div>
      ${r.daily ? '' : html`<div class="nt-row"><span class="k">Reminders</span><div class="nt-chips">
        <select data-change="r-repeat">${opts(d.repeats.map((m) => [m, m ? `every ${ntMinutes(m)}` : 'Off']), r.repeat)}</select>
        ${r.repeat ? html`<span class="muted small">at most</span><select data-change="r-repeat-max">${opts(Array.from({ length: d.limits.repeat_max }, (_, j) => [j + 1, `${j + 1}×`]), r.repeat_max || 5)}</select>` : ''}
        <label class="minisw" style="width:auto;margin-left:10px"><input type="checkbox" data-change="r-recover" ${r.recover ? 'checked' : ''}><span class="track"></span><span class="on">Send recovery</span><span class="off">No recovery</span></label></div></div>`}
      <div class="nt-row"><span class="k">Send to</span><div class="nt-chips">
        ${r.send.map((s) => chip('ep', tById(s.target), 'r-send-del', `data-v="${s.target}"`,
          html` <select data-change="r-prio" data-v="${s.target}" aria-label="Priority">${opts(NOTIFY_PRIO, s.prio)}</select>`))}
        ${addSel('r-send-add', '+ Endpoint', d.targets.filter((t) => !r.send.some((s) => s.target === t.id)).map((t) => [t.id, tName(t)]))}
        ${r.send.length ? '' : html`<span class="c-red small">add an endpoint</span>`}</div></div>
      <div class="nt-row"><span class="k">Next</span><div><select data-change="r-stop">${opts([['1', 'Stop here'], ['', 'Continue with the next rule']], r.stop ? '1' : '')}</select></div></div>
    </div>`;
  }
  function renderRules() {
    const box = $('#nt-rules');
    if (!box) return;
    setHTML(box, html`${st.rules.length ? st.rules.map(ruleCard) : html`<div class="panel empty">No rules yet: nothing is sent. Add a rule, or drag an event or endpoint onto the button below.</div>`}`);
    const full = st.rules.length >= st.d.limits.rules;
    $('#nt-add').disabled = full;
    tryDevices();
  }
  function tryDevices() {
    const box = $('#nt-try-pick');
    if (!box || box.firstChild) return;
    const KIND = { agent: 'agent', local: 'agentless', virtual: 'virtual device' }, group = (id) => st.d.groups.find((g) => g.id === id)?.name;
    setHTML(box, pick('trydev', st.d.devices.map((x) => ({ v: x.id, label: x.name, sub: [group(x.group), KIND[x.kind]].filter(Boolean).join(' · ') })), '', { change: 'try-dev', ph: 'Search name or group…' }));
    tryEvents();
  }
  const tryDev = () => $('#nt-try-pick input[type=hidden]')?.value || '';
  function tryEvents() {
    const dev = st.d.devices.find((x) => x.id === tryDev()), sel = $('#nt-try-ev');
    if (!sel) return;
    const cur = sel.value;
    setHTML(sel, html`${st.d.events.filter((e) => dev && e.kinds.includes(dev.kind)).map((e) => html`<option value="${e.key}" ${e.key === cur ? 'selected' : ''}>${e.title}</option>`)}`);
  }
  const newRule = () => ({ name: `Rule ${st.rules.length + 1}`, on: true, events: [], min_sev: 1, groups: [], devices: [], from: '', to: '', days: [],
    recover: true, wait: 0, repeat: 0, repeat_max: 5, send: [], stop: false });
  const ruleOf = (t) => st.rules[+t.closest('.nt-rule').dataset.i];
  const edit = (fn, again = true) => (t) => { fn(ruleOf(t), t); dirty(); if (again) renderRules(); };
  const cleanRules = () => st.rules.map((x) => {
    const { _scope, ...r } = x;
    if (scopeOf(x) === 'only' && !r.groups.length && !r.devices.length) throw new Error(`Rule ${r.name}: add a group or device, or choose All devices`);
    return r;
  });
  const cleanQuiet = () => st.quiet.map((q) => {
    if (!q.days.length) throw new Error('Every quiet-hours schedule needs at least one day');
    return { days: q.days, from: q.from, to: q.to };
  });
  const quietOn = (q, day, m) => {
    const on = (d) => q.days.includes((d + 7) % 7);
    if (!q.from) return on(day);
    const [f, t] = [q.from, q.to].map((v) => +v.slice(0, 2) * 60 + +v.slice(3));
    return f < t ? on(day) && m >= f && m < t : (on(day) && m >= f) || (on(day - 1) && m < t);
  };
  function weekBar() {
    const box = $('#nt-week');
    if (!box) return;
    const on = $('#nt form')?.quiet?.checked;
    const rows = NT_DAYS.map(([d, l]) => html`<div class="nt-wk-day">${l}</div><div class="nt-wk-bar">${Array.from({ length: 48 }, (_, i) => {
      const q = on && st.quiet.some((x) => x.days.length && quietOn(x, d, i * 30));
      return html`<span class="${q ? 'q' : ''}"></span>`;
    })}</div>`);
    setHTML(box, html`<div class="nt-week">${rows}<div></div><div class="nt-wk-scale"><span>00</span><span>06</span><span>12</span><span>18</span><span>24</span></div></div>`);
  }
  function renderQuiet() {
    const box = $('#nt-quiet');
    if (!box) return;
    setHTML(box, html`${st.quiet.map((q, i) => html`<div class="nt-qrow" data-q="${i}">
        <span class="nt-days">${NT_DAYS.map(([v, l]) => html`<label><input type="checkbox" data-change="q-day" data-v="${v}" ${q.days.includes(v) ? 'checked' : ''}><span>${l}</span></label>`)}</span>
        <select data-change="q-timed" aria-label="When">${opts([['', 'All day'], ['1', 'Between']], q.from ? '1' : '')}</select>
        ${q.from ? html`<span class="row" style="gap:6px;flex-wrap:nowrap;align-items:center"><input type="time" value="${q.from}" data-change="q-from" style="width:120px" aria-label="From"><span class="muted small">and</span><input type="time" value="${q.to}" data-change="q-to" style="width:120px" aria-label="To"></span>` : ''}
        <button type="button" class="btn ghost sm iconbtn" data-act="q-del" title="Remove schedule">${icon('trash')}</button></div>`)}
      ${st.quiet.length ? '' : html`<div class="dim small">No schedules: no quiet hours on any day.</div>`}
      ${st.quiet.length < 7 ? html`<div><button type="button" class="btn sm" data-act="q-add">${icon('plus')} Add schedule</button></div>` : ''}`);
    weekBar();
  }
  const qOf = (t) => st.quiet[+t.closest('.nt-qrow').dataset.q];
  const qedit = (fn, again = true) => (t) => { fn(qOf(t), t); dirty(); if (again) renderQuiet(); else weekBar(); };
  function dropOn(r, kind, v) {
    if (kind === 'ev' && !r.events.includes(v)) r.events.push(v);
    if (kind === 'ep' && !r.send.some((s) => s.target === v)) r.send.push({ target: v, prio: 3 });
  }
  function renderTry() {
    const box = $('#nt-try-out'), x = st.tried;
    if (!box) return;
    if (!x) { setHTML(box, ''); return; }
    if (x.error) { setHTML(box, html`<div class="c-red small">${x.error}</div>`); return; }
    setHTML(box, html`<div class="small" style="margin-top:8px">${NOTIFY_EVENT[x.event]} with severity <b>${SEV_NAMES[x.sev]}</b>:</div>
      <ol class="nt-steps">${x.steps.map((s) => html`<li class="${s.match ? 'c-green' : 'dim'}">${s.match ? icon('check') : '×'} ${s.name}${s.why ? html` <span class="muted">— ${s.why}</span>` : ''}</li>`)}</ol>
      <div class="small">${x.sends.length ? html`Sends to ${x.sends.map((s, i) => html`${i ? ', ' : ''}<b>${tById(s.target)}</b> (${NOTIFY_PRIO.find(([v]) => v === s.prio)?.[1]}${s.daily ? ', in the daily report' : s.wait ? `, after ${ntMinutes(s.wait)}` : ''}${s.on ? '' : ', but it is off'})`)}.` : 'Nothing is sent.'}
        ${x.held ? html` <span class="c-amber">Held until the quiet hours end (quiet: ${x.quiet}).</span>` : ''}</div>`);
  }

  const sevOwn = (l) => (l?.length ? html`<div class="small">Own level: ${l.slice(0, 3).map((x, i) => html`${i ? ', ' : ''}${x.group ? 'group ' : ''}${x.name} (${SEV_NAMES[x.sev]})`)}${l.length > 3 ? html` <span title="${l.slice(3).map((x) => `${x.group ? 'group ' : ''}${x.name} (${SEV_NAMES[x.sev]})`).join(', ')}">and ${l.length - 3} more</span>` : ''}</div>` : '');
  const sevList = (d, open) => html`<details class="panel panel-pad sevlist" id="nt-sev" ${open ? 'open' : ''}><summary><h2>Severity</h2><span class="muted small">The level of each event</span></summary>
    <div class="dim small" style="margin:8px 0 4px">A group or a device can have its own level, which goes before this list.</div>
    ${[...d.events].sort((a, b) => b.std - a.std).map((e) => html`<div class="sevline"><div><div>${e.title}</div><div class="dim small">${SEV_WHEN[e.key] || ''}</div>${sevOwn(d.sev_own[e.key])}</div>
      <select name="sev-${e.key}" aria-label="Severity of ${e.title}">${SEV_NAMES.slice(1).map((n, i) => html`<option value="${i + 1}" ${i + 1 === e.sev ? 'selected' : ''}>${n}${i + 1 === e.std ? ' (default)' : ''}</option>`)}</select></div>`)}</details>`;
  const sevBody = (f) => Object.fromEntries(st.d.events.map((e) => [e.key, +f[`sev-${e.key}`].value]));

  function build() {
    const d = st.d, sevOpen = !!$('#nt-sev')?.open;
    st.rules = structuredClone(d.rules).map((r) => ({ ...r, groups: r.groups || [], devices: r.devices || [], days: r.days || [], from: r.from || '', to: r.to || '', send: r.send || [] }));
    st.repOn = d.report;
    st.repAt = d.report_at;
    st.quiet = structuredClone(d.quiet_sched).map((q) => ({ days: q.days || [], from: q.from || '', to: q.to || '' }));
    setHTML($('#nt'), html`<form class="form" data-submit="save"><div class="stack">
      <div><div class="nt-tabs" id="nt-top" role="tablist" style="--n:${PANES.length};--i:0"><span class="nt-slider"></span>
        ${PANES.map(([id, l]) => html`<button type="button" class="nt-tab" role="tab" data-act="nt-pane" data-id="${id}">${l}</button>`)}</div></div>

      <div class="nt-pane stack" data-pane="endpoints">
        <div class="row" style="gap:10px;align-items:center;flex-wrap:wrap"><div class="nt-tabs" id="nt-tabs" role="tablist" style="--n:${d.targets.length};--i:0"><span class="nt-slider"></span>
          ${d.targets.map((t) => html`<button type="button" class="nt-tab" role="tab" data-act="nt-tab" data-id="${t.id}"><span class="nt-dot"></span>${tName(t)}</button>`)}</div>
          ${d.targets.filter((t) => t.type === 'webhook').length < 5 ? html`<button type="button" class="btn sm" data-act="wh-add" title="Add a webhook endpoint (at most 5)">${icon('plus')} Webhook</button>` : ''}</div>
        ${d.targets.map((t) => (t.type === 'pushover' ? pushoverPanel(t) : t.type === 'log' ? logPanel(t) : t.type === 'receiver' ? receiverPanel(t) : t.type === 'webhook' ? webhookPanel(t) : ntfyPanel(t)))}
      </div>

      <div class="nt-pane stack" data-pane="router">
        <div class="panel panel-pad">
          <div class="nt-palette"><span class="muted small nt-pl">Events</span><span class="nt-pchips">${d.events.map((e) => html`<span class="nt-chip ev" draggable="true" data-drag="ev" data-v="${e.key}" title="Drag onto a rule">${icon('grip')}${e.title}</span>`)}</span></div>
          <div class="nt-palette" style="margin-top:6px"><span class="muted small nt-pl">Endpoints</span><span class="nt-pchips">${d.targets.map((t) => html`<span class="nt-chip ep" draggable="true" data-drag="ep" data-v="${t.id}" title="Drag onto a rule">${icon('grip')}${tName(t)}${t.on ? '' : html` <span class="dim">(off)</span>`}</span>`)}</span></div>
          <div class="dim small" style="margin-top:6px"><b>One outage, one message.</b> When something goes down, you get one message about it and how many other devices are affected. An event goes down the rules from top to bottom. Every rule that takes it sends to its endpoints, until a rule says Stop here. Devices in maintenance send nothing.</div>
        </div>
        ${sevList(d, sevOpen)}
        <div id="nt-rules" class="stack"></div>
        <div><button type="button" class="btn nt-drop" id="nt-add" data-act="r-add">${icon('plus')} Add rule</button></div>
        <div class="panel panel-pad">
          <h2 style="margin:0 0 6px">Try it</h2>
          <div class="row" style="gap:8px;align-items:center;flex-wrap:wrap">
            <div id="nt-try-pick" style="width:260px;max-width:100%"></div>
            <select id="nt-try-ev" aria-label="Event"></select>
            <select id="nt-try-day" aria-label="Day">${opts(NT_DAYS, new Date().getDay())}</select>
            <input type="time" id="nt-try-time" value="${new Date().toTimeString().slice(0, 5)}" style="width:120px" aria-label="Time">
            <button type="button" class="btn" data-act="r-try">${icon('play')} Try</button></div>
          <div class="dim small" style="margin-top:4px">Shows what the rules above would do when this event happens on this device at that time, with your changes, before you save. Nothing is sent.</div>
          <div id="nt-try-out"></div>
        </div>
      </div>

      <div class="nt-pane stack" data-pane="options">
        <div class="panel panel-pad">
          <h2 style="margin:0 0 8px">Quiet hours</h2>
          <label class="checkrow"><input type="checkbox" name="quiet" data-change="q-on" ${d.quiet ? 'checked' : ''}> Hold messages in the quiet hours</label>
          <div id="nt-quiet" class="stack" style="gap:8px;margin-top:6px"></div>
          <div id="nt-week" style="margin-top:10px"></div>
          <div class="dim small">The last step after the router: messages in quiet hours wait and are sent when the quiet hours end. What has recovered by then is not sent at all. A time window past midnight belongs to the day it starts on. Schedules may overlap: quiet always wins.</div>
          <label class="checkrow" style="margin-top:8px"><input type="checkbox" name="quiet_emergency" ${d.quiet_all ? '' : 'checked'}> Emergency ignores the quiet hours</label>
        </div>
        <div class="panel panel-pad">
          <div class="row" style="justify-content:space-between;align-items:center;margin-bottom:8px"><h2 style="margin:0">Daily report</h2>
            <label class="minisw" style="width:auto"><input type="checkbox" name="report" data-change="rep-on" ${d.report ? 'checked' : ''}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label></div>
          <div class="row" style="gap:10px;align-items:center;flex-wrap:wrap">
            <span class="muted small">Sent at</span><select name="report_at" data-change="rep-at" aria-label="Report time">${opts(Array.from({ length: 48 }, (_, j) => { const t = `${String(j >> 1).padStart(2, '0')}:${j & 1 ? '30' : '00'}`; return [t, t]; }), d.report_at)}</select>
            <span class="muted small">on</span><span class="nt-days" id="nt-rep-days">${NT_DAYS.map(([v, l]) => html`<label><input type="checkbox" name="report_day" value="${v}" ${!d.report_days?.length || d.report_days.includes(v) ? 'checked' : ''}><span>${l}</span></label>`)}</span></div>
          <label class="checkrow" style="margin-top:8px"><input type="checkbox" name="report_empty" ${d.report_silent ? '' : 'checked'}> Send "Nothing to report" when nothing is open</label>
          <div class="dim small">One message per endpoint at priority Low, with what the rules set to "Add to daily report" take and is still open at that moment, whenever it started. What is solved by then is not listed. Quiet hours apply.</div>
        </div>
        <div class="panel panel-pad">
          <h2 style="margin:0 0 8px">Limit</h2>
          <div class="field">Per device and endpoint at most<div class="row" style="gap:8px;align-items:center">
            <input type="number" name="throttle_n" value="${d.throttle_n}" min="1" max="${d.limits.throttle_n}" step="1" required style="width:80px"><span class="muted">messages in</span>
            <input type="number" name="throttle_min" value="${d.throttle_min}" min="1" max="${d.limits.throttle_min}" step="1" required style="width:90px"><span class="muted">minutes</span></div></div>
          <div class="dim small">For a device that keeps going down and up. Further messages wait; when there is room again, one message says how things stand.</div>
        </div>
        <div class="panel panel-pad">
          <h2 style="margin:0 0 8px">Link</h2>
          <label class="field">Public address of Coremon<input type="text" name="public_url" value="${d.public_url || ''}" placeholder="https://coremon.example.org" spellcheck="false" autocomplete="off" style="max-width:420px"></label>
          <label class="checkrow"><input type="checkbox" name="link" ${d.no_link ? '' : 'checked'}> Messages link to the device in Coremon</label>
          <div class="dim small">The address your phone can open Coremon on. Without one, or with this off, no message has a link; each endpoint can also leave it out.</div>
        </div>
        <div class="dim small">Times are in the time zone of Settings › General: ${d.tz} (${zoneAbbr()}).</div>
      </div>
      <div><button class="btn primary">Save</button></div>
    </div></form>`);
    showPane(st.pane);
    showTab(st.tab && target(st.tab) ? st.tab : d.targets[0].id); // a save keeps the tab; a visit opens the first
    statusAll();
    renderRules();
    renderQuiet();
    renderTry();
  }
  const val = (id, name) => fld(id, name)?.value ?? '';
  const whHeaders = (id) => [...document.querySelectorAll(`.wh-h[data-id="${id}"]`)].map((r) => ({ name: r.querySelector('[data-k=n]').value.trim(), value: r.querySelector('[data-k=v]').value }))
    .filter((h) => h.name || h.value);
  const targetBody = (id) => (id === 'log' ? { id, on: fld(id, 'on').checked } : id === 'receiver' ? { id, on: fld(id, 'on').checked } : target(id)?.type === 'webhook'
    ? { id, on: fld(id, 'on').checked, no_link: !fld(id, 'link').checked, name: val(id, 'name').trim(), url: val(id, 'url').trim(), insecure: fld(id, 'insecure').checked,
      headers: whHeaders(id), secret: val(id, 'secret'), secret_clear: !!fld(id, 'secret_clear')?.checked }
    : id === 'pushover'
    ? { id, on: fld(id, 'on').checked, no_link: !fld(id, 'link').checked, app_token: val(id, 'app_token').trim(), user_key: val(id, 'user_key').trim(), devices: val(id, 'devices').trim() }
    : { id, on: fld(id, 'on').checked, no_link: !fld(id, 'link').checked, server: val(id, 'server').trim(), topic: val(id, 'topic').trim(), auth: val(id, 'auth'),
      token: val(id, 'token'), user: val(id, 'user').trim(), password: val(id, 'password') });
  function dragging(el) {
    let src = null;
    el.addEventListener('dragstart', (e) => {
      const g = e.target.closest?.('[data-drag]');
      if (!g) return;
      src = { kind: g.dataset.drag, v: g.dataset.v, i: +g.dataset.i };
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', g.dataset.drag);
      if (src.kind === 'rule') e.dataTransfer.setDragImage(g.closest('.nt-rule'), 20, 20);
    });
    const zone = (e) => e.target.closest?.('.nt-rule, .nt-drop');
    el.addEventListener('dragover', (e) => {
      const z = src && zone(e);
      if (!z || (src.kind === 'rule' && !z.classList.contains('nt-rule'))) return;
      e.preventDefault();
      document.querySelectorAll('#nt .drop').forEach((x) => x !== z && x.classList.remove('drop'));
      z.classList.add('drop');
    });
    el.addEventListener('dragleave', (e) => { const z = zone(e); if (z && !z.contains(e.relatedTarget)) z.classList.remove('drop'); });
    el.addEventListener('dragend', () => { src = null; document.querySelectorAll('#nt .drop').forEach((x) => x.classList.remove('drop')); });
    el.addEventListener('drop', (e) => {
      const z = src && zone(e);
      if (!z) return;
      e.preventDefault();
      const s = src;
      src = null;
      if (z.classList.contains('nt-drop')) {
        if (st.rules.length >= st.d.limits.rules) return;
        const r = newRule();
        if (s.kind === 'ev') r.events = [s.v];
        dropOn(r, s.kind, s.v);
        st.rules.push(r);
      } else {
        const to = +z.dataset.i;
        if (s.kind === 'rule') {
          const [r] = st.rules.splice(s.i, 1);
          st.rules.splice(to, 0, r);
        } else dropOn(st.rules[to], s.kind, s.v);
      }
      dirty();
      renderRules();
    });
  }
  return {
    interval: 15000,
    mount(el) {
      el.innerHTML = r(html`${settingsTabs('notifications')}<div class="page-head"><div><h1>Notifications</h1><div class="sub">Messages when something needs your attention</div></div></div><div id="nt"></div>`);
      dragging(el);
    },
    async refresh() {
      const d = await GET('notify');
      const first = !st.d;
      st.d = d;
      if (first) build();
      else statusAll();
      loadReceivers();
    },
    acts: {
      onoff: (t) => { const l = t.closest('.bigswitch'); l.classList.toggle('on', t.checked); l.querySelector('.state').textContent = t.checked ? 'On' : 'Off'; t.closest('.nt-target')?.classList.toggle('is-on', t.checked); status(t.dataset.id); dot(t.dataset.id); },
      'nt-tab': (b) => showTab(b.dataset.id),
      'nt-pane': (b) => showPane(b.dataset.id),
      auth: (t) => setHTML($('#nt-auth'), authFields(t.value, target('ntfy'))),
      'gen-topic': () => { fld('ntfy', 'topic').value = randTopic(); dirty(); },
      'r-add': () => { st.rules.push(newRule()); dirty(); renderRules(); },
      'r-del': edit((r) => { st.rules.splice(st.rules.indexOf(r), 1); }),
      'r-move': edit((r, t) => { const i = st.rules.indexOf(r), j = i + +t.dataset.dir; if (j >= 0 && j < st.rules.length) [st.rules[i], st.rules[j]] = [st.rules[j], st.rules[i]]; }),
      'r-name': edit((r, t) => { r.name = t.value.trim(); }, false),
      'r-on': edit((r, t) => { r.on = t.checked; t.closest('.nt-rule').classList.toggle('is-on', t.checked); }, false),
      'r-ev-add': edit((r, t) => { if (t.value) r.events.push(t.value); }),
      'r-ev-del': edit((r, t) => { r.events = r.events.filter((e) => e !== t.dataset.v); }),
      'r-sev': edit((r, t) => { r.min_sev = +t.value; }, false),
      'r-scope': edit((r, t) => { r._scope = t.value; if (t.value === 'all') { r.groups = []; r.devices = []; } }),
      'try-dev': () => tryEvents(),
      'q-on': () => weekBar(),
      'wh-hrow': (b) => {
        const box = $(`#wh-hs-${b.dataset.id}`);
        if (box.querySelectorAll('.wh-h').length < 5) box.insertAdjacentHTML('beforeend', r(whRow(b.dataset.id)));
        if (box.querySelectorAll('.wh-h').length >= 5) b.remove();
      },
      'rc-code': async () => { st.rc = { ...st.rc, ...(await POST('receivers/code', {})) }; renderReceivers(); },
      'rc-cancel': async () => { await POST('receivers/code/cancel', {}); st.rc = { ...st.rc, code: '', code_until: 0 }; renderReceivers(); },
      'rc-del': async (b) => {
        if (!(await confirmBox(`Remove the Receiver on ${b.dataset.name}?`, 'It is disconnected at once and has to be paired again to receive messages.', { okText: 'Remove', danger: true }))) return;
        await POST('receivers/remove', { id: b.dataset.id });
        loadReceivers();
      },
      'wh-add': async () => {
        if (pageDirty()) { toast('Save your changes first', '', true); return; }
        const res = await POST('notify/webhook', {});
        st.tab = res.id;
        st.d = null;
        view.refresh();
      },
      'wh-del': async (b) => {
        if (pageDirty()) { toast('Save or undo your changes first', '', true); return; }
        const id = b.dataset.id, used = st.d.rules.filter((x) => x.send.some((s) => s.target === id)).map((x) => x.name);
        if (!(await confirmBox(`Delete ${tById(id)}?`, used.length ? `It is removed from the rules ${used.join(', ')}. Messages still waiting for it are dropped.` : 'Messages still waiting for it are dropped.', { okText: 'Delete', danger: true }))) return;
        await POST('notify/webhook/delete', { id });
        st.tab = null;
        st.d = null;
        view.refresh();
      },
      'rep-on': (t) => { st.repOn = t.checked; renderRules(); },
      'rep-at': (t) => { st.repAt = t.value; renderRules(); },
      'q-add': () => { st.quiet.push({ days: [1, 2, 3, 4, 5], from: '22:00', to: '07:00' }); dirty(); renderQuiet(); },
      'q-del': qedit((q) => { st.quiet.splice(st.quiet.indexOf(q), 1); }),
      'q-day': qedit((q, t) => { const v = +t.dataset.v; q.days = t.checked ? [...q.days, v] : q.days.filter((x) => x !== v); }, false),
      'q-timed': qedit((q, t) => { [q.from, q.to] = t.value ? ['22:00', '07:00'] : ['', '']; }),
      'q-from': qedit((q, t) => { q.from = t.value; }, false),
      'q-to': qedit((q, t) => { q.to = t.value; }, false),
      'r-g-add': edit((r, t) => { if (t.value) r.groups.push(t.value === '~' ? '' : t.value); }),
      'r-g-del': edit((r, t) => { r.groups = r.groups.filter((g) => g !== t.dataset.v); }),
      'r-d-add': edit((r, t) => { if (t.value) r.devices.push(t.value); }),
      'r-d-del': edit((r, t) => { r.devices = r.devices.filter((x) => x !== t.dataset.v); }),
      'r-timed': edit((r, t) => { [r.from, r.to] = t.value ? ['22:00', '07:00'] : ['', '']; }),
      'r-from': edit((r, t) => { r.from = t.value; }, false),
      'r-to': edit((r, t) => { r.to = t.value; }, false),
      'r-day': edit((r, t) => {
        const all = NT_DAYS.map(([v]) => v), cur = r.days.length ? r.days : all, v = +t.dataset.v;
        const next = t.checked ? [...cur, v] : cur.filter((x) => x !== v);
        r.days = next.length === 7 ? [] : next;
        if (!next.length) { t.checked = true; r.days = [v]; }
      }, false),
      'r-wait': edit((r, t) => { r.daily = t.value === 'daily'; r.wait = r.daily ? 0 : +t.value; }),
      'r-repeat': edit((r, t) => { r.repeat = +t.value; }),
      'r-repeat-max': edit((r, t) => { r.repeat_max = +t.value; }, false),
      'r-recover': edit((r, t) => { r.recover = t.checked; }, false),
      'r-send-add': edit((r, t) => { if (t.value) r.send.push({ target: t.value, prio: 3 }); }),
      'r-send-del': edit((r, t) => { r.send = r.send.filter((s) => s.target !== t.dataset.v); }),
      'r-prio': edit((r, t) => { const s = r.send.find((x) => x.target === t.dataset.v); if (s) s.prio = +t.value; }, false),
      'r-stop': edit((r, t) => { r.stop = !!t.value; }, false),
      'r-try': async () => {
        const f = form();
        try {
          st.tried = await POST('notify/try', { rules: cleanRules(), dev: tryDev(), event: $('#nt-try-ev').value, day: +$('#nt-try-day').value, time: $('#nt-try-time').value,
            quiet: f.quiet.checked, quiet_sched: cleanQuiet(), quiet_all: !f.quiet_emergency.checked, sev: sevBody(f) });
        } catch (e) {
          st.tried = { error: e.message };
        }
        renderTry();
      },
      test: async (b) => {
        const id = b.dataset.id;
        b.disabled = true;
        try {
          st.test[id] = await POST('notify/test', targetBody(id));
        } catch (e) {
          st.test[id] = { ok: false, error: e.message };
        } finally {
          b.disabled = false;
        }
        status(id);
        dot(id);
      },
      save: async (f) => {
        if (!f.querySelector('[name=report_day]:checked')) throw new Error('Daily report: choose at least one day');
        const res = await POST('notify', {
          targets: st.d.targets.map((t) => targetBody(t.id)), rules: cleanRules(), no_link: !f.link.checked, public_url: f.public_url.value.trim(),
          quiet: f.quiet.checked, quiet_sched: cleanQuiet(), quiet_all: !f.quiet_emergency.checked,
          report: f.report.checked, report_at: f.report_at.value, report_silent: !f.report_empty.checked,
          report_days: [...f.querySelectorAll('[name=report_day]:checked')].map((x) => +x.value),
          throttle_n: +f.throttle_n.value, throttle_min: +f.throttle_min.value, sev: sevBody(f),
        });
        const on = st.d.targets.filter((t) => fld(t.id, 'on').checked).map((t) => tName(t));
        if (res.warning) toast(res.warning, '', true);
        else toast(on.length ? `Saved — on: ${on.join(' and ')}` : 'Saved — notifications are off', 'ok');
        st.d = null;
        view.refresh();
      },
    },
  };
}

const NL_STATUS = { sent: ['ok', 'sent'], delayed: ['upd', 'sent late'], failed: ['sec', 'failed'], dropped: ['sec', 'given up'], quiet: ['mute', 'quiet hours'], held: ['mute', 'held back'], logged: ['ok', 'logged'] };
const nlStatus = (s) => NL_STATUS[s] || ['mute', s === 'unrouted' ? 'no rule' : s];
function NotifyLog() {
  const target = (d, id) => d.targets.find((t) => t.id === id)?.name || NOTIFIER[id] || '';
  const v = logView({
    tab: 'notifications', title: 'Notifications', sub: 'The last 1000 messages: sent, held back or failed', ph: 'Search the messages…', path: 'notify/log',
    selects: [
      ['status', 'All statuses', () => Object.entries(NL_STATUS).map(([k, [, n]]) => [k, n[0].toUpperCase() + n.slice(1)])],
      ['event', 'All events', () => Object.entries(NOTIFY_EVENT)],
      ['target', 'All endpoints', (d) => d.targets.map((t) => [t.id, t.name])],
      ['dev', 'All devices', (d) => namesSorted(d.names)],
      ['days', 'All dates', () => [...LOG_PERIODS]],
    ],
    note: (d) => html`${!d.on ? html`<div class="notice grey">Notifications are off.${canChange() ? html` Switch them on under <a href="#/settings/notifications">Settings → Notifications</a>.` : ''}</div>` : ''}
      ${d.waiting ? html`<div class="notice">${d.waiting} message${d.waiting === 1 ? '' : 's'} waiting to be sent.</div>` : ''}`,
    table: (d) => html`<table class="tbl logtbl"><thead><tr><th>Time</th><th>Status</th><th>Endpoint</th><th>Event</th><th>Rule</th><th>Message</th><th>Detail</th></tr></thead><tbody>
      ${d.entries.map((x, i) => { const [cls, txt] = nlStatus(x.status); return html`<tr class="clickable" data-act="nl-open" data-i="${i}" title="Show the whole message"><td class="muted mono small nowrap">${fmtDate(x.at, true)}</td><td><span class="badge ${cls} xs">${txt}</span></td>
        <td class="small">${target(d, x.target) || html`<span class="dim">${x.target ? 'deleted' : x.status === 'held' ? 'none' : 'all'}</span>`}</td><td class="small">${NOTIFY_EVENT[x.event] || x.event}</td><td class="small">${x.rule || ''}</td><td class="full">${x.title}</td><td class="muted small full">${x.error || ''}</td></tr>`; })}</tbody></table>`,
    acts: {
      'nl-open': (t) => {
        const d = v.st.d;
        const x = d?.entries[+t.dataset.i];
        if (!x) return;
        const [cls, txt] = nlStatus(x.status);
        openModal(html`<h2 style="margin:0 0 4px">${x.title}</h2>
          <div class="row small muted" style="gap:10px;flex-wrap:wrap;margin-bottom:10px"><span>${fmtDate(x.at, true)}</span><span class="badge ${cls} xs">${txt}</span>
            <span>${target(d, x.target) || (x.target ? 'deleted endpoint' : x.status === 'held' ? 'not sent' : 'all endpoints')}</span><span>${NOTIFY_EVENT[x.event] || x.event}</span>${x.rule ? html`<span>rule ${x.rule}</span>` : ''}</div>
          ${x.body ? html`<div class="nl-body">${x.body}</div>` : html`<div class="dim small">No message text stored for this entry.</div>`}
          ${x.error ? html`<div class="small c-amber" style="margin-top:8px">${x.error}</div>` : ''}
          <div class="actions"><button class="btn ghost" data-act="close" autofocus>Close</button></div>`, { acts: { close: () => closeModal() } });
      },
    },
  });
  return v;
}

// Work in progress goes here. Click the version number 5 times to show it
// (admins only, gone again after signing in).
// Wrap new stuff in: if (experimentsOn()) { ... }
const EXP_KEY = 'coremon.experiments';
let expMem = false;
const experimentsOn = () => {
  if (!canChange()) return false;
  try { return sessionStorage.getItem(EXP_KEY) === '1'; } catch { return expMem; }
};
function setExperiments(on) {
  expMem = on;
  try { if (on) sessionStorage.setItem(EXP_KEY, '1'); else sessionStorage.removeItem(EXP_KEY); } catch {}
}
let verClicks = [];
function versionClick() {
  if (!canChange()) return;
  const t = Date.now();
  verClicks = [...verClicks.filter((x) => t - x < 3000), t];
  if (verClicks.length < 5) return;
  verClicks = [];
  const on = !experimentsOn();
  setExperiments(on);
  toast(`Experimental features are ${on ? 'on' : 'off'}`, 'ok');
  if (pageDirty()) renderNav(); else route();
}

// ---- Reporting ----
const dmy = (s) => (s ? s.split('-').reverse().join('-') : '');
const upPct = (x) => (x.up + x.down > 0 ? (100 * x.up) / (x.up + x.down) : null);
const onPct = (x) => (x.on + x.off > 0 ? (100 * x.on) / (x.on + x.off) : null);
const onText = (x) => { const p = onPct(x); return `On ${p > 0 && p < 1 ? '<1' : p < 100 ? Math.min(99, Math.round(p)) : 100}%`; };
// Never rounds a device that was down up to 100%.
const rpPct = (p) => (p === null ? '—' : p === 100 ? '100%' : `${Math.min(p, 99.99).toFixed(2)}%`);
// Small columns, one per day (or per few days in a long period).
function dayCols(days, val, text, label) {
  const per = Math.ceil(days.length / 45), cols = [];
  for (let i = 0; i < days.length; i += per) {
    const g = days.slice(i, i + per);
    cols.push({ v: g.reduce((a, x) => a + val(x), 0), from: g[0].day, to: g[g.length - 1].day });
  }
  const top = Math.max(...cols.map((c) => c.v), 0);
  return html`<div class="rp-cols" role="img" aria-label="${label}">${cols.map((c) => html`<span title="${dmy(c.from)}${c.to !== c.from ? ` – ${dmy(c.to)}` : ''}: ${text(c.v)}"><i style="height:${top > 0 && c.v > 0 ? Math.max(6, (c.v / top) * 100).toFixed(1) : 0}%"></i></span>`)}</div>`;
}
const PERIODS = [['last7', 'Last 7 days'], ['last30', 'Last 30 days'], ['week', 'This week'], ['lastweek', 'Last week'], ['month', 'This month'], ['lastmonth', 'Last month'], ['custom', 'Custom…']];
const periodQuery = (st) => (st.period === 'custom' ? `from=${st.from}&to=${st.to}` : `period=${st.period}`);
const periodHTML = (st) => html`<select name="period" aria-label="Period" data-change="rp-period">${PERIODS.map(([k, l]) => html`<option value="${k}" ${k === st.period ? 'selected' : ''}>${l}</option>`)}</select>
  ${st.period === 'custom' ? html`<input type="date" name="from" aria-label="From" value="${st.from}" data-change="rp-date"><span class="muted">to</span><input type="date" name="to" aria-label="To" value="${st.to}" data-change="rp-date">` : ''}`;
// The parts every report shares: the period, its dates in the head, loading.
function reportPage(tab, title, path, st, render) {
  const controls = () => setHTML($('#rp-ctl'), periodHTML(st));
  async function load() {
    if (st.period === 'custom' && (!st.from || !st.to)) return;
    const q = periodQuery(st), d = await GET(`reports/${path}?${q}`);
    if (q !== periodQuery(st) || !$('#rp-range')) return;
    st.d = d;
    if (st.period !== 'custom') { st.from = d.from; st.to = d.to; }
    $('#rp-range').textContent = `${dmy(d.from)} – ${dmy(d.to)}`;
    render();
  }
  return {
    interval: 60000,
    mount(el) {
      el.innerHTML = r(html`${subTabs('reporting', tab)}<div class="page-head"><div><h1>${title}</h1><div class="sub" id="rp-range"></div></div><span class="spacer"></span><div class="row" id="rp-ctl"></div></div><div id="rp"></div>`);
      controls();
    },
    refresh: load,
    acts: {
      'rp-period': (t) => { st.period = t.value; st.sel = null; controls(); return load(); },
      'rp-date': (t) => { st[t.name] = t.value; st.sel = null; return load(); },
    },
  };
}
function TopLists() {
  const st = { period: 'last7', from: '', to: '', sort: 'name', dir: 1, all: false, d: null };
  const COLS = [
    ['name', 'Device', (x) => x.name.toLowerCase(), 1],
    ['group', 'Group', (x) => (x.group || '').toLowerCase(), 1],
    ['up', 'Uptime', (x) => upPct(x) ?? 101, 1],
    ['outs', 'Outages', (x) => x.outs, -1],
    ['long', 'Longest outage', (x) => x.long, -1],
    ['svc', 'Services up', (x) => upPct({ up: x.svc_up, down: x.svc_down }) ?? 101, 1],
    ['recv', 'Updates received', (x) => (x.agent ? x.recv : -1), -1],
    ['inst', 'Updates installed', (x) => (x.agent ? x.inst : -1), -1],
    ['sec', 'Days with security updates', (x) => (x.agent ? x.sec_days : -1), -1],
    ['boots', 'Reboots', (x) => (x.agent ? x.boots : -1), -1],
    ['jobs', 'Failed jobs', (x) => (x.agent ? x.jobs : -1), -1],
  ];
  const none = html`<span class="dim">—</span>`;
  function ranked(title, sub, rows, val, text, empty) {
    const list = rows.filter((x) => val(x) > 0).sort((a, b) => val(b) - val(a) || a.name.localeCompare(b.name)).slice(0, 5);
    const top = list.length ? val(list[0]) : 0;
    return html`<div class="panel panel-pad"><h2>${title} <span class="muted small">${sub}</span></h2>
      ${list.length ? html`<div class="rp-rank">${list.map((x) => html`<a href="#/device/${x.id}" title="${x.name}: ${text(x)}"><span class="nm">${x.name}</span><span class="v">${text(x)}</span><span class="tr"><i style="width:${Math.max(2, (val(x) / top) * 100).toFixed(1)}%"></i></span></a>`)}</div>` : html`<div class="dim small">${empty}</div>`}</div>`;
  }
  // Devices that can be switched off: how long they were on, no uptime.
  function usage(rows) {
    const list = rows.filter((x) => x.can_be_off && onPct(x) !== null).sort((a, b) => onPct(b) - onPct(a) || a.name.localeCompare(b.name));
    return list.length ? html`<div class="panel panel-pad"><h2>Usage <span class="muted small">devices that can be switched off</span></h2>
      <div class="rp-rank rp-usage">${list.map((x) => html`<a href="#/device/${x.id}" title="${x.name}: on ${dur(x.on)}, off ${dur(x.off)}"><span class="nm">${x.name}</span><span class="v">${onText(x)}</span><span class="tr"><i style="width:${onPct(x).toFixed(1)}%"></i></span></a>`)}</div></div>` : '';
  }
  function table(rows) {
    const col = COLS.find((c) => c[0] === st.sort) || COLS[0];
    const list = [...rows].sort((a, b) => { const x = col[2](a), y = col[2](b); return (x < y ? -1 : x > y ? 1 : 0) * st.dir || a.name.localeCompare(b.name); });
    const th = ([k, t, , first]) => html`<th class="sortable ${st.sort === k ? 'on' : ''} ${k === 'name' || k === 'group' ? '' : 'num'}" data-act="tl-sort" data-k="${k}" data-first="${first}" title="Sort by ${t.toLowerCase()}">${t}${st.sort === k ? (st.dir > 0 ? ' ▲' : ' ▼') : ''}</th>`;
    const n = (x, v) => (x.agent && x.has_data ? String(v) : none);
    return html`<div class="panel rp-table"><table class="tbl"><thead><tr>${COLS.map(th)}</tr></thead><tbody>
      ${list.map((x) => html`<tr><td><a href="#/device/${x.id}"><b>${x.name}</b></a></td><td class="muted small">${x.group || html`<span class="dim">Ungrouped</span>`}</td>
        <td class="num">${x.can_be_off ? (onPct(x) === null ? none : html`<span class="muted nowrap" title="On for ${dur(x.on)}, off for ${dur(x.off)}">${onText(x)}</span>`) : rpPct(upPct(x))}</td><td class="num">${upPct(x) === null ? none : String(x.outs)}</td><td class="num">${x.long ? dur(x.long) : none}</td><td class="num">${rpPct(upPct({ up: x.svc_up, down: x.svc_down }))}</td>
        <td class="num">${n(x, x.recv)}</td><td class="num">${n(x, x.inst)}</td><td class="num">${n(x, x.sec_days)}</td><td class="num">${n(x, x.boots)}</td><td class="num">${n(x, x.jobs)}</td></tr>`)}</tbody></table></div>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    if (!d.rows.length) { setHTML($('#rp'), html`<div class="panel empty">No devices yet.</div>`); return; }
    const sum = (k) => d.rows.reduce((a, x) => a + x[k], 0);
    const total = upPct({ up: sum('up'), down: sum('down') });
    const tile = (cls, label, value, note, cols) => html`<div class="panel stat ${cls}"><div class="label">${label}</div><div class="value">${value}</div><div class="statnote">${note}</div>${cols}</div>`;
    setHTML($('#rp'), html`
      <div class="stats rp-stats">
        ${tile('c-cyan', 'Updates installed', sum('inst'), `${sum('recv')} received`, dayCols(d.days, (x) => x.inst, (v) => nOf(v, 'update') + ' installed', 'Updates installed per day'))}
        ${tile('c-cyan', 'Reboots', sum('boots'), `on ${nOf(d.rows.filter((x) => x.boots).length, 'device')}`, dayCols(d.days, (x) => x.boots, (v) => nOf(v, 'reboot'), 'Reboots per day'))}
        ${tile('c-cyan', 'Average uptime', rpPct(total), `${sum('down') ? dur(sum('down')) : 'no'} downtime in all`, dayCols(d.days, (x) => x.down, (v) => (v ? dur(v) : 'no') + ' downtime', 'Downtime per day'))}
        ${tile('c-cyan', 'Outages', sum('outs'), `on ${nOf(d.rows.filter((x) => x.outs).length, 'device')}`, dayCols(d.days, (x) => x.outs, (v) => nOf(v, 'outage'), 'Outages per day'))}
      </div>
      <div class="rp-cards">
        ${ranked('Most updates', 'installed', d.rows, (x) => x.inst, (x) => String(x.inst), 'No updates installed in this period.')}
        ${ranked('Most reboots', '', d.rows, (x) => x.boots, (x) => String(x.boots), 'No reboots in this period.')}
        ${ranked('Lowest uptime', 'bar: downtime', d.rows, (x) => { const p = upPct(x); return p === null ? 0 : 100 - p; }, (x) => rpPct(upPct(x)), 'No downtime in this period.')}
        ${ranked('Most outages', '', d.rows, (x) => x.outs, (x) => String(x.outs), 'No outages in this period.')}
        ${usage(d.rows)}
      </div>
      <button class="btn ghost" data-act="tl-all" aria-expanded="${st.all}">${st.all ? 'Hide the table' : `Show all devices (${d.rows.length})`}</button>
      ${st.all ? table(d.rows) : ''}`);
  }
  const page = reportPage('top', 'Top lists', 'top', st, render);
  Object.assign(page.acts, {
    'tl-all': () => { st.all = !st.all; render(); },
    'tl-sort': (t) => {
      const k = t.dataset.k;
      if (st.sort === k) st.dir = -st.dir; else { st.sort = k; st.dir = +t.dataset.first; }
      render();
    },
  });
  return page;
}

function HealthReport() {
  const st = { period: 'last30', from: '', to: '', all: false, sel: null, d: null };
  const WORD = { r: 'needs action', a: 'attention', g: 'healthy', o: 'off', '-': 'no data' }, RANK = { '-': 0, o: 1, g: 2, a: 3, r: 4 };
  const addDays = (s, n) => { const d = new Date(s + 'T00:00:00Z'); d.setUTCDate(d.getUTCDate() + n); return d.toISOString().slice(0, 10); };
  const legend = (off) => html`<div class="rp-legend">${[['g', 'Healthy'], ['a', 'Attention'], ['r', 'Needs action'], ...(off ? [['o', 'Off']] : []), ['-', 'No data']].map(([k, l]) => html`<span><i class="rp-sq ${k === '-' ? 'n' : k}"></i>${l}</span>`)}</div>`;
  function history(d) {
    const bad = d.rows.filter((x) => /[ra]/.test(x.days)), rows = st.all ? d.rows : bad;
    const n = d.rows[0]?.days.length || 0, per = Math.max(1, Math.ceil(n / 62));
    const row = (x) => {
      const cells = [];
      for (let i = 0; i < n; i += per) {
        const part = [...x.days.slice(i, i + per)], k = part.reduce((a, c) => (RANK[c] > RANK[a] ? c : a), '-');
        const from = addDays(d.from, i), to = addDays(d.from, i + part.length - 1), on = st.sel?.id === x.id && st.sel.from === from;
        cells.push(html`<button class="rp-sq ${k === '-' ? 'n' : k} ${on ? 'on' : ''}" data-act="hr-day" data-id="${x.id}" data-from="${from}" data-to="${to}" aria-pressed="${on}" title="${dmy(from)}${to !== from ? ` – ${dmy(to)}` : ''}: ${WORD[k]}" aria-label="${x.name}, ${dmy(from)}: ${WORD[k]}"></button>`);
      }
      return html`<div class="rp-hrow"><a href="#/device/${x.id}" title="${x.name}">${x.name}</a><div class="rp-days">${cells}</div></div>${st.sel?.id === x.id ? why(x) : ''}`;
    };
    return html`<div class="panel panel-pad rp-block"><div class="rp-top"><h2>Health history</h2>${legend(rows.some((x) => x.days.includes('o')))}</div>
      ${rows.length ? html`<div class="rp-hist">${rows.map(row)}</div><div class="rp-hrow rp-axis"><span></span><div><span>${dmy(d.from)}</span><span>${dmy(d.to)}</span></div></div>` : html`<div class="dim small">${d.rows.length ? 'No device had a problem in this period.' : 'No devices yet.'}</div>`}
      ${d.rows.length > bad.length ? html`<button class="btn ghost sm" data-act="hr-all" aria-expanded="${st.all}" style="margin-top:10px">${st.all ? 'Show only devices with a problem' : `Show all devices (${d.rows.length})`}</button>` : ''}</div>`;
  }
  function why(x) {
    const { from, to } = st.sel, days = Object.keys(x.why).filter((k) => k >= from && k <= to).sort().reverse();
    return html`<div class="rp-hrow"><span></span><div class="rp-why">${days.length ? days.map((k) => html`<div><b class="small">${dmy(k)}</b>${x.why[k].map((y) => html`<span class="badge ${y.level === 'red' ? 'sec' : 'upd'}">${y.text}</span>`)}</div>`) : html`<div><b class="small">${dmy(from)}${to !== from ? ` – ${dmy(to)}` : ''}</b><span class="muted small">${((s) => (s.includes('g') ? 'Healthy' : s.includes('o') ? 'Off' : 'No data'))(x.days.slice(Math.round((Date.parse(from) - Date.parse(st.d.from)) / 864e5), Math.round((Date.parse(to) - Date.parse(st.d.from)) / 864e5) + 1))}</span></div>`}</div></div>`;
  }
  function trend(label, list, k) {
    const W = 200, H = 60, v = list.map((x) => x[k]), top = Math.max(...v, 1), cur = v[v.length - 1], was = v[0];
    const x = (i) => (v.length > 1 ? (i / (v.length - 1)) * W : W), y = (n) => H - 2 - (n / top) * (H - 6);
    const pts = v.map((n, i) => `${x(i).toFixed(1)},${y(n).toFixed(1)}`).join(' '), w = W / Math.max(v.length, 1);
    return html`<div class="panel panel-pad"><h2>${label}</h2>
      ${v.length ? html`<div class="rp-now"><b>${cur}</b>${v.length > 1 ? html`<span class="muted small">${was === cur ? 'unchanged' : `was ${was}`}</span>` : ''}</div>
      ${v.length > 1 ? html`<svg class="rp-trend" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${label}: ${was} on ${dmy(list[0].day)}, ${cur} on ${dmy(list[list.length - 1].day)}"><polygon points="0,${H} ${pts} ${W},${H}"/><polyline points="${pts}"/>${v.map((n, i) => html`<rect x="${(i * w).toFixed(2)}" y="0" width="${w.toFixed(2)}" height="${H}"><title>${dmy(list[i].day)}: ${n}</title></rect>`)}</svg>
      <div class="rp-ends"><span>${dmy(list[0].day)}</span><span>${dmy(list[list.length - 1].day)}</span></div>` : html`<div class="dim small">The graph starts tomorrow.</div>`}` : html`<div class="dim small">No data in this period.</div>`}</div>`;
  }
  const forecast = (list) => html`<div class="panel panel-pad rp-block"><h2>Disk forecast</h2>
    ${list.length ? html`<div class="rp-disks">${list.map((x) => html`<div><a href="#/device/${x.id}">${x.name}</a><span class="mono small muted">${x.mount}</span><span class="tr"><i style="width:${Math.min(100, x.last).toFixed(1)}%"></i></span><b>${Math.round(x.last)}%</b><span class="${x.full_in && x.full_in <= 7 ? 'c-red' : x.full_in && x.full_in <= 30 ? 'c-amber' : 'muted'} small">${x.full_in ? `Full in about ${nOf(x.full_in, 'day')}` : x.known ? 'Not filling up' : 'Forecast after a week'}</span></div>`)}</div>`
      : html`<div class="dim small">Add a disk check to a device to see it here.</div>`}</div>`;
  // One point per day: the average as a line, a band up to the day's highest.
  function useGraph(name, kind, u, d) {
    const load = u?.unit === 'per core', label = kind === 'memory' ? 'Memory' : load ? 'Load' : 'CPU', f = (n) => (load ? n.toFixed(2) : `${Math.round(n)}%`);
    if (!u) return html`<div class="rp-use none"></div>`;
    if (!u.days.length) return html`<div class="rp-use"><div class="rp-uh"><span class="muted">${label}</span><span class="dim small">No data in this period</span></div></div>`;
    const W = 300, H = 60, span = Math.max(1, (Date.parse(d.to) - Date.parse(d.from)) / 864e5), w = W / (span + 1);
    const top = load ? Math.max(u.limit, u.max) * 1.1 : 100;
    const x = (k) => (((Date.parse(k) - Date.parse(d.from)) / 864e5 + 0.5) * w).toFixed(1), y = (n) => (H - (Math.min(n, top) / top) * H).toFixed(1);
    // A single day has no line to draw: give it the width of its day.
    const pts = (k, list) => (list.length === 1 ? [-w / 2, w / 2].map((o) => `${(+x(list[0].day) + o).toFixed(1)},${y(list[0][k])}`) : list.map((p) => `${x(p.day)},${y(p[k])}`));
    return html`<div class="rp-use"><div class="rp-uh"><span class="muted">${label}</span><b>${f(u.avg)}</b><span class="muted small">highest ${f(u.max)}</span><span class="spacer"></span><span class="dim small">limit ${f(u.limit)}</span></div>
      <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${name}, ${label.toLowerCase()}: average ${f(u.avg)}, highest ${f(u.max)}, limit ${f(u.limit)}">
        <polygon points="${[...pts('max', u.days), ...pts('avg', u.days).reverse()].join(' ')}"/><polyline points="${pts('avg', u.days).join(' ')}"/><line x1="0" x2="${W}" y1="${y(u.limit)}" y2="${y(u.limit)}"/>
        ${u.days.map((p) => html`<rect x="${(x(p.day) - w / 2).toFixed(1)}" y="0" width="${w.toFixed(1)}" height="${H}"><title>${dmy(p.day)}: average ${f(p.avg)}, highest ${f(p.max)}</title></rect>`)}</svg></div>`;
  }
  const loads = (d) => (d.loads.length ? html`<div class="panel panel-pad rp-block"><div class="rp-top"><h2>Memory and load</h2><div class="rp-legend"><span><i class="rp-k line"></i>Average per day</span><span><i class="rp-k band"></i>Up to the highest</span><span><i class="rp-k lim"></i>Your limit</span><span class="dim">Load is per core</span></div></div>
    <div class="rp-loads">${d.loads.map((x) => html`<div><a href="#/device/${x.id}" title="${x.name}">${x.name}</a>${useGraph(x.name, 'memory', x.memory, d)}${useGraph(x.name, 'load', x.load, d)}</div>`)}</div></div>` : '');
  function render() {
    const d = st.d;
    if (!d) return;
    setHTML($('#rp'), html`${history(d)}
      <div class="rp-trends">${trend('Open security updates', d.trends, 'sec')}${trend('Critical vulnerabilities', d.trends, 'crit')}${trend('Devices waiting for a reboot', d.trends, 'reboot')}</div>
      ${forecast(d.disks)}${loads(d)}`);
  }
  const page = reportPage('health', 'Health', 'health', st, render);
  Object.assign(page.acts, {
    'hr-all': () => { st.all = !st.all; render(); },
    'hr-day': (t) => {
      const { id, from, to } = t.dataset;
      st.sel = st.sel?.id === id && st.sel.from === from ? null : { id, from, to };
      render();
    },
  });
  return page;
}
function zoneItems(cur) {
  let zones = [];
  try { zones = Intl.supportedValuesOf('timeZone'); } catch { zones = []; }
  zones = [...new Set(['UTC', ...zones, ...(cur ? [cur] : [])])];
  const y = new Date().getUTCFullYear();
  const days = [new Date(Date.UTC(y, 0, 15, 12)), new Date(Date.UTC(y, 6, 15, 12))];
  const info = (z, d) => {
    try {
      const part = (o, lang = 'en-GB') => new Intl.DateTimeFormat(lang, { timeZone: z, timeZoneName: o }).formatToParts(d).find((p) => p.type === 'timeZoneName')?.value || '';
      const off = part('longOffset').replace('GMT', 'UTC') || 'UTC';
      const m = off.match(/([+-])(\d\d):(\d\d)/);
      const ab = ['en-GB', 'en-US', 'en-AU', 'en-NZ'].map((l) => part('short', l)).find((x) => x && !/^(GMT|UTC)[+-]/.test(x)) || '';
      return { off: off === 'UTC' ? 'UTC+00:00' : off, mins: m ? (m[1] === '-' ? -1 : 1) * (+m[2] * 60 + +m[3]) : 0, ab: ab === 'UTC' ? '' : ab };
    } catch { return { off: '', mins: 0, ab: '' }; }
  };
  const txt = (x) => (x.ab ? `${x.ab}, ${x.off}` : x.off);
  return zones.sort((a, b) => a.localeCompare(b)).map((z) => {
    const [a, b] = days.map((d) => info(z, d));
    const [std, dst] = a.mins <= b.mins ? [a, b] : [b, a];
    const sub = std.mins === dst.mins ? txt(std) : `${txt(std)} · summer time ${txt(dst)}`;
    return { v: z, label: z.replace(/_/g, ' '), sub, find: `${z} ${std.ab} ${dst.ab}` };
  });
}

function SettingsGeneral() {
  const st = { saved: null, next: 0, timer: null };
  const block = (name, title, sub, body) => html`<div class="panel panel-pad">
    <h2 style="margin:0">${title}</h2><div class="muted small" style="margin:4px 0 4px">${sub}</div>
    <form class="form" data-submit="save-${name}"><fieldset class="plain" ${canChange() ? '' : 'disabled'}>${body}
      ${ifChange(html`<div><button class="btn primary">Save</button></div>`)}</fieldset></form></div>`;
  const form = (name) => $(`form[data-submit="save-${name}"]`);
  async function preview(f) {
    const days = +f.ret.value;
    const info = $('#ret-info');
    if (!info) return;
    const p = await GET('retention?days=' + days).catch(() => null);
    if (!p || +f.ret.value !== days) return;
    const changed = days !== st.saved;
    const what = p.audit || p.jobs || p.conn
      ? html`<b>${p.audit}</b> audit entr${p.audit === 1 ? 'y' : 'ies'}, <b>${p.conn}</b> port change${p.conn === 1 ? '' : 's'} and <b>${p.jobs}</b> job${p.jobs === 1 ? '' : 's'} (with their output) from before ${fmtDate(p.cutoff)}`
      : html`nothing (no entries from before ${fmtDate(p.cutoff)})`;
    setHTML(info, changed
      ? html`<div class="notice" style="margin:0">After saving, the first cleanup with ${days} day${days === 1 ? '' : 's'} runs at <b>${fmtDate(p.at)}</b> and removes ${what}.</div>`
      : html`Cleanup runs every full hour. Next cleanup: <b>${fmtDate(p.at)}</b>, removing ${what}.`);
  }
  async function chPreview(f) {
    const days = +f.chist.value, info = $('#chist-info');
    if (!info) return;
    const p = await GET('checkhistory?days=' + days).catch(() => null);
    if (!p || +f.chist.value !== days) return;
    const day = (t) => fmtDate(t).split(' ')[0];
    const stored = p.stored ? html`Oldest information in a history file: <b>${day(p.oldest)}</b> (${p.stored} day${p.stored === 1 ? '' : 's'}, ${bytes(p.bytes)}).` : '';
    const what = p.remove ? html`removes <b>${p.remove}</b> day${p.remove === 1 ? '' : 's'} of history from before ${day(p.cutoff)}` : 'removes nothing';
    setHTML(info, days !== st.savedCh
      ? html`<div class="notice" style="margin:0">After saving, the first cleanup with ${days} days runs at <b>${fmtDate(p.at)}</b> and ${what}.</div>`
      : html`${stored} Next cleanup: <b>${fmtDate(p.at)}</b>, ${what}.`);
  }
  function osInfoBox(o) {
    if (!o) return;
    const hostOf = (u) => (u || '').replace(/^https?:\/\//, '').split('/')[0];
    setHTML($('#osinfo-box'), html`<div class="dim small">End-of-support dates of Debian and Ubuntu from Debian's distro-info-data (${hostOf(o.source)}), of Rocky Linux, AlmaLinux, RHEL, SLES, openSUSE Leap and Alpine from ${hostOf(o.source_el)} (for RHEL and SLES the end of normal support, not the paid extended support). openSUSE Tumbleweed is a rolling release without an end date.
      ${o.fetched_at ? html`Last fetched ${fmtDate(o.fetched_at)}` : 'Not fetched yet'}${o.next_at ? html` · next check ${fmtDate(o.next_at)}` : ''}.
      ${ifChange(html`<button type="button" class="btn ghost sm" data-act="osinfo-check" ${st.osChecking ? 'disabled' : ''}>${icon('refresh')} Check now</button>`)}</div>
      ${o.error ? html`<div class="notice red small" style="margin:6px 0 0">Last lookup failed (${fmtDate(o.last_try)}): ${o.error}. Retrying every 6 hours; the previous dates stay in use.</div>` : ''}`);
  }
  function ouiBox(o) {
    if (!o) return;
    const off = st.ouiOff;
    setHTML($('#oui-box'), html`<div class="dim small">Only while the network scan is on (Settings → Network scan): it names the vendor of each device found.
      ${o.oui_at ? html`${o.oui_count.toLocaleString()} vendors, downloaded ${fmtDate(o.oui_at)}` : 'Not downloaded yet'}.
      ${ifChange(html`<button type="button" class="btn ghost sm" data-act="oui-check" ${st.ouiChecking || off ? 'disabled' : ''} title="${off ? 'Switch the list on and save first' : 'Download the list again now'}">${icon('refresh')} Check now</button>`)}</div>
      ${o.oui_error ? html`<div class="notice red small" style="margin:6px 0 0">Last download failed: ${o.oui_error}.${o.oui_at ? ' The previous list stays in use.' : ''}</div>` : ''}`);
  }
  function vulnBox(v) {
    if (!v) return;
    const mins = Math.ceil((v.nvd_pending * (v.nvd_key_set ? 0.8 : 6.5)) / 60);
    setHTML($('#vuln-box'), html`<div class="dim small">The installed versions of the tracked applications are looked up at OSV.dev, which uses the distributions' own security data (Debian, Ubuntu, Rocky Linux, AlmaLinux, openSUSE, SLES 16, Alpine; not yet RHEL and SLES 15).
      Sent: the OS release (e.g. Debian:12 or Alpine:v3.22) and source package names with their versions — no host names or addresses.
      Severity comes from the OSV record, otherwise from NVD (only CVE numbers are sent there); CISA lists the actively exploited ones and FIRST (EPSS) the chance of exploitation.
      Proxmox VE and Proxmox Backup Server come from Proxmox's own package source: their CVEs come from NVD (only the product name is sent).
      For Debian, the Debian security tracker is downloaded with every check: Debian's own fixed versions (long-term support included), and CVEs Debian rates unimportant or won't fix in a stable release (no-dsa) count as minor. Minor CVEs are only listed: they never count, not even when actively exploited, except Debian's no-dsa ones, which still count when exploited.</div>
      <div class="dim small" style="margin-top:6px">${v.last_run ? html`Last check ${fmtDate(v.last_run)}` : 'Not checked yet'}${v.next_at ? html` · next ${fmtDate(v.next_at)}` : ''} · ${v.cves} CVE${v.cves === 1 ? '' : 's'} known for ${v.systems} device${v.systems === 1 ? '' : 's'}${v.kev_count ? html` · CISA list: ${v.kev_count} exploited CVEs` : ''}.
        ${v.nvd_pending ? html`${v.nvd_pending} severity lookup${v.nvd_pending === 1 ? '' : 's'} at NVD waiting (about ${mins} min).` : ''}
        ${ifChange(html`<button type="button" class="btn ghost sm" data-act="vuln-check" ${st.vulnChecking ? 'disabled' : ''}>${st.vulnChecking ? html`<span class="spin"></span>` : icon('refresh')} Check now</button>`)}</div>
      ${v.error ? html`<div class="notice red small" style="margin:6px 0 0">Last check failed (${fmtDate(v.last_try)}): ${v.error}. Retrying in 6 hours; the previous results stay in use.</div>` : ''}
      ${v.nvd_error ? html`<div class="notice small" style="margin:6px 0 0">NVD: ${v.nvd_error}. Retrying in a few minutes.</div>` : ''}
      ${v.deb_at ? html`<div class="dim small" style="margin-top:4px">Debian security tracker: data from ${fmtDate(v.deb_at)}.</div>` : ''}
      ${v.deb_error ? html`<div class="notice small" style="margin:6px 0 0">${v.deb_error} (${fmtDate(v.deb_try)}). ${v.deb_at ? 'The data from ' + fmtDate(v.deb_at) + ' stays in use' : 'Debian CVEs use OSV.dev alone'} until a download works.</div>` : ''}
      ${(v.unsupported || []).map((u) => html`<div class="notice small" style="margin:6px 0 0">${u.eol
        ? `${u.name} is no longer supported: no security data and no fixes are published, so it can't be checked. Upgrade to a supported release.`
        : `OSV.dev has no data for ${u.name}: devices on that release are not checked.`}</div>`)}
      <label class="field" style="margin-top:12px">NVD API key (optional)<div class="row">
        <input type="password" name="nvdkey" autocomplete="off" style="flex:1" placeholder="${v.nvd_key_set ? 'set — enter a new key to replace it' : 'none'}">
        ${ifChange(html`<button type="button" class="btn sm" data-act="nvd-save">Save key</button>${v.nvd_key_set ? html`<button type="button" class="btn ghost sm" data-act="nvd-remove">Remove</button>` : ''}`)}</div></label>
      <div class="dim small">${v.nvd_key_set ? html`<span class="badge ok xs">key set</span> ` : ''}Without a key NVD allows about 10 lookups a minute; a free key from nvd.nist.gov makes them about 8 times faster.</div>`);
  }
  function meBox() {
    const m = st.me || {};
    setHTML($('#tfa-me'), m.ip ? html`Your current address: <span class="mono">${m.ip}</span> – ${m.trusted ? html`<span class="badge ok xs">trusted</span>` : html`<span class="badge mute xs">not trusted${m.never ? ' (never trust)' : ''}</span>`}` : '');
    const u = m.unused || [];
    setHTML($('#tfa-never-hint'), u.length ? html`<span class="c-amber">${u.join(', ')}</span> <span class="dim">${u.length === 1 ? 'is' : 'are'} not in a trusted network: no effect.</span>` : '');
  }
  const meFrom = (x) => ({ ip: x.client_ip, trusted: x.client_trusted, never: x.client_never, unused: x.tfa_never_unused });
  function urlBox(k) {
    const d = st.d, v = st.addr[k], auto = !v, edit = st.edit[k];
    const lbl = k === 'url' ? 'Website address' : 'Address for outside devices';
    const sug = k === 'url' ? d.suggested_url : d.suggested_outside;
    const port = k === 'url' ? d.website_port : d.outside_port;
    const autoBtn = html`<button type="button" class="btn ghost sm" data-act="url-auto" data-k="${k}">Use automatic</button>`;
    setHTML($(`#${k}-box`), edit
      ? html`<label class="field">${lbl}<input type="text" name="${k}" value="${v || sug}" placeholder="https://host:${port}" autofocus></label>
          <div class="row">${autoBtn}<span class="dim small">Saved with the Save button.</span></div>`
      : html`<label class="field">${lbl}<div class="row">
          <input type="text" readonly tabindex="-1" style="flex:1;opacity:.75" value="${auto ? (sug || 'not available: open this page by host name or IP, or set it by hand') : v}">
          ${auto ? html`<span class="badge mute">automatic</span>` : html`<span class="badge upd">set by hand</span>`}
          ${ifChange(html`<button type="button" class="btn sm" data-act="url-change" data-k="${k}">${icon('edit')} Change</button>`)}
          ${!auto ? ifChange(autoBtn) : ''}</div></label>`);
    if (edit) $(`#${k}-box input[name=${k}]`).focus();
  }
  // Next to the two scan intervals: Scan now, and how long the latest scan took.
  const secs = (ms) => { const n = ms / 1000; if (n < 0.1) return 'less than 0.1 seconds'; if (n >= 120) return dur(n); const t = n < 9.95 ? String(+n.toFixed(1)) : String(Math.round(n)); return `${t} second${t === '1' ? '' : 's'}`; };
  function scanBox() {
    const x = st.scans;
    if (!x) return;
    for (const k of ['full', 'quick']) {
      const v = x[k], busy = k === 'full' ? x.scanning : st.quickBusy;
      const day = fmtDate(v.at).slice(0, 10) === fmtDate(now()).slice(0, 10);
      const said = [];
      if (v.at) said.push(`Latest scan: ${day ? hhmm(v.at) : fmtDate(v.at)}${v.switches ? `, ${v.switches} ${v.switches === 1 ? 'switch' : 'switches'} in ${secs(v.ms)}` : ''}.`);
      if (v.switches > 1 && v.slow_ms >= 100) said.push(`Slowest: ${v.slowest}, ${secs(v.slow_ms)}.`);
      if (v.failed.length) said.push(`No answer from ${v.failed.join(', ')}.`);
      setHTML($(`#scan-${k}-btn`), ifChange(html`<button type="button" class="btn" data-act="scan-${k}" ${x.off || busy || !x.switches ? 'disabled' : ''}>${busy ? html`<span class="spin"></span> Scanning…` : html`${icon('refresh')} Scan now`}</button>`));
      setHTML($(`#scan-${k}`), x.off ? '' : !x.switches ? 'No switch has SNMP set up yet.' : said.join(' ') || 'No scan yet since the master started.');
    }
  }
  const loadScans = async () => { st.scans = await GET('snmp/scans'); scanBox(); };
  return {
    refresh: loadScans,
    async mount(el) {
      const [d, lp] = await Promise.all([GET('settings'), GET('local')]);
      const s = d.settings, L = d.limits;
      const ps = lp.settings, PL = lp.limits, pg = lp.ping || {};
      st.saved = s.retention_days;
      st.savedCh = s.check_history_days;
      el.innerHTML = r(html`${settingsHead('general', 'General', 'General settings for this Coremon system')}

        ${canChange() ? '' : html`<div class="notice blue">Your account is read-only: you can see these settings but not change them.</div>`}
        <div class="setgrid">
        <div class="setcol">
        ${block('agents', 'Agents', 'How the master works with its agents', html`
            <label class="field">Heartbeat (seconds)<input type="number" name="hb" min="${L.heartbeat_min}" max="${L.heartbeat_max}" value="${s.heartbeat_sec}"></label>
            <div class="dim small" id="hb-hint"></div>
            <label class="field">Automatic update check interval (hours)<input type="number" name="interval" min="1" max="168" value="${s.check_interval_hours}"></label>
            <div class="dim small">Every this many hours, all agents check for package updates at once.</div>
            <label class="field">Lowest allowed agent version<select name="minagent">
              ${[...(d.agent_versions || [])].reverse().map((v, i) => html`<option value="${v}" ${v === (s.min_agent_version || d.min_agent) ? 'selected' : ''}>${v}${i === 0 ? ' (oldest stored)' : ''}</option>`)}</select></label>
            <div class="dim small">Older agents can still connect, but only to be updated: the master stores and shows none of their data and runs nothing else on them.</div>`)}
        ${block('access', 'Website & sign-in', 'How people and agents reach the master, and how users sign in', html`
            <label class="field">Website port<select name="port">
              <option value="8443" ${s.ui_port !== 443 ? 'selected' : ''}>8443 (default)</option>
              <option value="443" ${s.ui_port === 443 ? 'selected' : ''}>443 (https)</option></select></label>
            <div class="dim small">Only changes where the website is offered. With 443 the website is also still reachable on ${d.website_port}. Agents, installs, Passive Push and Receivers always use port ${d.outside_port}.</div>
            ${d.ui_port_error ? html`<div class="notice red" style="margin:0">${d.ui_port_error}</div>` : ''}
            <div id="url-box"></div>
            <div class="dim small">Used in links in notifications and by the Receiver's Open Coremon button. Automatic: the address your browser uses.</div>
            <div id="out-box"></div>
            <div class="dim small">Used in install commands, Passive Push addresses and the Receiver pairing hint. Automatic: the website's host with port ${d.outside_port}. Forward only this port when devices outside your network need the master.</div>
            <label class="field">Ask for the 2FA code<select name="tfamode">
              <option value="" ${s.tfa_mode !== 'untrusted' ? 'selected' : ''}>Always</option>
              <option value="untrusted" ${s.tfa_mode === 'untrusted' ? 'selected' : ''}>From untrusted networks</option></select></label>
            <label class="field">Trusted networks<input type="text" name="tfanets" value="${(s.tfa_trusted || []).join(', ')}" spellcheck="false" autocomplete="off" placeholder="none"></label>
            <div class="dim small">Comma separated, e.g. <span class="mono">192.168.5.0/24, 10.0.0.7/32, fd00::/64</span>. A single address is one host (/32). At most 20; none wider than /8 (IPv4) or /32 (IPv6).
              For users with 2FA on, a sign-in from a trusted network skips the code; the password is always needed. Turning 2FA off and downloading a backup still ask for the code.</div>
            <label class="field">Never trust<input type="text" name="tfanever" value="${(s.tfa_never || []).join(', ')}" spellcheck="false" autocomplete="off" placeholder="none"></label>
            <div class="dim small">Comma separated, e.g. <span class="mono">192.168.5.1, 10.8.0.0/24</span>. Never trusted, also when a trusted network above contains them: use it for a reverse proxy or VPN server, through which every sign-in would otherwise look trusted. At most 20.</div>
            <div class="small" id="tfa-never-hint"></div>
            <div class="small" id="tfa-me"></div>
            <label class="minisw swsel">Refuse users without 2FA from untrusted networks<input type="checkbox" name="tfareq" ${s.tfa_required ? 'checked' : ''}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label>
            <div class="dim small">When on, users who have not turned on 2FA can only sign in from a trusted network. Users with 2FA can sign in from anywhere.</div>`)}
        ${block('security', 'Security', 'How long a sign-in lasts', html`
            <label class="field">Sign out after<select name="hours">
              ${[4, 12, 24].map((n) => html`<option value="${n}" ${n === s.session_hours ? 'selected' : ''}>${n} hours${n === 12 ? ' (default)' : ''}</option>`)}</select></label>
            <div class="dim small">Counted from the sign-in, for every user, also while the website is in use.</div>`)}
        ${block('time', 'Time zone', 'The times on the website, of backups and of notifications', html`
            <div class="field">Time zone${pick('tz', zoneItems(s.time_zone), s.time_zone, { ph: 'Search a city, region or abbreviation…' })}</div>
            <div class="dim small">Every time on the website is shown in this zone, for every user, whatever zone their browser is in. Automatic backups run at 01:00 in it, and notifications use it for quiet hours and the daily summary. Summer time is followed automatically.</div>`)}
        ${block('remote', 'Remote commands', 'A console on agent device pages: commands typed there run on the device', html`
            <label class="checkrow"><input type="checkbox" name="rc" ${s.remote_commands ? 'checked' : ''}> Enable remote commands</label>
            <div class="dim small">Adds a Console button to the agent device pages for sending commands. The file system is read-only for these commands. Every command runs at most 15 seconds. Devices in report-only mode refuse remote commands.</div>
            <label class="checkrow"><input type="checkbox" name="rcro" ${s.remote_readonly ? 'checked' : ''}> Allow read-only users</label>
            <div class="dim small">Read-only users may then open the console too, and run only cd, ls, pwd, uname, uptime and ps (with any options), without shell features such as pipes or wildcards.</div>`)}
        </div>
        <div class="setcol">
        ${block('ping', 'Ping', 'How devices are pinged, by the master and by remote probes', html`
            ${pg.error ? html`<div class="notice red" style="margin:0"><b>The master cannot send pings.</b> ${pg.error}</div>` : ''}
            <div class="dim small">The same for every device with a ping: agentless devices, and agent devices with a ping on their Services tab. Services have their own settings, on each device's Services tab.</div>
            <label class="field">Ping every (seconds)<input type="number" name="interval" min="${PL.interval_min}" max="${PL.interval_max}" value="${ps.interval_sec}" required></label>
            <div class="dim small">${PL.interval_min}–${PL.interval_max} seconds. Default 60.</div>
            <label class="field">Wait for an answer (seconds)<input type="number" name="timeout" min="${PL.timeout_min}" max="${PL.timeout_max}" value="${ps.timeout_sec}" required></label>
            <div class="dim small">${PL.timeout_min}–${PL.timeout_max} seconds. Default 2.</div>
            <label class="field">Down after this many unanswered pings in a row<input type="number" name="down" min="${PL.down_min}" max="${PL.down_max}" value="${ps.down_after}" required></label>
            <div class="dim small" id="lc-hint"></div>
            <div class="dim small">${pg.method ? `The master sends pings through a ${pg.method}.` : 'The master has sent no ping yet.'} A device known by a name is looked up first, with the checking system's own DNS setup.</div>`)}
        ${block('lldp', 'Network layout', 'How Coremon finds out which device is connected where', html`
            <label class="minisw swsel">Agents listen for switches (LLDP)<input type="checkbox" name="lldp" ${s.lldp_off ? '' : 'checked'}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label>
            <div class="dim small">Used by Network → Topology and for suggestions on the Map. Agents only listen, they send nothing on the network. When off, they stop listening and send nothing about it to the master.</div>
            <label class="minisw swsel">Read switches (SNMP)<input type="checkbox" name="snmp" ${s.snmp_off ? '' : 'checked'}><span class="track"></span><span class="on">On</span><span class="off">Off</span></label>
            <label class="field">Full scan interval<div class="row"><select name="snmpmin" style="flex:1;min-width:0" ${s.snmp_off ? 'disabled' : ''}>
              ${[5, 15, 30, 60, 180, 720, 1440].map((n) => html`<option value="${n}" ${n === (s.snmp_min || 15) ? 'selected' : ''}>${NET_IV[n]}${n === 15 ? ' (default)' : ''}</option>`)}</select><span id="scan-full-btn"></span></div></label>
            <div class="small" id="scan-full"></div>
            <div class="dim small">The ports of the switches you set up SNMP for, and what is connected to them. When off, no switch is read and the ports are not shown; the SNMP settings of the switches are kept.</div>
            <label class="field">Quick scan interval<div class="row"><select name="portsec" style="flex:1;min-width:0" ${s.snmp_off ? 'disabled' : ''}>
              ${[[30, '30 seconds'], [60, '1 minute (default)'], [120, '2 minutes'], [180, '3 minutes'], [300, '5 minutes'], [600, '10 minutes'], [900, '15 minutes']].map(([n, t]) => html`<option value="${n}" ${n === (s.snmp_port_sec || 60) ? 'selected' : ''}>${t}</option>`)}</select><span id="scan-quick-btn"></span></div></label>
            <div class="small" id="scan-quick"></div>
            <div class="dim small">The quick scan only looks at the state of the ports, for Activity → Connectivity.</div>`)}
        ${block('lookups', 'Online lookups', 'What the master fetches from the internet, and how often', html`
            <label class="field">Look up OS support dates<select name="osinfo">
              ${(d.os_info_choices || [3, 14, 30, 90]).map((n) => html`<option value="${n}" ${n === s.os_info_days ? 'selected' : ''}>every ${n} days${n === 14 ? ' (default)' : ''}</option>`)}</select></label>
            <div id="osinfo-box"></div>
            <label class="field">Check applications for known vulnerabilities (CVEs)<select name="vulns">
              ${(d.vuln_choices || [1, 7, 30, 90]).map((n) => html`<option value="${n}" ${n === s.vuln_days ? 'selected' : ''}>every ${n === 1 ? 'day' : n + ' days'}${n === 1 ? ' (default)' : ''}</option>`)}</select></label>
            <div id="vuln-box"></div>
            <label class="field">GitHub repository for releases<input type="text" name="gh" placeholder="owner/name" value="${s.github_repo}"></label>
            <div class="dim small mono" style="word-break:break-all">${d.index_url ? 'Version index: ' + d.index_url : ''}</div>
            <label class="checkrow"><input type="checkbox" name="oui" ${s.oui_off ? '' : 'checked'}> Download the list of network card vendors (IEEE), weekly</label>
            <div id="oui-box"></div>`)}
        ${block('history', 'History & display', 'What is kept, and what is shown in addition', html`
            <label class="field">Keep audit log, connectivity and job history<span class="range"><input type="range" name="ret" min="${L.retention_min}" max="${L.retention_max}" step="1" value="${s.retention_days}"><b id="ret-val"></b></span></label>
            <div class="dim small" id="ret-info"></div>
            <label class="field">Keep services history<span class="range"><input type="range" name="chist" min="${L.check_history_min}" max="${L.check_history_max}" step="1" value="${s.check_history_days}"><b id="chist-val"></b></span></label>
            <div class="dim small">The up/down history, round-trip times and disk, memory and load readings shown on the device pages, in full detail. ${L.check_history_min}–${L.check_history_max} days, default 7. Not part of backups.</div>
            <div class="dim small" id="chist-info"></div>
            <label class="checkrow"><input type="checkbox" name="proberesults" ${s.probe_results_shown ? 'checked' : ''}> Show received probe results on Remote Probes</label>
            <div class="dim small">Activity › Remote Probes then also lists each batch of check results a remote probe sends, for 20 seconds, with the checks that failed. For all users.</div>
            <div class="field">Devices menu opens on<div class="segsw">${[['cards', 'Cards'], ['list', 'List']].map(([k, l]) => html`<label><input type="radio" name="home" value="${k}" ${k === (s.devices_home || 'cards') ? 'checked' : ''}><span>${l}</span></label>`)}</div></div>
            <div class="dim small">The page shown when you open Devices or sign in. The menu order stays the same. For all users.</div>`)}
        </div>
        </div>`);
      st.d = d;
      st.me = meFrom(d);
      meBox();
      const fa = form('access');
      const empty = () => !fa.tfanets.value.trim();
      fa.tfanets.addEventListener('input', () => { if (empty()) { fa.tfamode.value = ''; fa.tfareq.checked = false; } });
      fa.tfareq.addEventListener('change', () => { if (fa.tfareq.checked && empty()) { fa.tfareq.checked = false; toast('Enter a trusted network first', 'err'); } });
      fa.tfamode.addEventListener('change', () => { if (fa.tfamode.value && empty()) { fa.tfamode.value = ''; toast('Enter a trusted network first', 'err'); } });
      st.addr = { url: s.master_url || '', out: s.outside_url || '' };
      st.edit = { url: false, out: false };
      urlBox('url'); urlBox('out');
      osInfoBox(d.os_info);
      vulnBox(d.vulns);
      st.ouiOff = !!s.oui_off;
      GET('network').then((n) => { st.oui = n.status; ouiBox(st.oui); }).catch(() => {});
      const fg = form('agents'), fh = form('history');
      const hbHint = () => {
        const hb = +fg.hb.value || 0;
        $('#hb-hint').textContent = `Agents contact the master at least every ${hb}s. A device is shown offline after ${hb * 3}s without contact. Commands are delivered instantly regardless.`;
      };
      const retVal = () => { const days = +fh.ret.value; $('#ret-val').textContent = `${days} day${days === 1 ? '' : 's'}`; };
      fh.ret.addEventListener('input', () => { retVal(); clearTimeout(st.timer); st.timer = setTimeout(() => preview(fh), 250); });
      const chVal = () => { $('#chist-val').textContent = `${fh.chist.value} days`; };
      fh.chist.addEventListener('input', () => { chVal(); clearTimeout(st.chTimer); st.chTimer = setTimeout(() => chPreview(fh), 250); });
      chVal(); chPreview(fh);
      fg.hb.addEventListener('input', hbHint);
      const fp = form('ping');
      const pingHint = () => {
        const n = +fp.down.value || 1, i = +fp.interval.value || 0;
        $('#lc-hint').textContent = `${PL.down_min}–${PL.down_max}. Default 3. A device is shown down after about ${dur(n * i)} without an answer, and up again at the first answer.`;
      };
      fp.down.addEventListener('input', pingHint);
      fp.interval.addEventListener('input', pingHint);
      scanBox();
      hbHint(); retVal(); pingHint();
      preview(fh);
    },
    unmount() { clearTimeout(st.timer); clearTimeout(st.chTimer); },
    acts: {
      'osinfo-check': async () => {
        st.osChecking = true; osInfoBox(st.d.os_info);
        try {
          const res = await POST('osinfo/check');
          st.d.os_info = res.os_info;
          toast(res.os_info.error ? 'OS support lookup failed' : 'OS support dates updated', res.os_info.error ? 'err' : 'ok');
        } finally { st.osChecking = false; osInfoBox(st.d.os_info); }
      },
      'vuln-check': async () => {
        st.vulnChecking = true; vulnBox(st.d.vulns);
        try {
          const res = await POST('vulns/check');
          st.d.vulns = res.vulns;
          toast(res.vulns.error ? 'Vulnerability check failed' : res.vulns.deb_reused ? `Vulnerability data updated; Debian tracker data from ${fmtDate(res.vulns.deb_at)} used` : 'Vulnerability data updated', res.vulns.error ? 'err' : 'ok');
        } finally { st.vulnChecking = false; vulnBox(st.d.vulns); }
      },
      'oui-check': async () => {
        st.ouiChecking = true; ouiBox(st.oui);
        try {
          st.oui = await POST('network/vendors/refresh');
          toast(st.oui.oui_error ? 'Vendor list download failed' : 'Vendor list downloaded', st.oui.oui_error ? 'err' : 'ok');
        } finally { st.ouiChecking = false; ouiBox(st.oui); }
      },
      'nvd-save': async () => {
        const k = $('#vuln-box input[name=nvdkey]').value.trim();
        if (!k) return toast('Enter the key first', 'err');
        st.d.vulns = (await POST('vulns/nvdkey', { key: k })).vulns;
        vulnBox(st.d.vulns); toast('NVD API key saved', 'ok');
      },
      'nvd-remove': async () => {
        st.d.vulns = (await POST('vulns/nvdkey', { key: '' })).vulns;
        vulnBox(st.d.vulns); toast('NVD API key removed', 'ok');
      },
      'url-change': (el) => { const k = el.dataset.k; st.edit[k] = true; urlBox(k); },
      'url-auto': (el) => { const k = el.dataset.k; st.addr[k] = ''; st.edit[k] = false; urlBox(k); toast('Automatic address — press Save to apply'); },
      'save-agents': async (f) => {
        await POST('settings/agents', { heartbeat_sec: +f.hb.value, check_interval_hours: +f.interval.value, min_agent_version: f.minagent?.value || '' });
        toast('Agents settings saved', 'ok');
      },
      'save-ping': async (f) => {
        await POST('local', { interval_sec: +f.interval.value, timeout_sec: +f.timeout.value, down_after: +f.down.value });
        toast('Ping settings saved', 'ok');
      },
      'save-access': async (f) => {
        if (!f.tfanets.value.trim()) { f.tfamode.value = ''; f.tfareq.checked = false; }
        const val = (k) => (st.edit[k] ? f[k].value.trim() : st.addr[k]);
        const res = await POST('settings/access', { ui_port: +f.port.value, master_url: val('url'), outside_url: val('out'), tfa_mode: f.tfamode.value, tfa_trusted: f.tfanets.value, tfa_never: f.tfanever.value, tfa_required: f.tfareq.checked });
        const s = res.settings;
        st.addr = { url: s.master_url || '', out: s.outside_url || '' };
        st.edit = { url: false, out: false };
        urlBox('url'); urlBox('out');
        f.tfamode.value = s.tfa_mode || '';
        f.tfanets.value = (s.tfa_trusted || []).join(', ');
        f.tfanever.value = (s.tfa_never || []).join(', ');
        f.tfareq.checked = !!s.tfa_required;
        st.me = meFrom(res);
        meBox();
        if (res.ui_port_error) toast(res.ui_port_error, 'err');
        else toast('Website & sign-in settings saved', 'ok');
      },
      'save-lldp': async (f) => { await POST('settings/lldp', { lldp: f.lldp.checked, snmp: f.snmp.checked, snmp_min: +f.snmpmin.value, snmp_port_sec: +f.portsec.value }); toast('Network layout settings saved', 'ok'); await loadScans(); },
      'scan-full': async () => {
        await POST('snmp/scan');
        const v = view;
        do { await loadScans(); await new Promise((ok) => setTimeout(ok, 700)); } while (st.scans.scanning && view === v);
        if (view === v) scanDone('Full scan', st.scans.full.failed);
      },
      'scan-quick': async () => {
        st.quickBusy = true; scanBox();
        try { scanDone('Quick scan', (await POST('connectivity/check')).failed); } finally { st.quickBusy = false; await loadScans(); }
      },
      'save-security': async (f) => {
        const hours = +f.hours.value, was = st.d.settings.session_hours;
        const since = was * 3600 - (signOut.at - Date.now()) / 1000;
        if (since >= hours * 3600 && !(await confirmBox('Sign out now?', `You signed in more than ${hours} hours ago, so saving this signs you out at once.`, { okText: 'Save and sign out', danger: true }))) return;
        st.d.settings.session_hours = (await POST('settings/security', { session_hours: hours })).settings.session_hours;
        toast('Security settings saved', 'ok');
        GET('session').then((x) => { if (!x.authenticated) showLogin(); });
      },
      'save-lookups': async (f) => {
        await POST('settings/lookups', { os_info_days: +f.osinfo.value, vuln_days: +f.vulns.value, github_repo: f.gh.value, oui_list: f.oui.checked });
        if (f.nvdkey?.value.trim()) {
          st.d.vulns = (await POST('vulns/nvdkey', { key: f.nvdkey.value.trim() })).vulns;
          vulnBox(st.d.vulns);
        }
        st.ouiOff = !f.oui.checked; ouiBox(st.oui);
        toast('Online lookups saved', 'ok');
      },
      'save-history': async (f) => {
        const res = await POST('settings/history', { retention_days: +f.ret.value, check_history_days: +f.chist.value, probe_results_shown: f.proberesults.checked, devices_home: f.home.value });
        session.devices_home = res.settings.devices_home || 'cards';
        st.saved = res.settings.retention_days;
        st.savedCh = res.settings.check_history_days;
        toast('History & display saved', 'ok');
        preview(f);
        chPreview(f);
      },
      'save-remote': async (f) => {
        await POST('settings/remote', { remote_commands: f.rc.checked, remote_readonly: f.rcro.checked });
        toast('Remote commands saved', 'ok');
      },
      'save-time': async (f) => {
        const res = await POST('settings/time', { time_zone: f.tz.value });
        session.time_zone = res.settings.time_zone;
        $('#clock')?.setAttribute('title', clockTitle());
        toast(`Time zone saved: ${session.time_zone} (${zoneAbbr()})`, 'ok');
        osInfoBox(st.d.os_info);
        vulnBox(st.d.vulns);
        preview(form('history'));
      },
    },
  };
}

// The active sessions of a user, in My Account and behind the count on the Users page.
const sessionRows = (list) => list.map((x) => html`<div class="sessrow"><div><div>${fmtDate(x.start)} <span class="dim small">${ago(x.start)}</span>${x.current ? html` <span class="badge ok xs">this browser</span>` : ''}</div>
  <div class="dim small">from <span class="mono">${x.ip}</span>${x.last_ip !== x.ip ? html`, now <span class="mono c-amber">${x.last_ip}</span>` : ''} · last used ${ago(x.last)}</div></div>
  ${x.current ? '' : html`<button type="button" class="btn sm" data-act="sess-end" data-id="${x.id}">Sign out</button>`}</div>`);

function SettingsUsers() {
  const st = { users: [] };
  const roleOpts = (sel) => html`<option value="admin" ${sel === 'admin' ? 'selected' : ''}>Administrator</option><option value="viewer" ${sel === 'viewer' ? 'selected' : ''}>Read-only</option>`;
  function render() {
    const me = session.user?.id;
    setHTML($('#u-list'), html`<div class="panel"><table class="tbl"><thead><tr><th>User</th><th>Role</th><th>Last sign-in</th><th class="w1"></th></tr></thead>
      <tbody>${st.users.map((u) => html`<tr><td><b>${u.name}</b>${u.id === me ? html` <span class="dim small">(you)</span>` : ''}
          ${u.permanent ? html` <span class="badge mute xs" title="The admin account cannot be removed or demoted">permanent</span>` : ''}
          ${u.must_change ? html` <span class="badge upd xs" title="Signs in with a generated password that must be changed first">must change password</span>` : ''}
          ${u.locked ? html` <span class="badge sec xs" title="Cannot sign in until an administrator unlocks the account">locked</span>` : ''}
          ${u.two_fa ? html` <span class="badge ok xs" title="Signs in with a code from an authenticator app${u.two_fa_since ? ' (since ' + fmtDate(u.two_fa_since) + ')' : ''}">2FA</span>` : ''}</td>
        <td>${u.id === me || u.permanent ? html`<span class="muted">${roleLabel(u.role)}</span>` : html`<select class="sm" data-change="role" data-id="${u.id}">${roleOpts(u.role)}</select>`}</td>
        <td title="Created ${fmtDate(u.created)}">${u.last_login ? html`<div class="lastin">${fmtDate(u.last_login)}</div><div class="dim small mono">${u.last_ip || '—'}</div>` : html`<span class="dim">never</span>`}
          ${u.sessions ? u.id === me ? html`<a class="small" href="#/account">${nOf(u.sessions, 'active session')}</a>` : html`<button type="button" class="linkbtn small sesslink" data-act="sessions" data-id="${u.id}">${nOf(u.sessions, 'active session')}</button>` : ''}</td>
        <td class="w1"><div class="row" style="flex-wrap:nowrap">${u.id === me ? html`<a class="btn ghost sm" href="#/account">My Account</a>`
          : html`${u.locked ? html`<button class="btn primary sm" data-act="unlock" data-id="${u.id}">Unlock</button>` : html`<button class="btn warn sm" data-act="lock" data-id="${u.id}">Lock</button>`}
            ${u.two_fa ? html`<button class="btn warn sm" data-act="tfa-off" data-id="${u.id}">Turn off 2FA</button>` : ''}
            <button class="btn warn sm" data-act="reset" data-id="${u.id}">Reset password</button>${u.permanent ? '' : html`<button class="btn danger sm" data-act="del" data-id="${u.id}" title="Remove">${icon('trash')}</button>`}`}</div></td></tr>`)}</tbody></table></div>`);
  }
  const userBy = (id) => st.users.find((u) => u.id === id);
  return {
    mount(el) {
      el.innerHTML = r(html`${settingsHead('users', 'Users', 'Who can sign in to this website')}
        <div class="stack" style="max-width:860px">
          <div class="panel panel-pad"><h2>Add a user</h2>
            <div class="muted small"><b>Administrator</b>: everything. <b>Read-only</b>: sees all devices, jobs, releases, the audit log and settings, changes nothing (except their own password) and cannot see enrollment tokens.</div>
            <form class="row" style="margin-top:12px;align-items:flex-end" data-submit="create">
              <label class="field">User name<input type="text" name="name" maxlength="32" autocapitalize="none" spellcheck="false" required style="width:180px"></label>
              <label class="field">Role<select name="role">${roleOpts('viewer')}</select></label>
              <label class="field">Password (${pwRange()})<input type="password" name="pw" autocomplete="new-password" minlength="${pwMin()}" maxlength="${pwMax()}" required style="width:180px"></label>
              <button class="btn primary">${icon('plus')} Add user</button>
            </form>
          </div>
          <div id="u-list"></div>
        </div>`);
    },
    async refresh() { st.users = await GET('users'); render(); },
    interval: 15000,
    acts: {
      create: async (f) => {
        await POSTSEALED('users', { name: f.name.value, role: f.role.value, password: f.pw.value });
        toast(`User ${f.name.value.toLowerCase()} added`, 'ok');
        f.reset();
        view.refresh();
      },
      role: async (t) => {
        const u = userBy(t.dataset.id);
        try {
          await POSTSEALED('users/' + u.id, { role: t.value });
          toast(`${u.name} is now ${roleLabel(t.value)} (signed out)`, 'ok');
        } catch (e) { t.value = u.role; throw e; }
        view.refresh();
      },
      reset: (t) => {
        const u = userBy(t.dataset.id);
        openModal(html`<h3>New password for ${u.name}</h3><form class="form" data-submit="save">
          <label class="field">New password (${pwRange()})<input type="password" name="pw" autocomplete="new-password" minlength="${pwMin()}" maxlength="${pwMax()}" autofocus required></label>
          <div class="dim small">${u.name} is signed out and signs in again with the new password.</div>
          <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">Set password</button></div></form>`, {
          acts: { cancel: () => closeModal(), save: async (f) => { await POSTSEALED('users/' + u.id, { password: f.pw.value }); closeModal(); toast(`Password of ${u.name} changed`, 'ok'); } },
        });
      },
      lock: async (t) => {
        const u = userBy(t.dataset.id);
        if (!(await confirmBox(`Lock ${u.name}?`, `${u.name} is signed out at once and cannot sign in until an administrator unlocks the account.`, { okText: 'Lock account', danger: true }))) return;
        await POSTSEALED('users/' + u.id, { locked: true });
        toast(`${u.name} locked (signed out)`, 'ok');
        view.refresh();
      },
      'tfa-off': async (t) => {
        const u = userBy(t.dataset.id);
        if (!(await confirmBox(`Turn off 2FA for ${u.name}?`, `${u.name} then signs in with the password only, and can turn 2FA on again in My Account. Use this when the authenticator app is lost.`, { okText: 'Turn off 2FA', danger: true }))) return;
        await POSTSEALED('users/' + u.id, { two_fa: false });
        toast(`2FA turned off for ${u.name}`, 'ok');
        view.refresh();
      },
      sessions: async (t) => {
        const u = userBy(t.dataset.id);
        const load = async () => {
          const list = await GET(`users/${u.id}/sessions`);
          setHTML($('#u-sess'), list.length ? sessionRows(list) : html`<div class="dim small">No active sessions.</div>`);
          $('#u-sess-all').hidden = !list.length;
        };
        const end = async (body) => { await POST(`users/${u.id}/sessions/end`, body); toast(body.all ? `${u.name} is signed out everywhere` : 'Session signed out', 'ok'); await load(); view.refresh(); };
        openModal(html`<h3>Active sessions of ${u.name}</h3><div id="u-sess"></div>
          <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Close</button><button type="button" class="btn warn" id="u-sess-all" data-act="sess-all" hidden>Sign out everywhere</button></div>`, {
          acts: { cancel: () => closeModal(), 'sess-end': (b) => end({ id: b.dataset.id }), 'sess-all': () => end({ all: true }) },
        });
        await load();
      },
      unlock: async (t) => {
        const u = userBy(t.dataset.id);
        await POSTSEALED('users/' + u.id, { locked: false });
        toast(`${u.name} unlocked`, 'ok');
        view.refresh();
      },
      del: async (t) => {
        const u = userBy(t.dataset.id);
        if (!(await confirmBox(`Remove user ${u.name}?`, `${u.name} can no longer sign in. Their entries in the audit log stay.`, { okText: 'Remove user', danger: true }))) return;
        await POST(`users/${u.id}/delete`);
        toast(`${u.name} removed`, 'ok');
        view.refresh();
      },
    },
  };
}

function SettingsSystem() {
  const st = { d: null, range: '1h' };
  const HC = { good: ['c-green', 'Good'], attention: ['c-amber', 'Attention'], problem: ['c-red', 'Problem'] };
  const pct = (v) => (v == null || v < 0 ? '—' : `${v.toFixed(1)}%`);
  const gb = (b) => `${(b / 2 ** 30).toFixed(1)} GB`;
  function chart(g, rng) {
    if (!g.length) return html`<div class="dim small">No samples yet: the first come in within a minute.</div>`;
    const W = 600, H = 140, t1 = now(), t0 = t1 - rng;
    const x = (t) => ((t - t0) / rng) * W, y = (v) => H - (Math.min(100, Math.max(0, v)) / 100) * H;
    const line = (k) => {
      let d = '', prev = null;
      for (const s of g) {
        if (s[k] < 0) { prev = null; continue; }
        d += `${prev && s.t - prev <= 90 ? 'L' : 'M'}${x(s.t).toFixed(1)} ${y(s[k]).toFixed(1)} `;
        prev = s.t;
      }
      return d;
    };
    const grid = [25, 50, 75].map((v) => html`<line x1="0" x2="${W}" y1="${y(v)}" y2="${y(v)}" class="sys-grid"/>`);
    return html`<svg viewBox="0 0 ${W} ${H}" class="sys-chart" preserveAspectRatio="none" role="img" aria-label="CPU and memory over time">${grid}
      <path d="${line('m')}" class="sys-l mem"/><path d="${line('s')}" class="sys-l scpu"/><path d="${line('p')}" class="sys-l pcpu"/></svg>
      <div class="row small muted" style="justify-content:space-between"><span>${rng === 3600 ? '1 hour ago' : '24 hours ago'}</span><span>now</span></div>
      <div class="row small" style="gap:14px;margin-top:4px"><span><i class="sys-key scpu"></i>CPU, system</span><span><i class="sys-key pcpu"></i>CPU, Coremon</span><span><i class="sys-key mem"></i>Memory, system</span><span class="dim">0–100%</span></div>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    const [cls, word] = HC[d.health.state] || HC.good, m = d.master, dv = d.devices, rs = d.res, ag = dv.agents;
    const row = (k, v) => html`<tr><td class="muted">${k}</td><td>${v}</td></tr>`;
    setHTML($('#sys'), html`
      <div class="panel panel-pad"><div class="row" style="gap:10px;align-items:center"><span class="sys-dot ${cls}"></span><h2 style="margin:0">Health: <span class="${cls}">${word}</span></h2></div>
        ${d.health.reasons?.length ? html`<ul class="small" style="margin:8px 0 0;padding-left:20px">${d.health.reasons.map((x) => html`<li>${x}</li>`)}</ul>` : html`<div class="dim small" style="margin-top:6px">CPU, memory and disk are within their limits, and the backups, notifications, CVE lookups and certificate work.</div>`}</div>
      <div class="grid2" style="gap:14px;align-items:start">
        <div class="panel panel-pad"><h2 style="margin:0 0 4px">Connection status</h2>
          <div class="small" style="margin-bottom:8px">${nOf(dv.registered, 'device')} registered · ${dv.connected} connected · out of max ${dv.max}</div>
          <table class="kv small"><tbody>
            ${row('Master', html`${m.version} <span class="dim">(${m.build}, ${m.os})</span>`)}
            ${row('Running since', html`${fmtDate(m.started)} <span class="dim">(${dur(now() - m.started)})</span>`)}
            ${row('Agents connect to', html`<span class="mono">${m.url || m.listen}</span>`)}
            ${m.http ? row('Local web address', html`<span class="mono">http://${m.http}</span>`) : ''}
            ${row('Certificate valid until', m.cert_until > 0 ? fmtDate(m.cert_until) : '—')}
            ${row('Agents', html`${dv.connected} connected${ag.offline ? html` · <span class="c-red">${ag.offline} offline</span>` : ''}${ag.pending ? ` · ${ag.pending} waiting for approval` : ''}${ag.maint ? ` · ${ag.maint} in maintenance` : ''}${ag.report_only ? ` · ${ag.report_only} report only` : ''}`)}
            ${row('Agent versions', dv.versions.length ? html`${dv.versions.map((v, i) => html`${i ? ' · ' : ''}<span class="${v.older ? 'c-amber' : ''}">${v.v}: ${v.n}</span>`)}${dv.versions.some((v) => v.older) ? html` <span class="dim">(amber: older than ${dv.latest})</span>` : ''}` : html`<span class="dim">none</span>`)}
          </tbody></table></div>
        <div class="panel panel-pad"><h2 style="margin:0 0 8px">Master resources</h2>
          ${rs.available ? html`<table class="kv small"><tbody>
            ${row('CPU', html`Coremon ${pct(rs.proc_cpu)} · system ${pct(rs.sys_cpu)} <span class="dim">(5 min average ${pct(rs.cpu5)}, ${rs.cpus} CPU${rs.cpus === 1 ? '' : 's'})</span>`)}
            ${row('Memory', rs.mem_total ? html`Coremon ${bytes(rs.proc_mem)} · system ${bytes(rs.mem_used)} of ${bytes(rs.mem_total)} (${pct(rs.mem_pct)})` : '—')}
            ${row('Disk free', rs.disk_total ? html`<b>${gb(rs.disk_free)}</b> (${pct(rs.disk_free_pct)}) of ${gb(rs.disk_total)}` : '—')}
            ${row('Data directory', rs.data_size ? bytes(rs.data_size) : '—')}
          </tbody></table>` : html`<div class="dim small">Not available on this platform.</div>`}</div>
      </div>
      <div class="panel panel-pad"><div class="row" style="justify-content:space-between;align-items:center;margin-bottom:8px"><h2 style="margin:0">CPU and memory</h2>
        <div class="row" style="gap:4px">${[['1h', '1 hour'], ['24h', '24 hours']].map(([k, l]) => html`<button type="button" class="btn sm ${st.range === k ? 'primary' : 'ghost'}" data-act="sys-range" data-r="${k}">${l}</button>`)}</div></div>
        ${chart(d.graph, d.range)}</div>`);
  }
  return {
    interval: 10000,
    mount(el) {
      el.innerHTML = r(html`${settingsHead('system', 'System', 'The health of the master, its resources and its connections')}<div class="stack" style="max-width:980px" id="sys"></div>`);
    },
    async refresh() { st.d = await GET(`system?range=${st.range}`); render(); },
    acts: { 'sys-range': (b) => { st.range = b.dataset.r; view.refresh(); } },
  };
}

function SettingsBackups() {  const st = { d: null };
  const slotName = (n) => (n ? `Slot ${n}` : 'Before restore');
  const made = (b) => html`${fmtDate(b.created)} <span class="dim small">· master ${b.version} · ${bytes(b.size)}</span>`;
  function render() {
    const d = st.d;
    if (!d) return;
    const rows = d.slots.map((b, i) => [i + 1, b]);
    const sources = [...rows, ...(d.before ? [[0, d.before]] : [])].filter(([, b]) => b);
    setHTML($('#bk'), html`
      <div class="panel panel-pad"><h2>Backup</h2>
        <div class="muted small">Stored ${d.encrypted ? 'encrypted ' : ''}in <code>${d.dir}</code>. Download a backup to allow a restore to another machine.</div>
        ${d.encrypted ? '' : html`<div class="c-amber small" style="margin-top:6px">Encryption is off: this master has no data key.</div>`}
        <table class="tbl" style="margin-top:12px"><tbody>
          ${rows.map(([n, b]) => html`<tr><td class="w1"><b>${slotName(n)}</b></td><td>${b ? made(b) : html`<span class="dim">empty</span>`}</td>
            <td class="w1">${b ? html`<button class="btn danger sm" data-act="del" data-slot="${n}">${icon('trash')} Delete</button>` : ''}</td></tr>`)}
          ${d.before ? html`<tr><td class="w1"><b>Before restore</b></td><td>${made(d.before)} <span class="dim small">· made automatically before the last restore</span></td>
            <td class="w1"><button class="btn danger sm" data-act="del" data-slot="0">${icon('trash')} Delete</button></td></tr>` : ''}
        </tbody></table>
        <div class="row" style="margin-top:14px">
          <button class="btn primary" data-act="run" ${st.busy ? 'disabled' : ''}>${st.busy ? html`<span class="spin"></span>` : icon('download')} Backup now</button>
          <button class="btn" data-act="download" ${d.has_2fa ? '' : 'disabled'} title="${d.has_2fa ? 'Create an encrypted backup and download it' : 'Turn on 2FA in My Account first'}">${icon('download')} Download backup now</button>
          ${d.has_2fa ? '' : html`<span class="dim small">Downloading needs 2FA: <a href="#/account">turn it on in My Account</a>.</span>`}
        </div>
        <div class="row" style="margin-top:16px;align-items:flex-end;gap:10px">
          <label class="field" style="max-width:260px;margin:0">Automatic backup<select data-change="schedule">
            ${d.schedules.map((x) => html`<option value="${x}" ${x === d.schedule ? 'selected' : ''}>${{ off: 'Off', daily: 'Daily', weekly: 'Weekly (default)', monthly: 'Monthly' }[x]}</option>`)}</select></label>
          <span style="padding-bottom:9px">at</span>
          <label class="field" style="margin:0"><select data-change="backup-at" ${d.schedule === 'off' ? 'disabled' : ''} aria-label="Time of the automatic backup" style="width:110px">
            ${d.times.map((x) => html`<option value="${x}" ${x === d.at ? 'selected' : ''}>${x}</option>`)}</select></label>
        </div>
        <div class="dim small" style="margin-top:8px">${d.next ? `Next backup: ${d.next}` : 'No automatic backups.'}</div>
        <div class="notice blue small" style="margin:14px 0 0">For safety, keep backup files secured: store copies in a safe place and protect the encryption password.</div>
      </div>
      <div class="panel panel-pad"><h2>Restore</h2>
        <div class="muted small">Replaces all Coremon data with a backup. The backup is checked first; nothing changes until you confirm. The current data is kept as the before-restore backup.</div>
        ${sources.length ? html`<table class="tbl" style="margin-top:12px"><tbody>${sources.map(([n, b]) => html`<tr><td class="w1"><b>${slotName(n)}</b></td><td>${made(b)}</td>
          <td class="w1"><button class="btn warn sm" data-act="check" data-slot="${n}">Restore…</button></td></tr>`)}</tbody></table>` : html`<div class="dim small" style="margin-top:10px">No local backups yet.</div>`}
        <form class="row" data-submit="check-file" style="margin-top:16px;align-items:flex-end">
          <label class="field">Restore from a downloaded file<input type="file" name="file" accept=".cmbak" required></label>
          <label class="field">Encryption password<input type="password" name="pw" autocomplete="off" required style="width:200px"></label>
          <button class="btn warn">Check file…</button>
        </form>
      </div>`);
  }
  async function confirmRestore(info) {
    const warn = [];
    if (info.newer_key) warn.push(`${info.newer_key} device${info.newer_key === 1 ? '' : 's'} already trust${info.newer_key === 1 ? 's' : ''} a newer master key and will need a new install command.`);
    if (info.added_since) warn.push(`${info.added_since} device${info.added_since === 1 ? ' was' : 's were'} added after this backup and will no longer be known; ${info.added_since === 1 ? 'it needs' : 'they need'} a new install command.`);
    const body = html`<div>The backup checked out fine:</div>
      <div class="facts" style="margin:10px 0"><div><div class="k">From</div><div class="v">${info.source}</div></div><div><div class="k">Made</div><div class="v">${fmtDate(info.created)}</div></div>
        <div><div class="k">Master version</div><div class="v">${info.version}</div></div><div><div class="k">Users / devices</div><div class="v">${info.users} / ${info.systems}</div></div></div>
      ${warn.map((w) => html`<div class="notice small" style="margin:6px 0">${w}</div>`)}
      <div class="notice red small" style="margin:10px 0 0"><b>Are you really sure?</b> All current Coremon data is replaced by this backup. Everyone is signed out, the master restarts
        (the website is away for a few seconds), and you then sign in with the users and passwords <b>from the backup</b>.</div>`;
    if (!(await confirmBox('Restore this backup?', body, { okText: 'Restore', danger: true }))) return;
    await POST('backups/restore', { token: info.token });
    openModal(html`<h3>Restoring…</h3><div class="row muted" style="margin-top:12px"><span class="spin"></span>The master is restarting with the restored data. This page signs you out when it is back.</div>`);
    const t0 = Date.now();
    await new Promise((res) => setTimeout(res, 3000));
    while (Date.now() - t0 < 120000) {
      try { const r = await fetch('/api/ui/session', { headers: { 'X-Coremon': '1' } }); if (r.ok) break; } catch {}
      await new Promise((res) => setTimeout(res, 1500));
    }
    closeModal();
    location.hash = '#/';
    await boot().catch(() => showLogin());
  }
  return {
    async mount(el) {
      el.innerHTML = r(html`${settingsHead('backups', 'Backups', 'Backups of the Coremon data, to import into a fresh install or to go back to if something goes wrong')}<div class="stack" style="max-width:860px" id="bk"></div>`);
    },
    async refresh() { st.d = await GET('backups'); render(); },
    interval: 15000,
    acts: {
      run: async () => {
        st.busy = true; render();
        try { st.d = await POST('backups/run'); toast('Backup created in slot 1', 'ok'); } finally { st.busy = false; render(); }
      },
      del: async (t) => {
        const n = +t.dataset.slot;
        if (!(await confirmBox(`Delete ${slotName(n).toLowerCase()}?`, 'This backup file is removed for good.', { okText: 'Delete', danger: true }))) return;
        st.d = await POST('backups/delete', { slot: n });
        toast('Backup deleted', 'ok'); render();
      },
      schedule: async (t) => {
        st.d = await POST('backups/schedule', { schedule: t.value });
        toast(t.value === 'off' ? 'Automatic backup off' : `Automatic backup: ${t.value}`, 'ok'); render();
      },
      'backup-at': async (t) => {
        st.d = await POST('backups/schedule', { at: t.value });
        toast(`Automatic backup at ${t.value}`, 'ok'); render();
      },
      download: () => {
        const min = st.d.min_password, max = st.d.max_password;
        openModal(html`<h3>Download backup</h3>
          <div class="muted small" style="margin-top:6px">The file is encrypted with the encryption password you choose here. It is needed to restore the backup and cannot be recovered. Use a long one.</div>
          <form class="form" data-submit="go">
            <label class="field">Code from your authenticator app<input type="text" name="code" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9 ]{6,7}" maxlength="7" required style="max-width:160px"></label>
            <label class="field">Encryption password (${min}–${max} characters)<input type="password" name="pw" autocomplete="new-password" minlength="${min}" maxlength="${max}" required></label>
            <label class="field">Repeat the encryption password<input type="password" name="pw2" autocomplete="new-password" minlength="${min}" maxlength="${max}" required></label>
            <div class="actions"><button type="button" class="btn ghost" data-act="cancel">Cancel</button><button class="btn primary">${icon('download')} Create and download</button></div>
          </form>`, {
          acts: {
            cancel: () => closeModal(),
            go: async (f) => {
              if (f.pw.value !== f.pw2.value) return toast('The encryption passwords do not match', 'err');
              const res = await fetch('/api/ui/backups/download', { method: 'POST', headers: { 'X-Coremon': '1', 'Content-Type': 'application/json' },
                body: JSON.stringify({ code: f.code.value.replace(/\s/g, ''), password: f.pw.value }) });
              if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
              const blob = await res.blob();
              const name = (res.headers.get('Content-Disposition') || '').match(/filename="([^"]+)"/)?.[1] || 'coremon-backup.cmbak';
              const a = document.createElement('a');
              a.href = URL.createObjectURL(blob);
              a.download = name;
              document.body.appendChild(a); a.click(); a.remove();
              setTimeout(() => URL.revokeObjectURL(a.href), 10000);
              closeModal();
              toast(`Downloaded ${name}`, 'ok');
            },
          },
        });
        $('.modal input[name=code]')?.focus();
      },
      check: async (t) => confirmRestore(await POST('backups/check', { slot: +t.dataset.slot })),
      'check-file': async (f) => {
        const fd = new FormData();
        fd.append('file', f.file.files[0]);
        fd.append('password', f.pw.value);
        const res = await fetch('/api/ui/backups/check-file', { method: 'POST', headers: { 'X-Coremon': '1' }, body: fd });
        if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
        await confirmRestore(await res.json());
      },
    },
  };
}

function qrSVG(rows) {
  const n = rows.length, q = 4;
  let d = '';
  rows.forEach((row, y) => { for (let x = 0; x < n; x++) if (row[x] === '1') d += `M${x + q},${y + q}h1v1h-1z`; });
  return raw(`<svg class="qr" viewBox="0 0 ${n + 2 * q} ${n + 2 * q}" shape-rendering="crispEdges" role="img" aria-label="QR code"><rect width="100%" height="100%" fill="#fff"/><path d="${d}" fill="#000"/></svg>`);
}

function SettingsAccount() {
  const st = { enroll: null };
  function tfaBox() {
    const u = session.user || {};
    const codeField = html`<label class="field">Code from the app<input type="text" name="code" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9 ]{6,7}" maxlength="7" required style="max-width:160px"></label>`;
    let body;
    if (u.two_fa) {
      body = html`<div class="row"><span class="badge ok">${icon('check')} on</span><span class="muted small">${u.two_fa_since ? 'since ' + fmtDate(u.two_fa_since) : ''}</span></div>
        <form class="form" data-submit="tfa-disable">${codeField}<div style="margin-top:8px"><button class="btn danger">Turn off 2FA</button></div></form>`;
    } else if (st.enroll) {
      const key = st.enroll.secret.replace(/(.{4})/g, '$1 ').trim();
      body = html`<div class="muted small">1. Scan this QR code with your authenticator app (Google or Microsoft Authenticator, 2FAS Auth, …).</div>
        <div class="qrbox">${qrSVG(st.enroll.qr)}</div>
        <div class="muted small">Can't scan? Enter this key by hand (time-based, 6 digits):</div>
        <code class="tfakey">${key}</code>
        <form class="form" data-submit="tfa-enable"><div class="muted small">2. Enter the code the app now shows to confirm.</div>${codeField}
          <div class="row" style="margin-top:8px"><button class="btn primary">Turn on 2FA</button><button type="button" class="btn ghost" data-act="tfa-cancel">Cancel</button></div></form>`;
    } else {
      body = html`<div class="row"><span class="badge mute">off</span></div>
        <div class="muted small" style="margin-top:8px">With 2FA, signing in also asks for a 6-digit code from an authenticator app on your phone.</div>
        <div style="margin-top:12px"><button class="btn primary" data-act="tfa-start">${icon('shield')} Turn on 2FA</button></div>`;
    }
    setHTML($('#tfa'), html`<h2>Two-factor authentication (2FA)</h2>${body}`);
    $('#tfa input[name=code]')?.focus();
  }
  const loadSessions = async () => {
    const list = await GET('account/sessions');
    setHTML($('#sess'), html`<h2>Active sessions</h2><div class="muted small">Where you are signed in now.</div>${sessionRows(list)}
      ${list.length > 1 ? html`<div style="margin-top:12px"><button type="button" class="btn warn" data-act="sess-all">Sign out everywhere else</button></div>` : ''}`);
  };
  return {
    mount(el) {
      el.innerHTML = r(html`${settingsHead('account', 'My Account', `Signed in as ${session.user?.name} (${roleLabel(session.user?.role)})`)}
        ${session.initial_password ? html`<div class="notice">You are still using the generated initial password — please change it.</div>` : ''}
        <div class="stack" style="max-width:480px">
        <div class="panel panel-pad previn"><span class="previn-ic">${icon('clock')}</span>
          <div><div class="previn-lbl">Previous sign-in</div>
          ${session.prev_login ? html`<div class="previn-when">${fmtDate(session.prev_login)} <span class="previn-ago">${ago(session.prev_login)}</span></div>
            <div class="previn-ip">from <span class="mono">${session.prev_ip || 'an unknown address'}</span></div>`
    : html`<div class="previn-when">This is your first sign-in</div><div class="previn-ip">Next time, your previous sign-in shows here.</div>`}</div></div>
        <div class="panel panel-pad" id="sess"></div>
        <div class="panel panel-pad"><h2>Notification email</h2>
          <form class="form" data-submit="email" style="margin-top:0">
            <label class="field">Email address<input type="email" name="email" value="${session.notify_email || ''}" maxlength="254" autocomplete="email" placeholder="name@example.com"></label>
            <div style="margin-top:8px"><button class="btn primary">Save</button></div>
          </form>
        </div>
        <div class="panel panel-pad"><h2>Change password</h2>
          <form class="form" data-submit="pw" style="margin-top:0">
            <label class="field">Current password<input type="password" name="cur" autocomplete="current-password" required></label>
            <label class="field">New password (${pwRange()})<input type="password" name="new" autocomplete="new-password" minlength="${pwMin()}" maxlength="${pwMax()}" required></label>
            <label class="field">Repeat new password<input type="password" name="new2" autocomplete="new-password" minlength="${pwMin()}" maxlength="${pwMax()}" required></label>
            <div style="margin-top:8px"><button class="btn primary">Change password</button></div>
          </form>
        </div>
        <div class="panel panel-pad" id="tfa"></div></div>`);
      tfaBox();
    },
    refresh: loadSessions,
    interval: 30000,
    acts: {
      'sess-end': async (t) => { await POST('account/sessions/end', { id: t.dataset.id }); toast('Session signed out', 'ok'); await loadSessions(); },
      'sess-all': async () => { await POST('account/sessions/end', { all: true }); toast('Signed out everywhere else', 'ok'); await loadSessions(); },
      email: async (f) => {
        const res = await POST('account/email', { email: f.email.value.trim() });
        const before = session.notify_email || '';
        session.notify_email = res.email;
        f.email.value = res.email;
        toast(res.email === before ? 'Saved' : res.email ? 'Notification email saved' : 'Notification email removed', 'ok');
      },
      pw: async (f) => {
        if (f.new.value !== f.new2.value) return toast('New passwords do not match', 'err');
        await POSTSEALED('password', { current: f.cur.value, new: f.new.value });
        session.initial_password = false;
        f.reset();
        toast('Password changed', 'ok');
        route();
      },
      'tfa-start': async () => { st.enroll = await POST('account/2fa/start'); tfaBox(); },
      'tfa-cancel': () => { st.enroll = null; tfaBox(); },
      'tfa-enable': async (f) => {
        await POST('account/2fa/enable', { code: f.code.value.replace(/\s/g, '') });
        st.enroll = null;
        session.user = { ...session.user, two_fa: true, two_fa_since: Math.floor(Date.now() / 1000) };
        toast('2FA is on (other sessions signed out)', 'ok');
        tfaBox();
      },
      'tfa-disable': async (f) => {
        await POST('account/2fa/disable', { code: f.code.value.replace(/\s/g, '') });
        session.user = { ...session.user, two_fa: false, two_fa_since: 0 };
        toast('2FA is off', 'ok');
        tfaBox();
      },
    },
  };
}

function SettingsIdentity() {
  const st = { d: null };
  function slot(s) {
    if (s === 'current') return html`<span class="badge ok">${icon('check')} current</span>`;
    if (s === 'new') return html`<span class="badge info">${icon('check')} new</span>`;
    if (s) return html`<span class="badge sec">✗ unknown</span>`;
    return html`<span class="dim">—</span>`;
  }
  function status(a, d) {
    if (!a.reported_at) return html`<span class="dim">not reported yet</span>`;
    if (a.slots.includes('unknown')) return html`<span class="badge sec">trusts an unknown key</span>`;
    if (d.rotating) return a.has_next ? html`<span class="badge ok">ready to switch</span>` : html`<span class="badge upd">waiting for the new key</span>`;
    return a.slots.includes('current') && !a.slots.some((s) => s && s !== 'current') ? html`<span class="badge ok">${icon('check')} correct</span>` : html`<span class="badge upd">updating keys</span>`;
  }
  function render() {
    const d = st.d;
    if (!d) return;
    const ready = d.agents.filter((a) => a.has_next).length;
    setHTML($('#id-keys'), html`
      <div class="panel panel-pad"><h2>Master payload key</h2>
        <div class="muted small">All traffic between master and agents is encrypted and signed with this key, independent of the HTTPS certificate. Agents only accept messages signed by a key they trust.</div>
        ${d.full ? html`<div class="keyrow"><span class="klbl">Current key</span><code class="mono">sha256//${d.current}</code></div>
          ${d.next ? html`<div class="keyrow"><span class="klbl">New key</span><code class="mono">sha256//${d.next}</code><span class="dim small">generated ${fmtDate(d.next_at)}</span></div>` : ''}`
        : html`<div class="dim small" style="margin-top:12px">Key fingerprints are shown to administrators only.${d.rotating ? ` A new key was generated ${fmtDate(d.next_at)} and is being handed to the devices.` : ''}</div>`}
        ${canChange() ? html`<div class="row" style="margin-top:14px">
          ${d.rotating ? html`<span class="muted small">${ready} of ${nOf(d.agents.length, 'device')} have the new key.</span><span class="spacer"></span>
              <button class="btn ghost" data-act="cancel-key">Cancel</button>
              <button class="btn primary" data-act="switch-key">${icon('refresh')} Switch to new key</button>`
            : html`<span class="muted small">Generate a new key if the current one may have leaked. Nothing changes until you switch.</span><span class="spacer"></span>
              <button class="btn" data-act="gen-key">${icon('plus')} Generate new key</button>`}
        </div>` : ''}
        <div class="dim small" style="margin-top:12px">If this key is ever lost (for example a new master without a backup), agents stop connecting. Run a new install command (Devices → Add device) on each device; it updates the stored key.</div>
      </div>
`);
    // The certificate blocks only on load and after a change: the 5 s refresh
    // would otherwise wipe what is being typed in Extra names.
    if (st.certDirty !== false) renderCert(d);
    st.certDirty = false;
    d.agents = d.agents.filter((a) => !(a.core_version && versionLess(a.core_version, '0.3.0')));
    setHTML($('#id-agents'), d.agents.length ? html`<div class="panel"><table class="tbl">
      <thead><tr><th>Device</th><th>Slot 1</th><th>Slot 2</th><th>Status</th><th>Reported</th></tr></thead>
      <tbody>${d.agents.map((a) => html`<tr><td>${agentDot(a)} <a href="#/device/${a.id}"><b>${a.name}</b></a></td>
        <td>${slot(a.slots[0])}</td>
        <td>${slot(a.slots[1])}</td>
        <td>${status(a, d)}</td>
        <td class="muted small">${a.reported_at ? when(a.reported_at) : '—'}</td></tr>`)}</tbody></table></div>`
      : html`<div class="panel empty">No devices yet.</div>`);
  }
  function renderCert(d) {
    const ca = d.ca;
    const nameList = (l) => html`<div class="chips">${l.map((n) => html`<code class="mono certname">${n}</code>`)}</div>`;
    setHTML($('#id-cert'), html`
      <div class="panel panel-pad"><h2>Website certificate (HTTPS)</h2>
        <div class="muted small">Carries the website traffic, signed by the Coremon CA below.</div>
        ${d.full ? html`<div class="keyrow"><span class="klbl">Fingerprint</span><code class="mono">sha256//${d.https}</code></div>` : ''}
        <div class="keyrow"><span class="klbl">Valid</span><span>${fmtDate(d.cert_from)} – ${fmtDate(d.cert_until)}
          ${d.cert_until - now() < d.cert_renew_days * 86400 ? html` <span class="badge upd xs">renewing soon</span>` : ''}</span></div>
        <div class="keyrow"><span class="klbl">Automatic names</span>${nameList(d.cert_auto)}</div>
        ${canChange() ? html`<form class="form" data-submit="save-names" style="margin-top:14px">
            <div class="field">Extra names<textarea name="names" rows="4" spellcheck="false" placeholder="coremon.example.org&#10;10.20.0.5">${d.cert_names.join('\n')}</textarea></div>
            <div class="dim small">One per line: DNS names (a wildcard only as the first part, like *.lan.example.org) and IP addresses, at most 20. Saving issues the certificate again right away.</div>
            <div class="row"><button class="btn primary">Save</button><span class="spacer"></span>
              <span class="muted small">Renewed automatically ${d.cert_renew_days} days before it expires.</span>
              <button type="button" class="btn" data-act="new-cert">${icon('refresh')} Generate new certificate</button></div>
          </form>`
        : html`<div class="keyrow"><span class="klbl">Extra names</span>${d.cert_names.length ? nameList(d.cert_names) : html`<span class="dim">none</span>`}</div>`}
      </div>
      ${ca ? html`<div class="panel panel-pad" style="margin-top:18px"><h2>Coremon CA</h2>
        <div class="muted small">Import this certificate once on each computer and phone that opens this website. Browsers there then trust the website without a warning, also after renewals and name changes.</div>
        <div class="keyrow"><span class="klbl">Name</span><span>${ca.name}</span></div>
        <div class="keyrow"><span class="klbl">SHA-256</span><span class="kval"><code class="mono">${ca.fingerprint}</code></span></div>
        <div class="keyrow"><span class="klbl">Valid</span><span>${fmtDate(ca.from)} – ${fmtDate(ca.until)}</span></div>        <div class="row" style="margin-top:14px"><button class="btn primary" data-act="ca-download">${icon('download')} Download CA certificate</button><span class="spacer"></span>
          ${ifChange(html`<button class="btn" data-act="new-ca">${icon('refresh')} Generate new CA</button>`)}</div>
        <details class="caimport" style="margin-top:14px"><summary>How to import it</summary>
          <div class="small">Compare the SHA-256 above with what the system shows before trusting it.
          <ul>
            <li><b>Windows</b>: open <code>coremon-ca.crt</code> → Install Certificate → Local Machine (or Current User) → Place all certificates in: <i>Trusted Root Certification Authorities</i>. Chrome and Edge use it after a restart.</li>
            <li><b>macOS</b>: open it in Keychain Access (System keychain), double-click Coremon CA → Trust → <i>When using this certificate: Always Trust</i>.</li>
            <li><b>Linux</b> (Debian, Ubuntu): <code>sudo cp coremon-ca.crt /usr/local/share/ca-certificates/ &amp;&amp; sudo update-ca-certificates</code>. Chrome on Linux uses its own list: Settings → Privacy and security → Security → Manage certificates → Authorities → Import.</li>
            <li><b>Firefox</b> (all systems): Settings → Privacy &amp; Security → Certificates → View Certificates → Authorities → Import, tick <i>Trust this CA to identify websites</i>.</li>
            <li><b>Android</b>: Settings → Security → Encryption &amp; credentials → Install a certificate → CA certificate, then pick the file.</li>
            <li><b>iPhone, iPad</b>: open the file from the Files app or Safari and allow the profile, install it under Settings → General → VPN &amp; Device Management, then turn on Coremon CA under Settings → General → About → Certificate Trust Settings.</li>
          </ul>
          After a new CA, remove the old Coremon CA and import the new one.</div></details>
      </div>` : ''}`);
  }
  async function act(action, body = {}) {
    st.d = await POST('identity/' + action, body);
    st.certDirty = true;
    render();
  }
  return {
    interval: 5000,
    mount(el) {
      el.innerHTML = r(html`${settingsHead('identity', 'Identity', 'How agents recognise this master')}
        <div class="stack" style="max-width:1000px"><div id="id-keys"></div><div id="id-cert"></div>
          <div><h2 style="font-size:15px;margin:6px 0 12px">Keys per device</h2><div id="id-agents"></div></div></div>`);
    },
    async refresh() { st.d = await GET('identity'); render(); },
    acts: {
      'gen-key': async () => {
        if (!(await confirmBox('Generate a new master key?', 'The master keeps using the current key. The new key is sent to every device over its current, verified connection; you switch when they all have it.', { okText: 'Generate' }))) return;
        await act('generate'); toast('New key generated — distributing to devices', 'ok');
      },
      'new-cert': async () => {
        if (!(await confirmBox('Generate a new HTTPS certificate?', html`The current certificate is replaced by a new one signed by the Coremon CA, valid for 1 year. It is used immediately.
          <ul style="margin:10px 0 0 18px"><li>Browsers that trust the Coremon CA accept it without a warning; others show the warning once more.</li>
          <li>Agents and install commands are not affected.</li></ul>`, { okText: 'Generate new certificate' }))) return;
        await act('cert');
        toast('New certificate in use', 'ok');
      },
      'save-names': async (f) => {
        await act('names', { names: [f.names.value] });
        toast('Names saved; the new certificate is in use', 'ok');
      },
      'new-ca': async () => {
        if (!(await confirmBox('Generate a new Coremon CA?', html`A new CA replaces the current one, and the website certificate is issued again, signed by it.
          <ul style="margin:10px 0 0 18px"><li>Everyone who imported the current CA gets the warning again until they import the new one (and should remove the old one).</li>
          <li>Do this when the CA key may have leaked.</li>
          <li>Agents and install commands are not affected.</li></ul>`, { okText: 'Generate new CA', danger: true }))) return;
        await act('ca');
        toast('New Coremon CA in use — download and import it again', 'ok');
      },
      'ca-download': async () => {
        const res = await fetch('/api/ui/identity/ca.crt', { headers: { 'X-Coremon': '1' } });
        if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
        const a = document.createElement('a');
        a.href = URL.createObjectURL(await res.blob());
        a.download = 'coremon-ca.crt';
        document.body.appendChild(a); a.click(); a.remove();
        setTimeout(() => URL.revokeObjectURL(a.href), 10000);
      },
      'cancel-key': async () => {
        if (!(await confirmBox('Cancel the new key?', 'The new key is discarded and devices remove it again. The current key stays in use.', { okText: 'Discard new key', danger: true }))) return;
        await act('cancel'); toast('New key discarded', 'ok');
      },
      'switch-key': async () => {
        const missing = st.d.agents.filter((a) => !a.has_next);
        if (!missing.length) {
          if (!(await confirmBox('Switch to the new key?', 'The master starts using the new key and the old key is deleted. Devices reconnect with the new key and remove the old one.', { okText: 'Switch' }))) return;
          await act('switch'); toast('Switched to the new key', 'ok'); return;
        }
        await new Promise((resolve) => {
          openModal(html`<h3>Not all devices have the new key</h3>
            <div class="notice red" style="margin:12px 0 0">${missing.length === 1 ? 'This device has' : `These ${missing.length} devices have`} not reported the new key and will <b>lose contact</b> after the switch:
              <ul>${missing.map((a) => html`<li><b>${a.name}</b> — ${a.online ? 'waiting for the new key' : 'offline'}</li>`)}</ul>
              They can be reconnected later with a new install command.</div>
            <div class="actions"><button class="btn primary" data-act="no" autofocus>Cancel</button><button class="btn danger" data-act="yes">Switch anyway</button></div>`, {
            acts: {
              no: () => { closeModal(); },
              yes: async () => { closeModal(); try { await act('switch', { force: true }); toast('Switched to the new key', 'ok'); } catch (e) { fail(e); } },
            },
            onClose: resolve,
          });
        });
      },
    },
  };
}

boot().catch(() => showLogin());
