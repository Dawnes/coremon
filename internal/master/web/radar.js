// The backdrop of the sign-in screens: a turning wireframe globe in the
// logo's cyan with the continents (Natural Earth coastlines, public domain, in
// coast.txt), a few decorative blips over cities with a typed contact log,
// corner read-outs, a faint grid with edge ticks and scanlines. Nothing on it
// is real data. It stops by itself
// once its canvas leaves the page, and stands still with "reduce motion".

// The logo's colours: cyan for the globe, violet for the blips.
const LINE = '34, 211, 238';
const BLIP = '167, 139, 250';
const TURN = 30; // seconds per rotation
const TILT = 18; // degrees the north pole leans towards the viewer
const FPS = 30;
const D2R = Math.PI / 180;

let coast = null; // [[lon, lat], ...] per line, in degrees
async function loadCoast() {
  if (coast) return coast;
  try {
    const t = await (await fetch('/coast.txt', { cache: 'force-cache' })).text();
    const abc = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';
    const v = (s, i) => abc.indexOf(s[i]) * 64 + abc.indexOf(s[i + 1]);
    coast = t.trim().split(' ').map((l) => {
      const pts = [];
      for (let i = 0; i + 3 < l.length; i += 4) pts.push([v(l, i) / 4 - 180, v(l, i + 2) / 4 - 90]);
      return pts;
    });
  } catch { coast = []; }
  return coast;
}

// Lines of the graticule: meridians every 20°, a few parallels and the equator.
function graticule() {
  const mer = [], par = [];
  for (let lon = -180; lon < 180; lon += 20) {
    const l = [];
    for (let lat = -90; lat <= 90; lat += 3) l.push([lon, lat]);
    mer.push(l);
  }
  for (const lat of [-60, -30, 0, 30, 60]) {
    const l = [];
    for (let lon = -180; lon <= 180; lon += 3) l.push([lon, lat]);
    par.push({ lat, l });
  }
  return { mer, par };
}

// Where blips show up: 50 cities [name, lon, lat], mostly well inland so
// they sit on land rather than on the coastline; a few large coastal ones.
// Amsterdam and New York are drawn a little inland; the contact log shows
// their real position (the 4th and 5th values). No Antarctica or Greenland.
const SPOTS = [
  // Americas
  ['DENVER', -104.99, 39.74], ['DALLAS', -96.8, 32.78], ['KANSAS CITY', -94.58, 39.1], ['CHICAGO', -87.63, 41.88], ['ATLANTA', -84.39, 33.75],
  ['CALGARY', -114.07, 51.05], ['MEXICO CITY', -99.13, 19.43], ['BOGOTA', -74.07, 4.71], ['BRASILIA', -47.88, -15.79], ['LA PAZ', -68.15, -16.5],
  ['SAO PAULO', -46.63, -23.55], ['CORDOBA', -64.18, -31.42],
  // Europe
  ['MADRID', -3.7, 40.42], ['PARIS', 2.35, 48.86], ['BERLIN', 13.4, 52.52], ['VIENNA', 16.37, 48.21], ['WARSAW', 21.01, 52.23], ['KYIV', 30.52, 50.45],
  ['MOSCOW', 37.62, 55.75], ['YEKATERINBURG', 60.6, 56.84],
  // Africa
  ['BAMAKO', -8.0, 12.64], ['NIAMEY', 2.11, 13.51], ['KHARTOUM', 32.53, 15.5], ['ADDIS ABABA', 38.76, 9.03], ['KAMPALA', 32.58, 0.35],
  ['NAIROBI', 36.82, -1.29], ['KINSHASA', 15.27, -4.32], ['LUSAKA', 28.32, -15.39], ['JOHANNESBURG', 28.05, -26.2],
  // Middle East and Asia
  ['ANKARA', 32.85, 39.93], ['RIYADH', 46.68, 24.71], ['TEHRAN', 51.39, 35.69], ['KABUL', 69.21, 34.56], ['ALMATY', 76.89, 43.24],
  ['NOVOSIBIRSK', 82.92, 55.03], ['DELHI', 77.21, 28.61], ['HYDERABAD', 78.49, 17.39], ['ULAANBAATAR', 106.91, 47.89], ['CHENGDU', 104.07, 30.57],
  ['XIAN', 108.94, 34.34], ['WUHAN', 114.31, 30.59],
  // Australia
  ['ALICE SPRINGS', 133.88, -23.7],
  // Coastal
  ['AMSTERDAM', 5.95, 52.21, 4.9, 52.37], ['NEW YORK', -75.0, 41.4, -74.01, 40.71], ['LONDON', -0.13, 51.51], ['TOKYO', 139.69, 35.69],
  ['SHANGHAI', 121.47, 31.23], ['MUMBAI', 72.88, 19.08], ['SYDNEY', 151.21, -33.87], ['LOS ANGELES', -118.24, 34.05],
];
const NAME_W = Math.max(...SPOTS.map((s) => s[0].length));

// "52.4N 004.9E"
function pos(lat, lon) {
  const f = (v, w) => Math.abs(v).toFixed(1).padStart(w, '0');
  return `${f(lat, 4)}${lat < 0 ? 'S' : 'N'} ${f(lon, 5)}${lon < 0 ? 'W' : 'E'}`;
}

// The backdrop: grid, ticks, scanlines and the corner read-outs (HTML).
export function backdrop() {
  return `<div class="radarbg" aria-hidden="true">
    <div class="rb-corner tl rb-log" data-rb-log></div>
    <div class="rb-corner tr"><span data-rb="utc">UTC --:--:--</span><br><span data-rb="local">LOCAL TIME --:--:--</span><br><span data-rb="date"></span></div>
    <div class="rb-corner bl">SYSTEM ONLINE</div>
    <div class="rb-corner br">LINK SECURE</div>
  </div>`;
}

// globe starts drawing on the canvas, and the read-outs in root. offset:
// the master's time zone as seconds east of UTC, for LOCAL TIME.
export async function globe(canvas, root, offset = 0) {
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const lines = await loadCoast();
  const { mer, par } = graticule();
  const ctx = canvas.getContext('2d');
  const t0 = performance.now();
  const blips = [];
  const set = (k, v) => { const el = root?.querySelector(`[data-rb="${k}"]`); if (el && el.textContent !== v) el.textContent = v; };
  let last = 0, size = 0, dpr = 1;

  function fit() {
    const w = canvas.clientWidth;
    dpr = Math.min(window.devicePixelRatio || 1, 2);
    if (w && (w !== size || canvas.width !== Math.round(w * dpr))) {
      size = w;
      canvas.width = canvas.height = Math.round(w * dpr);
    }
  }

  // A new blip at a city on (or just turning onto) the near side; the globe
  // turns west to east, so spots west of the centre come into view.
  function spawn(lon0, now) {
    const free = SPOTS.filter((s) => {
      const d = ((s[1] - lon0 + 540) % 360) - 180;
      return d > -110 && d < 40 && !blips.some((b) => b.spot === s);
    });
    if (!free.length) return false;
    const spot = free[Math.floor(Math.random() * free.length)];
    blips.push({ spot, lon: spot[1], lat: spot[2], born: now, life: 6 + Math.random() * 4, logged: false });
    return true;
  }

  // The contact log (top left): a line per blip once it shows on the near
  // side, typed out; at most 4 lines, the newest at the bottom and brightest,
  // the oldest fading out at the top.
  const logEl = root?.querySelector('[data-rb-log]');
  const two = (n) => String(n).padStart(2, '0');
  const hms = (x) => `${two(x.getUTCHours())}:${two(x.getUTCMinutes())}:${two(x.getUTCSeconds())}`;
  // Contacts are typed one after another.
  const queue = [];
  let typing = false;
  function contact(spot) {
    queue.push(spot);
    if (!typing) next();
  }
  function next() {
    const spot = queue.shift();
    typing = !!spot;
    if (!spot || !logEl || !logEl.isConnected) { typing = false; return; }
    const [name, , , rlon = spot[1], rlat = spot[2]] = spot;
    const text = `${hms(new Date(Date.now() + offset * 1000))}  CONTACT  ${name.padEnd(NAME_W)}  ${pos(rlat, rlon)}`;
    const line = document.createElement('div');
    line.className = 'rb-line';
    const t = document.createElement('span'), cur = document.createElement('span');
    cur.className = 'rb-cur';
    cur.textContent = '█';
    line.append(t, cur);
    for (const c of logEl.querySelectorAll('.rb-cur')) c.remove();
    logEl.append(line);
    const live = [...logEl.querySelectorAll('.rb-line:not(.out)')];
    while (live.length > 4) {
      const old = live.shift();
      old.classList.add('out');
      setTimeout(() => old.remove(), 700);
    }
    live.forEach((l, i) => { l.style.opacity = [1, 0.72, 0.5, 0.34][live.length - 1 - i]; });
    if (still) { t.textContent = text; next(); return; }
    let i = 0;
    const tick = setInterval(() => {
      if (!line.isConnected) { clearInterval(tick); typing = false; return; }
      if (i >= text.length) { clearInterval(tick); setTimeout(next, 250); return; }
      t.textContent = text.slice(0, ++i);
    }, 30);
  }

  function draw(now) {
    fit();
    if (!size) return;
    const sec = (now - t0) / 1000;
    // Turning west to east, like the real thing: the centre longitude goes down.
    const lon0 = still ? 10 : 180 - ((sec * 360) / TURN) % 360;
    const phi0 = TILT * D2R, sp0 = Math.sin(phi0), cp0 = Math.cos(phi0);
    const R = (size / 2 - 6) * dpr, cx = (size / 2) * dpr, cy = cx;
    // Orthographic projection; z > 0 is the near side.
    const proj = (lon, lat) => {
      const l = (lon - lon0) * D2R, p = lat * D2R, cl = Math.cos(l), cp = Math.cos(p), spp = Math.sin(p);
      return [cx + R * cp * Math.sin(l), cy - R * (cp0 * spp - sp0 * cp * cl), sp0 * spp + cp0 * cp * cl];
    };
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.lineCap = ctx.lineJoin = 'round';

    // Lines in two passes: the far side faint, the near side bright.
    const stroke = (list, near, alpha, width, glow) => {
      ctx.beginPath();
      for (const l of list) {
        let prev = null;
        for (const [lon, lat] of l) {
          const p = proj(lon, lat);
          const on = near ? p[2] >= 0 : p[2] < 0;
          if (on && prev) ctx.lineTo(p[0], p[1]);
          else if (on) ctx.moveTo(p[0], p[1]);
          prev = on ? p : null;
        }
      }
      ctx.strokeStyle = `rgba(${LINE}, ${alpha})`;
      ctx.lineWidth = width * dpr;
      ctx.shadowColor = glow ? `rgba(${LINE}, 0.8)` : 'transparent';
      ctx.shadowBlur = glow ? glow * dpr : 0;
      ctx.stroke();
    };
    const eq = par.filter((x) => x.lat === 0).map((x) => x.l), others = par.filter((x) => x.lat !== 0).map((x) => x.l);
    stroke(mer, false, 0.07, 1, 0);
    stroke(others, false, 0.05, 1, 0);
    stroke(lines, false, 0.12, 1, 0);
    // The rim, with a soft halo.
    const halo = ctx.createRadialGradient(cx, cy, R * 0.85, cx, cy, R * 1.08);
    halo.addColorStop(0, `rgba(${LINE}, 0)`);
    halo.addColorStop(0.7, `rgba(${LINE}, 0.10)`);
    halo.addColorStop(1, `rgba(${LINE}, 0)`);
    ctx.fillStyle = halo;
    ctx.shadowBlur = 0;
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.beginPath();
    ctx.arc(cx, cy, R, 0, Math.PI * 2);
    ctx.strokeStyle = `rgba(${LINE}, 0.55)`;
    ctx.lineWidth = 1.2 * dpr;
    ctx.shadowColor = `rgba(${LINE}, 0.8)`;
    ctx.shadowBlur = 8 * dpr;
    ctx.stroke();
    stroke(mer, true, 0.28, 1, 0);
    stroke(others, true, 0.2, 1, 0);
    stroke(eq, true, 0.45, 1, 3);
    stroke(lines, true, 0.95, 1.3, 6);

    // Blips: fade in, turn with the globe, pulse, fade out.
    if (!still || !blips.length) {
      for (let i = blips.length - 1; i >= 0; i--) if (sec - blips[i].born > blips[i].life) blips.splice(i, 1);
      while (blips.length < 3 || (blips.length < 5 && Math.random() < 0.005)) if (!spawn(lon0, sec)) break;
    }
    for (const b of blips) {
      const p = proj(b.lon, b.lat);
      if (p[2] < 0.05) continue;
      if (!b.logged) { b.logged = true; contact(b.spot); }
      const age = sec - b.born, env = still ? 1 : Math.min(1, age / 0.8, (b.life - age) / 1.2);
      const ph = still ? 0.3 : (age % 1.4) / 1.4;
      ctx.shadowColor = `rgba(${BLIP}, 0.9)`;
      ctx.shadowBlur = 10 * dpr;
      ctx.fillStyle = `rgba(${BLIP}, ${0.95 * env})`;
      ctx.beginPath();
      ctx.arc(p[0], p[1], 2.6 * dpr, 0, Math.PI * 2);
      ctx.fill();
      ctx.shadowBlur = 0;
      ctx.strokeStyle = `rgba(${BLIP}, ${0.7 * env * (1 - ph)})`;
      ctx.lineWidth = 1 * dpr;
      ctx.beginPath();
      ctx.arc(p[0], p[1], (3 + ph * 14) * dpr, 0, Math.PI * 2);
      ctx.stroke();
    }

    // The read-outs.
    const d = new Date(), l = new Date(d.getTime() + offset * 1000);
    set('utc', `UTC ${hms(d)}`);
    set('local', `LOCAL TIME ${hms(l)}`);
    set('date', `${l.getUTCFullYear()}-${two(l.getUTCMonth() + 1)}-${two(l.getUTCDate())}`);
  }

  function frame(now) {
    if (!canvas.isConnected) return; // the page moved on: stop
    if (now - last >= 1000 / FPS) { last = now; draw(now); }
    requestAnimationFrame(frame);
  }
  if (still) {
    draw(performance.now());
    // Only the clock moves; redrawn on resize.
    const tick = setInterval(() => { if (!canvas.isConnected) clearInterval(tick); else draw(performance.now()); }, 1000);
  } else requestAnimationFrame(frame);
}
