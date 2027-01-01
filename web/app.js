'use strict';
const main = document.getElementById('main'), topbar = document.getElementById('side');
let me = null, leave = null, turn = 0;
let routeQuiet = false, quietAsk = 0; // a page drawn again because Plex changed: see "live" below
// The name a person goes by: their "Name to show" from BackTrackarr when there
// is one, else their own. Only for showing; what's sent stays the real name.
let moreNames = [];
let lastOut = null; // a title just left out of a smart list, for Undo
const person = n => { if (!n) return n; const k = String(n).toLowerCase(), x = [...moreNames, ...((me && me.names) || [])].find(x => x && x.display && String(x.name).toLowerCase() === k); return x ? x.display : n; };

// h builds elements. Text always goes in as text, never as HTML.
function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'value' || k === 'checked' || k === 'className' || k === 'disabled' || k === 'selected') e[k] = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  e.append(...kids.flat(9).filter(k => k != null && k !== false).map(k => k instanceof Node ? k : String(k)));
  return e;
}
async function api(path, body, method, signal) {
  const q = quietAsk ? { 'X-Frontarr-Quiet': '1' } : {}; // the page asking by itself isn't someone being here: see lock.go
  const r = await fetch('/api/' + path, body === undefined && !method ? { headers: q, signal } : { signal, method: method || 'POST', headers: { 'Content-Type': 'application/json', ...q }, body: JSON.stringify(body || {}) });
  const j = await r.json().catch(() => ({}));
  if (r.status === 401 && me && me.signedIn) { me = null; start(); }
  if (path === 'progress' && body && body.state === 'playing') hereNow(); // watching is being here
  if (r.status === 423) { // see lock.js
    if (j.confirm) { await again(); return api(path, body, method); }
    if (j.locked) wasLocked();
  }
  if (!r.ok) throw Object.assign(new Error(j.error || 'Something went wrong.'), { signedOut: r.status === 401, status: r.status });
  return j;
}
let toastTimer;
function toast(t, ms) {
  const e = document.getElementById('toast');
  e.textContent = t; e.className = 'on';
  clearTimeout(toastTimer); toastTimer = setTimeout(() => e.className = '', ms || 4000);
}
const tryIt = fn => async ev => { try { await fn(ev); } catch (e) { toast(e.message); } };
const plural = (n, one, many) => n.toLocaleString() + ' ' + (n === 1 ? one : many || one + 's');
const clock = s => { s = Math.max(0, Math.floor(s)); const p = n => String(n).padStart(2, '0'), H = Math.floor(s / 3600); return (H ? H + ':' + p(Math.floor(s / 60) % 60) : Math.floor(s / 60)) + ':' + p(s % 60); };
const mins = ms => { const m = Math.round(ms / 60000); return m >= 60 ? Math.floor(m / 60) + ' h ' + (m % 60) + ' min' : m + ' min'; };
const epNo = c => 'S' + c.season + ' E' + c.episode;
const ago = t => { if (!t) return 'never'; const m = Math.round((Date.now() / 1000 - t) / 60); return m < 1 ? 'just now' : m < 60 ? plural(m, 'minute') + ' ago' : m < 2880 ? plural(Math.round(m / 60), 'hour') + ' ago' : plural(Math.round(m / 1440), 'day') + ' ago'; };

// One of Plex's pictures to choose from that didn't come is asked for once more.
function retryPic(e) {
  const i = e.target;
  if (i.dataset.again || !i.isConnected) return i.remove();
  i.dataset.again = '1';
  const src = i.src;
  setTimeout(() => { if (i.isConnected) { i.removeAttribute('src'); i.src = src; } else i.remove(); }, 1500 + Math.random() * 2000);
}
function pic(path, kind, name) {
  const p = h('div', { className: 'pic' }, name);
  if (path && !path.startsWith('/:/')) p.append(pictures.add('/img?k=' + kind + '&p=' + encodeURIComponent(path)));
  return p;
}
// Each card remembers its title, so cards can be chosen several at a time.
const cardOf = new WeakMap();
function card(c) { const e = cardEl(c); cardOf.set(e, c); return e; }
function cardEl(c) {
  const ep = c.type === 'episode';
  if (['artist', 'album', 'track'].includes(c.type)) return h('a', { className: 'card square', href: '#/title/' + c.key, title: c.title, onclick: c.type === 'track' ? e => { e.preventDefault(); listen([c], 0); } : null }, pic(c.showThumb || c.thumb, 'poster', c.title), h('b', {}, c.title), h('small', {}, c.type === 'artist' ? '' : c.show || c.year || ''));
  const p = pic(ep ? c.showThumb || c.thumb : c.thumb, 'poster', ep ? c.show : c.title);
  if (c.left) p.append(h('span', { className: 'mark', title: c.left + ' unwatched' }, c.left));
  else if (c.watched) p.append(h('span', { className: 'mark', title: 'Watched' }, '✓'));
  if (c.offset && c.duration) p.append(h('div', { className: 'prog' }, h('i', { style: 'width:' + Math.min(100, c.offset / c.duration * 100) + '%' })));
  return h('a', { className: 'card', href: '#/title/' + c.key, title: c.title }, p, h('b', {}, ep ? c.show : c.title), h('small', {}, ep ? epNo(c) + ' · ' + c.title : c.note || c.year || ''));
}
const grid = cs => h('div', { className: 'grid' }, cs.map(card));
// Plex's addresses: shown as text with Change; nothing changes until Save, and
// Save first tries each address and says next to it whether it works.
function plexAddresses(d, plexNow) {
  const box = h('div', {}), modes = { auto: 'Automatic', home: 'Home only', away: 'Away only' };
  const view = () => {
    const line = (t, v, on) => h('div', { className: 'plan' }, h('span', { className: 'dim' }, t), h('span', {}, v || h('span', { className: 'dim' }, 'Not set')), on ? h('span', { className: 'badge' }, 'In use') : h('span'));
    box.replaceChildren(h('p', { className: 'dim', role: 'status' }, plexNow(d)),
      line('Home', d.home, d.works && d.using === 'home'), line('Away', d.away, d.works && d.using === 'away'), line('Use', modes[d.mode] || modes.auto, false),
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: edit }, 'Change'),
        d.before && (d.before.home || d.before.away) && h('button', { onclick: tryIt(async () => { if (confirm('Put back the addresses from before the last change?\nHome: ' + (d.before.home || 'not set') + '\nAway: ' + (d.before.away || 'not set'))) { d = await api('addresses', { home: d.before.home, away: d.before.away, mode: d.before.mode || 'auto' }); toast(plexNow(d)); view(); } }) }, 'Put back')));
  };
  const edit = () => {
    const one = (label, v, eg) => { const i = h('input', { type: 'text', value: v || '', placeholder: eg, autocomplete: 'off', spellcheck: false, style: 'width:min(100%,360px)' }), say = h('small', { role: 'status' }); return { i, say, el: h('label', { className: 'addr' }, h('b', {}, label), i, h('small', { className: 'dim' }, 'For example ' + eg), say) }; };
    const home = one('Home address', d.home, '192.168.1.20 or http://192.168.1.20:32400'), away = one('Away address', d.away, 'plex.example.com or https://plex.example.com');
    let mode = d.mode || 'auto';
    const pick = pickList('Use', Object.entries(modes), mode, e => { mode = e.target.value; });
    const anyway = h('button', { hidden: true }, 'Save anyway'), save = h('button', { className: 'main-btn' }, 'Save');
    const store = async () => { d = await api('addresses', { home: home.i.value, away: away.i.value, mode }); toast('Saved. ' + plexNow(d)); view(); };
    [home.i, away.i].forEach(i => i.addEventListener('input', () => { anyway.hidden = true; }));
    save.onclick = tryIt(async () => {
      save.disabled = true; save.textContent = 'Trying…';
      try {
        const r = await api('addresses/test', { home: home.i.value, away: away.i.value });
        let ok = true;
        for (const [x, k] of [[home, 'home'], [away, 'away']]) {
          const t = r[k]; if (t.address) x.i.value = t.address;
          x.say.textContent = t.why || ''; x.say.className = t.ok ? 'good' : 'bad';
          if (!t.ok) ok = false;
        }
        if (!home.i.value.trim() && !away.i.value.trim()) throw new Error('Give at least one address.');
        if (ok) await store(); else { anyway.hidden = false; anyway.onclick = tryIt(store); toast('Not saved yet: one address doesn’t work from here.'); }
      } finally { save.disabled = false; save.textContent = 'Save'; }
    });
    box.replaceChildren(home.el, away.el, h('label', { className: 'bar' }, h('span', {}, 'Use'), pick), h('div', { className: 'bar' }, save, anyway, h('button', { onclick: view }, 'Cancel')));
    home.i.focus();
  };
  view();
  return box;
}
function field(label, el) { el.setAttribute('aria-label', label); return el; }
const pickList = (label, opts, value, on) => field(label, h('select', { onchange: on }, opts.map(([v, t]) => h('option', { value: v, selected: v === value }, t))));

// ---- pages ----
async function start() {
  liveClose();
  try { await lockOnOpening(); [me] = await Promise.all([api('me'), themesReady]); if (me.signedIn) { await readLock(); hereNow(); } } catch (e) { main.replaceChildren(h('div', { className: 'gate' }, h('p', { className: 'bad' }, e.message), h('button', { onclick: start }, 'Try again'))); return; }
  if (!me.signedIn) return signIn();
  if (await pickFirst()) return;
  if (me.locked) return lockScreen();
  bedFrom(me.bedtime && me.bedtime.in);
  shelfFor(me.id); look(); sideCarry(); drawTop(); route(); liveOpen();
  if (me.backtrackarr) loadCenter();
  if (me.backtrackarr) loadShelf(); // abs.js
  trackSoon();
}
const icons = { home: 'M3 11l9-8 9 8v10h-6v-6H9v6H3z', search: 'M10 3a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM15.5 15.5L21 21', movie: 'M3 5h18v14H3zM8 5v14M16 5v14M3 12h18', show: 'M3 6h18v12H3zM8 21h8M8 2l4 4 4-4', music: 'M9 18V5l11-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z', audiobook: 'M4 14v-2a8 8 0 0 1 16 0v2M4 14h3v6H4zM17 14h3v6h-3z', photo: 'M3 5h18v14H3zM3 16l5-5 4 4 3-3 6 6M15 9h.01', live: 'M12 12h.01M8 8a6 6 0 0 0 0 8M16 8a6 6 0 0 1 0 8M5 5a10 10 0 0 0 0 14M19 5a10 10 0 0 1 0 14', dvr: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z', star: 'M12 3l2.8 5.8 6.2.9-4.5 4.4 1 6.2-5.5-3-5.5 3 1-6.2L3 9.700l6.2-.9z', smart: 'M4 6h16M7 12h10M10 18h4', list: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01', stack: 'M4 8h16v12H4zM7 4h10', gear: 'M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.2 2.2M16.9 16.9l2.2 2.2M4.9 19.1l2.2-2.2M16.9 7.1l2.2-2.2', copy: 'M4 12a8 8 0 0 1 14-5l2 2M20 4v5h-5M20 12a8 8 0 0 1-14 5l-2-2M4 20v-5h5', menu: 'M4 6h16M4 12h16M4 18h16', check: 'M5 12l5 5L20 7', pulse: 'M3 12h4l3-8 4 16 3-8h4', folder: 'M3 6h6l2 2h10v11H3z', bell: 'M6 9a6 6 0 0 1 12 0c0 6 3 8 3 8H3s3-2 3-8M10 21h4', ask: 'M4 5h16v11H9l-5 4z', down: 'M12 3v12M7 10l5 5 5-5M4 20h16', compass: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM15.500 8.500l-2 5-5 2 2-5z' };
function icon(name) {
  const ns = 'http://www.w3.org/2000/svg', v = document.createElementNS(ns, 'svg'), p = document.createElementNS(ns, 'path');
  v.setAttribute('viewBox', '0 0 24 24'); v.setAttribute('aria-hidden', 'true'); v.setAttribute('class', 'icon'); p.setAttribute('d', icons[name]); v.append(p); return v;
}
// ---- how it looks and what's in the sidebar; saved to your account ----
const prefs = () => me && me.prefs || {};
function look() {
  const p = prefs(), r = document.documentElement, set = (k, v) => r.style.setProperty(k, v);
  paintTheme(); // theme.js
  r.style.fontSize = (p.text || 100) + '%'; set('--card', p.posters ? p.posters + 'px' : ''); if (!p.posters) r.style.removeProperty('--card');
  r.classList.toggle('spaced', !!p.spaced); r.classList.toggle('calm', !!p.calm); r.classList.toggle('bigfocus', !!p.bigfocus); r.classList.toggle('underline', !!p.underline);
}
let saveTimer, unsaved = false;
// Settings belong to the account; another device may have changed them.
async function prefsAgain() {
  if (document.hidden || unsaved || !me || !me.signedIn) return;
  const m = await api('me').catch(() => null);
  if (m && m.locked) return wasLocked();
  if (m && m.signedIn && !unsaved && JSON.stringify(m.prefs) !== JSON.stringify(me.prefs)) { me.prefs = m.prefs; look(); drawTop(); }
}
document.addEventListener('visibilitychange', prefsAgain);
function keep(change) {
  me.prefs = { ...prefs(), ...change }; look(); drawTop();
  clearTimeout(saveTimer); unsaved = true; saveTimer = setTimeout(() => api('prefs', me.prefs).catch(e => toast('Not saved: ' + e.message)).finally(() => { unsaved = false; }), 400);
}
// Only the owner manages libraries, and only those on their own server.
const canManage = sec => me.owner && /^\d+$/.test(sec.id);
// refreshBtn has Plex fetch one title's poster and details again (owner, own server).
const refreshBtn = c => me.owner && /^\d+$/.test(c.key) && h('button', { title: 'Download the poster and details of this title again', onclick: tryIt(async e => { e.currentTarget.disabled = true; await api('refresh/' + c.key, {}); toast('Plex is refreshing “' + c.title + '”. Changes show here in a minute or so.'); }) }, 'Refresh details');
// dropLibrary deletes a library from Plex, once its name is typed.
function dropLibrary(d) {
  const box = field('Library name', h('input', { autocomplete: 'off', spellcheck: 'false', placeholder: d.title, oninput: () => { go.disabled = box.value.trim() !== d.title.trim(); } }));
  const go = h('button', { className: 'main-btn', disabled: true, onclick: tryIt(async () => {
    go.disabled = true;
    try { await api('library/' + d.id, { confirm: box.value }, 'DELETE'); } catch (e) { go.disabled = false; throw e; }
    dlg.close(); toast('“' + d.title + '” was deleted from Plex.'); me = await api('me'); drawTop(); location.hash = '#/libraries';
  }) }, 'Delete library');
  const dlg = ask('Delete “' + d.title + '”?', h('p', {}, 'Plex forgets everything in this library: titles, watch history, ratings and collections. This can’t be undone. Your files stay on disk.'), h('p', {}, 'To go ahead, type the library’s name: ', h('b', {}, d.title)), box, h('div', { className: 'bar' }, go));
  box.focus();
}
// folderList edits a library's folders: one box per folder, as Plex's server sees the path.
function folderList(folders) {
  const box = h('div', { className: 'folders-edit' });
  const row = v => { const r = h('div', { className: 'bar' }, field('Folder', h('input', { value: v || '', placeholder: '/data/movies', spellcheck: 'false', autocomplete: 'off', style: 'width:min(100%,460px)' })), h('button', { onclick: () => { r.remove(); if (!box.children.length) box.append(row('')); } }, 'Remove')); return r; };
  box.append(...(folders.length ? folders : ['']).map(row));
  const add = h('button', { onclick: () => { const r = row(''); box.append(r); r.querySelector('input').focus(); } }, 'Add a folder');
  // Plex shows its own folders, so nothing has to be typed.
  const use = p => { const empty = [...box.querySelectorAll('input')].find(i => !i.value.trim()); if (empty) empty.value = p; else box.append(row(p)); };
  const browse = h('button', { onclick: () => browseFolders(use) }, 'Browse Plex’s folders…');
  return { el: h('div', {}, box, h('p', { className: 'dim' }, 'Choose each folder from Plex, or type it the way the computer running Plex sees it, like /data/movies, or D:\\Movies on Windows.'), h('div', { className: 'bar' }, browse, add)), get: () => [...box.querySelectorAll('input')].map(i => i.value.trim()).filter(Boolean) };
}
// browseFolders walks the folders the computer running Plex can see and hands back the one chosen.
function browseFolders(use) {
  const list = h('div', { className: 'folder-pick', 'aria-live': 'polite' }), here = h('p', { role: 'status' }), up = h('button', {}, 'Up one folder'), take = h('button', { className: 'main-btn' }, 'Use this folder');
  const dlg = ask('Plex’s folders', here, h('div', { className: 'bar' }, up, take), list);
  const go = tryIt(async path => {
    list.replaceChildren(h('p', { className: 'dim' }, 'Asking Plex…'));
    let d;
    try { d = await api('libraries/browse?' + new URLSearchParams({ path })); } catch (e) { list.replaceChildren(h('p', { className: 'bad' }, e.message)); throw e; }
    here.textContent = d.path || 'Drives and starting places';
    up.hidden = !d.path; up.onclick = () => go(d.up);
    take.hidden = !d.path; take.onclick = () => { use(d.path); dlg.close(); };
    list.replaceChildren(...(d.folders.length ? d.folders.map(f => h('button', { onclick: () => go(f.path) }, icon('folder'), h('span', {}, f.title))) : [h('p', { className: 'dim' }, 'No folders in here.')]));
    const first = list.querySelector('button'); if (first) first.focus();
  });
  go('');
}
const libKinds = [['movie', 'Films'], ['show', 'TV'], ['artist', 'Music'], ['photo', 'Photos'], ['video', 'Other videos']];
const languages = [['en-US', 'English (US)'], ['en-GB', 'English (UK)'], ['en-AU', 'English (Australia)'], ['en-CA', 'English (Canada)'], ['de-DE', 'German'], ['fr-FR', 'French'], ['fr-CA', 'French (Canada)'], ['es-ES', 'Spanish'], ['es-MX', 'Spanish (Mexico)'], ['it-IT', 'Italian'], ['nl-NL', 'Dutch'], ['pt-BR', 'Portuguese (Brazil)'], ['pt-PT', 'Portuguese'], ['sv-SE', 'Swedish'], ['da-DK', 'Danish'], ['nb-NO', 'Norwegian'], ['fi-FI', 'Finnish'], ['pl-PL', 'Polish'], ['cs-CZ', 'Czech'], ['hu-HU', 'Hungarian'], ['ru-RU', 'Russian'], ['tr-TR', 'Turkish'], ['ja-JP', 'Japanese'], ['ko-KR', 'Korean'], ['zh-CN', 'Chinese']];
// arrange puts things in the order somebody chose; new ones go last.
const arrange = (list, order) => [...list].sort((a, b) => { const i = x => { const n = (order || []).indexOf(x.id); return n < 0 ? 999 : n; }; return i(a) - i(b); });
function sideItems() {
  const ic = { movie: 'movie', show: 'show', artist: 'music', audiobook: 'audiobook', photo: 'photo' }, order = ['movie', 'show', 'artist', 'audiobook', 'photo'];
  const libs = [...me.sections].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind)).map(s => ({ id: 'lib' + s.id, href: '#/library/' + s.id, icon: ic[s.kind] || 'stack', title: s.title, media: s.kind || s.type }));
  return [{ id: 'home', href: '#/', icon: 'home', title: 'Home' }, { id: 'search', href: '#/search', icon: 'search', title: 'Search' }, ...libs, ...shelfSide(),
    ...(me.live ? [{ id: 'live', href: '#/live', icon: 'live', title: 'Live TV' }] : []), ...(me.live && me.dvr ? [{ id: 'dvr', href: '#/dvr', icon: 'dvr', title: 'DVR' }] : []),
    { id: 'watchlist', href: '#/lists/watchlist', icon: 'star', title: 'Watchlist' }, { id: 'smart', href: '#/lists/smart', icon: 'smart', title: 'Smart lists' }, { id: 'fixed', href: '#/lists/fixed', icon: 'list', title: 'Playlists' }, { id: 'collection', href: '#/lists/collection', icon: 'stack', title: 'Collections' },
    ...(me.owner ? [{ id: 'activity', href: '#/activity', icon: 'pulse', title: 'Activity' }, { id: 'arr', href: '#/arr', icon: 'copy', title: 'Connections' }, { id: 'add', href: '#/add', icon: 'search', title: 'Add titles' }, { id: 'apps', href: '#/apps', icon: 'down', title: 'Queue and calendar' }, { id: 'checkup', href: '#/checkup', icon: 'check', title: 'Checkup' }, { id: 'libraries', href: '#/libraries', icon: 'stack', title: 'Libraries' }] : []),
    ...(me.backtrackarr ? [{ id: 'foryou', href: '#/foryou', icon: 'star', title: 'For you' }, { id: 'explore', href: '#/explore', icon: 'compass', title: 'Explore' }] : []),
    ...(center.notices ? [{ id: 'notices', href: '#/notices', icon: 'bell', title: 'Notices', badge: center.unread }] : []),
    ...(center.requests ? [{ id: 'requests', href: '#/requests', icon: 'ask', title: 'Requests' }] : []),
    ...(me.backtrackarr && me.owner ? [{ id: 'bthistory', href: btLink('/history'), icon: 'list', title: 'History' }, { id: 'btcalendar', href: btLink('/calendar'), icon: 'dvr', title: 'Calendar' }, { id: 'btyear', href: btLink('/year'), icon: 'pulse', title: 'Year in BackTrackarr' }] : []),
    ...(me.reports ? [{ id: 'reports', href: '#/reports', icon: 'pulse', title: 'Reports' }] : []),
    { id: 'year', href: '#/year', icon: 'pulse', title: 'Your year' }, { id: 'downloads', href: '#/downloads', icon: 'down', title: 'Downloads' },
    { id: 'copy', href: '#/copy', icon: 'copy', title: 'Plex copy' }, { id: 'settings', href: '#/settings', icon: 'gear', title: 'Settings' }];
}
// ---- the menu: in groups (menu.js), arranged in place with Edit ----
// Per person (prefs.side): order, hidden, names and pins. Per device: which
// groups are folded (each person's own), narrow and the width.
let sideEditing = false;
const sideCur = () => ({ order: [], hidden: [], names: {}, pins: [], ...(prefs().side || {}) });
const sideAll = () => [...sideItems(), ...sideCur().pins.map(x => ({ ...x, pin: true }))];
const sideWho = () => String((here() || {}).id || me.name || '');
const sideLayout = () => MENU.layout(sideAll(), sideCur(), !!me.owner, MENU.shutOf(prefs().menuShut));
// Folding a group is saved by itself, at once, and the person's other open apps hear of it.
const sideFold = v => { me.prefs = { ...prefs(), menuShut: v }; drawTop(); return api('pref', { key: 'menuShut', value: v }); };
// Once after the update: the folds this browser kept for itself go to the server, if it has none yet.
function sideCarry() {
  const who = sideWho(), c = MENU.carry(localStorage, who, prefs().menuShut);
  if (!c) { if (prefs().menuShut) MENU.forget(localStorage, who); return; }
  api('pref', { key: 'menuShut', value: c }).then(r => { MENU.forget(localStorage, who); if (me && r.prefs) { me.prefs = { ...prefs(), menuShut: r.prefs.menuShut }; drawTop(); } }).catch(() => { });
}
const sideSave = change => keep({ side: { ...sideCur(), ...change } });
// Before or after another entry, in whichever group that one is; sideSend: to the end of a group.
function sideMove(id, target, after) { const v = MENU.placed(sideAll(), sideCur(), !!me.owner, id, target, after); if (v) sideSave(v); }
function sideSend(id, group) { const v = MENU.sent(sideAll(), sideCur(), !!me.owner, id, group); if (v) sideSave(v); }
// A whole group before or after another.
function sideGroupMove(group, target, after) { const groups = MENU.groupMoved(sideCur(), group, target, after); if (groups) sideSave({ groups }); }
const sideDone = () => { sideEditing = false; drawTop(); topbar.querySelector('.side-edit-btn')?.focus(); };
function sideLook() {
  const narrow = localStorage.sideNarrow === '1', w = +localStorage.sideW || 0;
  document.body.classList.toggle('side-narrow', narrow);
  if (w && !narrow) topbar.style.setProperty('--side-w', w + 'px'); else topbar.style.removeProperty('--side-w');
}
function drawTop() {
  topbar.hidden = false;
  sideLook();
  document.body.classList.toggle('side-editing', sideEditing);
  const n = sideCur(), L = sideLayout(), now = location.hash || '#/';
  const count = c => h('span', { className: 'count', 'aria-label': plural(c, 'new notice') }, c > 99 ? '99+' : c);
  const link = x => h('a', { href: x.href, title: x.name, className: x.href === now ? 'on' : '' }, icon(x.icon), h('span', {}, x.name), x.badge ? count(x.badge) : null);
  let nav;
  if (!sideEditing) nav = h('nav', { 'aria-label': 'Menu' }, L.top.map(link), L.groups.map(g => {
    // A folded group still says that the page you're on is in it, and how many notices wait.
    const inside = g.shut && g.items.some(x => x.href === now), unread = g.shut ? g.items.reduce((t, x) => t + (x.badge || 0), 0) : 0;
    if (g.single) return h('div', { className: 'side-sec side-one' }, g.items.map(link));
    const fold = () => { sideFold(MENU.folded(prefs().menuShut, g.id, Date.now())).catch(e => toast('Not saved: ' + e.message)); topbar.querySelector('#side-h-' + g.id)?.focus(); };
    return h('section', { className: 'side-sec', 'aria-labelledby': 'side-h-' + g.id },
      h('h2', { className: 'side-h' }, h('button', { id: 'side-h-' + g.id, className: inside ? 'on' : '', 'aria-expanded': String(!g.shut), 'aria-controls': 'side-g-' + g.id, title: g.title, onclick: fold }, h('span', { className: 'caret', 'aria-hidden': 'true' }, g.shut ? '▸' : '▾'), h('span', {}, g.title), unread ? count(unread) : null)),
      h('div', { id: 'side-g-' + g.id, className: 'side-items', hidden: g.shut }, g.shut ? [] : g.items.map(link)));
  }));
  else nav = sideEditor(n, L);
  topbar.replaceChildren(h('div', { className: 'side-head' }, h('a', { className: 'brand', href: '#/' }, h('img', { src: 'icon.svg', alt: '' }), h('span', {}, 'Frontarr')),
    h('button', { className: 'who top', title: 'Accounts', 'aria-label': 'Accounts: ' + person(me.name), onclick: tryIt(accounts) }, face(here(), me.name)),
    h('button', { className: 'menu', 'aria-label': 'Menu', 'aria-expanded': String(document.body.classList.contains('menu-open')), onclick: e => e.currentTarget.setAttribute('aria-expanded', String(document.body.classList.toggle('menu-open'))) }, icon('menu'))), nav,
    sideEditing ? null : h('div', { className: 'side-tools' },
      h('button', { className: 'who side-edit-btn', title: 'Move, hide and rename what’s in the menu', onclick: () => { sideEditing = true; document.body.classList.add('menu-open'); drawTop(); topbar.querySelector('.side-list li button, .side-list li input')?.focus(); } }, icon('menu'), h('span', {}, 'Edit menu')),
      h('button', { className: 'who', title: 'Reads Plex again. Nothing is scanned.', onclick: () => refreshFrontarr() }, icon('copy'), h('span', {}, 'Refresh Frontarr')),
      me.owner ? h('button', { className: 'who', title: 'Plex looks for new files in the libraries you choose', onclick: () => refreshLibraries() }, icon('copy'), h('span', {}, 'Scan Plex libraries')) : null),
    sideEditing ? null : h('div', { className: 'side-foot' }, L.bottom.map(link)),
    h('div', { className: 'side-grip', title: 'Drag to make the menu wider or narrower', onpointerdown: sideGrip }));
}
// Drag the right edge to change the width; kept on this device.
function sideGrip(e) {
  e.preventDefault(); localStorage.removeItem('sideNarrow');
  const move = ev => { const w = Math.max(160, Math.min(420, ev.clientX - topbar.getBoundingClientRect().left)); localStorage.sideW = w; sideLook(); };
  const up = () => { removeEventListener('pointermove', move); removeEventListener('pointerup', up); };
  addEventListener('pointermove', move); addEventListener('pointerup', up);
}
function sideEditor(n, L) {
  const focusAfter = (id, sel) => setTimeout(() => topbar.querySelector('[data-side="' + id + '"] ' + sel)?.focus());
  // One list for each group. An entry goes anywhere: drag it onto any list, carry it past the edge of its
  // group with the arrows, or pick a group. A group's own arrows, or dragging its heading, move the whole group.
  const shown = L.groups.map(g => g.id);
  const rows = (title, list, gid) => {
    const ol = h('ol', { className: 'side-list', 'aria-label': title, 'data-group': gid || '' }), at = shown.indexOf(gid);
    const before = gid && at > 0 ? L.groups[at - 1].items.at(-1) : null, next = gid && at < shown.length - 1 ? L.groups[at + 1].items[0] : null;
    ol.append(...list.map((x, i) => {
      const gone = () => x.pin ? sideSave({ pins: n.pins.filter(y => y.id !== x.id) }) : sideSave({ hidden: [...n.hidden, x.id] });
      // Past the edge of its group an entry goes on into the next one.
      const upTo = i ? [list[i - 1].id, false] : before ? [before.id, true] : null, downTo = i < list.length - 1 ? [list[i + 1].id, true] : next ? [next.id, false] : null;
      const up = h('button', { 'aria-label': 'Move ' + x.name + ' up', disabled: !upTo, onclick: () => { sideMove(x.id, ...upTo); focusAfter(x.id, '.up:not(:disabled), .down'); } }, '↑');
      const down = h('button', { 'aria-label': 'Move ' + x.name + ' down', disabled: !downTo, onclick: () => { sideMove(x.id, ...downTo); focusAfter(x.id, '.down:not(:disabled), .up'); } }, '↓');
      up.className = 'up'; down.className = 'down';
      const name = field('Name for ' + x.title, h('input', { value: x.name, maxlength: 40, onchange: e => { const v = e.target.value.trim(); sideSave({ names: { ...n.names, [x.id]: v && v !== x.title ? v : undefined } }); } }));
      const to = gid ? h('select', { className: 'side-to', 'aria-label': 'Move ' + x.name + ' to another group', title: 'Move to another group', onchange: e => { const g = e.target.value; if (g) { sideSend(x.id, g); focusAfter(x.id, '.side-to'); } } },
        h('option', { value: '' }, 'Move to…'), L.every.filter(g => g.id !== gid).map(g => h('option', { value: g.id }, g.title))) : null;
      return h('li', { 'data-side': x.id, onkeydown: e => { if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) { e.preventDefault(); (e.key === 'ArrowUp' ? up : down).click(); } } },
        h('span', { className: 'grip', title: 'Drag to move', 'aria-hidden': 'true', onpointerdown: e => sideDrag(e, x.id, !!gid) }, '⠿'), x.icon ? icon(x.icon) : null, name, up, down, to,
        h('button', { 'aria-label': (x.pin ? 'Remove ' : 'Hide ') + x.name, title: x.pin ? 'Remove' : 'Hide', onclick: gone }, x.pin ? '✕' : 'Hide'));
    }));
    const gUp = gid && h('button', { className: 'gup', 'aria-label': 'Move the group ' + title + ' up', disabled: at <= 0, onclick: () => { sideGroupMove(gid, shown[at - 1], false); setTimeout(() => topbar.querySelector('[data-head="' + gid + '"] .gup:not(:disabled), [data-head="' + gid + '"] .gdown')?.focus()); } }, '↑');
    const gDown = gid && h('button', { className: 'gdown', 'aria-label': 'Move the group ' + title + ' down', disabled: at >= shown.length - 1, onclick: () => { sideGroupMove(gid, shown[at + 1], true); setTimeout(() => topbar.querySelector('[data-head="' + gid + '"] .gdown:not(:disabled), [data-head="' + gid + '"] .gup')?.focus()); } }, '↓');
    return [h('div', { className: 'side-head', 'data-head': gid || '' }, gid ? h('span', { className: 'grip', title: 'Drag to move the group', 'aria-hidden': 'true', onpointerdown: e => sideGroupDrag(e, gid) }, '⠿') : null, h('h2', {}, title), gUp, gDown), ol];
  };
  const narrow = localStorage.sideNarrow === '1';
  return h('div', { className: 'side-editor', onkeydown: e => { if (e.key === 'Escape') { e.preventDefault(); sideDone(); } } },
    // The way out stays in sight however far the list is scrolled.
    h('div', { className: 'side-done' }, h('strong', {}, 'Editing the menu'), h('button', { className: 'main-btn', onclick: sideDone }, 'Done')),
    h('p', { className: 'dim' }, 'Drag ⠿ or use the arrows to move an entry anywhere, also into another group; “Move to…” sends it to a group. The arrows beside a group’s name, or dragging it, move the whole group. Settings always stays at the bottom.'),
    L.top.length ? rows('At the top', L.top) : null, L.groups.map(g => rows(g.title, g.items, g.id)),
    L.hidden.length ? [h('h2', {}, 'Hidden'), h('ul', { className: 'side-list' }, L.hidden.map(x => h('li', { className: 'off' }, x.icon ? icon(x.icon) : null, h('span', {}, x.name), h('button', { 'aria-label': 'Show ' + x.name, onclick: () => sideSave({ hidden: n.hidden.filter(y => y !== x.id) }) }, 'Show'))))] : null,
    h('div', { className: 'bar' }, h('button', { 'aria-pressed': String(narrow), onclick: () => { localStorage.sideNarrow = narrow ? '' : '1'; drawTop(); } }, narrow ? 'Full width' : 'Icons only'),
      h('button', { onclick: () => { if (confirm('Put the menu back the way it came? Your order, hidden entries, pins and names go.')) { localStorage.removeItem('sideW'); localStorage.removeItem('sideNarrow'); keep({ side: {} }); sideFold({ at: Date.now(), shut: ['manage'] }).catch(() => { }); } } }, 'Reset')),
    h('button', { className: 'main-btn', onclick: sideDone }, 'Done'));
}
// Dragging with a mouse, a pen or a finger: a line shows where it will land.
// Dragging an entry: onto any entry of any group (free: not Home and Search, which stay at the top).
function sideDrag(e, id, free) {
  e.preventDefault();
  const box = topbar.querySelector('.side-editor'), me0 = box.querySelector('[data-side="' + id + '"]'), list = me0.parentNode; me0.classList.add('dragging');
  let target = null, after = false;
  const clear = () => box.querySelectorAll('.drop-before,.drop-after').forEach(x => x.classList.remove('drop-before', 'drop-after'));
  const move = ev => {
    const li = document.elementFromPoint(ev.clientX, ev.clientY)?.closest('.side-list li[data-side]');
    clear(); target = null;
    if (!li || li === me0 || (li.parentNode !== list && (!free || !li.parentNode.dataset.group))) return;
    const r = li.getBoundingClientRect(); after = ev.clientY > r.top + r.height / 2; target = li.dataset.side;
    li.classList.add(after ? 'drop-after' : 'drop-before');
  };
  const up = () => { removeEventListener('pointermove', move); removeEventListener('pointerup', up); removeEventListener('pointercancel', up); clear(); me0.classList.remove('dragging'); if (target) sideMove(id, target, after); };
  addEventListener('pointermove', move); addEventListener('pointerup', up); addEventListener('pointercancel', up);
}
// Dragging a group's heading: onto another group's heading or entries.
function sideGroupDrag(e, gid) {
  e.preventDefault();
  const box = topbar.querySelector('.side-editor'), me0 = box.querySelector('[data-head="' + gid + '"]'); me0.classList.add('dragging');
  let target = null, after = false;
  const clear = () => box.querySelectorAll('.drop-before,.drop-after').forEach(x => x.classList.remove('drop-before', 'drop-after'));
  const move = ev => {
    const el = document.elementFromPoint(ev.clientX, ev.clientY), head = el?.closest('.side-head[data-head]') || el?.closest('.side-list[data-group]')?.previousElementSibling;
    clear(); target = null;
    const g = head?.dataset.head;
    if (!g || g === gid) return;
    const r = head.getBoundingClientRect(), ol = head.nextElementSibling.getBoundingClientRect(); after = ev.clientY > (r.top + ol.bottom) / 2; target = g;
    (after ? head.nextElementSibling : head).classList.add(after ? 'drop-after' : 'drop-before');
  };
  const up = () => { removeEventListener('pointermove', move); removeEventListener('pointerup', up); removeEventListener('pointercancel', up); clear(); me0.classList.remove('dragging'); if (target) sideGroupMove(gid, target, after); };
  addEventListener('pointermove', move); addEventListener('pointerup', up); addEventListener('pointercancel', up);
}
// pinBtn puts a list or collection in the menu (under Playlists), or takes it off.
const pinned = id => sideCur().pins.some(x => x.id === id);
const pinBtn = (id, href, title, ic) => h('button', { 'aria-pressed': String(pinned(id)), onclick: e => { const n = sideCur(), on = pinned(id); sideSave({ pins: on ? n.pins.filter(x => x.id !== id) : [...n.pins, { id, href, title, icon: ic }] }); e.currentTarget.setAttribute('aria-pressed', String(!on)); e.currentTarget.textContent = on ? 'Pin to menu' : 'Unpin from menu'; toast(on ? '“' + title + '” is off the menu.' : '“' + title + '” is in the menu, under Playlists.'); } }, pinned(id) ? 'Unpin from menu' : 'Pin to menu');
// Refresh Frontarr: the server reads this person's copy from Plex again and, for the owner, asks BackTrackarr to
// do the same. Plex is asked to scan nothing: that is "Scan Plex libraries" below. freshLines says how it stands.
const freshLines = s => {
  if (s.running) return [(s.step || 'Starting') + (s.total ? ' (' + s.done + ' of ' + s.total + ')' : '') + '…'];
  if (!s.finished) return ['Not refreshed from here yet.'];
  const out = ['Last refreshed ' + ago(s.finished) + '.'], bt = s.backtrackarr;
  out.push(s.error ? 'Reading Plex stopped: ' + s.error : plural(s.titles, 'title') + ' in your copy. ' + (s.added || s.removed ? s.added + ' new, ' + s.removed + ' gone.' : 'Nothing was added or removed.'));
  if (bt) out.push(bt.state === 'running' ? (bt.already ? 'BackTrackarr was already refreshing' : 'BackTrackarr is reading') + (bt.jobs && bt.jobs.length ? ': ' + bt.jobs.map(j => j.name + ' ' + (j.state || '')).join(', ') : '') + '…' : bt.state === 'done' ? 'BackTrackarr is up to date.' : bt.message);
  return out;
};
async function refreshFrontarr() {
  const box = h('div', { role: 'status' }), go = h('button', { className: 'main-btn' }, 'Refresh now');
  let timer, s = (await api('fresh')).state;
  const draw = () => {
    box.replaceChildren(...freshLines(s).map(t => h('p', {}, t)));
    go.disabled = s.running;
    clearTimeout(timer);
    const wait = s.running ? 1000 : s.backtrackarr && s.backtrackarr.state === 'running' ? 5000 : 0;
    if (wait && d.isConnected) timer = setTimeout(async () => { try { s = (await api('fresh')).state; } catch { } draw(); }, wait);
  };
  go.onclick = tryIt(async () => { s = (await api('fresh', {})).state; draw(); });
  const d = ask('Refresh Frontarr', h('p', { className: 'dim' }, 'Reads Plex again, so every screen shows how things are now. Nothing is scanned: to have Plex look for new files, use “Scan Plex libraries”.'), box, h('div', { className: 'bar' }, go));
  d.addEventListener('close', () => clearTimeout(timer));
  draw();
}
// Refresh libraries: tick one or more (remembered on this device), then Plex looks for new files in each.
async function refreshLibraries() {
  const libs = await api('libraries'), kept = (() => { try { return JSON.parse(localStorage.refreshPicks || 'null'); } catch { return null; } })();
  const ticks = libs.map(l => h('input', { type: 'checkbox', value: l.id, checked: kept ? kept.includes(l.id) : true, onchange: () => count() }));
  const full = h('input', { type: 'checkbox' }), go = h('button', { className: 'main-btn' }, 'Refresh');
  const picked = () => ticks.filter(t => t.checked).map(t => t.value);
  const count = () => { const n = picked().length; go.disabled = !n; go.textContent = !n ? 'Refresh' : n === libs.length ? 'Refresh all ' + n : n === 1 ? 'Refresh 1 library' : 'Refresh ' + n + ' libraries'; };
  const all = on => () => { ticks.forEach(t => { t.checked = on; }); count(); };
  go.onclick = tryIt(async () => {
    const ids = picked(), names = libs.filter(l => ids.includes(l.id)).map(l => l.title);
    if (full.checked && !confirm('Download posters, descriptions and ratings again for ' + names.join(', ') + '? This can take hours for a large library.')) return;
    go.disabled = true;
    try {
      await api('libraries/scan', { ids, full: full.checked });
      localStorage.refreshPicks = JSON.stringify(ids);
      d.close();
      toast((full.checked ? 'Plex is refreshing ' : 'Plex is looking for new files in ') + names.join(', ') + '. New titles show up here when it’s done.');
    } finally { count(); }
  });
  const d = ask('Scan Plex libraries',
    h('p', { className: 'dim' }, 'Plex looks through its folders for new, moved and removed files. To only read what Plex already has, use “Refresh Frontarr”.'),
    h('div', { className: 'bar' }, h('button', { onclick: all(true) }, 'All'), h('button', { onclick: all(false) }, 'None')),
    h('div', {}, libs.map((l, i) => h('label', { className: 'tick' }, ticks[i], h('span', {}, l.title, l.busy ? h('small', { className: 'dim' }, ' · ' + (l.doing || 'working…')) : null)))),
    h('label', { className: 'tick' }, full, h('span', {}, 'Also download posters and details again', h('small', { className: 'dim', style: 'display:block' }, 'Slow: can take hours. Leave it off to only find new, moved or removed files.'))),
    h('div', { className: 'bar' }, go));
  count();
}
// ---- accounts: the ones used on this device, and the Plex Home ----
let device = { accounts: [] }; // who can be switched to here, from the server
const here = () => device.accounts.find(x => x.on);
const face = (p, name) => p && p.thumb ? h('img', { className: 'who-pic', src: p.thumb, alt: '', referrerpolicy: 'no-referrer' }) : h('span', { className: 'who-pic' }, (person(name) || '?')[0].toUpperCase());
// Remembered until the browser closes, so "who's watching" isn't asked again on every page.
const opened = () => { document.cookie = 'frontarr_open=1; path=/; SameSite=Lax'; };
async function loadDevice() { device = await api('accounts').catch(() => ({ accounts: [] })); return device; }
// Everyone to choose from: the accounts of this device first, then the rest of the Plex Home.
async function everyone() {
  const [d, home] = await Promise.all([loadDevice(), me && me.signedIn && !me.locked ? api('people').catch(() => ({ people: [] })) : { people: [] }]);
  const known = d.accounts.map(x => ({ id: x.id, name: x.name, thumb: x.thumb, on: x.on, pin: x.pin, lock: x.lock, go: pin => api('accounts/switch', { id: x.id, pin }) }));
  return [...known, ...home.people.filter(p => !known.some(k => k.id == p.id)).map(p => ({ id: p.id, name: p.title, thumb: p.thumb, pin: p.protected, on: !!me && !device.accounts.length && p.id == home.me, go: pin => api('people/switch', { uuid: p.uuid, pin }) }))];
}
// The people as pictures. One tap switches; only a Plex Home PIN has to be typed.
function faces(list, done) {
  const box = h('div', { className: 'people' });
  const finish = async p => { opened(); if (!p.on) location.hash = '#/'; done(p); };
  const go = async (p, pin) => { if (p.on) return finish(p); const r = await p.go(pin || ''); if (r.pin) return askPin(p); await finish(p); };
  const askPin = p => {
    const f = h('input', { type: 'password', inputmode: 'numeric', autocomplete: 'off', maxlength: 4, placeholder: 'PIN', 'aria-label': 'PIN for ' + person(p.name) });
    const msg = h('p', { className: 'bad' });
    const send = async () => { try { await go(p, f.value); } catch (e) { msg.textContent = e.message; f.value = ''; f.focus(); } };
    f.onkeydown = e => { if (e.key === 'Enter') send(); };
    box.replaceChildren(h('p', {}, 'PIN for ' + person(p.name)), f, msg, h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: send }, 'Switch'), h('button', { onclick: () => draw() }, 'Back')));
    f.focus();
  };
  const draw = () => box.replaceChildren(...list.map(p => h('button', { className: 'person' + (p.on ? ' on' : ''), onclick: tryIt(() => go(p)) }, face(p, p.name), h('span', {}, person(p.name)), (p.pin || p.lock) && !p.on ? h('small', { className: 'dim' }, p.lock ? 'Locked' : 'PIN') : null)));
  draw();
  return box;
}
// On opening Frontarr with more than one account here: who's watching? Not
// when this account is kept signed in.
async function pickFirst() {
  await loadDevice();
  if (!device.pick || document.cookie.includes('frontarr_open=1')) return false;
  const list = await everyone();
  topbar.hidden = true;
  main.replaceChildren(h('div', { className: 'gate wide' }, h('img', { src: 'icon.svg', alt: '' }), h('h1', {}, 'Who’s watching?'), faces(list, start), h('button', { onclick: () => signIn(true) }, 'Add account')));
  return true;
}
async function accounts() {
  const list = await everyone(), mine = here();
  const keep = h('input', { type: 'checkbox', checked: device.keep, onchange: tryIt(async () => { try { await api('accounts/keep', { on: keep.checked }); device.keep = keep.checked; toast(keep.checked ? 'This device opens as ' + person(me.name) + ' until you sign out.' : 'Off. The sign-in ends after 90 days.'); } catch (e) { keep.checked = !keep.checked; throw e; } }) });
  const dlg = ask('Accounts', faces(list, p => { dlg.close(); if (!p.on) start(); }),
    mine ? h('label', { className: 'tick' }, keep, h('span', {}, 'Keep me signed in as me', h('small', { className: 'dim' }, 'Frontarr opens straight as ' + person(me.name) + ' on this device, without asking who’s watching, until you sign out. For your own devices.'))) : null,
    h('div', { className: 'bar' }, h('button', { onclick: () => { dlg.close(); signIn(true); } }, 'Add account'), h('button', { onclick: tryIt(async () => { await lockSettings(); }) }, 'Lock…'), lockIs.on && h('button', { onclick: tryIt(lockNow) }, 'Lock now'), h('button', { onclick: tryIt(async () => { await signOut(); dlg.close(); }) }, 'Sign out ' + person(me.name))));
}
async function signOut() { await api('logout', {}); me = null; location.hash = '#/'; start(); }
// Looks for BackTrackarr on the network and pairs with one click: BackTrackarr
// asks its admin to allow it, then hands over a key by itself.
// invited: BackTrackarr's admin chose Pair there and opened this page with
// BackTrackarr's address and a one-time invite, so it allows this by itself.
function btkPairBox(invited) {
  const box = h('div', { className: 'pairing' }, h('p', { className: 'dim' }, invited ? 'Pairing with BackTrackarr…' : 'Looking for BackTrackarr on your network…'));
  const pair = (url, invite) => tryIt(async () => {
    const r = await api('backtrackarr/pair', { url, self: location.origin, invite: invite || '' });
    box.replaceChildren(...(invite ? [h('p', { className: 'dim' }, 'Pairing with BackTrackarr at ' + url + '…')] : [h('p', {}, 'In BackTrackarr, allow Frontarr. It shows the code ', h('b', { style: 'font-size:1.3em;letter-spacing:.12em' }, r.code), '.'),
      h('a', { className: 'btn main-btn', href: r.allow, target: '_blank', rel: 'noopener' }, 'Open BackTrackarr to allow'), h('p', { className: 'dim' }, 'Waiting…')]));
    for (let i = 0; i < 200 && box.isConnected; i++) {
      await new Promise(res => setTimeout(res, invite ? 300 : 3000));
      const s = await api('backtrackarr/pair');
      if (s.state === 'paired') { toast('Paired with BackTrackarr'); me.backtrackarr = true; drawTop(); if (invite) location.hash = '#/arr'; else route(); return; }
      if (s.state !== 'waiting') { box.replaceChildren(h('p', { className: 'bad' }, s.state === 'denied' ? 'BackTrackarr said no.' : 'That ran out. Try again.')); return; }
    }
  });
  if (invited) { setTimeout(() => pair(invited.url, invited.invite)(new Event('click')), 0); return box; }
  api('backtrackarr/find?hint=' + encodeURIComponent(location.hostname)).then(r => {
    const typed = field('Address of BackTrackarr', h('input', { type: 'url', placeholder: 'http://192.168.1.20:8787' }));
    box.replaceChildren(...(r.found || []).map(u => h('div', { className: 'bar' }, h('span', {}, 'Found BackTrackarr at ' + u), h('button', { className: 'main-btn', onclick: pair(u) }, 'Pair'))),
      !(r.found || []).length && h('p', { className: 'dim' }, 'No BackTrackarr found on this network. Type its address:'),
      h('div', { className: 'bar' }, typed, h('button', { onclick: ev => pair(typed.value)(ev) }, 'Pair with this address')));
  }).catch(e => box.replaceChildren(h('p', { className: 'bad' }, e.message)));
  return box;
}
// The BackTrackarr box on Connections: address and API key, kept on the server.
async function btkBox(invited) {
  const st = await api('backtrackarr'), u = field('Home address of BackTrackarr', h('input', { value: st.url || '', type: 'url', placeholder: 'http://192.168.1.20:8787' })), aw = field('Away address (optional)', h('input', { value: st.away || '', type: 'url', placeholder: 'Away: https://backtrackarr.example.com (optional)' })), k = field('API key of BackTrackarr', h('input', { type: 'password', placeholder: st.connected ? 'Leave empty to keep the key' : 'API key', autocomplete: 'off' }));
  const save = url => tryIt(async () => { const r = await api('backtrackarr', { url, away: url ? aw.value : '', key: url ? k.value : '' }); toast(url ? 'BackTrackarr connected' + (r.version ? ' (' + r.version + ')' : '') : 'BackTrackarr disconnected'); me.backtrackarr = !!url; drawTop(); route(); });
  return h('section', { className: 'set' }, h('h2', {}, 'BackTrackarr'),
    st.problem ? h('p', { className: 'bad' }, st.problem) : h('p', { className: 'dim' }, st.connected ? 'Connected' + (st.version ? ', version ' + st.version : '') + (st.using === 'away' ? ', at its away address' : '') + '. Its suggestions are under For you.' : 'History, statistics and suggestions. Make an API key in BackTrackarr under Settings → API keys.'),
    st.backup && h('p', { className: st.backup.warn ? 'bad' : 'dim' }, st.backup.line),
    st.back && h('p', { className: st.back.warn ? 'bad' : 'dim' }, st.back.line),
    st.goneSince && h('p', { className: 'dim' }, 'Not answering since ' + new Date(st.goneSince * 1000).toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }) + '. Playing carries on; changes made here are kept and sent when it is back.'),
    st.moved && h('p', { className: 'dim' }, st.moved + '.'),
    me.owner && (invited || !st.connected) && btkPairBox(invited),
    me.owner && st.connected && addrBox(st),
    me.owner && h('details', {}, h('summary', { className: 'dim' }, st.connected ? 'Change the key, or disconnect' : 'Connect with an API key instead'), h('div', { className: 'bar' }, u, aw, k, h('button', { className: 'main-btn', onclick: ev => save(u.value)(ev) }, 'Connect'), st.connected && h('button', { onclick: save('') }, 'Disconnect'))));
}
// What the server does by itself, and when each job last ran: no app has to
// be open for any of it.
function workBox() {
  const body = h('div', {}, h('p', { className: 'dim' }, 'Loading…'));
  api('work').then(d => body.replaceChildren(
    h('p', { className: d.insideApp ? 'bad' : 'dim' }, d.line + ' Running since ' + when(d.started) + '.'),
    ...d.jobs.map(j => h('div', { style: 'margin:8px 0' }, h('div', {}, j.title), h('div', { className: j.problem && !j.off ? 'bad' : 'dim' },
      j.off ? j.off : (j.at ? 'Last ran ' + when(j.at) : 'Not yet since the server started') + ' · ' + j.every + (j.problem ? ' · ' + j.problem : '')))))).catch(e => body.replaceChildren(h('p', { className: 'bad' }, e.message)));
  return h('section', { className: 'set', id: 'work' }, h('h2', {}, 'The server’s own work'), body);
}
// The addresses both apps use to reach each other, in sight: BackTrackarr's
// home and away, and this Frontarr's own (given to BackTrackarr). Home is
// tried first, away when home doesn't answer.
function addrBox(st) {
  const shown = (v, on) => v ? h('span', {}, v, on ? h('span', { className: 'dim' }, ' (in use)') : null) : h('span', { className: 'dim' }, 'not set');
  const row = (label, v, on) => h('div', {}, h('span', { className: 'dim' }, label + ': '), shown(v, on));
  const inp = (label, v, ph) => field(label, h('input', { value: v || '', type: 'url', placeholder: ph }));
  const bh = inp('BackTrackarr at home', st.url, 'BackTrackarr at home: http://192.168.1.20:8787'), ba = inp('BackTrackarr away from home', st.away, 'BackTrackarr away: https://backtrackarr.example.com'),
    sh = inp('This Frontarr at home', st.selfHome, 'This Frontarr at home: http://192.168.1.20:8788'), sa = inp('This Frontarr away from home', st.selfAway, 'This Frontarr away: https://frontarr.example.com');
  const form = h('div', { hidden: true },
    h('div', { className: 'bar' }, bh, ba), h('div', { className: 'bar' }, sh, sa),
    h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async ev => {
      ev.currentTarget.disabled = true;
      try {
        if (bh.value.trim() !== (st.url || '') || ba.value.trim() !== (st.away || '')) await api('backtrackarr', { url: bh.value, away: ba.value, key: '' });
        const r = await api('backtrackarr/self', { home: sh.value, away: sa.value });
        toast(r.problem || 'Addresses saved, and BackTrackarr was told.'); route();
      } finally { ev.currentTarget.disabled = false; }
    }) }, 'Save addresses'), h('button', { onclick: () => { form.hidden = true; edit.hidden = false; } }, 'Cancel')));
  const edit = h('button', { onclick: () => { form.hidden = false; edit.hidden = true; bh.focus(); } }, 'Change addresses');
  return h('div', { id: 'addresses' }, h('h3', {}, 'Addresses'),
    row('BackTrackarr at home', st.url, st.using === 'home'), row('BackTrackarr away from home', st.away, st.using === 'away'),
    row('This Frontarr at home', st.selfHome), row('This Frontarr away from home', st.selfAway),
    h('p', { className: 'dim' }, 'Home is tried first, away when home doesn’t answer. If either app moves, the other finds it again by itself.'),
    h('div', { className: 'bar' }, edit,
      h('button', { onclick: tryIt(async ev => { ev.currentTarget.disabled = true; const r = await api('backtrackarr/refind', {}); toast(r.message); route(); }) }, 'Find BackTrackarr again now'),
      st.url && h('a', { className: 'btn', href: st.url + '/frontarr/pair', target: '_blank', rel: 'noopener' }, 'Open BackTrackarr’s Frontarr page')),
    form);
}
// adding: another account for this device, with someone signed in already.
// reset: the lock was forgotten, and this takes it off.
function signIn(adding, reset) {
  topbar.hidden = true; paintCss();
  if (leave) { leave(); leave = null; }
  let stop = false; leave = () => stop = true;
  const box = h('div', { className: 'gate' });
  const show = (...k) => box.replaceChildren(h('img', { src: 'icon.svg', alt: '' }), h('h1', {}, 'Frontarr'), ...k.flat().filter(Boolean));
  const inApp = navigator.userAgent.includes('FrontarrApp'), onTV = navigator.userAgent.includes('FrontarrTV');
  const begin = async code => {
    const tab = code || inApp ? null : window.open('', '_blank'); // opened by the click itself, or the browser blocks it
    try {
      const s = await api('login/start', { code, reset: !!reset });
      if (code) show(h('p', {}, 'On your phone or computer, open plex.tv/link and enter this code:'), h('h1', { style: 'letter-spacing:.2em;font-size:3rem' }, s.code));
      else {
        if (tab) { tab.opener = null; tab.location = s.url; }
        if (inApp) location.href = s.url; // the app opens this in the normal browser
        show(h('p', {}, 'Approve Frontarr in the Plex window, then come back here.'), h('a', { className: 'btn', href: s.url, target: inApp ? null : '_blank', rel: 'noopener' }, 'Open Plex again'), back());
      }
      const check = async server => {
        while (!stop) {
          const r = await api('login/check', { id: s.id, server });
          if (r.done) { leave = null; opened(); location.hash = '#/'; return start(); }
          if (r.choose) return show(h('p', {}, 'Which server should Frontarr use?'), ...r.choose.map(c => h('button', { onclick: () => check(c.id).catch(fail) }, c.name)));
          await new Promise(r => setTimeout(r, 2000));
        }
      };
      await check('');
    } catch (e) { if (tab) tab.close(); fail(e); }
  };
  const back = () => adding && h('button', { onclick: () => { stop = true; leave = null; start(); } }, 'Cancel');
  const go = () => [!onTV && h('button', { className: 'main-btn', onclick: () => begin(false) }, 'Sign in with Plex'), h('button', { className: onTV ? 'main-btn' : '', onclick: () => begin(true) }, 'Sign in with a code'), back()];
  const fail = e => show(h('p', { className: 'bad' }, e.message), go());
  if (reset) show(h('p', {}, 'Sign in to Plex as ' + person(me.name) + ' to take the lock off.'), h('p', { className: 'dim' }, 'If Plex in this browser is signed in as someone else, choose the code and enter it where ' + person(me.name) + ' is signed in.'), go());
  else if (adding) show(h('p', { className: 'dim' }, 'Sign in with the Plex account to add. If Plex in this browser is still signed in as someone else, choose the code and enter it where the other person is signed in.'), go());
  else show(h('p', { className: 'dim' }, me.setUp ? 'Use your own Plex account.' : 'Start by signing in with the account that owns your Plex server. Frontarr then makes its own copy of your library.'), go());
  main.replaceChildren(box);
  // Others who use this device can step in without signing in again.
  if (!adding) loadDevice().then(d => { if (d.accounts.length && !stop && !box.querySelector('.people')) show(h('p', { className: 'dim' }, 'Choose an account, or add one.'), faces(d.accounts.map(x => ({ ...x, go: pin => api('accounts/switch', { id: x.id, pin }) })), start), go()); });
}
async function route() {
  if (!me || !me.signedIn) return;
  if (leave) { leave(); leave = null; }
  const mine = ++turn;
  document.body.classList.remove('menu-open', 'picking');
  const [page, ...args] = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
  topbar.querySelectorAll('a').forEach(a => a.classList.toggle('on', a.getAttribute('href') === location.hash));
  paintCss();
  // Quiet: the same page again with what changed, staying where the reader is.
  const quiet = routeQuiet, y = scrollY, at = quiet && main.contains(document.activeElement) && document.activeElement.getAttribute('href');
  routeQuiet = false;
  const slow = quiet ? 0 : setTimeout(() => { if (mine === turn) main.replaceChildren(h('p', { className: 'dim' }, 'Loading…')); }, 250);
  try {
    await beforePage(page);
    let out;
    if (quiet) quietAsk++;
    try { out = await (pages[page || 'home'] || pages.home)(...args); } finally { if (quiet) quietAsk--; }
    if (mine !== turn) return;
    clearTimeout(slow);
    main.replaceChildren(...[out].flat());
    whole.settle(); // the full length is there before the page is put where it was
    if (quiet) { scrollTo(0, y); const b = at && [...main.querySelectorAll('a[href]')].find(a => a.getAttribute('href') === at); if (b) b.focus({ preventScroll: true }); }
    else { scrollTo(0, 0); main.focus({ preventScroll: true }); }
  } catch (e) {
    clearTimeout(slow);
    if (mine !== turn) return;
    if (quiet) liveSoon(); // what's shown stays; asked again in a while
    else main.replaceChildren(h('p', { className: 'bad' }, e.message), h('button', { onclick: route }, 'Try again'));
  }
}
// ---- live: the server says when something changed on Plex, and the page asks again ----
// Only ids come over this line (see live.go); what's shown is asked for the
// usual way. Closed while the tab is hidden, so it doesn't hold a connection.
let liveLine = null, liveTimer = 0, liveRetry = 0, liveLast = 0, liveMissed = false;
const liveBusy = () => unsaved || !!document.querySelector('dialog[open], .player') || document.body.classList.contains('picking') || /^(INPUT|TEXTAREA|SELECT)$/.test((document.activeElement || {}).tagName || '');
function liveTouches(n) {
  const [page, ...args] = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
  if (!page || page === 'home') return n.what !== 'title';
  if (page === 'title') return n.what !== 'library' && (!n.keys || n.keys.includes(args[0]));
  // A long library isn't pulled from under a reader who is far down it.
  if (page === 'library') return (n.what === 'library' || n.what === 'all') && (!n.section || n.section === args[0]) && scrollY < 300;
  return false;
}
function liveSoon() { if (!liveTimer) liveTimer = setTimeout(liveDraw, 1500); }
function liveDraw() {
  liveTimer = 0;
  if (!me || !me.signedIn || me.locked || document.hidden) return;
  const wait = liveBusy() ? 5000 : 10000 - (Date.now() - liveLast); // not under a film or a box being typed in, and not over and over
  if (wait > 0) { liveTimer = setTimeout(liveDraw, wait); return; }
  liveLast = Date.now(); routeQuiet = true; route();
}
function liveClose() { clearTimeout(liveRetry); if (liveLine) { liveLine.close(); liveLine = null; } }
function liveOpen() {
  if (liveLine || !me || !me.signedIn || me.locked || document.hidden || !window.EventSource) return;
  const es = liveLine = new EventSource('/api/events');
  es.onmessage = e => {
    let n; try { n = JSON.parse(e.data); } catch { return; }
    if (n.what === 'hello') { if (!liveMissed) return; liveMissed = false; n = { what: 'all' }; } // back after a gap: whatever happened meanwhile
    if (n.what === 'prefs') return prefsAgain(); // a setting changed in another of this person's apps: the menu's folds, say
    if (liveTouches(n)) liveSoon();
  };
  es.onerror = () => {
    liveMissed = true;
    if (es.readyState !== 2) return; // the browser tries again by itself
    liveClose(); liveRetry = setTimeout(liveOpen, 30000); // refused (locked, signed out, too many): later
  };
}
document.addEventListener('visibilitychange', () => { if (document.hidden) { liveMissed = true; liveClose(); } else liveOpen(); });
// The ordinary Plex playlist Frontarr keeps matching a smart playlist Plex can't hold.
function mirrorLine(m, l, edit) {
  const set = (b, said) => tryIt(async () => { await edit(b); if (said) toast(said); route(); });
  if (m.gone) return h('p', { className: 'bar', role: 'status' }, 'The copy of this playlist on Plex was deleted in Plex. ', h('button', { onclick: set({ op: 'remake' }, 'Made again on Plex.') }, 'Make it again'), h('button', { onclick: set({ op: 'mirror', on: false }) }, 'Stop keeping it on Plex'));
  if (!m.on) return h('p', { className: 'bar dim' }, 'Only in Frontarr. ', h('button', { onclick: set({ op: 'mirror', on: true }, 'Kept on Plex as “' + l.name + ' (Frontarr)”.') }, 'Keep it on Plex too'));
  const when = m.at ? new Date(m.at * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }) : '';
  return h('div', {}, h('p', { className: 'bar dim' }, m.made ? 'Kept on Plex by Frontarr as “' + l.name + ' (Frontarr)”' + (when ? ', updated ' + when : '') + '. Other Plex apps play it in this order.' : 'Going on Plex in a moment.',
    h('button', { onclick: () => { if (confirm('Stop keeping “' + l.name + '” on Plex? The copy on Plex is deleted; the playlist stays here.')) set({ op: 'mirror', on: false }, 'No longer on Plex.')(); } }, 'Stop keeping it on Plex')),
    m.note && h('p', { className: 'dim' }, m.note));
}
// ruleEditor edits s.rules in place and calls changed() after each change.
function ruleEditor(menu, s, preview, hide) {
    const names = menu.names, rules = h('div');
    let ids = 0;
    const newRule = () => ({ field: 'genre', op: 'is', value: '' });
    // A group holds rules and other groups, so this draws itself inside itself.
    const drawRule = (r, i, list) => {
      if (hide && hide.has(r)) return null;
      const gone = h('button', { 'aria-label': 'Remove', onclick: () => { list.splice(i, 1); draw(); } }, 'Remove');
      if (r.match) return h('div', { className: 'group' }, h('div', { className: 'bar' }, pickList('Match', [['all', 'All of these'], ['any', 'Any of these']], r.match, e => { r.match = e.target.value; preview(); }), gone),
        r.rules.map(drawRule), h('button', { onclick: () => { r.rules.push(newRule()); draw(); } }, 'Add a rule here'));
      const kind = menu.fields[r.field], listId = 'v' + ids++;
      const changed = v => { r.value = v; preview(); };
      let val;
      if (kind === 'yesno') val = pickList('Value', [['yes', 'Yes'], ['no', 'No']], r.value, e => changed(e.target.value));
      else {
        const range = kind === 'date' && r.op.endsWith('in the last');
        val = h('span', { style: 'display:grid' }, field('Value', h('input', { value: r.value, type: kind === 'number' ? 'number' : kind === 'date' && !range ? 'date' : 'text', step: 'any', list: listId, placeholder: range ? '30 days' : '', oninput: e => changed(e.target.value) })));
        if (['tag', 'choice', 'collection'].includes(kind)) { const dl = h('datalist', { id: listId }); val.append(dl); api('smart/values?field=' + r.field).then(vs => dl.append(...vs.map(v => h('option', { value: v })))).catch(() => { }); }
      }
      const scopes = { '': '', show: 'The show’s ', episode: 'An episode’s ' }, sc = r.scope || '';
      const label = k => sc ? scopes[sc] + names[k].toLowerCase() : names[k];
      return h('div', { className: 'rule' }, field('What', h('select', { onchange: e => { r.field = e.target.value; const k = menu.fields[r.field]; r.op = menu.ops[k][0]; r.value = k === 'yesno' ? 'yes' : ''; draw(); } }, menu.groups.map(g => h('optgroup', { label: g.name }, g.fields.map(k => h('option', { value: k, selected: k === r.field }, label(k))))))),
        
        pickList('How', menu.ops[kind].map(o => [o, o]), r.op, e => { if (kind === 'date') r.value = ''; r.op = e.target.value; draw(); }), val,
        s.type === 'mixed' && list === s.rules && pickList('For', [['', 'for every kind'], ['movie', 'for films only'], ['show', 'for series only'], ['season', 'for seasons only'], ['episode', 'for episodes only']], r.kind || '', e => { if (e.target.value) r.kind = e.target.value; else delete r.kind; preview(); }), gone);
    };
    const draw = quiet => { rules.replaceChildren(...s.rules.map(drawRule).filter(Boolean)); if (quiet !== true) preview(); };
    draw(true);
    return { el: h('div', {}, rules, h('div', { className: 'bar' }, h('button', { onclick: () => { s.rules.push(newRule()); draw(); } }, 'Add a rule'), h('button', { onclick: () => { s.rules.push({ match: 'any', rules: [newRule(), newRule()] }); draw(); } }, 'Add a group'))), draw };
}
const ready = rs => rs.filter(r => r.match ? ready(r.rules).length === r.rules.length && r.rules.length : (r.value || '').trim());
const sortPick = (menu, s, on) => [pickList('Sort by', menu.sorts, s.sort, e => { s.sort = e.target.value; on(); }), pickList('Order', [['', 'lowest first'], ['1', 'highest first']], s.desc ? '1' : '', e => { s.desc = !!e.target.value; on(); }),
  pickList('Then by', [['', 'then by…'], ...menu.sorts.map(([k, t]) => [k, 'then ' + t.toLowerCase()])], s.then || '', e => { s.then = e.target.value; on(); }), pickList('Order of the second', [['', 'lowest first'], ['1', 'highest first']], s.thenDesc ? '1' : '', e => { s.thenDesc = !!e.target.value; on(); })];
// Something to play in order: a playlist, a collection, a shuffled library.
function playAll(cards, i = 0) {
  const isSound = cards.length && cards[0].type === 'track', l = cards.filter(c => isSound ? c.type === 'track' : ['movie', 'episode'].includes(c.type));
  if (!l.length) return toast('There’s nothing to play here. Open a title to play it.');
  if (isSound) listen(l, i); else play(l[i].key, l[i].offset, null, { list: l, i });
}
const mix = l => l.map(x => [Math.random(), x]).sort((a, b) => a[0] - b[0]).map(x => x[1]);
// finder searches your library and hands over what's chosen.
function finder(label, on) {
  const out = h('div'); let timer, ask = 0;
  const box = field(label, h('input', { type: 'search', placeholder: label, style: 'width:min(100%,420px)', oninput: () => { clearTimeout(timer); timer = setTimeout(async () => {
    const q = box.value.trim(), my = ++ask; if (!q) return out.replaceChildren();
    const look = () => api('search?whole=1&q=' + encodeURIComponent(q));
    try { const d = await look(); if (my !== ask) return;
      if (!d.total) return out.replaceChildren(h('p', { className: 'dim' }, 'Nothing in your library matches.'));
      const found = h('div', { className: 'found' }), list = whole({ first: d, again: look, one: true, root: found, tile: c => h('div', { className: 'plan' }, h('span', { className: 'dim' }, kindName[c.type] || ''), h('span', { className: 'cut', title: rowName(c) }, rowName(c)), h('button', { 'aria-label': 'Add ' + c.title, onclick: tryIt(() => on(c)) }, 'Add')) });
      found.append(list.el); out.replaceChildren(found); } catch (e) { out.replaceChildren(h('p', { className: 'bad' }, e.message)); }
  }, 250); } }));
  return h('div', {}, h('div', { className: 'bar' }, box), out);
}
const kindName = { movie: 'Movie', show: 'Show', season: 'Season', episode: 'Episode', artist: 'Artist', album: 'Album', track: 'Track' };
const rowName = c => (c.show ? c.show + (c.type === 'episode' ? ' · ' + epNo(c) : '') + ' · ' : '') + c.title + (c.year && c.type !== 'episode' ? ' (' + c.year + ')' : '');
const where = (value, words) => pickList('Where to keep it', words || [['1', 'On Plex, so every Plex app has it'], ['', 'Only in Frontarr']], value ? '1' : '');
// more folds a page's less-used actions under one "More" button: one main action, two or three beside it, the
// rest in here, in the same order on the web, the Mac and Android. It closes on a choice, on Escape and on a click elsewhere.
function more(...kids) {
  kids = kids.flat(Infinity).filter(Boolean);
  if (!kids.length) return null;
  const d = h('details', { className: 'more' }, h('summary', { className: 'btn' }, 'More'), h('div', { className: 'more-list' }, kids));
  d.addEventListener('click', e => { if (e.target.closest('.more-list button, .more-list a')) d.open = false; });
  d.addEventListener('keydown', e => { if (e.key === 'Escape' && d.open) { e.stopPropagation(); d.open = false; d.querySelector('summary').focus(); } });
  return d;
}
document.addEventListener('click', e => document.querySelectorAll('details.more[open]').forEach(d => { if (!d.contains(e.target)) d.open = false; }));
// Where Share and Play on another device go in a title's More (together.js puts them in).
const shareSlot = () => h('span', { className: 'more-share', hidden: true });
function ask(title, ...kids) {
  const back = document.activeElement, d = h('dialog', { 'aria-label': title, onclose: () => { d.remove(); if (back && back.isConnected) back.focus(); } }, h('h2', {}, title), ...kids, h('div', { className: 'bar' }, h('button', { onclick: () => d.close() }, 'Close')));
  document.body.append(d); d.showModal(); return d;
}
// dropContinue takes a title off this person's Continue rows (and Plex's own
// Continue watching) until it's played again.
// notNow takes a title off Up next until something newer happens there.
const notNow = c => tryIt(async () => { await api('upnext/' + encodeURIComponent(c.key), undefined, 'DELETE'); toast(rowName(c) + ' is off Up next for now.'); route(); });
const dropContinue = c => tryIt(async () => { await api('continue/' + encodeURIComponent(c.key), undefined, 'DELETE'); toast(rowName(c) + ' is off Continue until you play it again.'); route(); });
// addKeys adds titles to a list, 500 at a time: the server takes no more at once.
async function addKeys(id, keys) {
  const sum = { added: 0, already: 0 };
  for (let i = 0; i < keys.length; i += 500) {
    try { const r = await api('list/' + id + '/edit', { op: 'add', keys: keys.slice(i, i + 500), once: true }); sum.added += r.added || 0; sum.already += r.already || 0; }
    catch (e) { throw i ? new Error('Only the first ' + i + ' titles went in. ' + e.message) : e; }
  }
  return sum;
}
// addTo puts one title, or several, into a list, each only if it isn't there yet.
async function addTo(cs) {
  cs = [cs].flat();
  const keys = cs.map(c => c.key), one = cs.length === 1;
  const ls = (await api('lists')).filter(l => !l.rules && (l.kind !== 'watchlist' || l.source === 'backtrackarr') && l.kind !== 'smart'), name = field('Name', h('input', { placeholder: 'Name of a new list', maxlength: 200 })), kind = pickList('Kind', [['fixed', 'Playlist'], ['collection', 'Collection']], 'fixed'), at = where(true);
  const box = h('div', { className: 'choices' }), find = field('Find a list', h('input', { type: 'search', placeholder: 'Find a list', oninput: () => draw() }));
  const said = (r, list) => r.added ? (one ? 'Added to ' + list + '.' : 'Added ' + r.added + ' to ' + list + (r.already ? ', ' + r.already + (r.already === 1 ? ' was' : ' were') + ' already there.' : '.')) : one ? 'It’s already in ' + list + '.' : 'All ' + r.already + ' were already in ' + list + '.';
  const draw = () => { const q = find.value.toLowerCase(), l = ls.filter(x => x.name.toLowerCase().includes(q)).sort((a, b) => (a.kind === 'collection') - (b.kind === 'collection')); box.replaceChildren(...l.map(x => h('button', { onclick: tryIt(async e => { e.currentTarget.disabled = true; try { const r = await addKeys(x.id, keys); toast(said(r, x.name)); d.close(); } catch (er) { draw(); throw er; } }) }, x.name, h('span', { className: 'dim' }, (x.kind === 'collection' ? 'Collection' : x.kind === 'watchlist' ? 'Watchlist' : 'Playlist') + (x.source === 'own' ? '' : x.source === 'backtrackarr' ? ' · BackTrackarr' : ' · Plex'))))); if (!l.length) box.replaceChildren(h('p', { className: 'dim' }, 'No list with that name.')); };
  draw();
  const d = ask(one ? 'Add “' + cs[0].title + '” to a list' : 'Add ' + plural(cs.length, 'title') + ' to a list', find, box, h('h3', {}, 'New list'), h('div', { className: 'bar' }, name, kind, at, h('button', { className: 'main-btn', onclick: tryIt(async () => { const l = await api('lists/new', { name: name.value, kind: kind.value, keys: keys.slice(0, 500), plex: !!at.value }); if (keys.length > 500) try { await addKeys(l.id, keys.slice(500)); } catch (e) { d.close(); throw new Error(name.value.trim() + ' was made, but not every title went in. Add them again to finish: those already there are skipped. ' + e.message); } toast(name.value.trim() + ' was made' + (one ? '.' : ' with ' + plural(cs.length, 'title') + '.')); d.close(); }) }, 'Make it')));
}
// chooser lets titles of a whole list be ticked, to add them to a list at once.
// It gives the Select button; a bar at the bottom says what to do with them.
// What's chosen stays chosen when it's scrolled away.
const pickMost = 5000; // as many as go into one request
function chooser(list) {
  const box = list.el;
  let on = false, last = null;
  const chosen = new Map(), count = h('b', { role: 'status' });
  const cards = () => [...box.querySelectorAll('.card')].filter(e => cardOf.has(e));
  const mark = e => { const t = on && chosen.has(cardOf.get(e).key); e.classList.toggle('chosen', t); if (on) { e.setAttribute('role', 'button'); e.setAttribute('aria-pressed', String(t)); } else { e.removeAttribute('role'); e.removeAttribute('aria-pressed'); } };
  const show = () => { cards().forEach(mark); count.textContent = chosen.size + ' chosen'; };
  const set = (e, t) => { const c = cardOf.get(e); if (t) chosen.set(c.key, c); else chosen.delete(c.key); };
  const many = async (from, to, t) => {
    if (to - from > pickMost) { to = from + pickMost; toast('That’s the most at once: ' + pickMost.toLocaleString() + ' titles.'); }
    for (const c of await list.some(from, to)) if (t) { if (!chosen.has(c.key)) chosen.set(c.key, c); } else chosen.delete(c.key);
    show();
  };
  const tick = (e, range) => {
    const i = list.place(e), t = !chosen.has(cardOf.get(e).key), j = range && last != null ? last : -1;
    set(e, t); last = i; show();
    if (j >= 0) tryIt(() => many(Math.min(i, j), Math.max(i, j) + 1, t))();
  };
  const hit = ev => on && ev.target.closest && ev.target.closest('.card');
  box.addEventListener('click', ev => { const e = hit(ev); if (!e || !cardOf.has(e)) return; ev.preventDefault(); ev.stopPropagation(); tick(e, ev.shiftKey); }, true);
  box.addEventListener('keydown', ev => { const e = hit(ev); if (!e || !cardOf.has(e) || ev.key !== ' ') return; ev.preventDefault(); tick(e, ev.shiftKey); }, true);
  new MutationObserver(() => { if (on) show(); }).observe(box, { childList: true, subtree: true });
  const keys = ev => { if (!bar.isConnected) return removeEventListener('keydown', keys); if (ev.key === 'Escape' && !document.querySelector('dialog[open]')) { ev.preventDefault(); stop(); } };
  const bar = h('div', { className: 'pickbar', role: 'region', 'aria-label': 'Chosen titles', hidden: true }, count,
    h('button', { className: 'main-btn', onclick: tryIt(async () => { if (!chosen.size) return toast('Tick some titles first.'); await addTo([...chosen.values()]); }) }, 'Add to list…'),
    me.owner && h('button', { onclick: tryIt(async () => { if (!chosen.size) return toast('Tick some titles first.'); await editMany([...chosen.values()]); }) }, 'Edit together…'),
    h('button', { onclick: tryIt(() => many(0, list.total, true)) }, 'Select all'),
    h('button', { onclick: () => { chosen.clear(); last = null; show(); } }, 'Clear'),
    h('button', { onclick: () => stop() }, 'Done'));
  const stop = () => { if (!on) return; on = false; chosen.clear(); last = null; bar.hidden = true; document.body.classList.remove('picking'); removeEventListener('keydown', keys); btn.setAttribute('aria-pressed', 'false'); cards().forEach(mark); btn.focus(); };
  const btn = h('button', { 'aria-pressed': 'false', title: 'Tick titles to add them to a list at once', onclick: () => { if (on) return stop(); on = true; bar.hidden = false; document.body.classList.add('picking'); addEventListener('keydown', keys); btn.setAttribute('aria-pressed', 'true'); show(); } }, 'Select');
  return { btn, bar, stop };
}
// ---- Home rows: each with its own poster size, filters and sorting ----
const rowSizes = [['s', 'Small', .7], ['m', 'Medium', 1], ['l', 'Large', 1.4], ['xl', 'Very large', 1.9]];
const rowSortNames = [['', 'As it comes'], ['added', 'Newest added'], ['title', 'Title'], ['year', 'Year'], ['released', 'Release date'], ['audienceRating', 'Rating'], ['lastWatched', 'Last watched'], ['runtime', 'Length']];
const rowOpt = title => ((prefs().home || {}).rows || {})[title] || {};
// homeRow draws one row. The whole length is there at once: what isn't loaded
// yet is an empty space, filled as it scrolls into view.
function homeRow(r, each) {
  const strip = h('div', { className: 'strip' }), sec = h('section', { className: 'row' });
  let got = 0, total = 0, busy = false, tries = 0;
  const spacer = h('div', { className: 'strip-rest', 'aria-hidden': 'true' });
  const sizeIt = () => { const f = (rowSizes.find(x => x[0] === rowOpt(r.title).size) || rowSizes[1])[2]; strip.style.setProperty('--card', 'calc(' + (getComputedStyle(document.documentElement).getPropertyValue('--card').trim() || '150px') + ' * ' + f + ')'); };
  const rest = () => { spacer.style.width = 'calc((var(--card) + var(--gap)) * ' + Math.max(0, total - got) + ')'; spacer.hidden = got >= total; };
  const fill = (cards, n, again) => { if (again) { strip.replaceChildren(spacer); got = 0; strip.scrollLeft = 0; } strip.insertBefore(h('div', { style: 'display:contents' }, cards.map(each)), spacer); got += cards.length; total = n || got; rest(); };
  const more = new IntersectionObserver(async es => {
    if (!es.some(e => e.isIntersecting) || busy || got >= total) return;
    busy = true;
    try { const d = await api('home/row?' + new URLSearchParams({ title: r.title, offset: got })); fill(d.cards, d.total); tries = 0; } catch { await new Promise(r => setTimeout(r, Math.min(30000, 2000 * 2 ** tries++))); } finally { busy = false; }
    if (spacer.getBoundingClientRect().left < strip.getBoundingClientRect().right) { more.unobserve(spacer); more.observe(spacer); }
  }, { root: strip, rootMargin: '0px 800px 0px 0px' });
  strip.append(spacer); more.observe(spacer);
  const name = h('small', { className: 'dim row-says' });
  const says = () => { const o = rowOpt(r.title), bits = [o.unwatched && 'unwatched', o.genre, o.decade && o.decade + 's', o.library && ((me.sections.find(x => x.id === o.library) || {}).title || ''), o.sort && (rowSortNames.find(x => x[0] === o.sort) || [, ''])[1].toLowerCase()].filter(Boolean); name.textContent = bits.length ? bits.join(' · ') : ''; };
  const change = h('button', { className: 'row-edit', title: 'Poster size, filters and sorting for this row', 'aria-label': 'Change the row ' + r.title, onclick: tryIt(() => rowPanel(r.title, async o => { const d = await api('home/row', { title: r.title, ...o }); me.prefs = d.prefs; sizeIt(); says(); if (d.row) fill(d.row.cards, d.row.total, true); else fill([], 0, true); }, () => { sec.remove(); })) }, icon('smart'), h('span', {}, 'Change'));
  sec.append(h('div', { className: 'row-head' }, h('h2', {}, r.title), name, r.link && h('a', { href: r.link }, 'See all'), change), strip);
  sizeIt(); says(); fill(r.cards, r.total);
  return sec;
}
let genreList;
// rowPanel: the choices for one row, applied as soon as one is picked.
async function rowPanel(title, apply, hidden) {
  const o = { ...rowOpt(title) };
  genreList = genreList || await api('home/genres').catch(() => []);
  const send = tryIt(async () => { await apply(Object.fromEntries(Object.entries(o).filter(([, v]) => v !== '' && v !== false && v != null))); });
  const sizes = h('div', { className: 'bar sizes', role: 'group', 'aria-label': 'Poster size' }, rowSizes.map(([v, t]) => h('button', { 'aria-pressed': String((o.size || 'm') === v), onclick: e => { o.size = v === 'm' ? '' : v; sizes.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(b === e.currentTarget))); send(); } }, t)));
  const pick = (label, k, opts) => h('label', { className: 'slide' }, h('span', {}, label), pickList(label, opts, o[k] || '', e => { o[k] = e.target.value; send(); }));
  const un = h('input', { type: 'checkbox', checked: !!o.unwatched, onchange: () => { o.unwatched = un.checked; send(); } });
  const desc = h('input', { type: 'checkbox', checked: !!o.desc, onchange: () => { o.desc = desc.checked; send(); } });
  const d = ask(title,
    h('h3', {}, 'Poster size'), sizes,
    h('h3', {}, 'Show only'), h('label', { className: 'tick' }, un, h('span', {}, 'Not watched yet')),
    pick('Genre', 'genre', [['', 'Any genre'], ...genreList.map(g => [g, g])]),
    pick('Decade', 'decade', [['', 'Any decade'], ...Array.from({ length: 13 }, (_, i) => 2020 - i * 10).map(y => [String(y), y + 's'])]),
    pick('Library', 'library', [['', 'Any library'], ...me.sections.filter(x => x.type !== 'photo').map(x => [x.id, x.title])]),
    h('h3', {}, 'Sorted by'), pick('Sorted by', 'sort', rowSortNames), h('label', { className: 'tick' }, desc, h('span', {}, 'Reverse the order')),
    h('div', { className: 'bar' }, h('button', { onclick: () => { for (const k in o) delete o[k]; d.close(); send(); } }, 'Put this row back as it was'),
      h('button', { onclick: () => { const hp = prefs().home || {}; keep({ home: { ...hp, hidden: [...(hp.hidden || []), title] } }); d.close(); hidden(); toast('“' + title + '” is hidden. Bring it back under Settings → Home rows.'); } }, 'Hide this row')));
  return d;
}
const pages = {
  async home() {
    const d = await api('home');
    if (!d.rows.length) return [h('h1', {}, 'Nothing here yet'), h('p', {}, 'Frontarr is still copying your library from Plex.'), h('a', { className: 'btn main-btn', href: '#/copy' }, 'See the copy')];
    const hp = prefs().home || {};
    // On the Continue rows, a right-click or long press offers Remove from Continue.
    const keep = c => { const e = card(c); e.addEventListener('contextmenu', ev => { ev.preventDefault(); const m = ask(rowName(c), h('p', { className: 'dim' }, 'It comes back by itself when you play it again.'), h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: ev2 => { m.close(); dropContinue(c)(ev2); } }, 'Remove from Continue'), h('a', { className: 'btn', href: '#/title/' + c.key, onclick: () => m.close() }, 'Open'))); }); return e; };
    // Up next: right-click or long press for Not now.
    const later = c => { const e = card(c); e.addEventListener('contextmenu', ev => { ev.preventDefault(); const m = ask(rowName(c), h('p', { className: 'dim' }, 'It comes back by itself when you watch more of it, or a new episode arrives.'), h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: ev2 => { m.close(); notNow(c)(ev2); } }, 'Not now'), h('a', { className: 'btn', href: '#/title/' + c.key, onclick: () => m.close() }, 'Open'))); }); return e; };
    // Up next is new: it goes right after Continue watching in a saved order.
    const order = [...(hp.order || [])], cw = order.indexOf('Continue watching');
    if (cw >= 0 && !order.includes('Up next')) order.splice(cw + 1, 0, 'Up next');
    const each = r => r.title === 'Up next' ? later : /^Continue (watching|listening)$/.test(r.title) ? keep : card;
    return arrange(d.rows.map(r => ({ ...r, id: r.title })), order).filter(r => !(hp.hidden || []).includes(r.id)).map(r => homeRow(r, each(r)));
  },
  async library(id) {
    const sec = me.sections.find(s => s.id === id);
    if (!sec) throw new Error('That library isn’t in your copy.');
    if (sec.type === 'photo') return photoLibrary(sec);
    const music = sec.type === 'artist', book = sec.kind === 'audiobook', menu = await api('smart');
    // What you chose here last time is kept for each library.
    const saved = (prefs().library || {})[id] || {}, s = { type: sec.type, sort: 'title', desc: false, then: '', thenDesc: false, match: 'all', rules: [], ...JSON.parse(JSON.stringify(saved)) };
    let ask = 0, marks = [];
    const count = h('span', { className: 'dim', role: 'status' });
    const query = at => new URLSearchParams({ section: id, type: s.type, sort: s.sort, desc: s.desc ? 1 : '', then: s.then || '', thenDesc: s.thenDesc ? 1 : '', rules: ready(s.rules).length ? JSON.stringify({ match: s.match, rules: ready(s.rules) }) : '', offset: at });
    const fetch1 = () => { const q = query(0); q.set('marks', '1'); q.set('whole', '1'); return api('items?' + q); };
    const got = d => { marks = d.marks || []; drawStrip(); count.textContent = plural(d.total, 'title'); return d; };
    const load = async () => { const my = ++ask, d = await fetch1(); if (my !== ask) return; got(d); if (list.el.getBoundingClientRect().top < 0) list.jump(0); list.set(d); };
    // The strip at the side: letters, or years, ratings and months for other sorts.
    const abc = h('nav', { className: 'abc side', 'aria-label': 'Jump to a place in the list', hidden: true }), big = h('div', { className: 'big-letter', hidden: true, 'aria-hidden': 'true' });
    const jump = m => list.jump(m.at);
    let dragging = false, over = null, jumped = null, dragTimer;
    const markAt = e => { const b = document.elementFromPoint(e.clientX, e.clientY); return b && b.closest ? abc.contains(b) && b.closest('button') && marks[+b.closest('button').dataset.i] : null; };
    const drag = e => {
      const m = markAt(e); if (!m || m === over) return;
      over = m; big.textContent = m.label; big.hidden = false; big.classList.toggle('long', m.label.length > 2);
      clearTimeout(dragTimer); dragTimer = setTimeout(() => { if (jumped !== m) { jumped = m; jump(m); } }, 120);
    };
    abc.addEventListener('pointerdown', e => { if (e.button) return; dragging = true; over = jumped = null; try { abc.setPointerCapture(e.pointerId); } catch {} drag(e); });
    abc.addEventListener('pointermove', e => { if (dragging) drag(e); });
    const drop = () => { if (!dragging) return; dragging = false; big.hidden = true; clearTimeout(dragTimer); if (over && jumped !== over) { jumped = over; jump(over); } };
    abc.addEventListener('pointerup', drop); abc.addEventListener('pointercancel', drop);
    // The keyboard and screen readers press the buttons; the pointer has done its jump by then.
    abc.addEventListener('click', e => { const b = e.target.closest('button'); if (b && e.detail === 0) jump(marks[+b.dataset.i]); });
    const drawStrip = () => {
      abc.hidden = marks.length < 2; curWas = -2;
      abc.replaceChildren(...marks.map((m, i) => h('button', { 'data-i': i, className: m.count ? '' : 'none', title: m.count ? m.label + ': ' + plural(m.count, 'title') : 'Nothing under ' + m.label, 'aria-label': m.label + ', ' + (m.count ? plural(m.count, 'title') : 'nothing') }, m.label)));
    };
    // The mark of the first title in view is shown as the current one.
    let curWas = -2;
    const here = at => {
      let cur = -1;
      marks.forEach((m, i) => { if (m.count && m.at <= at) cur = i; });
      if (cur === curWas) return;
      curWas = cur;
      [...abc.children].forEach((b, i) => { if (i === cur) b.setAttribute('aria-current', 'true'); else b.removeAttribute('aria-current'); });
    };
    // Typing a letter jumps to it, when the list is by title and nothing is being typed into. G stays "go to" (keys.js).
    const onKey = e => {
      if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.key.length !== 1 || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName) || e.target.isContentEditable || document.querySelector('dialog[open],.player')) return;
      const l = /[a-z]/i.test(e.key) ? e.key.toUpperCase() : /\d/.test(e.key) ? '#' : '', m = l && marks.find(x => x.label === l);
      if (m && m.count) { e.preventDefault(); jump(m); }
    };
    addEventListener('keydown', onKey);
    let timer;
    const changed = () => { clearTimeout(timer); timer = setTimeout(tryIt(async () => { filterName(); keep({ library: { ...prefs().library, [id]: s } }); await load(); }), 250); };
    // The usual filters are one click each; anything else is a rule below them.
    const picked = new Set(), picks = h('div', { className: 'picks' });
    const usual = music ? ['genre', 'decade'] : ['watched', 'inProgress', 'genre', 'decade', 'contentRating', ...(s.type === 'movie' ? ['resolution', 'audioLanguage', 'watchlist'] : ['network', 'seasons'])];
    for (const f of usual) { const x = s.rules.find(x => x.field === f && x.op === 'is' && !x.scope && x.value); if (x) picked.add(x); }
    const values = Object.fromEntries(await Promise.all(usual.map(async f => [f, menu.fields[f] === 'yesno' ? [['yes', 'Yes'], ['no', 'No']] : f === 'decade' ? Array.from({ length: 13 }, (_, i) => 2020 - i * 10).map(y => [String(y), y + 's']) : (await api('smart/values?' + new URLSearchParams({ field: f, section: id })).catch(() => [])).map(v => [v, f === 'resolution' && /^\d+$/.test(v) ? v + 'p' : f === 'seasons' ? plural(+v, 'season') : v])])));
    const drawPicks = () => picks.replaceChildren(...usual.map(f => {
      const was = [...picked].find(x => x.field === f), opts = values[f];
      return h('label', {}, menu.names[f], pickList(menu.names[f], [['', 'Any'], ...(was && !opts.some(o => o[0] === was.value) ? [[was.value, was.value]] : []), ...opts], was ? was.value : '', e => {
        if (was) { picked.delete(was); s.rules.splice(s.rules.indexOf(was), 1); }
        if (e.target.value) { const x = { field: f, op: 'is', value: e.target.value }; picked.add(x); s.rules.push(x); }
        drawPicks(); const l = picks.children[usual.indexOf(f)]; l.querySelector('select').focus(); changed();
      }));
    }));
    const ed = ruleEditor(menu, s, changed, picked), title = h('summary', { className: 'btn' }), filterName = () => title.textContent = ready(s.rules).length ? 'Filters (' + ready(s.rules).length + ')' : 'Filters';
    filterName();
    drawPicks();
    const panel = h('details', { className: 'filters', open: prefs().filters !== false && !(innerWidth < 900 && !ready(s.rules).length), ontoggle: () => { if (innerWidth >= 900 && (prefs().filters !== false) !== panel.open) keep({ filters: panel.open }); } }, title, picks, h('div', { className: 'bar' }, 'Show titles matching', pickList('Match', [['all', 'all filters'], ['any', 'any filter']], s.match, e => { s.match = e.target.value; changed(); })), ed.el,
      h('div', { className: 'bar' }, h('button', { onclick: () => { s.rules.length = 0; picked.clear(); drawPicks(); ed.draw(); changed(); } }, 'Clear filters'), h('button', { onclick: () => { const start = { type: s.type, match: 'all', rules: [{ field: 'library', op: 'is', value: sec.title }, ...(ready(s.rules).length ? [{ match: s.match, rules: ready(s.rules) }] : [])], sort: s.sort, desc: s.desc, then: s.then, thenDesc: s.thenDesc }; location.hash = '#/smart'; history.replaceState({ start }, ''); } }, 'Save as a smart playlist')));
    const shuffle = tryIt(async () => { const q = query(0); q.set('sort', 'random'); if (s.type === 'show') { q.set('type', 'episode'); q.set('rules', ''); } else if (music) q.set('type', 'track'); playAll((await api('items?' + q)).cards); });
    leave = () => { clearTimeout(timer); clearTimeout(dragTimer); removeEventListener('keydown', onKey); };
    const list = whole({ first: got(await fetch1()), again: async () => got(await fetch1()), tile: card, klass: 'grid', moved: here }), sel = chooser(list);
    const sorts = sortPick(menu, s, changed); if (!s.then) sorts[2].hidden = sorts[3].hidden = true;
    return [h('h1', {}, sec.title), h('div', { className: 'bar' },
      pickList('Show', [...(music ? [['artist', book ? 'Authors' : 'Artists'], ['album', book ? 'Books' : 'Albums'], ['track', book ? 'Parts' : 'Tracks']] : sec.type === 'movie' ? [['movie', 'Movies']] : [['show', 'Shows'], ['episode', 'Episodes']]), ['folders', 'Folders']], s.type, e => { if (e.target.value === 'folders') { location.hash = '#/folders/' + encodeURIComponent(id); return; } s.type = e.target.value; changed(); }),
      'Sort', sorts, !book && h('button', { onclick: shuffle }, 'Shuffle'), sel.btn,
      // The rest is under More, as on Android: a second sort, and managing the library (owner).
      more(!s.then && h('button', { onclick: e => { sorts[2].hidden = sorts[3].hidden = false; e.currentTarget.remove(); (sorts[2].matches('select') ? sorts[2] : sorts[2].querySelector('select'))?.focus(); } }, 'Then sort by…'), canManage(sec) && h('a', { className: 'btn', href: '#/manage/' + id }, 'Manage library')), count), h('div', { className: 'lib' }, panel, h('div', { className: 'with-strip' }, h('div', {}, list.el), abc)), big, sel.bar].filter(Boolean);
  },
  // A library as its folders on disk. The way down is kept in the address:
  // each folder's key and name, so Back and Forward work and links can be shared.
  async folders(id, ...trail) {
    const sec = me.sections.find(s => s.id === id);
    if (!sec) throw new Error('That library isn’t in your copy.');
    const steps = []; for (let i = 0; i + 1 < trail.length; i += 2) steps.push({ key: trail[i], title: trail[i + 1] });
    const here = steps.length ? steps[steps.length - 1].key : '';
    const d = await api('folders?' + new URLSearchParams({ section: id, key: here }));
    const link = upto => '#/folders/' + [id, ...upto.flatMap(x => [x.key, x.title])].map(encodeURIComponent).join('/');
    const crumbs = h('nav', { className: 'crumbs', 'aria-label': 'Folders' }, h('a', { href: link([]) }, sec.title), steps.map((x, i) => [h('span', { 'aria-hidden': 'true' }, '›'), i === steps.length - 1 ? h('span', { 'aria-current': 'page' }, x.title) : h('a', { href: link(steps.slice(0, i + 1)) }, x.title)]));
    const shots = d.items.filter(c => c.type === 'photo' || c.type === 'clip');
    const tile = c => {
      if (c.type === 'photo' || c.type === 'clip') return shotTile(c, shots);
      if (c.plain) return h('div', { className: 'card', title: 'Not in Frontarr’s copy yet' }, pic(c.thumb, 'poster', c.title), h('b', {}, c.title), h('small', {}, 'Not copied yet'));
      return card(c);
    };
    const views = sec.type === 'photo' ? [['albums', 'Albums'], ['all', 'All photos']] : sec.type === 'artist' ? [['artist', sec.kind === 'audiobook' ? 'Authors' : 'Artists'], ['album', sec.kind === 'audiobook' ? 'Books' : 'Albums']] : sec.type === 'movie' ? [['movie', 'Movies']] : [['show', 'Shows'], ['episode', 'Episodes']];
    const toView = e => { const v = e.target.value; if (v === 'folders') return; const was = (prefs().library || {})[id] || {}; keep({ library: { ...prefs().library, [id]: sec.type === 'photo' ? { ...was, view: v } : { ...was, type: v } } }); location.hash = '#/library/' + encodeURIComponent(id); };
    const empty = !d.folders.length && !d.items.length;
    return [h('h1', {}, sec.title), h('div', { className: 'bar' }, pickList('Show', [...views, ['folders', 'Folders']], 'folders', toView), h('span', { className: 'dim', role: 'status' }, plural(d.folders.length, 'folder') + ', ' + plural(d.items.length, 'title'))), crumbs,
      d.folders.length ? whole({ all: d.folders, klass: 'grid folders', tile: f => h('a', { className: 'folder', title: f.title, href: link([...steps, { key: f.key, title: f.title }]) }, icon('folder'), h('span', {}, f.title)) }).el : null,
      d.items.length ? whole({ all: d.items, klass: 'grid' + (shots.length === d.items.length ? ' wide' : ''), tile }).el : null,
      empty ? h('p', { className: 'dim' }, 'This folder is empty.') : null].filter(Boolean);
  },
  async libraries() {
    if (!me.owner) return h('p', {}, 'Only the owner of the Plex server can manage its libraries.');
    const libs = await api('libraries'), word = Object.fromEntries(libKinds), kindOf = l => word[l.kind] || l.kind;
    const sect = (t, ...k) => h('section', { className: 'set' }, h('h2', {}, t), ...k);
    const name = field('Name', h('input', { maxlength: 200, placeholder: 'Name, like Kids films', style: 'width:min(100%,360px)' }));
    const lang = pickList('Language', languages, (languages.find(l => l[0] === navigator.language) || languages[0])[0]);
    const kind = pickList('Kind', libKinds, 'movie', () => { langRow.hidden = ['photo', 'video'].includes(kind.value); });
    const langRow = h('div', { className: 'bar' }, h('span', {}, 'Language for titles and descriptions'), lang);
    const folders = folderList([]);
    return [h('h1', {}, 'Libraries'),
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async e => { e.currentTarget.disabled = true; await api('libraries/scan', {}); toast('Plex is looking for new files in every library. New titles show up here when it’s done.'); }) }, 'Scan all libraries'), h('button', { onclick: () => refreshLibraries() }, 'Choose libraries…')),
      h('div', {}, libs.map(l => h('div', { className: 'plan' }, h('span', { className: 'dim' }, kindOf(l)), h('span', {}, h('b', {}, l.title), l.busy ? h('small', { className: 'dim', style: 'display:block' }, (l.doing || 'Working…') + (l.progress > 0 ? ' ' + l.progress + '%' : '')) : null,
        h('small', { className: 'dim', style: 'display:block' }, l.folders.join(' · ') || 'No folders')), h('a', { className: 'btn', href: '#/manage/' + l.id }, 'Manage')))),
      sect('Add a library', h('div', { className: 'bar' }, name, kind), langRow, h('h3', {}, 'Folders'), folders.el,
        h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async e => { const b = e.currentTarget; b.disabled = true; try { await api('libraries', { name: name.value, kind: kind.value, language: lang.value, folders: folders.get() }); toast('“' + name.value.trim() + '” was added to Plex. It shows in the menu once Plex has looked through it.'); route(); } finally { b.disabled = false; } }) }, 'Add library')))];
  },
  async manage(id) {
    const at = 'library/' + id, d = await api(at);
    const stop = h('button', { onclick: tryIt(async () => { await act('stop', 'Stopped.'); }) }, 'Stop'), state = h('p', { role: 'status' }), bar = h('progress', { max: 100, 'aria-label': 'Progress' });
    let timer, gone = false;
    const show = l => {
      state.textContent = l.busy ? (l.doing || 'Working…') + (l.progress > 0 ? ' ' + l.progress + '%' : '') : l.scanned ? 'Last looked for new files ' + new Date(l.scanned * 1000).toLocaleString() + '.' : 'Nothing is running.';
      stop.hidden = bar.hidden = !l.busy; if (l.progress > 0) bar.value = l.progress; else bar.removeAttribute('value');
    };
    const watch = () => { clearTimeout(timer); timer = setTimeout(async () => { try { const l = await api(at + '?brief=1'); if (gone) return; show(l); if (l.busy) watch(); } catch { if (!gone) watch(); } }, 2500); };
    const act = async (what, said, value, sid) => { await api(at, { do: what, value: value || '', id: sid || '' }); if (said) toast(said); watch(); };
    leave = () => { gone = true; clearTimeout(timer); };
    show(d); if (d.busy) watch();
    const job = (what, title, text, said, ask) => h('li', {}, h('span', {}, title, h('small', { className: 'dim', style: 'display:block' }, text)), h('button', { 'aria-label': title, onclick: tryIt(async () => { if (!ask || confirm(ask)) await act(what, said); }) }, 'Start'));
    const name = field('Library name', h('input', { value: d.title, maxlength: 200, style: 'width:min(100%,420px)' })), folders = folderList(d.folders);
    const setting = s => {
      const save = v => act('set', 'Saved in Plex.', v, s.id), note = s.summary && h('small', { className: 'dim', style: 'display:block' }, s.summary);
      if (s.kind === 'bool') return h('label', { className: 'tick' }, h('input', { type: 'checkbox', checked: s.value === '1', onchange: tryIt(e => save(e.target.checked ? '1' : '0')) }), h('span', {}, s.label, note));
      return h('div', { style: 'margin:12px 0' }, h('div', {}, s.label), note, s.kind === 'choice' ? pickList(s.label, s.options.map(o => [o.value, o.title]), s.value, tryIt(e => save(e.target.value))) : field(s.label, h('input', { value: s.value, onchange: tryIt(e => save(e.target.value)) })));
    };
    const sect = (t, ...k) => h('section', { className: 'set' }, h('h2', {}, t), ...k);
    return [h('h1', {}, 'Manage ' + d.title), h('p', {}, h('a', { href: '#/library/' + id }, 'Back to ' + d.title), ' · ', h('a', { href: '#/libraries' }, 'All libraries')), state, h('div', { className: 'bar' }, bar, stop),
      sect('Keep up to date', h('ul', { className: 'sorter jobs' },
        job('scan', 'Scan for new files', 'Finds titles you added, moved or removed.', 'Plex is looking for new files.'),
        job('refresh', 'Refresh all metadata', 'Downloads posters, descriptions and ratings again. This can take hours.', 'Plex is refreshing this library.', 'Refresh all metadata in “' + d.title + '”? Plex downloads everything again, which can take hours for a large library.'),
        job('analyze', 'Analyze files', 'Reads picture and sound details of each file again.', 'Plex is analyzing this library.'),
        job('trash', 'Empty trash', 'Forgets titles whose files are gone. Your files aren’t touched.', 'Trash emptied.', 'Empty the trash of “' + d.title + '”? Titles whose files are missing are removed from Plex, with their watch history. If a drive is disconnected, connect it first.'))),
      sect('Name', h('div', { className: 'bar' }, name, h('button', { onclick: tryIt(async () => { await act('rename', 'Renamed in Plex. The menu follows in a moment.', name.querySelector('input') ? name.querySelector('input').value : name.value); }) }, 'Save'))),
      sect('Folders', h('p', {}, 'Plex looks for titles in these folders.'), folders.el, h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async () => { await api(at, { do: 'folders', folders: folders.get() }); toast('Folders saved. Plex looks through them now.'); watch(); }) }, 'Save folders'))),
      d.settings.length ? sect('Settings in Plex', ...d.settings.map(setting)) : null,
      sect('Delete library', h('p', {}, 'Plex forgets everything in “' + d.title + '”: titles, watch history, ratings and collections. Your files stay on disk.'), h('button', { onclick: () => dropLibrary(d) }, 'Delete library…'))].filter(Boolean);
  },
  async search(q) {
    const box = field('Search', h('input', { type: 'search', value: q || '', placeholder: 'Titles, people, music, books', style: 'width:min(100%,520px)', onkeydown: e => { if (e.key === 'Enter' && e.target.value.trim()) location.hash = '#/search/' + encodeURIComponent(e.target.value.trim()); } }));
    if (!q) { setTimeout(() => box.focus(), 50); return [h('h1', {}, 'Search'), h('div', { className: 'bar' }, box)]; }
    const find = () => api('search?whole=1&q=' + encodeURIComponent(q)), d = await find(), g = whole({ first: d, again: find, tile: card, klass: 'grid' }), sel = chooser(g);
    const words = h('a', { className: 'btn', href: '#/ask/' + encodeURIComponent(q) }, 'Read it as plain words');
    return [h('h1', {}, 'Search'), h('div', { className: 'bar' }, box, words), h('div', { className: 'bar dim' }, d.total ? plural(d.total, 'result') : 'Nothing in your library matches. Try part of the title, or an actor’s name, or read it as plain words, like “90s comedies under 2 hours”.', d.total ? sel.btn : null), g.el, sel.bar];
  },
  // Plain words: "unwatched horror films after 2015". Read by the server with
  // no AI. "Have AI read it" asks through BackTrackarr: Gemini first, then
  // OpenAI, and Claude only after a yes, for that one question.
  async ask(q) {
    const box = field('Plain words', h('input', { type: 'search', value: q || '', placeholder: '90s comedies under 2 hours', style: 'width:min(100%,520px)', onkeydown: e => { if (e.key === 'Enter' && e.target.value.trim()) location.hash = '#/ask/' + encodeURIComponent(e.target.value.trim()); } }));
    const top = [h('h1', {}, 'Find with plain words'), h('p', { className: 'dim' }, 'Kinds, decades and years, length, genres, “unwatched”, “best”. Read here, with no AI.'), h('div', { className: 'bar' }, box)];
    if (!q) { setTimeout(() => box.focus(), 50); return top; }
    const out = h('div', {}), plain = () => api('ask?whole=1&q=' + encodeURIComponent(q));
    const paint = d => {
      // Asked again without AI only when it was read without: AI is never asked by itself.
      const g = whole({ first: d, again: d.ai ? () => new Promise(() => { toast('This list is old by now. Have AI read it again to see the rest.', 8000); }) : plain, tile: card, klass: 'grid' }), sel = chooser(g);
      const ai = claude => tryIt(async () => {
        out.replaceChildren(h('p', { className: 'dim', role: 'status' }, claude ? 'Asking Claude…' : 'Asking AI…'));
        try { paint(await api('ask?whole=1&q=' + encodeURIComponent(q) + '&ai=1' + (claude ? '&claude=1' : ''))); } catch (e) { paint(d); throw e; }
      });
      out.replaceChildren(...[
        h('p', {}, d.understood.length ? 'Looking for: ' + d.understood.map(I18N.tr).join(', ') + '.' : 'Nothing in that was understood.', d.unknown.length ? h('span', { className: 'dim' }, ' Left out: ' + d.unknown.join(', ') + '.') : null, d.ai ? h('span', { className: 'dim' }, ' Read by ' + d.ai + '.') : null),
        d.ai_problem ? h('p', { className: 'bad', role: 'status' }, d.ai_problem) : null,
        d.needs_claude ? h('p', { className: 'bar', role: 'status' }, 'Gemini and OpenAI couldn’t read this just now. Claude can, and that uses your Claude credit.', h('button', { onclick: ai(true) }, 'Use Claude this once'))
          : d.can_ai && !d.ai ? h('div', { className: 'bar' }, h('button', { onclick: ai(false) }, 'Have AI read it'), h('span', { className: 'dim' }, 'Gemini first, then OpenAI. Claude only if you say yes.')) : null,
        h('div', { className: 'bar dim' }, d.total ? plural(d.total, 'result') : 'Nothing matches all of that. Try fewer words.', d.total ? sel.btn : null), g.el, sel.bar].filter(Boolean));
    };
    paint(await plain());
    return [...top, out];
  },
  async title(key) {
    const d = await api('title/' + encodeURIComponent(key)), c = d.card, ep = c.type === 'episode';
    if (c.type === 'artist' || c.type === 'album') {
      const tracks = d.tracks || [], at = Math.max(0, tracks.findIndex(t => t.key === d.resume));
      return [h('div', { className: 'hero square' }, pic(c.thumb, 'poster', c.title), h('div', {}, c.showKey && h('a', { className: 'dim', href: '#/title/' + c.showKey }, c.show), h('h1', {}, c.title),
        h('div', { className: 'facts' }, [c.year, d.studio, tracks.length && mins(tracks.reduce((n, t) => n + t.duration, 0))].filter(Boolean).map(f => h('span', {}, f))),
        tracks.length ? h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: () => listen(tracks, d.resume ? at : 0) }, d.resume ? 'Carry on' : 'Play'), h('button', { onclick: () => listen(mix(tracks), 0) }, 'Shuffle'), h('button', { title: 'Songs like these', onclick: tryIt(() => instantMix(c.key)) }, 'Instant mix'),
          more(d.resume && h('button', { onclick: () => listen(tracks, 0, true) }, 'Start over'), d.inContinue && h('button', { onclick: dropContinue(c) }, 'Remove from Continue'), h('button', { onclick: tryIt(() => addTo(c)) }, 'Add to a list'), shareSlot(), editBtn(c), refreshBtn(c))) : h('div', { className: 'bar' }, c.type === 'artist' && h('button', { title: 'Songs like this artist’s', onclick: tryIt(() => instantMix(c.key)) }, 'Instant mix'), more(shareSlot(), editBtn(c))),
        h('p', {}, d.summary || ''), d.genres && d.genres.length ? h('p', { className: 'dim' }, d.genres.join(', ')) : null)),
        d.albums ? wholeCards(d.albums) : whole({ all: tracks, one: true, klass: 'tracks', tile: (t, i) => h('button', { className: 'track', title: t.title, onclick: () => listen(tracks, i) }, h('span', { className: 'dim' }, t.episode || i + 1), h('span', {}, t.title), h('span', { className: 'dim time' }, clock(t.duration / 1000))) }).el];
    }
    const mark = (k, w) => tryIt(async () => { await api('watched/' + k, { watched: w }); route(); });
    const eps = d.episodes || [], next = d.next || eps.find(e => e.offset) || eps.find(e => !e.watched && e.season) || eps[0];
    const playKey = c.type === 'show' ? next && next.key : c.type === 'season' ? null : c.key;
    const from = c.type === 'show' ? next && next.offset : c.offset;
    const file = (d.files || [])[0];
    const facts = [c.year, d.contentRating, c.duration && mins(c.duration), d.audienceRating && 'Rated ' + d.audienceRating, d.myRating && 'You: ' + d.myRating + '/10', d.studio, file && file.resolution && (/^\d+$/.test(file.resolution) ? file.resolution + 'p' : file.resolution.toUpperCase())].filter(Boolean);
    const out = [h('div', { className: 'hero' }, pic(ep ? c.showThumb || c.thumb : c.thumb, 'poster', c.title), h('div', {},
      ep && h('a', { className: 'dim', href: '#/title/' + c.showKey }, c.show + ' · ' + epNo(c)), h('h1', {}, c.title), h('div', { className: 'facts' }, facts.map(f => h('span', {}, f))),
      h('div', { className: 'bar' }, playKey && h('button', { className: 'main-btn', onclick: () => play(playKey, from) }, (from ? 'Resume ' : 'Play ') + (c.type === 'show' ? epNo(next) : from ? 'from ' + clock(from / 1000) : '')),
        ['movie', 'episode'].includes(c.type) && h('button', { onclick: tryIt(() => saveFile(c, file)) }, 'Download'),
        h('button', { onclick: mark(c.key, !c.watched) }, c.watched ? 'Mark as unwatched' : 'Mark as watched'), h('button', { onclick: tryIt(() => addTo(c)) }, 'Add to a list'),
        more(playKey && from ? h('button', { onclick: () => play(playKey, 0) }, 'Start over') : null,
          c.type === 'show' && eps.length > 1 && h('button', { onclick: () => playAll(mix(eps.filter(e => e.season))) }, 'Shuffle episodes'),
          d.inContinue && h('button', { onclick: dropContinue(c) }, 'Remove from Continue'),
          h('div', { className: 'more-line' }, h('span', { className: 'dim', 'aria-hidden': 'true' }, 'My rating'), pickList('My rating', [['-1', 'Not rated'], ...[10, 9, 8, 7, 6, 5, 4, 3, 2, 1].map(n => [String(n), n + ' of 10'])], d.myRating ? String(Math.round(d.myRating)) : '-1', tryIt(async e => { await api('rate/' + c.key, { rating: +e.target.value }); toast('Rating saved to Plex.'); }))),
          shareSlot(),
          center.requests && !ep && c.type !== 'season' && h('button', { onclick: () => askFor('download', c.title + (c.year ? ' (' + c.year + ')' : ''), 'Another version, a better copy, missing episodes, subtitles…') }, 'Ask for this'),
          !!(d.files || []).length && h('button', { onclick: () => fileInfo(c, d) }, 'File details'), editBtn(c), refreshBtn(c),
          (c.type === 'movie' || c.type === 'show') && d.genres && d.genres.length && h('button', { title: 'A smart playlist of ' + d.genres[0] + ' films and TV, best rated first', onclick: () => { location.hash = '#/smart'; history.replaceState({ start: { type: 'mixed', kinds: ['movie', 'show'], match: 'all', rules: [{ field: 'genre', op: 'is', value: d.genres[0] }], sort: 'audienceRating', desc: true } }, ''); } }, 'Smart playlist like this'))),
      (d.scores || []).length || (d.badges || []).length ? h('div', { className: 'facts' }, [...(d.badges || []), ...(d.scores || [])].map(x => h('span', { className: 'badge' }, x)), Object.entries(d.links || {}).map(([n, u]) => h('a', { href: u, target: '_blank', rel: 'noreferrer', style: 'color:var(--accent)' }, n + ' page'))) : null,
      moreScores(c, d.scores), d.tagline && h('p', {}, h('em', {}, d.tagline)), h('p', {}, d.summary || ''),
      d.genres && d.genres.length ? h('p', { className: 'dim' }, d.genres.join(', ')) : null,
      d.directors && d.directors.length ? h('p', { className: 'dim' }, 'Directed by ' + d.directors.join(', ')) : null,
      d.cast && d.cast.length ? h('p', { className: 'dim' }, 'With ', d.cast.slice(0, 10).map((p, i) => [i ? ', ' : '', h('a', { href: '#/search/' + encodeURIComponent(p.tag) }, p.tag)])) : null))];
    if (c.type === 'show' && eps.length) {
      const box = h('div');
      const seasons = [...new Set(eps.map(e => e.season))];
      const show = s => box.replaceChildren(whole({ all: eps.filter(e => e.season === s), one: true, tile: e => h('div', { className: 'ep' }, h('a', { href: '#/title/' + e.key }, (() => { const p = pic(e.thumb, 'still', epNo(e)); if (e.watched) p.append(h('span', { className: 'mark' }, '✓')); if (e.offset && e.duration) p.append(h('div', { className: 'prog' }, h('i', { style: 'width:' + e.offset / e.duration * 100 + '%' }))); return p; })()),
        h('a', { href: '#/title/' + e.key }, h('b', {}, e.episode + '. ' + e.title), h('div', { className: 'dim' }, mins(e.duration))), h('button', { onclick: () => play(e.key, e.offset) }, e.offset ? 'Resume' : 'Play')) }).el);
      const first = next ? next.season : seasons[0];
      out.push(h('div', { className: 'bar' }, h('h2', {}, 'Episodes'), pickList('Season', seasons.map(s => [String(s), s ? 'Season ' + s : 'Specials']), String(first), e => show(+e.target.value))), box);
      show(first);
    }
    if (me.owner && me.backtrackarr && (c.type === 'movie' || c.type === 'show')) out.push(autoDeleteBox(c));
    const extra = h('div'); out.push(extra);
    api('more/' + c.key).then(m => {
      if (m.extras.length) extra.append(h('section', { className: 'row', style: 'margin-top:30px' }, h('h2', { style: 'margin-bottom:10px' }, 'Trailers and extras'), h('div', { className: 'strip' }, m.extras.map(x => h('button', { className: 'card shot wide', onclick: () => play(x.key, 0) }, pic(x.thumb, 'still', x.title), h('b', {}, x.title), h('small', {}, clock(x.duration / 1000)))))));
      if (m.similar.length) extra.append(h('section', { className: 'row', style: 'margin-top:30px' }, h('h2', { style: 'margin-bottom:10px' }, 'More like this'), h('div', { className: 'strip' }, m.similar.map(card))));
    }).catch(() => { });
    return out;
  },
  async lists(only) {
    const ls = (await api('lists')).filter(l => !only || l.kind === only);
    if (only === 'watchlist' && ls.length) return pages.list(ls[0].id);
    const cards = g => whole({ all: g, klass: 'lists', tile: l => h('a', { href: '#/list/' + l.id }, h('div', { className: 'fan' }, l.cards.map(c => pic(c.showThumb || c.thumb, 'poster', ''))), h('b', {}, l.name), h('div', { className: 'dim' }, plural(l.count, 'title') + (l.source === 'plex' ? (l.edited ? ' · from Plex, changed here' : ' · from Plex') : l.source === 'backtrackarr' ? ' · kept in BackTrackarr' : ''))) }).el;
    const start = (g, how) => tryIt(async () => playAll(how(await api('lists/play?' + new URLSearchParams({ kind: only, group: g })))));
    const group = (t, f, empty) => {
      const all = ls.filter(f); if (!all.length) return empty ? [!only && h('h2', { style: 'margin:28px 0 12px' }, t), h('p', { className: 'dim' }, empty)] : [];
      if (!only) return [h('h2', { style: 'margin:28px 0 12px' }, t), cards(all)];
      // One kind of list: in sections by what's in them.
      const box = h('div'), names = [...new Set(all.map(l => l.group))], tabs = h('div', { className: 'bar', role: 'group', 'aria-label': 'Sections' });
      const draw = on => {
        sessionStorage.setItem('section-' + only, on);
        tabs.replaceChildren(...['', ...names].map(n => h('button', { 'aria-pressed': String(n === on), className: n === on ? 'main-btn' : '', onclick: () => { draw(n); tabs.querySelector('[aria-pressed=true]').focus(); } }, (n || 'All') + ' (' + (n ? all.filter(l => l.group === n).length : all.length) + ')')));
        box.replaceChildren(...names.filter(n => !on || n === on).map(n => h('section', { className: 'row' }, h('div', { className: 'bar', style: 'margin:24px 0 12px' }, h('h2', {}, n), n !== 'Empty' && n !== 'Photos' && [h('button', { className: 'main-btn', 'aria-label': 'Play all ' + n, onclick: start(n, x => x) }, 'Play all'), h('button', { 'aria-label': 'Shuffle ' + n, onclick: start(n, mix) }, 'Shuffle')]), cards(all.filter(l => l.group === n)))));
      };
      const last = sessionStorage.getItem('section-' + only); draw(names.includes(last) ? last : '');
      return [names.length > 1 && tabs, box];
    };
    return [h('div', { className: 'bar' }, h('h1', {}, { smart: 'Smart lists', fixed: 'Playlists', collection: 'Collections', watchlist: 'Watchlist' }[only] || 'Lists'), only !== 'watchlist' && only !== 'smart' && only !== 'collection' && h('a', { className: 'btn main-btn', href: '#/new/fixed' }, 'New playlist'), (!only || only === 'smart') && h('a', { className: 'btn main-btn', href: '#/smart' }, 'New smart playlist'), (!only || only === 'collection') && h('a', { className: 'btn main-btn', href: '#/new/collection' }, 'New collection'), (!only || only === 'collection') && h('a', { className: 'btn', href: '#/smart/collection' }, 'New smart collection')),
      group('Smart lists', l => l.kind === 'smart', (!only || only === 'smart') && 'A smart list fills itself from rules you choose, like unwatched comedies under 100 minutes.'), group('Watchlist', l => l.kind === 'watchlist'), group('Playlists', l => l.kind === 'fixed'), group('Collections', l => l.kind === 'collection'), only && only !== 'smart' && !ls.length && h('p', { className: 'dim' }, 'Nothing here yet. Lists from Plex arrive after your libraries are copied. You can also make one with New.')].flat().filter(Boolean);
  },
  async list(id) {
    const look = () => api('list/' + id + '?whole=1');
    let d = await look(); const l = d.list, bt = l.source === 'backtrackarr', plain = !l.rules && !l.plex && (l.kind !== 'watchlist' || bt), onPlex = l.source !== 'own' && !bt && !l.edited, body = h('div');
    const edit = async b => { const r = await api('list/' + l.id + '/edit', b); return r.id; };
    const smartL = !!l.rules, leaveOut = c => tryIt(async () => { await edit({ op: 'out', item: { key: c.key } }); lastOut = { id: l.id, key: c.key, name: rowName(c) }; route(); });
    // Where this person is in the list is marked, with Start over next to Play.
    const list = whole({ first: d, again: look, klass: 'grid', tile: c => { const e = card(c); if (d.place && c.key === d.place && e.matches('a')) { e.classList.add('here'); e.append(h('small', { className: 'here-tag' }, 'You were here')); } return e; } });
    // Arranging: one title on each line. The server keeps the order; a title is
    // named by its key and which of its appearances it is.
    const spot = c => smartL ? { key: c.key } : { key: c.key, nth: c.nth || 0 };
    const again = async (b, focus) => {
      await edit(b); d = await look(); list.set(d); if (!rows) return; await rows.swap(d);
      const li = focus && rows.tile(focus[0]); if (li) { const [up, dn] = li.querySelectorAll('button'), want = focus[1] < 0 ? up : dn; (want.disabled ? focus[1] < 0 ? dn : up : want).focus({ preventScroll: true }); }
    };
    const mover = (i, n) => [h('button', { 'aria-label': 'Move ' + n + ' up', disabled: !i, onclick: () => step(i, -1) }, '↑'), h('button', { 'aria-label': 'Move ' + n + ' down', disabled: i === rows.total - 1, onclick: () => step(i, 1) }, '↓')];
    let rows = null;
    const step = (i, by) => stepIt([i, i + by]), stepIt = tryIt(async ([from, to]) => { const [a, b] = await Promise.all([rows.item(from), rows.item(to)]); if (a && b) await again({ op: 'move', item: spot(a), next: spot(b), after: from < to }, [to, to - from]); });
    const arrange = () => {
      const can = !bt;
      rows = { total: d.total };
      rows = whole({ first: d, again: look, one: true, tag: 'ol', klass: 'sorter long', tile: (c, i) => { const n = rowName(c);
        return h('li', { draggable: can ? 'true' : null, className: can ? 'drag' : '' }, can && mover(i, n), h('span', { className: 'cut', title: n }, n), smartL ? h('button', { 'aria-label': 'Leave ' + n + ' out of this playlist', onclick: leaveOut(c) }, 'Leave out') : h('button', { 'aria-label': 'Remove ' + n, onclick: tryIt(() => again({ op: 'remove', item: spot(c) })) }, 'Remove')); } });
      if (can) dragWhole(rows, (a, b) => stepIt([a, b]));
      body.replaceChildren(smartL ? h('div', { className: 'bar' }, h('p', { className: 'dim' }, 'Drag titles to move them, or use the arrows. A whole series moves as one. Moving makes this your own order.'),
        pickList('New titles go', [['', 'New titles go at the end'], ['start', 'New titles go at the start'], ['series', 'New titles go next to their series']], l.rules.newAt || '', tryIt(async e => { await edit({ op: 'newAt', at: e.target.value }); l.rules.newAt = e.target.value; toast('Saved.'); })))
        : h('div', { className: 'set' }, h('h2', {}, 'Add titles'), finder('Search your library to add', async c => { await again({ op: 'add', keys: [c.key] }); toast('Added.'); })), rows.el);
    };
    const cover = () => { rows = null; body.replaceChildren(list.el); };
    let editing = false;
    const sel = chooser(list);
    const toggle = h('button', { 'aria-pressed': 'false', onclick: () => { sel.stop(); editing = !editing; sel.btn.hidden = editing; toggle.textContent = editing ? 'Done' : smartL ? 'Arrange or leave out' : 'Edit'; toggle.setAttribute('aria-pressed', String(editing)); editing ? arrange() : cover(); } }, smartL ? 'Arrange or leave out' : 'Edit');
    // Playing needs every title at once, so they're fetched when Play is pressed.
    const canPlay = d.plays, everything = async () => { const x = await api('list/' + l.id); return x.queue || x.cards; };
    cover();
    const startOver = h('button', { className: d.end ? 'main-btn' : '', onclick: tryIt(async () => { await edit({ op: 'startover' }); toast('Starting from the beginning.'); route(); }) }, 'Start over');
    const undo = lastOut && lastOut.id === l.id ? lastOut : null; lastOut = null;
    const c0 = d.counts;
    return [h('h1', {}, l.name), h('div', { className: 'bar' }, h('span', { className: 'dim' }, plural(d.total, 'title') + (bt ? ' · kept in BackTrackarr' : onPlex ? ' · on Plex' : d.mirror && d.mirror.on && d.mirror.made ? ' · here and on Plex' : ' · only in Frontarr')), d.next && ['movie', 'episode'].includes(d.next.type) && h('button', { className: 'main-btn', onclick: () => play(d.next.key, d.next.offset, null, null, l.id) }, (d.next.offset ? 'Resume ' : d.place ? 'Carry on: ' : 'Play ') + rowName(d.next)),
      d.next && d.next.type === 'track' && h('button', { className: 'main-btn', onclick: tryIt(async () => { const queue = await everything(), i = queue.findIndex(c => c.key === d.next.key); api('list/' + l.id + '/edit', { op: 'played', item: { key: d.next.key } }).catch(() => { }); playAll(queue, Math.max(0, i)); }) }, (d.place ? 'Carry on: ' : 'Play ') + d.next.title),
      canPlay && h('button', { className: d.next ? '' : 'main-btn', onclick: tryIt(async () => playAll(await everything())) }, 'Play all'), canPlay && h('button', { onclick: tryIt(async () => playAll(mix(await everything()))) }, 'Shuffle'),
      smartL && h('button', { 'aria-pressed': String(!!l.rules.unwatched), title: 'Watched titles leave the list and come back to the same place when marked unwatched', onclick: tryIt(async () => { await edit({ op: 'unwatched', on: !l.rules.unwatched }); route(); }) }, 'Only unwatched'),
      d.total ? sel.btn : null, (plain || smartL && d.total > 0) && toggle,
      // The rest, in the same order as the Mac and Android.
      more((d.place || d.end || d.again) && !d.end && startOver, l.rules && h('a', { className: 'btn', href: '#/smart/' + l.id }, 'Edit rules'), h('button', { 'aria-pressed': String(!!d.home), onclick: tryIt(async () => { const r = await api('list/' + l.id + '/home', { on: !d.home }); me.prefs = r.prefs; toast(r.home ? '“' + l.name + '” is on Home.' : '“' + l.name + '” is off Home.'); route(); }) }, d.home ? 'Take off Home' : 'Show on Home'), pinBtn('pin:list:' + l.id, '#/list/' + l.id, l.name, l.kind === 'collection' ? 'stack' : l.rules ? 'smart' : 'list'),
      l.kind !== 'watchlist' && !bt && h('button', { onclick: tryIt(async () => { const n = prompt(onPlex ? 'New name, here and on Plex' : 'New name', l.name); if (n && n.trim() && n !== l.name) { await edit({ op: 'rename', name: n }); route(); } }) }, 'Rename'),
      h('button', { onclick: tryIt(async () => { if (confirm(l.source === 'own' ? 'Delete “' + l.name + '”? This can’t be undone.' : 'Hide “' + l.name + '” in Frontarr? ' + (bt ? 'BackTrackarr' : 'Plex') + ' isn’t changed.')) { await api('list/' + l.id, {}, 'DELETE'); location.hash = '#/lists/' + l.kind; } }) }, l.source === 'own' ? 'Delete' : 'Hide'),
      l.source !== 'own' && !bt && l.kind !== 'watchlist' && h('button', { onclick: tryIt(async () => { if (confirm('Delete “' + l.name + '” from Plex? It disappears from every Plex app, and this can’t be undone. The titles themselves stay in your library.')) { await edit({ op: 'delete' }); location.hash = '#/lists/' + l.kind; } }) }, 'Delete from Plex'))),
      d.end && h('p', { className: 'bar' }, 'You’ve reached the end of this list. ', startOver),
      d.mirror && mirrorLine(d.mirror, l, edit),
      undo && h('p', { className: 'bar', role: 'status' }, 'Left out “' + undo.name + '”. ', h('button', { onclick: tryIt(async () => { await edit({ op: 'back', item: { key: undo.key } }); route(); }) }, 'Undo')),
      c0 && (c0.watched || c0.out) ? h('p', { className: 'dim' }, [c0.shown.toLocaleString() + ' shown', c0.watched && c0.watched.toLocaleString() + ' watched and hidden', c0.out && c0.out.toLocaleString() + ' left out'].filter(Boolean).join(' · ')) : null,
      l.note && h('p', { className: 'dim' }, l.note), bt && h('p', { className: 'dim' }, 'This list lives in BackTrackarr: changes here go there, and its changes come here within a few minutes. Rename or delete it in BackTrackarr.'), l.plex && h('details', {}, h('summary', { className: 'dim' }, 'Original Plex settings'), h('code', { style: 'overflow-wrap:anywhere' }, decodeURIComponent(l.plex.replace(/%(?![0-9a-f]{2})/gi, '%25')))),
      h('div', { style: 'height:16px' }), body, sel.bar,
      d.out && d.out.length ? [h('h2', { style: 'margin:28px 0 8px' }, 'Left out'), whole({ all: d.out, one: true, tag: 'ul', klass: 'sorter long out', tile: c => h('li', {}, h('span', { className: 'cut', title: rowName(c) }, rowName(c)), h('button', { onclick: tryIt(async () => { await edit({ op: 'back', item: { key: c.key } }); toast('Back in its place.'); route(); }) }, 'Bring back')) }).el] : null,
      d.missing.length ? [h('h2', { style: 'margin:28px 0 8px' }, 'Not in your library'), bt ? h('div', { className: 'bar' }, d.missing.map(m => { const n = m.title + (m.year ? ' (' + m.year + ')' : ''); return h('span', { className: 'chip' }, n, ' ', h('button', { 'aria-label': 'Remove ' + n, title: 'Remove', onclick: tryIt(async () => { await edit({ op: 'drop', title: m.title, year: m.year || 0 }); toast('Removed.'); route(); }) }, '✕')); })) : h('p', { className: 'dim' }, d.missing.map(m => m.title + (m.year ? ' (' + m.year + ')' : '')).join(' · '))] : null].flat().filter(Boolean);
  },
  async new(kind) {
    const col = kind === 'collection', picked = [], box = h('ol', { className: 'sorter long' }), name = field('Name', h('input', { placeholder: col ? 'Name this collection' : 'Name this playlist', maxlength: 200, style: 'width:min(100%,420px)' })), at = where(true, col && me.backtrackarr && me.owner ? [['1', 'On Plex, so every Plex app has it'], ['bt', 'In BackTrackarr, shown here too (movies and shows)'], ['', 'Only in Frontarr']] : null);
    const draw = () => box.replaceChildren(...picked.map((c, i) => h('li', {}, h('button', { 'aria-label': 'Move ' + c.title + ' up', disabled: !i, onclick: () => { picked.splice(i - 1, 0, picked.splice(i, 1)[0]); draw(); } }, '↑'), h('button', { 'aria-label': 'Move ' + c.title + ' down', disabled: i === picked.length - 1, onclick: () => { picked.splice(i + 1, 0, picked.splice(i, 1)[0]); draw(); } }, '↓'), h('span', {}, rowName(c)), h('button', { onclick: () => { picked.splice(i, 1); draw(); } }, 'Remove'))));
    return [h('h1', {}, col ? 'New collection' : 'New playlist'), h('div', { className: 'bar' }, name, at, h('button', { className: 'main-btn', onclick: tryIt(async e => { const b = e.currentTarget; b.disabled = true; try { const r = await api('lists/new', { name: name.value, kind: col ? 'collection' : 'fixed', keys: picked.map(c => c.key), plex: at.value === '1', where: at.value === 'bt' ? 'backtrackarr' : '' }); location.hash = '#/list/' + r.id; } finally { b.disabled = false; } }) }, 'Save')),
      h('p', { className: 'dim' }, col ? 'A collection on Plex holds one kind of title from one library. Only in Frontarr, you can mix anything.' : 'Adding a show or an album adds all its episodes or tracks.'), box, finder('Search your library to add', c => { picked.push(c); draw(); toast('Added. Save when you’re done.'); })];
  },
  async smart(id) {
    const making = id === 'collection' ? 'collection' : 'smart'; if (id === 'collection') id = '';
    const menu = await api('smart'), st0 = !id && history.state || {};
    let name = st0.name || '', s = { type: 'movie', match: 'all', rules: [{ field: 'watched', op: 'is', value: 'no' }], sort: 'added', desc: true, limit: 0 }, fromPlex = false, source = 'own', kind = making;
    if (st0.start) s = { ...s, ...JSON.parse(JSON.stringify(st0.start)) };
    if (id) { const l = (await api('list/' + id)).list; name = l.name; s = { ...s, ...l.rules, rules: l.rules.rules || [] }; fromPlex = l.source !== 'own' && !l.edited; source = l.source; kind = l.kind; }
    const out = h('div'), count = h('p', { className: 'dim', role: 'status' });
    const nameBox = field('List name', h('input', { value: name, placeholder: 'Name this list', maxlength: 200, style: 'width:min(100%,420px)' }));
    let named = !!id || !!name; nameBox.oninput = () => { named = !!nameBox.value.trim(); };
    let timer, ask = 0;
    const preview = () => { clearTimeout(timer); suggest(); timer = setTimeout(async () => {
      const my = ++ask;
      const blank = rs => rs.some(r => r.match ? blank(r.rules) : !(r.value || '').trim());
      if (blank(s.rules)) { count.textContent = 'Fill in every rule to see what matches.'; out.replaceChildren(); return; }
      try { const d = await api('smart/preview', s); if (my === ask) { count.textContent = plural(d.total, 'title') + ' right now'; out.replaceChildren(grid(d.cards)); } }
      catch (e) { if (my === ask) { count.textContent = e.message; out.replaceChildren(); } }
    }, 300); };
    leave = () => clearTimeout(timer);
    // The sentence: what, which, genre, order. Everything else is under More rules.
    const top = r => !r.match && !r.scope && !r.kind;
    let stR = s.match === 'all' ? s.rules.find(r => top(r) && (r.field === 'watched' || r.field === 'inProgress') && r.op === 'is') : null;
    let gR = s.match === 'all' ? s.rules.find(r => top(r) && r.field === 'genre' && r.op === 'is') : null;
    const hide = new Set([stR, gR].filter(Boolean));
    const kinds = [['movie', 'films'], ['show', 'TV series'], ['episode', 'episodes'], ['mixed', 'films and TV'], ['all', 'films, series, seasons and episodes'], ['artist', 'artists'], ['album', 'albums'], ['track', 'songs']];
    const kindNow = () => s.type === 'mixed' ? ((s.kinds || []).length === 4 ? 'all' : 'mixed') : s.type === '' ? 'mixed' : s.type;
    const stateNow = () => !stR ? '' : stR.field === 'inProgress' ? 'started' : stR.value === 'no' ? 'unwatched' : 'watched';
    const sorts = [['added:1', 'newest added'], ['title:', 'title'], ['audienceRating:1', 'best rated'], ['year:1', 'newest year'], ['year:', 'oldest year'], ['own', 'my own order'], ['show:', 'series, in episode order'], ['lastWatched:', 'longest since watched'], ['random:', 'shuffled']];
    const sortNow = () => s.sort === 'own' ? 'own' : s.sort + ':' + (s.desc ? '1' : '');
    const ed = ruleEditor(menu, s, preview, hide);
    const setKind = v => { if (v === 'mixed' || v === 'all') { s.type = 'mixed'; s.kinds = v === 'all' ? menu.kinds.slice() : ['movie', 'show']; } else { s.type = v; delete s.kinds; } ed.draw(); };
    const setState = v => {
      if (stR) { s.rules.splice(s.rules.indexOf(stR), 1); hide.delete(stR); stR = null; }
      if (v) { stR = v === 'started' ? { field: 'inProgress', op: 'is', value: 'yes' } : { field: 'watched', op: 'is', value: v === 'unwatched' ? 'no' : 'yes' }; s.rules.unshift(stR); hide.add(stR); }
      ed.draw();
    };
    const genres = h('datalist', { id: 'genre-values' });
    api('smart/values?field=genre').then(vs => genres.append(...vs.map(v => h('option', { value: v })))).catch(() => { });
    const genreBox = field('Genre', h('input', { list: 'genre-values', value: gR ? gR.value : '', placeholder: 'any genre', style: 'width:150px', oninput: e => {
      const v = e.target.value.trim();
      if (!v && gR) { s.rules.splice(s.rules.indexOf(gR), 1); hide.delete(gR); gR = null; }
      else if (v && !gR) { gR = { field: 'genre', op: 'is', value: v }; s.rules.push(gR); hide.add(gR); }
      else if (gR) gR.value = v;
      ed.draw();
    } }));
    const sortBox = pickList('Sorted by', [...sorts, ...(sorts.some(o => o[0] === sortNow()) ? [] : [[sortNow(), 'as set under More rules']])], sortNow(), e => { const [k, d] = e.target.value.split(':'); s.sort = k; s.desc = d === '1'; s.then = ''; newAt.hidden = k !== 'own'; preview(); });
    const word = { movie: 'films', show: 'series', episode: 'episodes', mixed: 'films and TV', all: 'films and TV', artist: 'artists', album: 'albums', track: 'songs' };
    function suggest() {
      if (named) return;
      const st = { unwatched: 'Unwatched', watched: 'Watched', started: 'Started' }[stateNow()], g = gR && gR.value.trim(), w = word[kindNow()];
      const t = [st && st.toLowerCase(), g, w].filter(Boolean).join(' ');
      nameBox.value = t.charAt(0).toUpperCase() + t.slice(1);
    }
    const sentence = s.match === 'all'
      ? h('div', { className: 'bar sentence' }, 'Show me', pickList('What', kinds, kindNow(), e => setKind(e.target.value)), 'that are', pickList('Which', [['', 'anything'], ['unwatched', 'unwatched'], ['watched', 'watched'], ['started', 'started, not finished']], stateNow(), e => setState(e.target.value)), 'and', genreBox, genres, ', sorted by', sortBox)
      : h('div', { className: 'bar sentence' }, 'Show me', pickList('What', kinds, kindNow(), e => setKind(e.target.value)), 'matching any of the rules under More rules, sorted by', sortBox);
    const unw = h('input', { type: 'checkbox', checked: !!s.unwatched, onchange: e => { s.unwatched = e.target.checked; preview(); } });
    const newAt = pickList('New titles go', [['', 'New titles go at the end'], ['start', 'New titles go at the start'], ['series', 'New titles go next to their series']], s.newAt || '', e => { s.newAt = e.target.value; });
    newAt.hidden = s.sort !== 'own';
    const more = h('details', { className: 'more-rules', open: hide.size < countAll(s.rules) || !!st0.blank }, h('summary', {}, 'More rules'),
      h('div', { className: 'bar' }, 'Match', pickList('Match', [['all', 'all rules'], ['any', 'any rule']], s.match, e => { s.match = e.target.value; preview(); })), ed.el,
      h('div', { className: 'bar' }, 'Sorted by', sortPick(menu, s, preview), 'up to', field('Most titles', h('input', { type: 'number', min: 0, style: 'width:100px', placeholder: 'no limit', value: s.limit || '', oninput: e => { s.limit = Math.max(0, parseInt(e.target.value) || 0); preview(); } })), 'titles'));
    function countAll(rs) { return rs.length; }
    const at = where(source === 'own', source === 'own' ? null : [['', 'Change it only in Frontarr'], ['1', 'Change it on Plex too']]), kindBox = pickList('Kind', [['smart', 'Smart playlist'], ['collection', 'Smart collection']], kind);
    kindBox.disabled = !!id;
    const starts = !id && h('div', { className: 'bar starters' }, h('span', { className: 'dim' }, 'Start from:'), menu.starters.map(x => h('button', { onclick: () => { history.replaceState({ start: x.rules, name: x.name, blank: x.blank || '' }, ''); route(); } }, x.name)));
    preview();
    if (st0.blank) setTimeout(() => { const i = [...more.querySelectorAll('input')].find(i => !i.value); if (i) i.focus(); }, 0);
    return [h('h1', {}, id ? 'Edit ' + name : kind === 'collection' ? 'New smart collection' : 'New smart playlist'), source !== 'own' && h('p', { className: 'dim' }, 'This list came from Plex. If you change it only in Frontarr, copies from Plex stop updating it.'),
      starts, sentence, h('div', { className: 'bar' }, h('label', {}, unw, ' Only unwatched: a title leaves when watched and comes back to the same place'), newAt), more,
      h('div', { className: 'bar' }, nameBox, kindBox, at, h('button', { className: 'main-btn', onclick: tryIt(async e => { const b = e.currentTarget; b.disabled = true; try { const r = await api('lists', { id: id ? +id : 0, name: nameBox.value, kind: kindBox.value, plex: !!at.value, rules: s }); location.hash = '#/list/' + r.id; } finally { b.disabled = false; } }) }, 'Save list')),
      count, out].filter(Boolean);
  },
  // A year in review: what this person watched and listened to (the owner can pick anyone).
  async year(y, who) {
    const d = await api('year?' + new URLSearchParams({ year: y || '', who: who || '' }));
    const go = (yy, w) => { location.hash = '#/year/' + yy + (w ? '/' + w : ''); };
    const me1 = d.people ? String(d.who) : '';
    const picks = h('div', { className: 'bar' }, pickList('Year', d.years.map(v => [String(v), String(v)]), String(d.year), e => go(e.target.value, who)),
      d.people && d.people.length > 1 ? pickList('Person', d.people.map(p => [String(p.id), p.name]), me1, e => go(d.year, e.target.value)) : null);
    const stat = (n, one, rest) => h('div', { className: 'stat' }, h('b', {}, n.toLocaleString()), h('span', { className: 'dim' }, n === 1 ? one : rest || one + 's'));
    const bars = (vals, names) => { const top = Math.max(1, ...vals); return h('div', { className: 'yr-bars', role: 'list' }, vals.map((v, i) => h('div', { role: 'listitem', title: names[i] + ': ' + plural(v, 'play') }, h('i', { style: 'height:' + Math.round(v / top * 100) + '%' }), h('small', {}, names[i])))); };
    const list = (t, l, link) => l.length ? h('section', { className: 'set' }, h('h2', {}, t), h('ol', {}, l.map(x => h('li', {}, link && x.key ? h('a', { href: '#/title/' + x.key }, x.title) : x.title, h('span', { className: 'dim' }, ' · ' + plural(x.plays, 'play')))))) : null;
    const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'], wd = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
    const busy = d.busiest ? new Date(d.busiest + 'T12:00').toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' }) : '';
    const head = h('h1', {}, d.year + ' in review' + (d.people && who ? ': ' + d.name : ''));
    if (!d.plays) return [head, picks, h('p', {}, 'Nothing played in ' + d.year + ' yet.'), !d.complete ? h('p', { className: 'dim' }, 'The play history is still being copied from Plex.') : null].filter(Boolean);
    return [head, picks,
      h('div', { className: 'stats' }, stat(d.plays, 'play'), stat(d.hours, 'hour'), stat(d.movies, 'film'), stat(d.episodes, 'episode'), d.tracks ? stat(d.tracks, 'song') : null, stat(d.days, 'day with something on', 'days with something on')),
      busy ? h('p', {}, 'Busiest day: ' + busy + ', with ' + plural(d.busiestPlays, 'play') + '.') : null,
      d.untimed ? h('p', { className: 'dim' }, 'Hours leave out ' + plural(d.untimed, 'play') + ' of titles no longer in your libraries.') : null,
      h('section', { className: 'set' }, h('h2', {}, 'By month'), bars(d.months, months)),
      h('section', { className: 'set' }, h('h2', {}, 'By day of the week'), bars(d.weekdays, wd)),
      list('Top films', d.topMovies, true), list('Top shows', d.topShows, true), list('Top artists', d.topArtists)].filter(Boolean);
  },
  // Things worth fixing in your libraries, worked out from Frontarr's copy.
  // Films and episodes saved to this computer from this browser; and, under
  // "All my devices" or "Everyone", who has downloaded what, to remove it.
  async downloads(which) {
    if (which === 'all') return tracked();
    const q = localStorage.downloadQuality || 'original', list = h('div'), note = h('div');
    const draw = () => { const l = savedFiles(); list.replaceChildren(...(l.length ? l.map(x => h('div', { className: 'plan' }, h('span', {}, h('a', { href: '#/title/' + x.key }, x.name), h('small', { className: 'dim', style: 'display:block' }, (x.quality === 'smaller' ? 'Smaller copy' : 'Original') + ' · ' + new Date(x.at).toLocaleString())),
      h('button', { onclick: tryIt(() => saveFile(x)) }, 'Download again'), h('button', { onclick: () => { localStorage.savedFiles = JSON.stringify(savedFiles().filter(y => y.key !== x.key)); draw(); trackSoon(); } }, 'Forget'))) : [h('p', { className: 'dim' }, 'Nothing is downloaded yet. Open a film or an episode and choose Download.')])); };
    draw();
    // What the owner removed, or turned off, shows once the server has answered.
    trackNow().then(() => { draw(); const gone = JSON.parse(localStorage.removedFiles || '[]'); note.replaceChildren(...[
      gone.length && h('div', { className: 'notice' }, h('div', {}, h('b', {}, gone.length === 1 ? 'The owner removed “' + gone[0] + '”.' : 'The owner removed ' + gone.length + ' downloads: ' + gone.join(', ') + '.'), h('div', { className: 'dim' }, 'Your browser saved ' + (gone.length === 1 ? 'the file' : 'the files') + ' on this computer, where Frontarr can’t reach. Please delete ' + (gone.length === 1 ? 'it' : 'them') + ' from your Downloads folder.')), h('button', { onclick: () => { delete localStorage.removedFiles; note.replaceChildren(); } }, 'OK')),
      trackState.stopped && h('p', { className: 'bad' }, trackState.stopped)].filter(Boolean)); });
    return [h('h1', {}, 'Downloads'), trackTabs(''), note, h('p', { className: 'dim' }, 'Download saves a film or an episode to this computer, to watch in any player with no connection. The Mac and Android apps keep downloads inside Frontarr instead, and send where you got to back to Plex.'),
      h('p', { className: 'dim' }, 'Download quality: ' + (q === 'smaller' ? 'Smaller copy' : 'Original') + '. ', h('a', { href: '#/settings' }, 'Change in Settings')), h('h2', {}, 'Downloaded from this browser'), list];
  },
  async checkup(kind, sec) {
    const kinds = [['duplicates', 'Duplicates'], ['missing', 'Missing episodes'], ['quality', 'Low quality'], ['subtitles', 'No subtitles']];
    kind = kinds.some(k => k[0] === kind) ? kind : 'duplicates'; sec = sec || '';
    const d = await api('checkup?' + new URLSearchParams({ kind, section: sec }));
    const go = (k, s) => { location.hash = '#/checkup/' + k + (s ? '/' + s : ''); };
    const tabs = h('div', { className: 'bar', role: 'group', 'aria-label': 'What to check' }, kinds.map(([k, t]) => h('button', { 'aria-pressed': String(k === kind), className: k === kind ? 'main-btn' : '', onclick: () => go(k, sec) }, t)));
    const libs = d.libraries.filter(l => kind !== 'missing' || l.type === 'show');
    const pick = pickList('Library', [['', 'All libraries'], ...libs.map(l => [l.id, l.title])], sec, e => go(kind, e.target.value));
    const about = {
      duplicates: 'Films you have more than once, in one library or several, and titles with more than one file.',
      missing: 'Gaps between the episodes you have. Specials aren’t counted, and episodes after the last one you have can’t be seen here.',
      quality: 'Films and episodes smaller than 720p, the worst first.',
      subtitles: 'Films and shows with no subtitles at all, not even in another language.'
    }[kind];
    const what = { duplicates: ['title kept twice', 'titles kept twice'], missing: ['show with gaps', 'shows with gaps'], quality: ['low-quality title', 'low-quality titles'], subtitles: ['title without subtitles', 'titles without subtitles'] }[kind];
    const count = h('p', {}, d.total ? plural(d.total, what[0], what[1]) + (d.total > d.rows.length ? ', the first ' + d.rows.length.toLocaleString() + ' shown' : '') : 'Nothing found. All good here.');
    const groups = [], byLib = new Map();
    for (const r of d.rows) { if (!byLib.has(r.library)) byLib.set(r.library, []); byLib.get(r.library).push(r); }
    for (const [lib, rows] of byLib) groups.push(h('section', { className: 'set' }, byLib.size > 1 || !sec ? h('h2', {}, lib) : null, rows.map(r => h('div', { className: 'check' },
      h('div', {}, h('a', { href: '#/title/' + r.key }, r.title + (r.year ? ' (' + r.year + ')' : '')), h('div', { className: 'dim' }, r.note)),
      r.copies && h('ul', {}, r.copies.map(c => h('li', {}, h('a', { href: '#/title/' + c.key }, c.library), ' · ', c.note)))))));
    return [h('h1', {}, 'Library checkup'), h('p', { className: 'dim' }, about), tabs, h('div', { className: 'bar' }, pick),
      kind === 'subtitles' && d.unknown ? h('p', { className: 'dim' }, plural(d.unknown, 'title isn’t', 'titles aren’t') + ' checked yet. Frontarr learns about subtitles once the Plex copy has read each title in full.') : null,
      count, ...groups].filter(Boolean);
  },
  async arr(how, btUrl, invite) {
    const cap = s => s[0].toUpperCase() + s.slice(1), l = await api('arr');
    const timer = setTimeout(() => { if (!main.querySelector('input:focus') && !main.querySelector('details[open]') && !main.querySelector('.pairing') && !document.querySelector('.player')) route(); }, 20000); leave = () => clearTimeout(timer);
    const form = x => {
      const u = field('Address of ' + (x.title || cap(x.name)), h('input', { value: x.url, type: 'url', placeholder: 'http://192.168.1.20:8989' })), k = field('API key of ' + (x.title || cap(x.name)), h('input', { type: 'password', autocomplete: 'off', placeholder: x.connected ? 'Key saved' : 'API key' }));
      const save = (url, done) => tryIt(async () => { await api('arr/connect', { name: x.name, url, key: url ? k.value : '' }); toast((x.title || cap(x.name)) + done); route(); });
      return h('details', {}, h('summary', { className: 'dim' }, x.connected ? 'Change connection' : 'Connect'), h('div', { className: 'bar' }, u, k, h('button', { className: 'main-btn', onclick: e => save(u.value, ' is connected.')(e) }, 'Save'), x.connected && h('button', { onclick: save('', ' was disconnected.') }, 'Disconnect')));
    };
    return [h('h1', {}, 'Connections'), await btkBox(how === 'pairbt' && btUrl && invite ? { url: btUrl, invite } : null), ...(me.backtrackarr ? [h('p', {}, h('a', { className: 'btn', href: '#/watches' }, 'Where your watches go: Trakt, Simkl and others'))] : []), ...l.sort((a, b) => b.connected - a.connected).map(x => h('section', { className: 'set' }, h('h2', {}, x.title || cap(x.name)),
      x.error && h('p', { className: 'bad' }, x.error), x.connected && !x.error && h('p', { className: 'dim' }, [...x.facts, (x.kind || x.name) === 'prowlarr' ? '' : plural(x.missing, (x.kind || x.name) === 'bazarr' ? 'missing subtitle' : (x.kind || x.name) === 'mylar' ? 'wanted issue' : 'missing title')].filter(Boolean).join(' · ')),
      x.health.map(t => h('p', { className: 'bad' }, t)), x.queue.map(q => h('div', { style: 'margin:10px 0' }, h('div', { style: 'overflow-wrap:anywhere' }, q.title), h('progress', { max: 1, value: q.done, 'aria-label': 'Progress' }), h('div', { className: 'dim' }, [Math.round(q.done * 100) + '%', q.status, q.left && q.left + ' left'].filter(Boolean).join(' · ')))), form(x))), ...(me.owner ? [workBox()] : [])];
  },
  // BackTrackarr's own pages, drawn from the outline it sends its apps.
  async bt(path) {
    path = path || '/';
    if (path.split('?')[0] === '/calendar') return btCalendar(path);
    const d = await api('backtrackarr/page?path=' + encodeURIComponent(path));
    btHere = path;
    return [h('div', { className: 'bt-page' }, ...btBlocks(d.Blocks || [], path))];
  },
  async notices(show) {
    show = ['dismissed', 'all'].includes(show) ? show : '';
    const d = await api('notices?seen=1' + (show ? '&show=' + show : ''));
    if (center.unread) { center.unread = 0; drawTop(); }
    const tabs = h('div', { className: 'bar' }, ...[['', 'To do'], ['dismissed', 'Dismissed' + (d.dismissed ? ' (' + d.dismissed + ')' : '')], ['all', 'All']].map(([k, t]) => h('a', { className: 'btn' + (k === show ? ' main-btn' : ''), href: '#/notices' + (k ? '/' + k : '') }, t)));
    const row = n => h('div', { className: 'notice' + (n.new ? ' new' : '') + (n.dismissed ? ' gone' : '') },
      h('a', { href: '#/notice/' + n.id }, h('b', {}, n.title), h('div', { className: 'dim' }, [n.from, when(n.at), n.kind && n.kind.state !== 'on' && kindState[n.kind.state], n.status === 'not sent' && 'Not sent'].filter(Boolean).join(' · '))),
      n.new ? h('span', { className: 'badge warn' }, 'New') : null,
      n.dismissed ? null : h('button', { onclick: tryIt(async ev => { await api('notices/' + n.id, { do: 'dismiss' }); ev.target.closest('.notice').remove(); toast('Dismissed.'); }) }, 'Dismiss'));
    return [h('h1', {}, 'Notices'), h('p', { className: 'dim' }, 'What BackTrackarr has sent. Open one to dismiss it, pause its kind for a while, post it silently or mute it.'), tabs,
      d.items.length ? h('div', { className: 'notices' }, d.items.map(row)) : h('p', {}, show ? 'Nothing here.' : 'All done: no notices to look at.')];
  },
  async notice(id) {
    const n = await api('notices/' + encodeURIComponent(id)), k = n.kind;
    const doIt = (what, done) => tryIt(async () => { const r = await api('notices/' + n.id, { do: what }); toast(r.message || 'Done.', 7000); done ? done() : route(); });
    const pauses = [['pause:1h', '1 hour'], ['pause:8h', '8 hours'], ['pause:1d', '1 day'], ['pause:1w', '1 week'], ['pause:forever', 'Until I turn it back on']];
    const pick = pickList('Pause for', pauses, 'pause:1h');
    const state = k && (k.state === 'paused' ? (k.until ? 'Paused until ' + when(k.until) + '.' : 'Paused until you turn it back on.') : k.state === 'muted' ? 'Muted: it isn\u2019t sent anywhere.' : k.state === 'silent' ? 'Posted silently: it arrives in Discord without a ping.' : 'On.');
    return [h('p', {}, h('a', { href: '#/notices' }, '\u2190 All notices')), h('h1', {}, n.title),
      h('p', { className: 'dim' }, [n.from, when(n.at), n.status === 'not sent' ? 'Not sent' + (n.why ? ': ' + n.why : '') : n.status === 'paused' ? 'Not sent: its kind was paused' : '', n.dismissed && 'Dismissed'].filter(Boolean).join(' · ')),
      n.description && h('p', {}, n.description),
      (n.fields || []).length ? h('dl', { className: 'fields' }, n.fields.map(([a, b]) => [h('dt', {}, a), h('dd', {}, b)])) : null,
      n.link && /^https?:\/\//.test(n.link) && h('p', {}, h('a', { href: n.link, target: '_blank', rel: 'noreferrer' }, 'Open the page it\u2019s about')),
      h('div', { className: 'bar' }, n.dismissed ? h('button', { onclick: doIt('undo') }, 'Bring it back') : h('button', { className: 'main-btn', onclick: doIt('dismiss', () => { location.hash = '#/notices'; }) }, 'Dismiss')),
      k && h('section', {}, h('h2', {}, 'Notices like this one'), h('p', {}, '\u201c' + k.label + '\u201d from ' + k.app + ': ' + state, k.app_off ? h('span', { className: 'dim' }, ' ' + k.app + ' itself is switched off in BackTrackarr.') : null),
        h('div', { className: 'bar' }, pick, h('button', { onclick: tryIt(ev => doIt(pick.value)(ev)) }, 'Pause'),
          k.state !== 'silent' && h('button', { onclick: doIt('silent') }, 'Post silently'),
          k.state !== 'muted' && h('button', { onclick: doIt('mute') }, 'Mute this kind'),
          k.state !== 'on' && h('button', { className: 'main-btn', onclick: doIt('on') }, 'Turn back on')))].filter(Boolean);
  },
  async requests(which) {
    const all = which === 'all', d = await api('requests' + (all ? '?all=1' : ''));
    const tabs = d.manage && h('div', { className: 'bar' }, h('a', { className: 'btn' + (all ? '' : ' main-btn'), href: '#/requests' }, 'Mine'), h('a', { className: 'btn' + (all ? ' main-btn' : ''), href: '#/requests/all' }, 'Everyone\u2019s'));
    const status = { waiting: 'Waiting', approved: 'Approved', denied: 'Turned down' };
    const row = r => {
      const note = h('input', { placeholder: 'A note to them (optional)', 'aria-label': 'A note to them (optional)', style: 'min-width:200px' });
      const answer = what => tryIt(async () => { const x = await api('requests/' + r.id + '/' + what, { answer: note.value.trim() }); toast(x.message || 'Done.'); route(); });
      return h('div', { className: 'notice' }, h('div', {}, h('b', {}, r.title || r.perm_label || r.kind_label),
        h('div', { className: 'dim' }, [r.kind_label, r.perm_label && r.perm_label !== r.title && r.perm_label, all && !r.mine && r.who, when(r.created_at)].filter(Boolean).join(' \u00b7 ')),
        r.detail && h('p', {}, r.detail), r.answer && h('p', { className: 'dim' }, 'Answer: ' + r.answer),
        r.status === 'waiting' && d.manage && all ? h('div', { className: 'bar' }, note, h('button', { className: 'main-btn', onclick: answer('approve') }, 'Approve'), h('button', { onclick: answer('deny') }, 'Turn down')) : null),
        h('span', { className: 'badge' + (r.status === 'waiting' ? ' warn' : '') }, status[r.status] || r.status),
        r.mine && r.status === 'waiting' ? h('button', { onclick: answer('cancel') }, 'Take back') : null);
    };
    return [h('div', { className: 'bar' }, h('h1', {}, 'Requests'), h('button', { className: 'main-btn', onclick: () => askFor('', '', '', d) }, 'Ask for something')),
      h('p', { className: 'dim' }, 'Ask for a movie or show, a download or more access. ' + (d.manage ? 'Answer what others ask under Everyone\u2019s.' : 'You\u2019ll see the answer here.')), tabs,
      d.items.length ? h('div', { className: 'notices' }, d.items.map(row)) : h('p', {}, all ? 'Nobody has asked for anything.' : 'You haven\u2019t asked for anything yet.')].filter(Boolean);
  },
  async foryou(kind) {
    kind = kind || 'movie';
    const d = await api('backtrackarr/recs?kind=' + kind);
    const tabs = h('div', { className: 'bar' }, ...[['movie', 'Movies'], ['show', 'Shows']].map(([k, t]) => h('a', { className: 'btn' + (k === kind ? ' main-btn' : ''), href: '#/foryou/' + k }, t)));
    const have = d.items.filter(x => x.key), other = d.items.filter(x => !x.key);
    const tile = x => h('div', { className: 'rec' }, h('b', {}, x.title + (x.year ? ' (' + x.year + ')' : '')),
      h('small', { className: 'dim' }, [x.tmdb_rating ? '★ ' + x.tmdb_rating.toFixed(1) : '', x.rt, (x.providers || []).join(', ')].filter(Boolean).join(' · ')),
      x.reason && h('p', { className: 'dim' }, x.reason), x.overview && h('p', {}, x.overview),
      x.added_to ? h('p', { className: 'dim' }, 'Asked for in ' + x.added_to) : !d.can_add && center.requests ? h('button', { onclick: () => askFor('title', x.title + (x.year ? ' (' + x.year + ')' : '')) }, 'Ask for this') : d.can_add && h('button', { onclick: tryIt(async ev => { const r = await api('backtrackarr/recs/' + x.id + '/add', {}); toast(r.message || 'Added.'); ev.target.disabled = true; ev.target.textContent = 'Added'; }) }, kind === 'movie' ? 'Add to Radarr' : 'Add to Sonarr'));
    return [h('h1', {}, 'For you'), h('p', { className: 'dim' }, 'Suggestions from BackTrackarr' + (d.user ? ' for ' + person(d.user) : '') + '.'), tabs,
      have.length ? h('section', { className: 'row' }, h('h2', {}, 'Already in Plex'), h('div', { className: 'grid' }, ...have.map(x => card({ key: x.key, title: x.title, year: x.year, thumb: x.thumb, type: kind === 'show' ? 'show' : 'movie' })))) : null,
      other.length ? h('section', {}, h('h2', {}, 'Not in Plex yet'), h('div', { className: 'recs' }, ...other.map(tile))) : null,
      !d.items.length && h('p', {}, 'BackTrackarr has no suggestions here yet.')].filter(Boolean);
  },
  async add(q0) {
    const l = (await api('arr')).filter(x => x.connected && x.canAdd);
    if (!l.length) return [h('h1', {}, 'Add titles'), h('p', {}, 'Connect Sonarr, Radarr, Lidarr or Readarr first.'), h('a', { className: 'btn main-btn', href: '#/arr' }, 'Connect an app')];
    const what = { sonarr: 'Shows', radarr: 'Movies', lidarr: 'Music', readarr: 'Books' };
    const app = pickList('What to add', l.map(x => [x.name, what[x.kind || x.name] + ' (' + (x.title || x.name) + ')']), l[0].name), box = field('Title', h('input', { type: 'search', value: q0 || '', placeholder: 'Title', style: 'width:min(100%,360px)', onkeydown: e => { if (e.key === 'Enter') go(); } })), out = h('div');
    const go = tryIt(async () => {
      const name = app.value, q = box.value.trim(); if (!q) return;
      out.replaceChildren(h('p', { className: 'dim' }, 'Searching…'));
      let d; try { d = await api('arr/find?' + new URLSearchParams({ app: name, q })); } catch (e) { out.replaceChildren(h('p', { className: 'bad' }, e.message)); return; }
      const prof = pickList('Quality', d.profiles.map(x => [String(x.id), x.name]), ''), dir = pickList('Folder', d.folders.map(x => [String(x.id), x.name]), ''), now = h('input', { type: 'checkbox', checked: true, style: 'min-height:0' });
      out.replaceChildren(h('div', { className: 'bar' }, prof, dir, h('label', { className: 'btn' }, now, 'Start searching for it')), ...(d.results.length ? d.results.map(r => h('div', { className: 'plan' }, h('span', { className: 'dim' }, r.year || ''), h('div', {}, h('b', {}, r.title), h('div', { className: 'dim' }, (r.overview || '').slice(0, 220))), r.have ? h('span', { className: 'dim' }, 'Already added') : h('button', { onclick: tryIt(async e => { const b = e.target; b.disabled = true; try { await api('arr/add', { app: name, q, ref: r.ref, profile: +prof.value, folder: +dir.value, search: now.checked }); b.textContent = 'Added'; toast(r.title + ' was added.'); } catch (x) { b.disabled = false; throw x; } }) }, 'Add'))) : [h('p', {}, 'Nothing found. Check the spelling.')]));
    });
    return [h('h1', {}, 'Add titles'), h('div', { className: 'bar' }, app, box, h('button', { className: 'main-btn', onclick: go }, 'Search')), out];
  },
  async settings() {
    // One list to order, hide and rename: used for the sidebar and for Home.
    const sorter = (items, key, rename) => {
      const box = h('ol', { className: 'sorter' });
      const cur = () => ({ order: [], hidden: [], names: {}, ...(prefs()[key] || {}) });
      const draw = (focus, dir) => {
        const c = cur(), list = arrange(items, c.order);
        const move = (i, d) => { const ids = list.map(x => x.id); const [x] = ids.splice(i, 1); ids.splice(i + d, 0, x); keep({ [key]: { ...cur(), order: ids } }); draw(x, d); };
        box.replaceChildren(...list.map((x, i) => {
          const name = c.names[x.id] || x.title, off = c.hidden.includes(x.id);
          const up = h('button', { 'aria-label': 'Move ' + name + ' up', disabled: !i, onclick: () => move(i, -1) }, '↑'), down = h('button', { 'aria-label': 'Move ' + name + ' down', disabled: i === list.length - 1, onclick: () => move(i, 1) }, '↓');
          if (x.id === focus) setTimeout(() => ((dir < 0 ? up : down).disabled ? (dir < 0 ? down : up) : (dir < 0 ? up : down)).focus());
          return h('li', { className: off ? 'off' : '' }, up, down, rename ? field('Name for ' + x.title, h('input', { value: c.names[x.id] || '', placeholder: x.title, maxlength: 40, onchange: e => keep({ [key]: { ...cur(), names: { ...cur().names, [x.id]: e.target.value.trim() } } }) })) : h('span', {}, name),
            x.fixed ? h('span') : h('button', { 'aria-pressed': String(off), onclick: () => { const n = cur(); keep({ [key]: { ...n, hidden: off ? n.hidden.filter(y => y !== x.id) : [...n.hidden, x.id] } }); draw(); } }, off ? 'Show' : 'Hide'));
        }));
      };
      draw(); return box;
    };
    const p = prefs(), sect = (t, ...k) => h('section', { className: 'set' }, h('h3', {}, t), ...k);
    // sub turns a ready-made section's heading into a part's heading, for use inside a group.
    const sub = el => { const t = el.querySelector(':scope > h2'); if (t) t.replaceWith(h('h3', {}, ...t.childNodes)); return el; };
    // What was hidden from the menu can still be opened from here, and shown again.
    const menuHidden = () => { const box = h('div'); const draw = () => { const l = sideLayout().hidden; box.replaceChildren(...(l.length ? [h('p', { className: 'dim' }, 'Hidden from the menu:'), ...l.map(x => h('div', { className: 'plan' }, h('span'), h('a', { href: x.href }, x.name), h('button', { 'aria-label': 'Show ' + x.name + ' in the menu', onclick: () => { sideSave({ hidden: sideCur().hidden.filter(y => y !== x.id) }); draw(); } }, 'Show')))] : [])); }; draw(); return box; };
    const tick = (k, t, d) => h('label', { className: 'tick' }, h('input', { type: 'checkbox', checked: !!p[k], onchange: e => keep({ [k]: e.target.checked }) }), h('span', {}, t, h('small', { className: 'dim' }, d)));
    const tick2 = (k, t, d) => h('label', { className: 'tick' }, h('input', { type: 'checkbox', checked: p[k] !== false, onchange: e => keep({ [k]: e.target.checked }) }), h('span', {}, t, h('small', { className: 'dim' }, d)));
    const slide = (k, t, min, max, step, def, unit) => { const v = h('span', { className: 'time' }, (p[k] || def) + unit); return h('label', { className: 'slide' }, h('span', {}, t), h('input', { type: 'range', min, max, step, value: p[k] || def, oninput: e => { v.textContent = e.target.value + unit; keep({ [k]: +e.target.value }); } }), v); };
    const homeRows = (await api('home').catch(() => ({ rows: [] }))).rows.map(r => ({ id: r.title, title: r.title }));
    const servers = h('div', {}, h('p', { className: 'dim' }, 'Asking Plex…'));
    const drawServers = async () => {
      try {
        const l = await api('servers');
        servers.replaceChildren(...l.map(x => h('div', { className: 'plan' }, h('span', { className: 'dim' }, x.main ? 'Main' : x.owned ? 'Yours' : 'Shared'), h('b', {}, x.name), x.main ? h('span') : h('button', { onclick: tryIt(async e => { e.target.disabled = true; e.target.textContent = 'Working…'; try { await api('servers', { id: x.id, add: !x.added }); toast(x.added ? x.name + ' removed.' : x.name + ' added. Its libraries appear as they’re copied.'); } finally { await drawServers(); } }) }, x.added ? 'Remove' : 'Add'))));
        if (l.length < 2) servers.append(h('p', { className: 'dim' }, 'No one has shared a server with your Plex account.'));
      } catch (e) { servers.replaceChildren(h('p', { className: 'bad' }, e.message)); }
    };
    drawServers();
    const bedBox = me.owner ? h('div', {}, h('p', { className: 'dim' }, 'Asking Plex…')) : null;
    const drawBed = async () => {
      try {
        const [pp, b] = await Promise.all([api('people'), api('bedtime')]);
        const kids = pp.people.filter(x => x.restricted && !x.admin);
        if (!kids.length) { bedBox.replaceChildren(h('p', { className: 'dim' }, 'No children in your Plex Home. Add one in Plex under Settings → Plex Home, then set a bedtime here.')); return; }
        bedBox.replaceChildren(h('p', { className: 'dim' }, 'Times are in ' + b.zone + ', the time zone set below.'), ...kids.map(k => {
          const cur = b.bedtimes[k.id] || {}, from = field('Bedtime for ' + person(k.title), h('input', { type: 'time', value: cur.from || '20:00' })), to = field('Morning for ' + person(k.title), h('input', { type: 'time', value: cur.to || '07:00' }));
          const set = tryIt(async e => { e.currentTarget.disabled = true; try { await api('bedtime', { id: k.id, from: from.value, to: to.value }); toast('Bedtime saved for ' + k.title + '.'); } finally { drawBed(); } });
          const off = tryIt(async () => { await api('bedtime', { id: k.id }); toast('No bedtime for ' + k.title + ' now.'); drawBed(); });
          return h('div', { className: 'plan bedtime' }, h('b', {}, person(k.title)), h('span', { className: 'bar', style: 'margin:0' }, 'From', from, 'to', to, h('span', { className: 'dim' }, cur.from ? '' : '(off)')), h('span', { className: 'bar', style: 'margin:0' }, h('button', { onclick: set }, cur.from ? 'Save' : 'Turn on'), cur.from && h('button', { onclick: off }, 'Turn off')));
        }));
      } catch (e) { bedBox.replaceChildren(h('p', { className: 'bad' }, e.message)); }
    };
    if (bedBox) drawBed();
    // While BackTrackarr notifies, Frontarr stays quiet (quiet.go).
    const quietBox = me.owner && me.backtrackarr ? h('div', {}, h('p', { className: 'dim' }, 'Asking BackTrackarr…')) : null;
    const drawQuiet = q => quietBox.replaceChildren(
      h('label', { className: 'tick' }, h('input', { type: 'checkbox', checked: q.on, onchange: async e => { const on = e.target.checked; try { drawQuiet(await api('notifications/quiet', { on })); toast('Saved.'); } catch (x) { e.target.checked = !on; toast(x.message); } } }),
        h('span', {}, 'Let BackTrackarr do the notifying', h('small', { className: 'dim' }, 'Frontarr sends none of its own while BackTrackarr’s notifications are on'))),
      h('p', { className: 'dim' }, !q.on ? 'Frontarr sends its own notifications too.' : q.now ? 'BackTrackarr’s notifications are on, so Frontarr is quiet.' : 'BackTrackarr’s notifications are off, or it isn’t answering, so Frontarr sends its own.'),
      h('p', { className: 'dim' }, 'You still hear from Frontarr if BackTrackarr stops answering. Webhooks you set up keep working.'));
    if (quietBox) api('notifications/quiet').then(drawQuiet).catch(e => quietBox.replaceChildren(h('p', { className: 'bad' }, e.message)));
    const plex = me.owner ? await api('addresses').catch(() => null) : null, wide = { style: 'width:min(100%,360px)' };
    const plexNow = d => (d.works ? 'Using the ' + d.using + ' address.' : 'Plex doesn’t answer right now.') + ' Frontarr uses home when it can, and away when it can’t.';
    const plexBox = plex && plexAddresses(plex, plexNow);
    const zone = me.owner ? await api('timezone').catch(() => null) : null, here = Intl.DateTimeFormat().resolvedOptions().timeZone;
    const zoneBox = zone && (() => {
      const all = (Intl.supportedValuesOf ? Intl.supportedValuesOf('timeZone') : [here]).filter(z => z !== zone.zone);
      const say = h('p', { className: 'dim', role: 'status' });
      const said = d => say.textContent = 'Frontarr uses ' + (d.zone || (d.fromEnv ? d.fromEnv + ' (from TZ in the compose file)' : d.using)) + ' for dates in smart-list rules and in its log.';
      const pick = pickList('Time zone', [['', 'Not set' + (zone.fromEnv ? ' (use TZ: ' + zone.fromEnv + ')' : ' (UTC)')], ...(zone.zone ? [[zone.zone, zone.zone]] : []), ...all.map(z => [z, z])], zone.zone, tryIt(async e => { const d = await api('timezone', { zone: e.target.value }); said(d); toast('Time zone saved.'); }));
      said(zone);
      return [say, h('div', { className: 'bar' }, pick, here && here !== zone.zone && h('button', { onclick: tryIt(async e => { const btn = e.currentTarget; const d = await api('timezone', { zone: here }); btn.remove(); pick.value = here; if (pick.value !== here) pick.append(h('option', { value: here, selected: true }, here)); said(d); toast('Time zone saved.'); }) }, 'Use this device’s (' + here + ')'))];
    })();
    const dq = localStorage.downloadQuality || 'original';
    const groups = [
      ['account', 'Account and sign-in', [
        sect('Signed in', h('div', { className: 'bar' }, h('span', { className: 'dim' }, 'Signed in as ' + person(me.name) + ' on ' + me.server), h('button', { onclick: tryIt(accounts) }, 'Accounts'), h('button', { onclick: tryIt(signOut) }, 'Sign out'))),
        sect('Servers', h('p', { className: 'dim' }, 'Add servers other people share with you. Their libraries appear next to yours.'), servers),
        sect('Keep a copy', h('div', { className: 'bar' }, h('button', { onclick: () => { const a = h('a', { href: URL.createObjectURL(new Blob([JSON.stringify(prefs(), null, 1)], { type: 'application/json' })), download: 'frontarr-settings.json' }); a.click(); URL.revokeObjectURL(a.href); } }, 'Save my settings to a file'), h('label', { className: 'btn' }, 'Load settings', h('input', { type: 'file', accept: '.json', className: 'sr', onchange: tryIt(async e => { let v; try { v = JSON.parse(await e.target.files[0].text()); } catch { } if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error('That isn’t a Frontarr settings file.'); me.prefs = {}; keep(v); route(); }) })))),
        sect('Start again', h('p', { className: 'dim' }, 'Puts the look, the menu and the Home rows back the way they came.'), h('button', { onclick: () => { if (confirm('Go back to the original look and order? Themes you made stay in the list.')) { me.prefs = { themes: ownThemes() }; keep({}); route(); } } }, 'Reset everything'))]],
      ['look', 'Appearance', [
        sect('Theme', themePart()),
        sect('Size', slide('text', 'Text', 80, 180, 5, 100, '%'), slide('posters', 'Posters', 90, 300, 10, 150, ' px')),
        sect('Language', h('p', { className: 'dim' }, 'The words on Frontarr’s own pages, on this device. Names of films and shows stay as they are.'), h('div', { className: 'bar' }, I18N.picker())),
        sect('Easier to use', tick('spaced', 'Easier-to-read text', 'More space between letters, words and lines'), tick('bigfocus', 'Bigger highlight', 'A thicker outline on what’s selected, for remotes and keyboards'), tick('underline', 'Underline links', 'So links don’t depend on colour'), tick('calm', 'Less motion', 'Turns off fades and smooth movement'))]],
      ['play', 'Playback', [
        sect('Playing', tick2('autoplay', 'Play the next one by itself', 'Episodes and playlists carry on after a short countdown'),
          h('label', { className: 'slide' }, h('span', {}, 'Ask “Still watching?”', h('small', { className: 'dim', style: 'display:block' }, 'When nobody has touched anything, before the next one starts')), pickList('Ask “Still watching?”', [['off', 'Never'], ['2', 'After 2 in a row'], ['3', 'After 3 in a row'], ['4', 'After 4 in a row'], ['6', 'After 6 in a row']], String(p.stillWatching || 3), e => keep({ stillWatching: e.target.value === 'off' ? 'off' : +e.target.value }))),
          h('label', { className: 'slide' }, h('span', {}, 'Video quality'), pickList('Video quality', [['', 'Best'], ['1080', '1080p'], ['720', '720p'], ['480', '480p']], p.quality || '', e => keep({ quality: e.target.value })))),
        bedBox && sect('Bedtime', h('p', { className: 'dim' }, 'Children can’t play anything between these times. They get a warning 5 minutes before, then the player stops.'), bedBox),
        sect('Keyboard shortcuts', ...KEYS.section())]],
      ['downloads', 'Downloads and offline copy', [
        sect('Downloads', h('p', { className: 'dim' }, 'For films and episodes you save from this browser.'), h('div', { className: 'bar' }, pickList('Download quality', [['original', 'Original, biggest and best (fastest)'], ['smaller', 'Smaller copy, about 1 GB an hour (Plex converts it, slower)']], dq, e => { localStorage.downloadQuality = e.target.value; toast('Saved.'); }), h('a', { className: 'btn', href: '#/downloads' }, 'Open Downloads'))),
        sect('Plex copy', h('p', { className: 'dim' }, 'What Frontarr has copied from Plex for you, and when it last looked.'), h('a', { className: 'btn', href: '#/copy' }, 'Open Plex copy'))]],
      ['menu', 'Menu', [
        sect('Menu', h('p', { className: 'dim' }, 'The menu is in groups. Move an entry anywhere, also into another group, move whole groups, hide or rename entries with Edit menu, at the bottom of the menu.'), h('div', { className: 'bar' }, h('button', { onclick: () => { sideEditing = true; document.body.classList.add('menu-open'); drawTop(); scrollTo(0, 0); } }, 'Edit the menu now')), menuHidden()), homeRows.length ? sect('Home rows', sorter(homeRows, 'home')) : null]],
      ['notices', 'Notifications', [
        sect('Notices', h('p', { className: 'dim' }, 'What Frontarr and its apps have to tell you is on the Notices page. Open a notice to turn its kind off or on.'), h('a', { className: 'btn', href: '#/notices' }, 'Open Notices')),
        quietBox && sect('Frontarr’s own notifications', quietBox),
        me.owner ? sect('Webhooks', h('p', { className: 'dim' }, 'Tell a Discord channel, ntfy, Home Assistant and others what happens here, and let Plex, Sonarr and Radarr tell Frontarr.'), h('a', { className: 'btn', href: '#/hooks' }, 'Set up webhooks')) : null]],
      ['lock', 'Lock and PIN', [
        sect('Lock', h('p', { className: 'dim' }, 'A PIN, password or passkey before anyone can use Frontarr as you. ' + (lockIs.on ? 'It’s on.' : 'It’s off.')), h('button', { onclick: tryIt(lockSettings) }, 'Lock…'))]],
      ['links', 'Connections', [
        sect('Refresh Frontarr', h('p', { className: 'dim' }, 'Reads Plex again, so every screen shows how things are now. Nothing is scanned.'), h('button', { onclick: () => refreshFrontarr() }, 'Refresh Frontarr')),
        me.owner && sect('Apps and services', h('p', { className: 'dim' }, 'Sonarr, Radarr, BackTrackarr and the other apps Frontarr talks to.'), h('a', { className: 'btn', href: '#/arr' }, 'Open Connections')),
        plex && sect('Plex addresses', plexBox),
        me.owner && sect('BackTrackarr pairing and addresses', h('p', { className: 'dim' }, 'Pairing with BackTrackarr, and the home and away addresses the two use to reach each other, are under ', h('a', { href: '#/arr' }, 'Connections → BackTrackarr → Addresses'), '.')),
        zone && sect('Time zone', ...zoneBox),
        me.owner ? sub(backupBox()) : null]],
      ['about', 'About', [
        sect('This server', h('p', {}, 'Signed in as ' + person(me.name) + ' on ' + me.server + '.'), h('p', { className: 'dim' }, 'You reach Frontarr at ' + location.host + '.' + (plex ? ' ' + plexNow(plex) : '')), h('p', { className: 'dim' }, 'The Mac and Android apps show their version and What’s new on their own Settings pages.'))]],
    ].map(([id, t, kids]) => [id, t, kids.filter(Boolean)]).filter(g => g[2].length);
    const go = id => () => { const el = document.getElementById('set-' + id); el.scrollIntoView({ block: 'start' }); el.querySelector('h2').focus(); };
    return [h('h1', {}, 'Settings'), h('p', { className: 'dim' }, 'Changes save by themselves and follow you to every device.'),
      h('nav', { className: 'set-jump', 'aria-label': 'Sections of Settings' }, groups.map(([id, t]) => h('button', { onclick: go(id) }, t))),
      ...groups.map(([id, t, kids]) => h('section', { className: 'set-group', id: 'set-' + id }, h('h2', { tabIndex: -1 }, t), kids))];
  },
  async activity() {
    // Live: looks again every 5 seconds while this page is open.
    let stop = false, timer, d, q = '', kind = '';
    leave = () => { stop = true; clearTimeout(timer); };
    const when = t => new Date(t * 1000).toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', second: '2-digit' });
    const kinds = [['', 'Everything'], ['play', 'Playing'], ['signin', 'Sign-ins'], ['stop', 'Stopped by you'], ['hook', 'Webhooks sent'], ['copy', 'Plex copy'], ['later', 'Offline changes not made'], ['clash', 'Offline changes too old'], ['error', 'Problems']], kindName = Object.fromEntries(kinds);
    const tag = (t, cls) => h('span', { className: 'badge' + (cls ? ' ' + cls : '') }, t);
    const head = (t, n) => h('h2', {}, t, n ? h('span', { className: 'dim' }, ' (' + n + ')') : null);
    const now = h('div', { 'aria-live': 'polite' }), hist = h('div');
    const name = s => s.show ? s.show + ': ' + s.title : s.title;
    const stopIt = s => tryIt(async e => {
      const msg = prompt('Stop ' + person(s.who) + ' playing “' + name(s) + '” on ' + s.device + '?\n\nA message for them (you can leave it empty):', '');
      if (msg === null || !confirm('Stop it now?')) return;
      e.target.disabled = true;
      try { await api('activity/stop', { session: s.id, reason: msg }); toast('Stopped.'); clearTimeout(timer); await draw(); } finally { e.target.disabled = false; }
    });
    const stream = s => {
      const mode = { direct: ['Direct', 'Plays the file as it is.'], stream: ['Direct stream', 'Only the file’s wrapper changes.'], convert: ['Converted', 'Plex converts it while it plays.'] }[s.mode] || ['Direct', ''];
      return h('div', { className: 'stream' }, pic(s.thumb, 'poster', s.show || s.title),
        h('div', {}, h('b', {}, s.show || s.title), h('div', { className: 'dim' }, s.show ? (s.season ? epNo(s) + ' · ' : '') + s.title : ''),
          h('div', {}, person(s.who), h('span', { className: 'dim' }, ' on ' + s.device + (s.app ? ' · ' + s.app : ''))),
          h('div', { className: 'tags' }, s.state === 'paused' ? tag('Paused') : s.state === 'buffering' ? tag('Waiting') : null, tag(s.home ? 'Home' : 'Away'), h('span', { className: 'badge' + (s.mode === 'convert' ? ' warn' : ''), title: mode[1] }, mode[0]), s.quality && tag(s.quality), s.mbps > 0 && tag(s.mbps.toFixed(1) + ' Mbps')),
          s.why && h('div', { className: 'dim' }, s.why),
          h('progress', { max: s.duration || 1, value: s.offset, 'aria-label': 'How far' }), h('div', { className: 'dim' }, s.duration ? clock(s.offset / 1000) + ' of ' + clock(s.duration / 1000) : ''),
          h('button', { onclick: stopIt(s), 'aria-label': 'Stop ' + person(s.who) + ' playing ' + name(s) }, 'Stop')));
    };
    const job = (title, sub, done, extra) => h('div', { className: 'job' }, h('div', {}, title, sub && h('span', { className: 'dim' }, ' · ' + sub)), done >= 0 ? h('progress', { max: 100, value: done, 'aria-label': 'Progress' }) : h('progress', { 'aria-label': 'Working' }), extra && h('div', { className: 'dim' }, extra));
    const drawHist = () => {
      const l = d.history.filter(n => (!kind || n.kind === kind) && (!q || (n.who + ' ' + person(n.who) + ' ' + n.what + ' ' + kindName[n.kind]).toLowerCase().includes(q)));
      hist.replaceChildren(...(l.length ? l.map(n => h('div', { className: 'plan note far' }, h('span', { className: 'dim' }, when(n.at)), h('b', {}, kindName[n.kind] || n.kind, n.who ? h('span', { className: 'dim' }, ' · ' + person(n.who)) : null), h('span', { className: n.ok ? '' : 'bad' }, n.what)))
        : [h('p', { className: 'dim' }, d.history.length ? 'Nothing matches.' : 'Nothing yet. What starts and stops playing, sign-ins, streams you stopped, webhooks sent, copies and problems show here, from when Frontarr last started.')]));
    };
    const draw = async () => {
      try { d = await api('activity'); } catch (e) { if (!stop) { now.replaceChildren(h('p', { className: 'bad' }, e.message)); clearTimeout(timer); timer = setTimeout(draw, 5000); } return; }
      if (stop || location.hash !== '#/activity') return;
      const total = d.streams.reduce((t, s) => t + s.mbps, 0), c = d.copy;
      now.replaceChildren(...[
        h('section', { className: 'set full' }, head('Playing now', d.streams.length), d.problem && h('p', { className: 'bad' }, d.problem),
          d.streams.length ? [h('p', { className: 'dim' }, plural(d.streams.length, 'stream') + ' · ' + total.toFixed(1) + ' Mbps in all · ' + d.streams.filter(s => s.mode === 'convert').length + ' converted'), h('div', { className: 'streams' }, d.streams.map(stream))] : !d.problem && h('p', { className: 'dim' }, 'Nobody is playing anything.')),
        h('section', { className: 'set' }, head('Plex is working on', d.tasks.length), d.tasks.length ? d.tasks.map(t => job(t.title, t.subtitle, t.progress)) : h('p', { className: 'dim' }, 'Nothing right now. Scans, matching and analysing show here while they run.')),
        d.recording.length ? h('section', { className: 'set' }, head('Recording now', d.recording.length), d.recording.map(r => h('p', {}, r))) : null,
        d.downloads.length ? h('section', { className: 'set' }, head('Downloading', d.downloads.length), d.downloads.map(x => job(x.title, x.app[0].toUpperCase() + x.app.slice(1), Math.round(x.done * 100), [Math.round(x.done * 100) + '%', x.status, x.left && x.left + ' left'].filter(Boolean).join(' · ')))) : null,
        c.running ? h('section', { className: 'set' }, head('Frontarr is copying from Plex'), job(c.step + (c.who ? ' for ' + person(c.who) : ''), '', c.total ? Math.round(c.done / c.total * 100) : -1, c.total ? c.done.toLocaleString() + ' of ' + c.total.toLocaleString() : '')) : null].filter(Boolean));
      drawHist();
      clearTimeout(timer); timer = setTimeout(draw, 5000);
    };
    await draw();
    return [h('h1', {}, 'Activity'), now, h('section', { className: 'set full' }, h('h2', {}, 'History'),
      h('div', { className: 'bar' }, field('Search the history', h('input', { type: 'search', placeholder: 'Search', oninput: e => { q = e.target.value.trim().toLowerCase(); drawHist(); } })), pickList('Show', kinds, '', e => { kind = e.target.value; drawHist(); })), hist)];
  },
  async hooks() {
    const d = await api('hooks'), kinds = [['backtrackarr', 'A Discord channel, picked from a list'], ['discord', 'Discord, with a pasted webhook address'], ['ntfy', 'ntfy'], ['json', 'Home Assistant or anything else']], when = t => new Date(t * 1000).toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
    const check = (on, name, hint) => { const i = h('input', { type: 'checkbox', checked: on }); return [i, h('label', { className: 'tick' }, i, h('span', {}, name, hint && h('small', { className: 'dim' }, hint)))]; };
    // BackTrackarr's Discord channels, asked for once and only when the page shows them.
    let asked;
    const channels = () => asked || (asked = api('hooks/channels').catch(e => ({ paired: true, problem: e.message })));
    const picker = x => {
      const sel = field('Discord channel', h('select', {})), box = h('div', {}, h('p', { className: 'dim' }, 'Reading the channels from BackTrackarr…'));
      channels().then(c => {
        // Every Discord channel, under its Discord category and in Discord's
        // order, whether BackTrackarr posts there already or not.
        const ready = c.channels || [], servers = c.discord || [], groups = [], at = {}, used = new Set();
        for (const sv of servers) for (const ch of sv.channels || []) {
          const label = (servers.length > 1 ? sv.name + ' · ' : '') + (ch.category || 'No category');
          if (!(label in at)) { at[label] = groups.length; groups.push([label, []]); }
          if (ch.channel) used.add(ch.channel);
          groups[at[label]][1].push(ch.channel ? ['c:' + ch.channel, '#' + ch.name] : ['d:' + ch.discord_id, '#' + ch.name + ' (added when you save)']);
        }
        const other = ready.filter(ch => !used.has(ch.id)).map(ch => ['c:' + ch.id, ch.name]);
        if (other.length) groups.unshift([groups.length ? 'Other channels' : 'Ready to use', other]);
        const say = (...k) => h('p', { className: 'dim' }, ...k);
        if (!c.paired) return box.replaceChildren(say('Connect BackTrackarr first: it is the one that talks to Discord. Open ', h('a', { href: '#/arr' }, 'Connections'), ', connect BackTrackarr, then come back here. Or choose another kind under “Send to”.'));
        if (!groups.length) return box.replaceChildren(say(c.problem || 'BackTrackarr has no Discord channels yet. Open BackTrackarr, go to its Notifications page, and add a Discord bot or a channel there. Then come back here.'));
        const known = ready.some(ch => ch.id === x.channel);
        sel.append(...[(!x.channel || x.gone || !known) && h('option', { value: '', selected: true }, x.gone || (x.channel && !known) ? 'Choose a new channel' : 'Choose a channel'),
          groups.map(([n, l]) => h('optgroup', { label: n }, l.map(([v, t]) => h('option', { value: v, selected: !x.gone && v === 'c:' + x.channel }, t)))),
        ].flat(9).filter(Boolean));
        box.replaceChildren(...[h('div', { className: 'bar' }, sel), x.gone && h('p', { className: 'bad' }, 'BackTrackarr no longer has the channel this used (' + x.host + '). Choose a new one and save.'),
          c.problem ? say(c.problem) : !c.bot && say('To see every channel in your Discord server here, add a Discord bot on BackTrackarr’s Notifications page.')].filter(Boolean));
      });
      // The channel to save: one BackTrackarr doesn't post to yet is added first.
      return [box, async () => { const v = sel.value; if (!v) throw new Error('Choose a Discord channel.'); return v[0] === 'c' ? v.slice(2) : (await api('hooks/channels', { discord_id: v.slice(2) })).id; }];
    };
    const form = x => {
      const name = field('Name', h('input', { value: x.name || '', maxLength: 60, placeholder: 'Name, such as Family Discord' })), kind = pickList('Send to', kinds, x.kind || 'backtrackarr', () => show());
      const pasted = h('div', { className: 'bar' }), picked = h('div', {});
      let chosen;
      const show = () => { const bt = kind.value === 'backtrackarr'; pasted.hidden = bt; picked.hidden = !bt; if (bt && !chosen) { const [box, get] = picker(x); chosen = get; picked.append(box); } };
      const url = field('Address', h('input', { type: 'url', autocomplete: 'off', placeholder: x.id ? 'Address saved (' + x.host + ')' : 'https://…' })), secret = field('Secret, if you want messages signed', h('input', { type: 'password', autocomplete: 'off', placeholder: x.signed ? 'Secret saved' : 'Secret (optional)' }));
      const [on, onBox] = check(x.on !== false, 'On'), evs = d.events.map(([id, t]) => [id, ...check(x.events ? x.events.includes(id) : ['added', 'watched', 'offline', 'online'].includes(id), t)]);
      pasted.append(url, secret); show();
      return h('div', {}, h('div', { className: 'bar' }, name, kind), pasted, picked, h('fieldset', { className: 'events' }, h('legend', {}, 'Send when'), evs.map(e => e[2])), onBox,
        h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async () => { const bt = kind.value === 'backtrackarr'; await api('hooks', { id: x.id || '', name: name.value, kind: kind.value, url: bt ? '' : url.value, secret: bt ? '' : secret.value, channel: bt ? await chosen() : '', on: on.checked, events: evs.filter(e => e[1].checked).map(e => e[0]) }); toast('Saved.'); route(); }) }, 'Save'),
          x.id && h('button', { onclick: tryIt(async e => { const b = e.target; b.disabled = true; try { await api('hooks/' + x.id + '/test', {}); toast('It arrived at ' + x.host + '.'); } finally { b.disabled = false; } }) }, 'Send a test'),
          x.id && h('button', { onclick: tryIt(async () => { if (confirm('Remove “' + x.name + '”?')) { await api('hooks/' + x.id, {}, 'DELETE'); route(); } }) }, 'Remove')));
    };
    const local = ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname), address = d.address && location.origin + d.address;
    const turn = (on, sure) => tryIt(async () => { if (!sure || confirm(sure)) { await api('hooks/address', { on }); route(); } });
    const notes = (l, none) => l && l.length ? l.map(n => h('div', { className: 'plan note' }, h('span', { className: 'dim' }, when(n.at)), h('b', {}, n.name), h('span', { className: n.ok ? '' : 'bad' }, n.what))) : h('p', { className: 'dim' }, none);
    return [h('h1', {}, 'Webhooks'),
      h('section', { className: 'set' }, h('h2', {}, 'Frontarr tells others'), h('p', { className: 'dim' }, 'Playing events come from Frontarr’s own apps. Watched and rated also come from other Plex apps, within about two minutes.'),
        d.hooks.map(x => h('details', {}, h('summary', {}, x.name + (x.on ? '' : ' (off)'), h('span', { className: 'dim' }, ' · ' + x.host), x.gone && h('span', { className: 'bad' }, ' · needs a new channel')), form(x))), h('details', { open: !d.hooks.length }, h('summary', {}, 'Add a webhook'), form({}))),
      h('section', { className: 'set' }, h('h2', {}, 'Others tell Frontarr'), h('p', { className: 'dim' }, 'New titles then appear in about a minute, instead of with the next copy.'),
        address ? [h('p', {}, 'Paste this address into Plex (Settings, Webhooks; needs Plex Pass), and into Sonarr and Radarr (Settings, Connect, Webhook). Anyone who has it can make Frontarr look for changes, so keep it private.'), field('Address for webhooks coming in', h('input', { value: address, readOnly: true, onfocus: e => e.target.select(), style: 'width:100%' })),
          local && h('p', { className: 'dim' }, 'If those apps run on another computer, put this computer’s network address in place of ' + location.hostname + '.'),
          h('div', { className: 'bar' }, h('button', { onclick: turn(true, 'Make a new address? The old one stops working.') }, 'Make a new address'), h('button', { onclick: turn(false, 'Turn it off? The address stops working.') }, 'Turn off'))] : h('button', { className: 'main-btn', onclick: turn(true) }, 'Turn on')),
      h('section', { className: 'set' }, h('h2', {}, 'Sent lately'), notes(d.sent, 'Nothing yet.')), h('section', { className: 'set' }, h('h2', {}, 'Received lately'), notes(d.came, 'Nothing yet.'))];
  },
  async photos(key) { return photoPage({ key }, 'Photos'); },
  // live (the guide) and dvr are in dvr.js.
  async copy() {
    const box = h('div'); let stop = false, timer; leave = () => { stop = true; clearTimeout(timer); };
    let was = false;
    const draw = async () => {
      const d = await api('copy'), s = d.status, n = d.counts;
      if (stop) return;
      if (was && !s.running) { me = await api('me'); drawTop(); }
      was = s.running;
      const go = full => tryIt(async () => { await api('copy' + (full ? '?full=1' : ''), {}); clearTimeout(timer); await draw(); });
      box.replaceChildren(h('p', {}, 'Frontarr keeps its own copy of your Plex data on this computer and refreshes it every 6 hours. Copying only reads from Plex.'),
        s.running ? h('div', {}, h('p', {}, s.step + (s.total ? ': ' + s.done.toLocaleString() + ' of ' + s.total.toLocaleString() : '…')), h('progress', s.total ? { max: s.total, value: s.done } : {})) : h('div', {}, h('p', { className: 'dim' }, 'Last complete copy: ' + ago(d.copiedAt)), d.lastCopy && d.lastCopy.at > d.copiedAt ? h('p', { className: 'dim' }, 'Last copy finished ' + ago(d.lastCopy.at) + ', with problems: ' + (d.lastCopy.problems || []).join('; ')) : null),
        s.error && h('p', { className: 'bad' }, s.error),
        h('div', { className: 'bar' }, h('button', { className: 'main-btn', disabled: s.running, onclick: go(false) }, 'Copy changes now'), me.owner && h('button', { disabled: s.running, onclick: go(true) }, 'Copy everything again')),
        h('table', {}, [['Movies', n.movies], ['Shows', n.shows], ['Episodes', n.episodes], ['Artists and authors', n.artists], ['Tracks', n.tracks], ['Photos', n.photos], ['Full records kept', n.full], ['Your ratings', n.ratings], ['Playlists', n.playlists], ['Smart lists copied as editable rules', n.smart], ['Smart lists running Plex’s own rules', n.smartLive], ['Collections', n.collections], ['Watchlist titles', n.watchlist], ['Plays in history', n.plays]].filter(r => r[1] != null).map(([t, v]) => h('tr', {}, h('td', {}, t), h('td', {}, v.toLocaleString())))),
        h('div', { className: 'bar' }, h('span', { className: 'dim' }, 'Signed in as ' + person(me.name) + ' on ' + me.server), h('button', { onclick: tryIt(accounts) }, 'Accounts'), h('button', { onclick: tryIt(signOut) }, 'Sign out')));
      timer = setTimeout(() => draw().catch(() => { }), s.running ? 1500 : 15000);
    };
    await draw();
    return [h('h1', { style: 'margin-bottom:12px' }, 'Plex copy'), box];
  },
};

// ---- player ----
// The photo viewer: Back and Next go through the photos given.
function viewPhotos(shots, i) {
  const img = h('img', { alt: '' }), cap = h('span'), back = document.activeElement, isVideo = p => p.video || p.type === 'clip';
  const n = () => shots.total ?? shots.length; let cur = null, turn = 0;
  const watch = h('button', { className: 'main-btn', onclick: () => { const p = cur; done(); play(p.key, 0); } }, 'Play video');
  const show = async (to, by = 1) => {
    const my = ++turn; i = (to + n()) % n();
    try {
      let p = null;
      for (let k = 0; k < n(); k++) { p = shots.item ? await shots.item(i) : shots[i]; if (my !== turn) return; if (p && !p.album) break; i = (i + by + n()) % n(); } // albums aren't pictures
      cur = p; img.src = '/img?k=photo&p=' + encodeURIComponent(p.thumb); watch.hidden = !isVideo(p); cap.textContent = (isVideo(p) ? 'Video · ' : '') + p.title + ' · ' + (i + 1) + ' of ' + n();
    } catch (e) { toast(e.message); }
  };
  const done = () => { removeEventListener('keydown', keys, true); removeEventListener('hashchange', done); el.remove(); if (back) back.focus(); };
  const keys = e => { const go = { ArrowLeft: -1, ArrowRight: 1 }[e.key]; if (go) { e.preventDefault(); e.stopPropagation(); show(i + go, go); } else if (['Escape', 'Backspace', 'GoBack'].includes(e.key)) { e.preventDefault(); e.stopPropagation(); done(); } };
  const el = h('div', { className: 'player photo', role: 'dialog', 'aria-label': 'Photo' }, img, h('div', { className: 'ui' }, h('div', { className: 'bar' }, h('button', { onclick: () => show(i - 1, -1) }, 'Back'), watch, h('button', { onclick: () => show(i + 1) }, 'Next'), h('button', { onclick: done }, 'Close'), cap)));
  document.body.append(el); addEventListener('keydown', keys, true); addEventListener('hashchange', done); show(i); el.querySelector('button').focus();
}
// all: the photos beside it, as a list or as a whole list whose photos come as they're needed.
function shotTile(p, all, at) {
  const box = pic(p.thumb, 'still', p.title);
  if (p.video || p.type === 'clip') box.append(h('span', { className: 'mark', title: 'Video' }, 'Video'));
  return h('button', { className: 'card shot', 'aria-label': (p.video || p.type === 'clip' ? 'Play video ' : '') + p.title, onclick: () => p.video || p.type === 'clip' ? play(p.key, 0) : viewPhotos(all, at == null ? all.indexOf(p) : at) }, box);
}
async function photoPage(where, title) {
  return [h('h1', { style: 'margin-bottom:16px' }, title), photoGrid(await photoFind(where), () => photoFind(where)).el];
}
const photoFind = where => api('photos?' + new URLSearchParams({ ...where, whole: 1 }));
const photoGrid = (d, again) => {
  if (!d.total) return { el: h('p', { className: 'dim' }, 'This album is empty.') };
  const list = whole({ first: d, again, klass: 'grid wide', tile: (p, i) => p.album ? h('a', { className: 'card', href: '#/photos/' + p.key }, pic(p.thumb, 'still', p.title), h('b', {}, p.title), h('small', {}, 'Album')) : shotTile(p, list, i) });
  return list;
};
// A photo library: its albums, every photo at once with filters, or its folders.
async function photoLibrary(sec) {
  const id = sec.id, s = { view: 'albums', year: '', month: '', kind: '', ...((prefs().library || {})[id] || {}) };
  if (s.view !== 'all') {
    const find = () => photoFind({ section: id });
    return [h('h1', {}, sec.title), h('div', { className: 'bar' }, viewPick(s)), photoGrid(await find(), find).el];
  }
  function viewPick() { return pickList('Show', [['albums', 'Albums'], ['all', 'All photos'], ['folders', 'Folders']], s.view, e => { if (e.target.value === 'folders') { location.hash = '#/folders/' + encodeURIComponent(id); return; } s.view = e.target.value; keep({ library: { ...prefs().library, [id]: s } }); route(); }); }
  // The years come from everything in the library, so a filter never hides them.
  let years = [];
  const box = h('div'), count = h('span', { className: 'dim', role: 'status' });
  const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const load = async () => {
    const q = { section: id, flat: 1 }; for (const k of ['year', 'month', 'kind']) if (s[k]) q[k] = s[k];
    const find = () => photoFind(q), d = await find(); years = d.years;
    count.textContent = s.kind ? plural(d.total, s.kind) : plural(d.total, 'photo or video', 'photos and videos');
    box.replaceChildren(d.total ? photoGrid(d, find).el : h('p', { className: 'dim' }, 'Nothing matches. Try another year or month.'));
  };
  const set = k => tryIt(async e => { s[k] = e.target.value; keep({ library: { ...prefs().library, [id]: s } }); await load(); });
  await load();
  return [h('h1', {}, sec.title), h('div', { className: 'bar' }, viewPick(),
    h('label', {}, 'Taken in ', pickList('Year taken', [['', 'any year'], ...(s.year && !years.includes(s.year) ? [[s.year, s.year]] : []), ...years.map(y => [y, y])], s.year, set('year'))),
    pickList('Month taken', [['', 'any month'], ...months.map((m, i) => [String(i + 1), m])], s.month, set('month')),
    pickList('Kind', [['', 'Photos and videos'], ['photo', 'Photos'], ['video', 'Videos']], s.kind, set('kind')), count), box];
}

// ---- music and audiobooks: a bar that keeps playing while you browse ----
const newSession = () => [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('');
let sound = null;
function stopSound() { if (sound) { const s = sound; sound = null; s.end(); } }
function listen(queue, i, fresh) {
  stopSound();
  // Two players: one sounds, the other gets the next song ready, so one song runs into the next with no gap.
  let audio = new Audio(), spare = new Audio(), ready = null, fading = false; spare.preload = 'auto';
  let info = null, session = '', dead = false, no = 0;
  const art = h('div', { className: 'pic' }), name = h('a', { href: '#/' }), who = h('small'), time = h('span', { className: 'time dim' }), seek = field('Position', h('input', { type: 'range', min: 0, value: 0 }));
  const toggle = h('button', { className: 'main-btn', onclick: () => audio.paused ? audio.play() : audio.pause() }, 'Pause');
  const speed = pickList('Speed', [['0.8', '0.8×'], ['1', '1×'], ['1.25', '1.25×'], ['1.5', '1.5×'], ['1.75', '1.75×'], ['2', '2×']], localStorage.bookSpeed || '1', e => { audio.playbackRate = +e.target.value; localStorage.bookSpeed = e.target.value; });
  const lyr = lyricsPanel({ seek: t => { audio.currentTime = t; if (audio.paused) audio.play(); } });
  const lyrBtn = h('button', { 'aria-pressed': 'false', onclick: () => { if (lyr.open) lyr.close(); else if (info) lyr.show(queue[i].key, info); lyrBtn.setAttribute('aria-pressed', String(lyr.open)); } }, 'Lyrics');
  const mixBtn = h('button', { title: 'Songs like this one', onclick: tryIt(() => instantMix(queue[i].key)) }, 'Instant mix');
  const fadeFor = () => { const v = prefs().musicFade || '0'; return v === 'gap' ? -1 : +v || 0; };
  const level = () => evenVolume(info && info.loudness, prefs().evenMusic);
  const options = () => {
    const what = h('p', { className: 'dim' }), say = () => { what.textContent = info ? 'Now: ' + (info.converted ? 'converted to MP3 by Plex' + (prefs().musicQuality ? ', up to ' + prefs().musicQuality + ' kbps' : '') : 'the original file' + (info.codec ? ' (' + info.codec.toUpperCase() + (info.bitrate ? ', ' + info.bitrate + ' kbps' : '') + ')' : '')) + '. ' + (info.loudness ? 'Plex measured this song’s loudness.' : 'Plex hasn’t measured this song’s loudness, so it plays as recorded.') : ''; };
    say();
    ask('Music options', h('label', { className: 'opt' }, h('span', {}, 'Quality'), pickList('Music quality', MUSIC_QUALITY, prefs().musicQuality || '', async e => { keep({ musicQuality: e.target.value }); ready = null; await go(i, audio.currentTime); say(); })),
      h('label', { className: 'opt' }, h('span', {}, 'Loudness'), pickList('Loudness', MUSIC_EVEN, prefs().evenMusic || 'off', e => { keep({ evenMusic: e.target.value }); if (!fading) audio.volume = level(); })),
      h('label', { className: 'opt' }, h('span', {}, 'Between songs'), pickList('Between songs', MUSIC_FADE, prefs().musicFade || '0', e => keep({ musicFade: e.target.value }))),
      what, h('p', { className: 'dim' }, 'A browser can run one song straight into the next, but a very short click can remain on MP3 files. Even loudness can only turn loud songs down, using Plex’s own measurements.'));
  };
  const bar = h('div', { className: 'now', role: 'region', 'aria-label': 'Now playing' }, art, h('div', { className: 'now-name' }, name, who), h('div', { className: 'bar' }, h('button', { onclick: () => audio.currentTime > 5 ? audio.currentTime = 0 : go(i - 1) }, 'Back'), h('button', { onclick: () => audio.currentTime -= 15 }, '−15 s'), toggle, h('button', { onclick: () => audio.currentTime += 30 }, '+30 s'), h('button', { onclick: () => go(i + 1) }, 'Next'), speed, lyrBtn, mixBtn, h('button', { onclick: options }, 'Options'), sleepPick(queue[i] && queue[i].type === 'track' ? 'song' : 'one'), h('button', { onclick: stopSound }, 'Stop')), seek, time);
  document.body.append(bar); document.body.classList.add('listening');
  const body = st => ({ key: queue[i].key, session, state: st, time: Math.round(audio.currentTime * 1000), duration: info ? info.duration : 0 });
  const report = st => info && api('progress', body(st)).catch(() => { });
  // shown puts a song's name, picture and lyrics on the bar.
  function shown(d) {
    info = d; bedFrom(d.bedtimeIn); name.textContent = d.title; name.href = '#/title/' + d.albumKey; who.textContent = [d.artist, d.album].filter(Boolean).join(' · ');
    art.replaceWith(art.n = pic(d.thumb, 'poster', '')); bar.prepend(art.n); bar.querySelectorAll('.pic').forEach((p, k) => k && p.remove());
    speed.hidden = !d.audiobook; mixBtn.hidden = lyrBtn.hidden = !!d.audiobook; seek.max = d.duration / 1000;
    if (lyr.open) lyr.show(queue[i].key, d);
    if (navigator.mediaSession) { navigator.mediaSession.metadata = new MediaMetadata({ title: d.title, artist: d.artist || '', album: d.album || '', artwork: d.thumb ? [{ src: '/img?k=poster&p=' + encodeURIComponent(d.thumb) }] : [] }); navigator.mediaSession.setActionHandler('nexttrack', () => go(i + 1)); navigator.mediaSession.setActionHandler('previoustrack', () => go(i - 1)); }
  }
  async function go(n, at) {
    if (n < 0 || n >= queue.length) return stopSound();
    if (ready && ready.i === n && at == null) return swap(0);
    report('stopped'); info = null; ready = null; spare.removeAttribute('src'); i = n; session = newSession(); const my = ++no;
    try {
      const d = await api('listen/' + queue[i].key, { session, quality: prefs().musicQuality || '' });
      if (dead || my !== no) return;
      shown(d);
      const from = at != null ? at : !fresh && d.audiobook ? d.offset / 1000 : 0; fresh = false;
      audio.onloadedmetadata = () => { if (from) audio.currentTime = from; audio.playbackRate = d.audiobook ? +speed.value : 1; };
      audio.volume = level(); audio.src = d.url; await audio.play();
    } catch (e) { if (!dead && my === no && e.name !== 'AbortError') toast(e.name === 'NotSupportedError' ? 'This file couldn’t be played.' : e.message); }
  }
  // prepare gets the next song loaded shortly before this one ends.
  async function prepare() {
    const n = i + 1, my = no; if (ready || n >= queue.length || !info || info.audiobook || fadeFor() < 0) return;
    ready = { i: n, d: null, session: newSession() };
    const mine = ready;
    try { const d = await api('listen/' + queue[n].key, { session: mine.session, quality: prefs().musicQuality || '' }); if (dead || my !== no || ready !== mine) return; mine.d = d; spare.src = d.url; spare.load(); }
    catch (e) { if (ready === mine) ready = null; }
  }
  // swap starts the song that is ready, fading across over secs seconds (0 = straight on).
  function swap(secs) {
    const r = ready; if (!r || !r.d) { ready = null; return go(i + 1, 0); }
    const old = audio, next = spare; ready = null;
    report('stopped'); no++;
    i = r.i; session = r.session; audio = next; spare = old; wire(audio); unwire(old);
    shown(r.d); const to = level(); audio.playbackRate = 1; audio.volume = secs > 0 ? 0 : to;
    audio.play().then(() => {
      if (!(secs > 0)) { old.pause(); old.removeAttribute('src'); return; }
      fading = true; const v0 = old.volume, t0 = Date.now(), t = setInterval(() => {
        const k = Math.min(1, (Date.now() - t0) / (secs * 1000)); if (audio === next && !audio.fading) audio.volume = to * k; old.volume = v0 * (1 - k);
        if (k >= 1 || dead || audio !== next) { clearInterval(t); fading = false; old.pause(); old.removeAttribute('src'); old.volume = 1; }
      }, 50);
    }).catch(() => { // the browser wants a click before a second player may sound: carry on with the first
      old.pause(); audio = old; spare = next; wire(audio); unwire(next); next.removeAttribute('src');
      audio.volume = to; audio.src = r.d.url; audio.play().catch(() => { });
    });
  }
  let drag = false;
  seek.oninput = () => drag = true; seek.onchange = () => { drag = false; audio.currentTime = +seek.value; };
  const unwire = a => { a.ontimeupdate = a.onplay = a.onpause = a.onended = a.onloadedmetadata = null; };
  const wire = a => {
    a.ontimeupdate = () => {
      if (!drag) seek.value = a.currentTime; time.textContent = clock(a.currentTime) + ' / ' + clock(info ? info.duration / 1000 : 0);
      lyr.tick(a.currentTime);
      const left = isFinite(a.duration) ? a.duration - a.currentTime : 1e9, f = fadeFor();
      if (left < Math.max(20, f + 12)) prepare();
      if (f > 0 && left <= f && ready && ready.d && !fading && !sleep.end && !a.fading && spare.readyState >= 3) swap(f);
    };
    a.onplay = () => { toggle.textContent = 'Pause'; report('playing'); }; a.onpause = () => { toggle.textContent = 'Play'; if (!dead && a === audio) report('paused'); };
    a.onended = () => { if (sleep.end) { sleepOff(); return stopSound(); } go(i + 1); };
  };
  wire(audio);
  const beat = setInterval(() => { if (!audio.paused) report('playing'); }, 10000);
  const gone = () => info && navigator.sendBeacon('/api/progress', new Blob([JSON.stringify(body('stopped'))], { type: 'application/json' }));
  addEventListener('pagehide', gone);
  const mine = { get media() { return audio; }, left: () => info ? info.duration / 1000 - audio.currentTime : 1e9, stop: stopSound, sound: true, now: () => audio.currentTime, goTo: t => { audio.currentTime = Math.max(0, t); }, next: () => go(i + 1) };
  playing = mine;
  sound = { end() { if (playing === mine) playing = null; report('stopped'); dead = true; clearInterval(beat); removeEventListener('pagehide', gone); for (const a of [audio, spare]) { unwire(a); a.pause(); a.removeAttribute('src'); } lyr.close(); bar.remove(); document.body.classList.remove('listening'); } };
  go(i);
}

// ---- Edit: words, pictures and the match, on Plex (the owner only) ----
const editBtn = c => me.owner && /^\d+$/.test(c.key) && ['movie', 'show', 'season', 'episode', 'artist', 'album', 'track'].includes(c.type) && h('button', { onclick: tryIt(() => editTitle(c)) }, 'Edit…');
async function editTitle(c) {
  const info = await api('meta/' + c.key), body = h('div'), tabs = h('div', { className: 'bar', role: 'group', 'aria-label': 'What to change' });
  let changed = false;
  const done = msg => { changed = true; toast(msg); };
  const kinds = info.pictures || ['poster', ...(info.art ? ['art'] : [])];
  const parts = [['words', 'Details'], info.tags && info.tags.length && ['tags', 'Tags & people'], ['poster', 'Poster'], kinds.includes('art') && ['art', 'Background'], kinds.includes('logo') && ['logo', 'Logo'], info.canMatch && ['match', 'Fix match'], ['tools', 'Files & tools']].filter(Boolean);
  const show = on => { tabs.replaceChildren(...parts.map(([id, t]) => h('button', { 'aria-pressed': String(id === on), className: id === on ? 'main-btn' : '', onclick: () => show(id) }, t))); ({ words, tags, poster: () => pictures('poster'), art: () => pictures('art'), logo: () => pictures('logo'), match, tools })[on](); };
  const reread = async () => Object.assign(info, await api('meta/' + c.key));
  // A tag list: names to take away, a box to add more; the cast has the part each played.
  const tags = () => {
    body.replaceChildren(h('p', { className: 'dim' }, 'Saving a list locks it, so Plex keeps it when it refreshes. Unlock to let Plex fill it in again.'), ...info.tags.map(l => {
      const have = l.tags.map(t => ({ ...t })), box = h('div', { className: 'tag-edit' });
      const add = h('input', { placeholder: l.roles ? 'Add a name' : 'Add', maxlength: 200, 'aria-label': 'Add to ' + l.label });
      const role = l.roles && h('input', { placeholder: 'Part played', maxlength: 200, 'aria-label': 'Part played' });
      const draw = () => box.replaceChildren(...have.map((t, i) => h('span', { className: 'chip' }, t.tag, l.roles && t.role && h('small', { className: 'dim' }, ' as ' + t.role), h('button', { className: 'link', 'aria-label': 'Take away ' + t.tag, onclick: () => { have.splice(i, 1); draw(); } }, '×'))), !have.length ? h('span', { className: 'dim' }, 'None') : '');
      const put = () => { const v = add.value.trim(); if (!v) return; if (!have.some(t => t.tag.toLowerCase() === v.toLowerCase())) have.push({ tag: v, role: role ? role.value.trim() : '' }); add.value = ''; if (role) role.value = ''; draw(); add.focus(); };
      add.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); put(); } });
      draw();
      return h('section', { className: 'meta-field' }, h('span', {}, h('b', {}, l.label), l.locked && [h('span', { className: 'badge', style: 'margin-left:10px' }, 'Locked'), h('button', { className: 'link', 'aria-label': 'Unlock ' + l.label, onclick: tryIt(async () => { await api('meta/' + c.key + '/tags', { field: l.id, unlock: true }); done(l.label + ' unlocked.'); await reread(); tags(); }) }, 'Unlock')]), box,
        h('div', { className: 'bar' }, add, role, h('button', { onclick: put }, 'Add'), h('button', { className: 'main-btn', onclick: tryIt(async e => { put(); e.currentTarget.disabled = true; try { await api('meta/' + c.key + '/tags', { field: l.id, tags: have }); done(l.label + ' saved to Plex.'); await reread(); tags(); } finally { e.target.disabled = false; } }) }, 'Save ' + l.label.toLowerCase())));
    }));
  };
  // Refresh, analyse, and the files, one of which can be deleted from the disk.
  const tools = () => {
    body.replaceChildren(h('div', { className: 'bar' }, h('button', { onclick: tryIt(async () => { await api('refresh/' + c.key, {}); done('Plex is fetching its details again.'); }) }, 'Refresh details'), h('span', { className: 'dim' }, 'Plex fetches this title’s details and pictures again (locked fields stay).')),
      h('div', { className: 'bar' }, h('button', { onclick: tryIt(async () => { await api('meta/' + c.key + '/analyze', {}); done('Plex is analysing the files.'); }) }, 'Analyse'), h('span', { className: 'dim' }, 'Plex looks at the files again: length, picture and sound.')),
      ...(info.files && info.files.length ? [h('h3', {}, 'Files'), ...info.files.map(f => h('div', { className: 'plan' }, h('span', { style: 'overflow-wrap:anywhere' }, f.name || 'File', h('small', { className: 'dim', style: 'display:block' }, [f.resolution && f.resolution + (/^\d+$/.test(f.resolution) ? 'p' : ''), f.container && f.container.toUpperCase(), f.size && (f.size / 1e9).toFixed(2) + ' GB'].filter(Boolean).join(' · '))),
        h('button', { className: 'danger', onclick: tryIt(async e => {
          const what = (f.name || 'this file');
          if (prompt('Delete ' + what + ' from the disk? This can’t be undone, and Plex can only do it when “Allow media deletion” is on in its settings.\n\nType DELETE to go ahead.') !== 'DELETE') return;
          e.currentTarget.disabled = true; await api('meta/' + c.key + '/deletefile', { media: f.id }); done('Deleted.'); await reread(); tools();
        }) }, 'Delete file')))] : []));
  };
  const words = (f = info.fields) => {
    const inputs = {};
    const save = h('button', { className: 'main-btn', onclick: tryIt(async e => {
      const values = {}; for (const x of f) if (inputs[x.id].value !== x.value) values[x.id] = inputs[x.id].value;
      if (!Object.keys(values).length) return toast('Nothing was changed.');
      e.currentTarget.disabled = true;
      try { await api('meta/' + c.key, { values }); done('Saved to Plex.'); info.fields = (await api('meta/' + c.key)).fields; words(); } finally { e.target.disabled = false; }
    }) }, 'Save');
    body.replaceChildren(h('p', { className: 'dim' }, 'What you change here is locked, so Plex keeps it when it refreshes. Unlock a field to let Plex fill it in again.'), ...f.map(x => {
      const el = inputs[x.id] = field(x.label, x.long ? h('textarea', { rows: 6 }) : x.id === 'originallyAvailableAt' ? h('input', { type: 'date' }) : h('input', { maxlength: x.id === 'year' ? 4 : 1000, inputmode: x.id === 'year' ? 'numeric' : null }));
      el.value = x.value;
      return h('div', { className: 'meta-field' }, h('span', {}, x.label, x.locked && [h('span', { className: 'badge', style: 'margin-left:10px' }, 'Locked'), h('button', { className: 'link', 'aria-label': 'Unlock ' + x.label, onclick: tryIt(async () => { await api('meta/' + c.key, { unlock: x.id }); done(x.label + ' unlocked. Plex fills it in at its next refresh.'); info.fields = (await api('meta/' + c.key)).fields; words(); }) }, 'Unlock')]), el);
    }), h('div', { className: 'bar' }, save));
  };
  const pictures = async kind => {
    const name = { art: 'background', logo: 'logo' }[kind] || 'poster', grid = h('div', { className: 'pic-choices' + (kind !== 'poster' ? ' wide' : '') }, h('p', { className: 'dim' }, 'Loading…'));
    const link = h('input', { type: 'url', placeholder: 'https://…', 'aria-label': 'A picture’s web address', style: 'flex:1 1 260px' });
    const fromLink = tryIt(async e => { if (!link.value.trim()) return link.focus(); e.currentTarget.disabled = true; try { await api('meta/' + c.key + '/link?kind=' + kind, { url: link.value.trim() }); link.value = ''; done('Plex fetched it and uses it now.'); load(); } finally { e.target.disabled = false; } });
    const file = h('input', { type: 'file', accept: 'image/jpeg,image/png,image/webp,image/gif', hidden: true, onchange: tryIt(async () => {
      const f = file.files[0]; file.value = ''; if (!f) return;
      if (f.size > 15 * 1024 * 1024) throw new Error('That picture is too large. The limit is 15 MB.');
      if (!/^image\/(jpeg|png|webp|gif)$/.test(f.type)) throw new Error('Choose a picture: JPEG, PNG, WebP or GIF.');
      await beforeRisk();
      toast('Uploading…');
      const r = await fetch('/api/meta/' + c.key + '/upload?kind=' + kind, { method: 'POST', headers: { 'Content-Type': f.type }, body: f }), j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || 'Something went wrong.');
      done('Uploaded. Plex uses it now.'); load();
    }) });
    body.replaceChildren(h('div', { className: 'bar' }, h('button', { onclick: () => file.click() }, 'Upload from this device'), file, h('span', { className: 'dim' }, 'JPEG, PNG, WebP or GIF, up to 15 MB.')), h('div', { className: 'bar' }, link, h('button', { onclick: fromLink }, 'Use this link')), grid);
    const load = async () => {
      try {
        const l = await api('meta/' + c.key + '/pictures?kind=' + kind);
        grid.replaceChildren(...(l.length ? l.map(x => h('button', { className: 'pic-choice' + (x.selected ? ' on' : ''), 'aria-pressed': String(!!x.selected), 'aria-label': (x.selected ? 'In use: ' : 'Use this ' + name + ': ') + x.provider, onclick: tryIt(async e => { if (x.selected) return; e.currentTarget.disabled = true; try { await api('meta/' + c.key + '/pictures?kind=' + kind, { url: x.url }); done('The new ' + name + ' is in use.'); } finally { load(); } }) },
          h('div', { className: 'pic' }, x.provider, x.src && h('img', { src: x.src, alt: '', loading: 'lazy', referrerpolicy: 'no-referrer', onerror: retryPic })), h('small', {}, x.selected ? 'In use' : x.provider))) : [h('p', { className: 'dim' }, 'Plex has no other ' + name + 's for this title. Upload one, or fix the match.')]));
      } catch (e) { grid.replaceChildren(h('p', { className: 'bad' }, e.message)); }
    };
    load();
  };
  const match = () => {
    const title = field('Title', h('input', { value: info.title, style: 'flex:1 1 220px' })), year = field('Year', h('input', { value: info.year || '', inputmode: 'numeric', maxlength: 4, style: 'width:90px', placeholder: 'Year' })), out = h('div');
    const search = tryIt(async () => {
      out.replaceChildren(h('p', { className: 'dim' }, 'Searching…'));
      try {
        const l = await api('meta/' + c.key + '/matches?' + new URLSearchParams({ title: title.value, year: year.value }));
        out.replaceChildren(...(l.length ? l.map(x => h('div', { className: 'plan' }, h('div', { className: 'pic' }, x.src && h('img', { src: x.src, alt: '', loading: 'lazy', onerror: retryPic })), h('span', {}, h('b', {}, x.name + (x.year ? ' (' + x.year + ')' : '')), h('small', { className: 'dim', style: 'display:block' }, 'Score ' + x.score), x.summary && h('small', { className: 'dim meta-sum' }, x.summary)),
          h('button', { onclick: tryIt(async e => { e.currentTarget.disabled = true; await api('meta/' + c.key + '/match', { guid: x.guid, name: x.name, year: x.year }); done('Matched. Plex is getting the new details; the page updates in a moment.'); d.close(); }) }, 'Choose'))) : [h('p', {}, 'Nothing found. Try a shorter title, or no year.')]));
      } catch (e) { out.replaceChildren(h('p', { className: 'bad' }, e.message)); }
    });
    title.addEventListener('keydown', e => { if (e.key === 'Enter') search(); });
    body.replaceChildren(h('p', { className: 'dim' }, info.matched ? 'Wrong title, poster or description? Search for the right one and choose it.' : 'This title isn’t matched yet. Search for it and choose the right one.'), h('div', { className: 'bar' }, title, year, h('button', { className: 'main-btn', onclick: search }, 'Search')), out,
      info.matched && h('div', { className: 'bar', style: 'margin-top:24px' }, h('button', { onclick: tryIt(async () => { if (!confirm('Unmatch “' + info.title + '”? Plex forgets its details, poster and description until you match it again. Your files aren’t touched.')) return; await api('meta/' + c.key + '/unmatch', {}); done('Unmatched.'); d.close(); }) }, 'Unmatch'), h('span', { className: 'dim' }, 'Removes the match and its details.')));
    search();
  };
  const d = ask('Edit “' + c.title + '”', tabs, body);
  d.classList.add('wide');
  d.addEventListener('close', () => { if (changed && location.hash.startsWith('#/title/')) route(); });
  show('words');
}
// Several titles of one kind at once: some details, and tags added or taken away.
async function editMany(cs) {
  const own = cs.filter(c => /^\d+$/.test(c.key));
  const kinds = [...new Set(own.map(c => c.type))];
  if (!own.length || kinds.length > 1) throw new Error('Choose titles of one kind (all films, all shows…) from your own server.');
  const info = await api('meta/' + own[0].key), out = {}, adds = {}, drops = {};
  const words = info.fields.filter(x => ['year', 'contentRating', 'studio', 'originallyAvailableAt'].includes(x.id)).map(x => { const el = out[x.id] = h('input', { placeholder: 'Leave empty to keep each as it is', type: x.id === 'originallyAvailableAt' ? 'date' : 'text' }); return field(x.label, el); });
  const lists = info.tags.filter(l => !l.roles).map(l => { adds[l.id] = h('input', { placeholder: 'Names to add, separated by commas' }); drops[l.id] = h('input', { placeholder: 'Names to take away, separated by commas' }); return h('section', { className: 'meta-field' }, h('b', {}, l.label), field('Add', adds[l.id]), field('Take away', drops[l.id])); });
  const split = v => v.split(',').map(x => x.trim()).filter(Boolean);
  const d = ask('Edit ' + own.length + ' titles together', h('p', { className: 'dim' }, 'Only what you fill in changes, on every chosen title, and is locked so Plex keeps it.' + (own.length < cs.length ? ' Titles on somebody else’s server are left out.' : '')), ...words, ...lists,
    h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async e => {
      const values = {}, add = {}, remove = {};
      for (const [k, el] of Object.entries(out)) if (el.value.trim()) values[k] = el.value.trim();
      for (const k of Object.keys(adds)) { if (split(adds[k].value).length) add[k] = split(adds[k].value); if (split(drops[k].value).length) remove[k] = split(drops[k].value); }
      if (!Object.keys(values).length && !Object.keys(add).length && !Object.keys(remove).length) return toast('Nothing was changed.');
      e.currentTarget.disabled = true;
      try { const r = await api('meta/batch', { keys: own.map(c => c.key), values, add, remove }); toast(r.changed === 1 ? 'Saved to Plex.' : 'Saved to Plex for ' + r.changed + ' titles.'); d.close(); } finally { e.target.disabled = false; }
    }) }, 'Save to all ' + own.length)));
  d.classList.add('wide');
}
// ---- who has downloaded what ----
// This browser tells the server what it saved, like the apps do, and hears
// what the owner removed. A browser's file is on the computer, out of reach:
// the person is asked to delete it.
const trackState = { stopped: '', timer: 0 };
const deviceId = () => localStorage.deviceId || (localStorage.deviceId = crypto.randomUUID());
const browserName = () => { const u = navigator.userAgent, b = /Edg\//.test(u) ? 'Edge' : /Firefox\//.test(u) ? 'Firefox' : /Chrome\//.test(u) ? 'Chrome' : /Safari\//.test(u) ? 'Safari' : 'Browser', o = /iPhone/.test(u) ? 'iPhone' : /iPad/.test(u) ? 'iPad' : /Android/.test(u) ? 'Android' : /Mac/.test(u) ? 'Mac' : /Windows/.test(u) ? 'Windows' : /Linux/.test(u) ? 'Linux' : ''; return b + (o ? ' on ' + o : ''); };
async function trackNow() {
  if (!me || !me.signedIn) return;
  for (let i = 0; i < 2; i++) {
    const l = savedFiles();
    if (!l.length && !localStorage.deviceTold) return; // never downloaded here: nothing to say
    let r;
    try { r = await api('offline/sync', { device: { id: deviceId(), name: browserName(), app: 'web' }, full: true, items: l.map(x => ({ key: x.key, title: x.name, size: x.size || 0, converted: x.quality === 'smaller', status: 'done', started: Math.round(x.at / 1000) })) }); } catch { return; }
    localStorage.deviceTold = '1';
    trackState.stopped = r.allowed === false ? r.message || 'Downloads are turned off for you.' : '';
    const gone = l.filter(x => (r.remove || []).includes(x.key));
    if (!gone.length) return;
    localStorage.removedFiles = JSON.stringify([...JSON.parse(localStorage.removedFiles || '[]'), ...gone.map(x => x.name)]);
    localStorage.savedFiles = JSON.stringify(l.filter(x => !gone.includes(x)));
  }
}
const trackSoon = () => { clearTimeout(trackState.timer); trackState.timer = setTimeout(trackNow, 1500); };
setInterval(trackNow, 15 * 60 * 1000);
addEventListener('visibilitychange', () => { if (!document.hidden) trackSoon(); });
const trackTabs = on => h('div', { className: 'bar' }, h('a', { className: 'btn' + (on ? '' : ' main-btn'), href: '#/downloads' }, 'This browser'), h('a', { className: 'btn' + (on ? ' main-btn' : ''), href: '#/downloads/all' }, me.owner ? 'Everyone’s, on every device' : 'On all my devices'));
const gb = n => !n ? '' : n >= 1e9 ? (n / 1e9).toFixed(1) + ' GB' : Math.max(1, Math.round(n / 1e6)) + ' MB';
// The page: totals, people, devices and every download, with search and
// filters, and Remove for one, a person, a device or everything.
async function tracked() {
  const f = { q: '', person: '', device: '', status: '', removed: '' }, body = h('div');
  const appName = { android: 'Android app', mac: 'Mac app', web: 'Browser' };
  let timer = 0, turn = 0;
  const act = (what, pick, sure, btn) => tryIt(async () => { if (sure && !confirm(sure)) return; const r = await api('offline/' + what, pick); toast(r.message || 'Done.'); load(); });
  const load = async () => {
    const my = ++turn, p = new URLSearchParams(Object.entries(f).filter(x => x[1]));
    let d;
    try { d = await api('offline' + (p.size ? '?' + p : '')); } catch (e) { if (my === turn) body.replaceChildren(h('p', { className: 'bad' }, e.message)); return; }
    if (my !== turn) return;
    if (!d.connected) { body.replaceChildren(h('p', { className: 'dim' }, 'Keeping track of downloads needs BackTrackarr. ' + (me.owner ? 'Connect it under Connections.' : 'The owner hasn’t connected it yet.'))); return; }
    const ev = d.everyone, t = d.total, whose = ev ? 'everyone’s' : 'your';
    const state = x => x.status === 'removed' ? ['Removed', ''] : x.removing ? ['Waiting for the device', ' warn'] : x.status === 'done' ? [x.app === 'web' ? 'Saved' : 'Downloaded', ''] : x.status === 'failed' ? ['Failed', ' warn'] : ['Downloading', ''];
    const person = g => h('div', { className: 'notice' }, h('div', {}, h('b', {}, g.name + (g.owner ? ' (owner)' : '')), h('div', { className: 'dim' }, [plural(g.files, 'download'), gb(g.bytes), plural(g.devices, 'device'), g.removing && g.removing + ' waiting to be removed', g.allowed === false && 'downloads turned off'].filter(Boolean).join(' · ')),
      h('div', { className: 'bar' }, h('button', { onclick: () => { f.person = f.person === g.id ? '' : g.id; f.device = ''; load(); } }, f.person === g.id ? 'Show everyone' : 'Show only theirs'),
        h('button', { onclick: act('remove', { person: g.id }, 'Remove everything ' + g.name + ' has downloaded, on all their devices? ' + plural(g.files, 'download') + (g.bytes ? ', ' + gb(g.bytes) : '') + '. Each device deletes its files the next time it checks in. Nothing is removed from Plex.') }, 'Remove all of theirs'),
        d.can_stop && !g.owner && (g.allowed === false ? h('button', { onclick: act('stop', { person: g.id, stop: false }) }, 'Let them download again') : h('button', { onclick: act('stop', { person: g.id, stop: true }, 'Stop ' + g.name + ' downloading? They can still watch. What they have already stays until you remove it.') }, 'Stop them downloading')))));
    const device = g => h('div', { className: 'notice' }, h('div', {}, h('b', {}, g.name), h('div', { className: 'dim' }, [ev && g.person, appName[g.app] || g.app, plural(g.files, 'download'), gb(g.bytes), 'last checked in ' + ago(g.last_seen)].filter(Boolean).join(' · ')),
      h('div', { className: 'bar' }, h('button', { onclick: () => { f.device = f.device === g.id ? '' : g.id; f.person = ''; load(); } }, f.device === g.id ? 'Show every device' : 'Show only this device'),
        h('button', { onclick: act('remove', { device: g.id }, 'Remove everything on ' + g.name + '? ' + plural(g.files, 'download') + (g.bytes ? ', ' + gb(g.bytes) : '') + '. It deletes its files the next time it checks in. Nothing is removed from Plex.') }, 'Remove everything on it'))));
    const item = x => { const [label, warn] = state(x); return h('div', { className: 'notice' }, h('div', {}, h('b', {}, /^\d+$/.test(x.key) ? h('a', { href: '#/title/' + x.key }, x.title || 'A title') : x.title || 'A title'),
      h('div', { className: 'dim' }, [ev && x.name, x.device_name, x.converted ? 'Smaller copy' : 'Original', gb(x.size), x.status === 'removed' ? 'removed ' + ago(x.updated) : 'started ' + ago(x.started)].filter(Boolean).join(' · ')),
      x.removing && h('div', { className: 'dim' }, (x.app === 'web' ? 'A browser saved this file on their computer. They’ll be asked to delete it when they next open Frontarr there. ' : 'It’s deleted the next time ' + x.device_name + ' checks in. ') + 'Last checked in ' + ago(x.last_seen) + (x.remove_by ? ' · asked by ' + x.remove_by : '') + '.')),
      h('span', { className: 'badge' + warn }, label),
      x.status === 'removed' ? null : x.removing ? h('button', { onclick: act('keep', { id: x.id }) }, 'Keep it after all') : h('button', { onclick: act('remove', { id: x.id }, 'Remove “' + x.title + '” from ' + x.device_name + (ev ? ' (' + x.name + ')' : '') + '? The file is deleted there the next time it checks in. It stays in Plex.') }, 'Remove')); };
    const narrowed = f.q || f.person || f.device || f.status;
    body.replaceChildren(...[
      h('p', {}, t.files ? [plural(t.files, 'download'), gb(t.bytes), ev && plural(t.people, 'person', 'people'), plural(t.devices, 'device'), t.removing && t.removing + ' waiting to be removed'].filter(Boolean).join(' · ') : ev ? 'Nobody has downloaded anything yet.' : 'You haven’t downloaded anything in the apps yet.'),
      t.files > 0 && h('div', { className: 'bar' }, h('button', { className: 'danger', onclick: act('remove', { all: true }, 'Remove ALL of ' + whose + ' downloads, on every device? ' + plural(t.files, 'download') + (t.bytes ? ', ' + gb(t.bytes) : '') + '. Each device deletes its files the next time it checks in. Nothing is removed from Plex.') }, ev ? 'Remove everything, everywhere' : 'Remove all my downloads')),
      ev && d.people.length > 0 && h('section', { className: 'set' }, h('h2', {}, 'People'), d.people.map(person)),
      d.devices.length > 0 && h('section', { className: 'set' }, h('h2', {}, 'Devices'), d.devices.map(device)),
      h('section', { className: 'set' }, h('h2', {}, 'Downloads' + (narrowed ? ' (' + d.items.length + ' shown)' : '')),
        d.items.length ? d.items.map(item) : h('p', { className: 'dim' }, narrowed ? 'Nothing matches.' : 'Nothing here.')),
      h('p', { className: 'dim' }, 'Titles in hidden libraries never show here. A phone or Mac hears about a removal about every 15 minutes, even with Frontarr closed. A browser hears when Frontarr is next opened there.')].filter(Boolean));
    // The pick lists follow who and what there is.
    fill(personPick, [['', 'Everyone'], ...d.people.map(g => [g.id, g.name])], f.person); fill(devicePick, [['', 'Every device'], ...d.devices.map(g => [g.id, g.name + (ev && g.person ? ' (' + g.person + ')' : '')])], f.device);
    personPick.hidden = !ev;
  };
  const fill = (sel, opts, v) => sel.replaceChildren(...opts.map(([val, text]) => h('option', { value: val, selected: val === v }, text)));
  const pick = (label, key, opts) => { const el = pickList(label, opts, '', e => { f[key] = e.target.value; load(); }); return el; };
  const personBox = pick('Person', 'person', [['', 'Everyone']]), deviceBox = pick('Device', 'device', [['', 'Every device']]);
  const personPick = personBox, devicePick = deviceBox; // pickList gives the <select> itself
  const search = h('input', { type: 'search', placeholder: 'Search titles, people, devices', 'aria-label': 'Search titles, people, devices', style: 'min-width:240px', oninput: e => { clearTimeout(timer); timer = setTimeout(() => { f.q = e.target.value.trim(); load(); }, 250); } });
  const bar = h('div', { className: 'bar' }, search, personBox, deviceBox,
    pick('Status', 'status', [['', 'Any status'], ['done', 'Downloaded'], ['downloading', 'Downloading'], ['failed', 'Failed'], ['removing', 'Waiting for the device'], ['removed', 'Removed']]),
    h('label', { className: 'tick' }, h('input', { type: 'checkbox', onchange: e => { f.removed = e.target.checked ? '1' : ''; load(); } }), h('span', {}, 'Show removed too')));
  load();
  return [h('h1', {}, me.owner ? 'Who has downloaded what' : 'Downloads'), trackTabs('all'), bar, body];
}
// Saving a film or episode to this computer: the original as it is, or a smaller copy Plex makes.
const savedFiles = () => { try { return JSON.parse(localStorage.savedFiles || '[]'); } catch { return []; } };
async function saveFile(c) {
  const quality = localStorage.downloadQuality || 'original', any = ['mkv', 'mp4', 'm4v', 'mov', 'avi', 'ts', 'mpegts', 'm2ts', 'webm', 'wmv', 'asf', 'flv', 'ogg'];
  const r = await api('download/' + c.key, { session: crypto.randomUUID(), quality: quality === 'smaller' ? '' : 'original', smaller: quality === 'smaller', containers: any, video: ['h264', 'hevc', 'mpeg4', 'vp9', 'av1', 'mpeg2video', 'vc1', 'vp8', 'msmpeg4v3'], audio: ['aac', 'mp3', 'ac3', 'eac3', 'dts', 'truehd', 'flac', 'opus', 'vorbis', 'pcm', 'alac', 'mp2'], subtitles: true });
  const name = (c.show ? c.show + ' - ' + epNo(c) + ' - ' : '') + c.title + (c.year && !c.show ? ' (' + c.year + ')' : '');
  const kind = r.converted ? 'mkv' : ((r.url.split('?')[0].match(/\.([a-z0-9]{2,4})$/i) || [])[1] || 'mkv');
  const a = h('a', { href: r.url + (r.url.includes('?') ? '&' : '?') + 'save=' + encodeURIComponent(name + '.' + kind), download: '' });
  document.body.append(a); a.click(); a.remove();
  localStorage.savedFiles = JSON.stringify([{ key: c.key, name, title: c.title, show: c.show, year: c.year, type: c.type, season: c.season, episode: c.episode, quality, size: r.size || 0, at: Date.now() }, ...savedFiles().filter(x => x.key !== c.key)].slice(0, 200));
  toast(r.converted ? 'Plex is making a smaller copy; your browser saves it as it comes.' : 'Your browser is saving the original file.');
  trackSoon();
}
function fileInfo(c, d) {
  const lang = pickList('Language', [['en', 'English'], ['es', 'Spanish'], ['fr', 'French'], ['de', 'German'], ['it', 'Italian'], ['pt', 'Portuguese'], ['nl', 'Dutch'], ['ja', 'Japanese'], ['ko', 'Korean'], ['zh', 'Chinese'], ['he', 'Hebrew'], ['ar', 'Arabic'], ['ru', 'Russian'], ['pl', 'Polish'], ['sv', 'Swedish']], 'en'), out = h('div');
  ask('Files of ' + c.title, ...d.files.map(f => h('section', {}, h('h3', {}, f.title), h('p', { className: 'dim' }, [f.width && f.width + ' × ' + f.height, f.frameRate, f.size && (f.size / 1e9).toFixed(1) + ' GB'].filter(Boolean).join(' · ')), h('ul', {}, f.streams.map(x => h('li', {}, x.kind + ': ' + x.title))))),
    ['movie', 'episode'].includes(c.type) && h('section', {}, h('h3', {}, 'Find subtitles'), h('p', { className: 'dim' }, 'Plex searches online and adds the one you choose to this title.'), h('div', { className: 'bar' }, lang, h('button', { onclick: tryIt(async () => { out.replaceChildren(h('p', { className: 'dim' }, 'Searching…')); try { const l = await api('subtitles/' + c.key + '?lang=' + lang.value); out.replaceChildren(...(l.length ? l.map(x => h('div', { className: 'plan' }, h('span', { className: 'dim' }, x.provider || ''), h('span', { style: 'overflow-wrap:anywhere' }, x.title, x.file && h('small', { className: 'dim', style: 'display:block' }, x.file)), h('button', { onclick: tryIt(async e => { e.currentTarget.disabled = true; await api('subtitles/' + c.key, { key: x.key }); toast('Plex is adding it. It shows up in the player in a moment.'); }) }, 'Add'))) : [h('p', {}, 'None found in that language.')])); } catch (e) { out.replaceChildren(h('p', { className: 'bad' }, e.message)); } }) }, 'Search')), out));
}
// Back up and restore Frontarr's own settings and lists, for everyone here
// (owner). No tokens or keys go in the file. Restoring shows what changes
// first, and can be undone.
function backupBox() {
  const undo = h('div', { className: 'bar' });
  const showUndo = () => api('backup/undo').then(d => undo.replaceChildren(...(d.at ? [h('span', { className: 'dim' }, 'Last restore: ' + ago(d.at) + '.'), h('button', { onclick: tryIt(async () => { if (!confirm('Put everything back as it was before the last restore?')) return; await api('backup/undo', {}); toast('Undone. Everything is as it was before the restore.'); location.reload(); }) }, 'Undo the last restore')] : []))).catch(() => { });
  showUndo();
  const save = tryIt(async () => {
    await beforeRisk();
    const r = await fetch('/api/backup', { credentials: 'same-origin' }); if (!r.ok) throw new Error('The backup couldn’t be made.');
    const a = h('a', { href: URL.createObjectURL(await r.blob()), download: 'frontarr-backup-' + new Date().toISOString().slice(0, 10) + '.json' }); a.click(); URL.revokeObjectURL(a.href);
  });
  const load = tryIt(async e => {
    let file; try { file = JSON.parse(await e.target.files[0].text()); } catch { } e.target.value = '';
    if (!file || typeof file !== 'object' || !file.frontarr_backup) throw new Error('That isn’t a Frontarr backup. Choose a file made with “Save a backup”.');
    const d = await api('backup/check', { file });
    const made = file.made ? new Date(file.made * 1000).toLocaleString() : '';
    const note = h('p', { className: 'dim' }, 'From ' + (file.server || 'Frontarr') + (made ? ', ' + made : '') + '. Lists you have here that the file doesn’t are kept. You can undo this afterwards.');
    const skipped = d.skipped.length ? [h('h3', {}, 'Skipped'), h('ul', {}, d.skipped.map(x => h('li', { className: 'dim' }, x)))] : [];
    if (!d.changes.length) return ask('Restore a backup', note, h('p', {}, 'Nothing would change: this server already matches the file.'), ...skipped);
    const go = h('button', { className: 'main-btn', onclick: tryIt(async () => { go.disabled = true; const r = await api('backup/restore', { file }); dlg.close(); toast('Restored ' + plural(r.changes.length, 'change') + '.'); showUndo(); setTimeout(() => location.reload(), 1200); }) }, 'Restore');
    const dlg = ask('Restore a backup', note, h('h3', {}, 'What changes'), h('ul', {}, d.changes.map(x => h('li', {}, x))), ...skipped, h('div', { className: 'bar' }, go));
  });
  return h('section', { className: 'set' }, h('h2', {}, 'Back up Frontarr'),
    h('p', { className: 'dim' }, 'Everyone’s settings and Home rows, bedtimes, the time zone and the lists people made here, in one file. No passwords, tokens, keys or addresses go in it.'),
    h('div', { className: 'bar' }, h('button', { onclick: save }, 'Save a backup'), h('label', { className: 'btn' }, 'Restore from a backup…', h('input', { type: 'file', accept: '.json,application/json', className: 'sr', onchange: load }))), undo);
}
// ---- sleep timer, "Still watching?" and bedtime ----
// One sleep timer for film and music: minutes, or the end of what's on. At
// the end the sound fades for ten seconds, then it pauses, so nothing else
// starts by itself.
const sleep = { at: 0, end: false, pick: '' };
// What is playing now: { media, left() seconds to the end, stop() }.
let playing = null;
const sleepPick = what => h('span', { className: 'sleep' }, pickList('Sleep timer', [['', 'Sleep timer: off'], ['15', 'Sleep in 15 min'], ['30', 'Sleep in 30 min'], ['45', 'Sleep in 45 min'], ['60', 'Sleep in 1 hour'], ['90', 'Sleep in 1½ hours'], ['end', 'Sleep at the end of this ' + what]], sleep.pick,
  e => { const v = e.target.value; sleep.pick = v; sleep.end = v === 'end'; sleep.at = +v ? Date.now() + v * 60000 : 0; sleepShow(); toast(v ? 'Sleep timer set.' : 'Sleep timer off.'); }), h('span', { className: 'sleep-left time', 'aria-live': 'off' }));
function sleepShow() {
  const t = sleep.at ? clock((sleep.at - Date.now()) / 1000) + ' left' : sleep.end ? 'At the end' : '';
  document.querySelectorAll('.sleep-left').forEach(e => e.textContent = t);
  document.querySelectorAll('.sleep select').forEach(e => e.value = sleep.pick);
}
const sleepOff = () => { sleep.at = 0; sleep.end = false; sleep.pick = ''; sleepShow(); };
// fade turns the sound down over ten seconds, then pauses.
function fade(media, then) {
  if (media.fading) return; media.fading = true;
  const v = media.volume; let k = 0;
  const t = setInterval(() => { k++; media.volume = Math.max(0, v * (1 - k / 40)); if (k >= 40 || !media.isConnected && media.tagName === 'VIDEO') { clearInterval(t); media.pause(); media.volume = v; media.fading = false; if (then) then(); } }, 250);
}
// Bedtime: when it starts, as a time on this device's clock (the server says
// how many seconds away it is, in its own time zone).
const bed = { at: 0, warned: false };
function bedFrom(secs) {
  if (secs == null) { bed.at = 0; return; }
  const at = Date.now() + secs * 1000;
  if (Math.abs(at - bed.at) > 5000) { bed.at = at; bed.warned = false; }
}
setInterval(() => {
  const now = Date.now(), p = playing && playing.media && !playing.media.paused && !playing.media.fading ? playing : null;
  if (sleep.at || sleep.end) sleepShow();
  if (sleep.at && now >= sleep.at) { sleepOff(); if (p) fade(p.media, () => toast('The sleep timer stopped this.', 8000)); }
  else if (sleep.end && p && p.left() <= 10) { sleepOff(); fade(p.media, () => toast('The sleep timer stopped this.', 8000)); }
  if (bed.at && playing) {
    if (now >= bed.at) { bed.at = 0; const q = playing, night = () => { q.stop(); toast('It’s bedtime now. Good night!', 15000); }; if (q.media.fading || q.media.paused) night(); else fade(q.media, night); }
    else if (now >= bed.at - 300000 && !bed.warned) { bed.warned = true; toast('Bedtime in ' + Math.max(1, Math.round((bed.at - now) / 60000)) + ' minutes.', 15000); }
  }
}, 1000);
// "Still watching?": how many play by themselves in a row with nobody
// touching a key, the mouse or the screen.
let autoRun = 0, mouseAt = '';
for (const t of ['keydown', 'pointerdown', 'touchstart', 'wheel']) addEventListener(t, () => autoRun = 0, { capture: true, passive: true });
addEventListener('mousemove', e => { const at = Math.round(e.screenX / 20) + ',' + Math.round(e.screenY / 20); if (mouseAt && at !== mouseAt) autoRun = 0; mouseAt = at; }, { capture: true, passive: true });
const stillAfter = () => { const v = prefs().stillWatching; return v === 'off' ? 0 : +v || 3; };
// from: the playlist or collection it was started from, so what comes next
// is worked out there. queue: Play all and Shuffle, which keep the list as it is.
async function play(key, offsetMs, live, queue, from) {
  stopSound();
  const session = crypto.randomUUID ? crypto.randomUUID() : [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('');
  const back = document.activeElement;
  const video = h('video', { playsinline: true, autoplay: true });
  const msg = h('div', { className: 'msg' }, 'Starting…'), seek = field('Position', h('input', { type: 'range', min: 0, max: 1, value: 0, step: 1 })), time = h('span', { className: 'time' }), heading = h('b'), tools = h('span', { className: 'bar', style: 'margin:0' });
  const toggle = h('button', { onclick: () => video.paused ? video.play() : video.pause() }, 'Pause'), skip = h('button', { className: 'skip main-btn', hidden: true });
  const subs = subLayer(), chain = soundChain(video), scrub = scrubPictures(seek, '', () => total());
  const el = h('div', { className: 'player', role: 'dialog', 'aria-label': 'Player' }, video, subs.el, msg, skip, h('div', { className: 'ui' }, heading, h('div', { className: 'seekwrap' }, scrub.el, seek), h('div', { className: 'bar' }, toggle, h('button', { onclick: () => jump(-10) }, '−10 s'), h('button', { onclick: () => jump(30) }, '+30 s'), time, tools, h('button', { onclick: () => document.fullscreenElement ? document.exitFullscreen() : el.requestFullscreen && el.requestFullscreen() }, 'Full screen'), h('button', { onclick: () => close() }, 'Close'))));
  document.body.append(el); document.body.style.overflow = 'hidden'; toggle.focus();
  let info, version = 0, base = 0, quality = prefs().quality || '', closed = false, loadNo = 0, dragging = false;
  let channel = '';
  const total = () => info ? info.duration / 1000 : 0, now = () => base + (video.currentTime || 0);
  const report = state => info && api('progress', { key, live: channel, session, state, time: Math.round(now() * 1000), duration: info.duration }).catch(() => { });
  async function load(at) {
    const my = ++loadNo;
    msg.textContent = 'Starting…';
    try {
      if (live) { const r = await api('tune', { dvr: live.dvr, channel: live.channel, session, quality, live: channel }); channel = r.live; bedFrom(r.bedtimeIn); info = { url: r.url, title: live.title, duration: 0, audio: [], subtitles: [] }; seek.hidden = true; at = 0; }
      else info = await api('play/' + key, { quality, version, offset: Math.floor(at), session, from: from || 0, text: true });
      if (!live) bedFrom(info.bedtimeIn);
      if (queue) info.next = queue.list[queue.i + 1];
    } catch (e) { msg.textContent = e.message; return; }
    if (closed || my !== loadNo) return;
    if (!info.direct && !video.canPlayType('application/vnd.apple.mpegurl')) { msg.textContent = 'This browser can’t play Plex’s converted video. Use Safari or an up-to-date Chrome or Edge.'; return; }
    heading.textContent = (info.show ? info.show + ' · ' + epNo(info) + ' · ' : '') + info.title;
    seek.max = Math.floor(total());
    // Subtitles that come as words are drawn here, so they can be styled and shifted.
    subs.set([]); scrub.set(live ? '' : info.previews); chain.apply();
    if (info.text) api('text/' + key + '/' + info.text.id).then(d => { if (!closed && my === loadNo) subs.set(parseSubs(d.text, d.codec)); }).catch(e => toast('The subtitles couldn’t be read: ' + e.message));
    base = 0;
    video.onloadedmetadata = () => {
      // Plex may list the whole film, or only what's left of it.
      if (!info.direct && at > 60 && isFinite(video.duration) && video.duration < total() - at + 60) base = at; else if (at) video.currentTime = at;
      msg.textContent = '';
    };
    video.src = info.url;
    video.play().catch(e => { toggle.textContent = 'Play'; if (e.name === 'NotAllowedError') msg.textContent = ''; });
    const track = (label, list, name, none) => list.length > (none ? 0 : 1) && pickList(label, [...(none ? [['0', none]] : []), ...list.map(t => [String(t.id), t.title || label])], String((list.find(t => t.selected) || { id: 0 }).id), tryIt(async e => { const t = now(); await api('tracks', { key, part: info.part, [name]: +e.target.value }); await load(t); }));
    tools.replaceChildren(...[track('Sound', info.audio, 'audio'), track('Subtitles', info.subtitles, 'subtitles', 'No subtitles'), !live && pickList('Speed', [['0.5', '0.5×'], ['0.75', '0.75×'], ['1', 'Normal speed'], ['1.25', '1.25×'], ['1.5', '1.5×'], ['2', '2×'], ['3', '3×']], String(video.playbackRate), e => { video.defaultPlaybackRate = video.playbackRate = +e.target.value; }), pickList('Quality', [['', 'Best quality'], ['1080', '1080p, 8 Mbps'], ['720', '720p, 4 Mbps'], ['480', '480p, 1.5 Mbps']], quality, e => { quality = e.target.value; load(now()); }),
      !live && info.versions.length > 1 && pickList('Version', info.versions.map(v => [String(v.id), v.title]), String(version), e => { version = +e.target.value; load(now()); }), !live && info.chapters.length > 1 && pickList('Chapters', [['', 'Chapters'], ...info.chapters.map(c => [String(c.start / 1000), clock(c.start / 1000) + ' ' + c.title])], '', e => { if (e.target.value) goTo(+e.target.value); e.target.value = ''; }),
      pickList('Picture size', [['', 'Whole picture'], ['cover', 'Fill the screen'], ['1.1', 'Zoom 110%'], ['1.25', 'Zoom 125%'], ['1.5', 'Zoom 150%']], prefs().zoom || '', e => { keep({ zoom: e.target.value }); zoom(); }), sleepPick(live ? 'show' : info.show ? 'episode' : 'film'), !live && h('button', { onclick: () => playerOptions({ subs, sound: chain, text: !!info.text, burnt: !info.text && info.subtitles.some(t => t.selected) }) }, 'Options'), document.pictureInPictureEnabled && h('button', { onclick: tryIt(() => document.pictureInPictureElement ? document.exitPictureInPicture() : video.requestPictureInPicture()) }, 'Small window'), info.next && h('button', { onclick: () => close(info.next) }, 'Next')].filter(Boolean));
  }
  const subTick = setInterval(() => { if (closed) { clearInterval(subTick); chain.end(); } else { subs.tick(now()); el.style.setProperty('--uih', el.classList.contains('idle') ? '0px' : el.querySelector('.ui').offsetHeight + 'px'); } }, 100);
  const zoom = () => { const z = prefs().zoom || ''; video.style.objectFit = z === 'cover' ? 'cover' : ''; video.style.transform = +z ? 'scale(' + z + ')' : ''; }; zoom();
  const jump = s => goTo(now() + s);
  function goTo(t) { if (live) { const r = video.seekable; if (r.length) video.currentTime = Math.max(r.start(0), Math.min(r.end(r.length - 1) - 3, t)); return; }
    t = Math.max(0, Math.min(total() - 1, t)); if (t < base) load(t); else video.currentTime = t - base; wake(); if (playing && playing.media === video && playing.onJump) playing.onJump(t); }
  seek.oninput = () => { dragging = true; time.textContent = clock(+seek.value) + ' / ' + clock(total()); };
  seek.onchange = () => { dragging = false; goTo(+seek.value); };
  video.ontimeupdate = () => {
    if (!info) return;
    if (live) time.textContent = 'Live'; else if (!dragging) { seek.value = now(); time.textContent = clock(now()) + ' / ' + clock(total()); }
    const m = (info.markers || []).find(m => ['intro', 'credits'].includes(m.type) && now() * 1000 >= m.startTimeOffset && now() * 1000 < m.endTimeOffset - 1000);
    skip.hidden = !m;
    if (m) { skip.textContent = m.type === 'intro' ? 'Skip intro' : info.next ? 'Next episode' : 'Skip credits'; skip.onclick = () => m.type !== 'intro' && info.next ? close(info.next) : goTo(m.endTimeOffset / 1000); }
  };
  video.onplay = () => { toggle.textContent = 'Pause'; report('playing'); };
  video.onpause = () => { toggle.textContent = 'Play'; if (!closed) report('paused'); };
  video.onwaiting = () => msg.textContent = 'Loading…'; video.onplaying = () => msg.textContent = '';
  video.onerror = () => { if (!closed && video.getAttribute('src')) msg.textContent = 'This video stopped working. Try a lower quality, or close and play it again.'; };
  video.onended = () => {
    if (sleep.end) { sleepOff(); return close(); }
    if (!info.next || prefs().autoplay === false) return close();
    if (stillAfter() && ++autoRun >= stillAfter()) return still();
    // Up next, with time to say no.
    let left = 8; const go = h('button', { className: 'main-btn', onclick: () => end(info.next) }), box = h('div', { className: 'upnext', role: 'alertdialog', 'aria-label': 'Up next' }, h('b', {}, 'Up next'), h('div', {}, rowName(info.next)), h('div', { className: 'bar' }, go, h('button', { onclick: () => end() }, 'Stop here')));
    const say = () => go.textContent = 'Play now (' + left + ')', tick = setInterval(() => { if (closed) return clearInterval(tick); if (--left < 1) end(info.next); else say(); }, 1000), end = n => { clearInterval(tick); box.remove(); close(n); };
    say(); el.append(box); go.focus();
  };
  // Nobody has touched anything for a while: ask before going on, and stop
  // if there's no answer in a minute.
  function still() {
    let left = 60; const count = h('small', { className: 'dim', role: 'timer' });
    const yes = h('button', { className: 'main-btn', onclick: () => { done(); autoRun = 0; close(info.next); } }, 'Keep watching');
    const box = h('div', { className: 'upnext', role: 'alertdialog', 'aria-label': 'Still watching?' }, h('b', {}, 'Still watching?'), h('div', {}, 'Next: ' + rowName(info.next)), h('div', { className: 'bar' }, yes, h('button', { onclick: () => { done(); close(); } }, 'Stop')), count);
    const say = () => count.textContent = 'Stops in ' + left + ' s if nobody answers.', tick = setInterval(() => { if (closed) return clearInterval(tick); if (--left < 1) { done(); autoRun = 0; close(); } else say(); }, 1000), done = () => { clearInterval(tick); box.remove(); };
    say(); el.append(box); yes.focus();
  }
  video.onclick = () => toggle.click();
  let idle;
  const wake = () => { el.classList.remove('idle'); clearTimeout(idle); idle = setTimeout(() => { if (!video.paused) el.classList.add('idle'); }, 3500); };
  el.onmousemove = wake; el.ontouchstart = wake;
  const keys = e => {
    const asleep = el.classList.contains('idle'); wake();
    if (e.key === 'Escape' || e.key === 'GoBack' || e.key === 'BrowserBack' || (e.key === 'Backspace' && e.target.tagName !== 'INPUT')) { e.preventDefault(); e.stopPropagation(); return close(); }
    const onBar = e.target === seek || e.target === document.body || asleep;
    if (onBar && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) { e.preventDefault(); e.stopPropagation(); jump(e.key === 'ArrowLeft' ? -10 : 30); }
    else if (e.key === ' ' && e.target.tagName !== 'BUTTON' && e.target.tagName !== 'SELECT' || e.key === 'MediaPlayPause') { e.preventDefault(); toggle.click(); }
    else if (e.target.tagName !== 'SELECT' && !e.metaKey && !e.ctrlKey && !e.altKey) { const act = { f: () => document.fullscreenElement ? document.exitFullscreen() : el.requestFullscreen(), m: () => video.muted = !video.muted, k: () => toggle.click(), j: () => jump(-10), l: () => jump(30), n: () => info && info.next && close(info.next), p: () => goTo(0) }[KEYS.standard(e.key, prefs().keys)]; if (act) { e.preventDefault(); act(); } }
  };
  addEventListener('keydown', keys, true);
  playing = { media: video, left: () => live || !info ? 1e9 : total() - now(), stop: () => close(), key: live ? '' : key, now, goTo, total, ready: () => !!info && video.readyState >= 1 && !video.seeking, next: () => info && info.next && close(info.next) };
  const beat = setInterval(() => report(video.paused ? 'paused' : 'playing'), 10000);
  const gone = () => info && navigator.sendBeacon('/api/progress', new Blob([JSON.stringify({ key, live: channel, session, state: 'stopped', time: Math.round(now() * 1000), duration: info.duration })], { type: 'application/json' }));
  addEventListener('pagehide', gone);
  const hash = () => close(); addEventListener('hashchange', hash);
  async function close(next) {
    if (closed) return; closed = true;
    if (playing && playing.media === video) playing = null;
    const last = report('stopped');
    clearInterval(beat); clearTimeout(idle); removeEventListener('keydown', keys, true); removeEventListener('pagehide', gone); removeEventListener('hashchange', hash);
    video.pause(); video.removeAttribute('src'); video.load();
    if (document.fullscreenElement && !next) document.exitFullscreen();
    el.remove(); document.body.style.overflow = '';
    if (next && next.key) return play(next.key, queue ? 0 : next.offset, null, queue && { list: queue.list, i: queue.i + 1 }, from);
    await last;
    if (back && back.isConnected) back.focus();
    route();
  }
  wake(); load((offsetMs || 0) / 1000);
}

// ---- arrow keys move between things, as on a TV remote ----
addEventListener('keydown', e => {
  const dir = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
  if (!dir || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  const at = document.activeElement, kind = at && at.tagName;
  if (kind === 'SELECT' && dir[1]) return;
  if (kind === 'INPUT' && at.type !== 'checkbox' && (dir[0] || at.type === 'number' || at.list)) return;
  const root = document.querySelector('.player') || document;
  if (e.defaultPrevented) return;
  const all = [...root.querySelectorAll('a[href],button:not(:disabled),input,select,summary')].filter(x => x !== at && x.getClientRects().length);
  if (!at || at === document.body || at === main) { const f = main.querySelector('a[href],button,input,select'); if (f && !document.querySelector('.player')) { e.preventDefault(); f.focus(); } return; }
  const a = at.getBoundingClientRect(); let best, score = Infinity;
  for (const x of all) {
    const b = x.getBoundingClientRect();
    const ahead = dir[0] ? (dir[0] > 0 ? b.left - a.right : a.left - b.right) : (dir[1] > 0 ? b.top - a.bottom : a.top - b.bottom);
    if (ahead < -8) continue;
    const side = dir[0] ? Math.max(0, b.top - a.bottom, a.top - b.bottom) : Math.abs((b.left + b.right) / 2 - (a.left + a.right) / 2);
    if (dir[0] && side > 0) continue;
    const v = Math.max(ahead, 0) * (dir[1] ? 3 : 1) + side;
    if (v < score) { score = v; best = x; }
  }
  if (best) { e.preventDefault(); best.focus({ preventScroll: true }); best.scrollIntoView({ block: 'center', inline: 'nearest' }); }
});
addEventListener('hashchange', route);
// ---- BackTrackarr's notices and requests, for whoever is signed in ----
// Kept and decided in BackTrackarr: its permissions say who sees what.
let center = {}, centerTimer = 0;
async function loadCenter() {
  try { center = await api('center'); } catch { center = {}; }
  drawTop();
  clearTimeout(centerTimer); centerTimer = setTimeout(loadCenter, 120000);
}
// A day and time, with the year when it is another one.
const when = t => { const d = new Date(t * 1000); return d.toLocaleString([], { year: d.getFullYear() === new Date().getFullYear() ? undefined : 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }); };
const kindState = { on: 'On', silent: 'Posted silently', paused: 'Paused', muted: 'Muted' };
// askFor sends a request to BackTrackarr. kind '' lets the person pick.
async function askFor(kind, title, hint, d) {
  d = d || await api('requests').catch(e => { toast(e.message); return null; });
  if (!d) return;
  const kinds = d.kinds || [], what = pickList('What', kinds.map(k => [k.key, k.label]), kind || 'title');
  const name = field('What you\u2019d like', h('input', { value: title || '', placeholder: 'Title', style: 'width:min(100%,420px)' }));
  const perm = pickList('Access to', (d.askable || []).map(p => [p.key, p.label]), '');
  const note = field('A note', h('textarea', { rows: 3, style: 'width:min(100%,420px)', placeholder: hint || 'Anything that helps' }));
  const tip = h('p', { className: 'dim' });
  const shown = () => { const k = kinds.find(x => x.key === what.value); tip.textContent = k ? k.hint : ''; const access = what.value === 'access'; perm.hidden = !access || !(d.askable || []).length; name.hidden = access; };
  what.addEventListener('change', shown); shown();
  const dlg = ask(kind ? 'Ask for this' : 'Ask for something', kind ? null : what, tip, name, perm, note, h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async () => {
    const access = what.value === 'access', body = { kind: what.value, title: access ? '' : name.value.trim(), detail: note.value.trim() };
    if (access) body.perm = perm.value;
    if (!body.title && !body.perm) { toast('Say what you\u2019d like.'); return; }
    const r = await api('requests', body);
    dlg.close(); toast(r.approved ? 'Sent, and approved automatically.' : 'Sent. The answer shows under Requests.', 6000);
    if ((location.hash || '').startsWith('#/requests')) route();
  }) }, 'Send')));
}
// The scripts after this one (abs.js, dvr.js …) are part of the page too: wait
// for all of them, or a slow first load draws the page without its menu.
if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', () => start()); else start();

// ---- BackTrackarr's pages ----
const btPaths = p => p === '/' || ['/history', '/calendar', '/year', '/show'].includes(p) || /^\/(year|title)\/[^/]+$/.test(p);
function btCls(b) { return b.cls ? ' ' + b.cls.split(' ').filter(Boolean).map(c => 'bt-' + c).join(' ') : ''; }
function btLink(href) { return '#/bt/' + encodeURIComponent(href); }
let btHere = '/';
function btHref(href) {
  // BackTrackarr's pager links are only the query ("?page=2&user=…"): they belong to the page shown.
  if (href && href.startsWith('?')) href = btHere.split('?')[0] + href;
  if (!href || !href.startsWith('/')) return null;
  const p = href.split('?')[0];
  return btPaths(p) ? btLink(href) : null;
}
function btRuns(b) {
  if (!b.runs) return [b.text || ''];
  return b.runs.map(r => {
    let el = r.href && btHref(r.href) ? h('a', { href: btHref(r.href) }, r.text) : h('span', {}, r.text);
    if (r.b) el = h('b', {}, el);
    if (r.i) el = h('i', {}, el);
    if (r.code) el = h('code', {}, el);
    if (r.cls) el.classList.add(...r.cls.split(' ').filter(Boolean).map(c => 'bt-' + c));
    return el;
  });
}
function btBlocks(list, here) {
  const out = [];
  for (const b of list || []) {
    const kids = () => btBlocks(b.children, here);
    switch (b.t) {
      case 'h': out.push(h('h' + Math.min(Math.max(b.level || 2, 1), 4), {}, b.text || '')); break;
      case 'p': out.push(h('p', { className: b.cls ? b.cls.split(' ').map(c => 'bt-' + c).join(' ') : '' }, ...btRuns(b))); break;
      case 'panel': out.push(h('section', { className: 'bt-panel' + btCls(b) }, ...kids())); break;
      case 'details': out.push(h('details', { open: !!b.open }, h('summary', {}, b.text || 'More'), ...kids())); break;
      case 'cell': out.push(...kids()); break;
      case 'table': out.push(h('div', { className: 'bt-scroll' }, h('table', { className: 'bt-table' },
        b.head && b.head.length ? h('thead', {}, h('tr', {}, ...b.head.map(x => h('th', {}, x)))) : null,
        h('tbody', {}, ...(b.rows || []).map(r => h('tr', {}, ...r.map(c => h('td', { className: c.cls ? 'bt-' + c.cls : '' }, ...btBlocks(c.children, here))))))))); break;
      case 'list': out.push(h('ul', { className: 'bt-list' + btCls(b) }, ...(b.items || []).map(it => h('li', {}, ...btBlocks(it, here))))); break;
      case 'link': { const to = btHref(b.href); out.push(to ? h('a', { href: to, className: b.style === 'ghost' || b.style === 'link' ? '' : 'btn' }, b.text || b.label || '') : h('span', {}, b.text || '')); break; }
      case 'pre': out.push(h('pre', {}, b.text || '')); break;
      case 'hr': out.push(h('hr')); break;
      case 'form': { const f = btForm(b, here); if (f) out.push(f); break; }
    }
  }
  return out.filter(Boolean);
}
// Only forms that look things up are drawn: nothing here changes BackTrackarr.
function btForm(b, here) {
  if ((b.method || 'get').toLowerCase() !== 'get') return null;
  const to = (b.action || here.split('?')[0]).split('?')[0];
  if (!btPaths(to)) return null;
  const fields = [], hasButton = (b.children || []).some(x => x.t === 'button');
  const go = form => { const q = new URLSearchParams(); for (const [k, v] of new FormData(form)) if (v !== '') q.append(k, v); location.hash = btLink(to + (q.toString() ? '?' + q : '')); };
  const walk = list => { for (const x of list || []) {
    if (x.t === 'field') {
      if (x.type === 'select') fields.push(h('label', {}, x.label ? h('span', { className: 'dim' }, x.label + ' ') : null, h('select', { name: x.name, onchange: e => { if (!hasButton) go(e.target.form); } }, ...(x.options || []).map(o => h('option', { value: o.value, selected: !!o.selected }, o.label)))));
      else if (x.type === 'checkbox') fields.push(h('label', {}, h('input', { type: 'checkbox', name: x.name, value: x.value || 'on', checked: !!x.checked }), ' ' + (x.label || '')));
      else fields.push(h('input', { type: x.type === 'hidden' ? 'hidden' : (x.type === 'search' ? 'search' : x.type === 'number' ? 'number' : x.type === 'date' ? 'date' : 'text'), name: x.name, value: x.value || '', placeholder: x.placeholder || x.label || '', 'aria-label': x.type === 'hidden' ? null : x.label || x.placeholder || null }));
    } else if (x.t === 'button') fields.push(h('button', { type: 'submit' }, x.text || 'Go'));
    else if (x.children && !['panel', 'details', 'table', 'list'].includes(x.t)) walk(x.children);
    else fields.push(...btBlocks([x], here)); // the pager's links and "Page 1 of …"
  } };
  walk(b.children);
  if (!fields.length) return null;
  return h('form', { className: 'bar', onsubmit: e => { e.preventDefault(); go(e.target); } }, ...fields);
}

// Whether what is on screen differs from what BackTrackarr holds: then it isn't saved yet, whatever the tick shows.
function autoDeleteUnsaved(held, shown) {
  const a = [...(held.users || [])].sort().join('\n'), b = [...(shown.users || [])].sort().join('\n');
  return !!shown.enabled !== !!held.enabled || a !== b || shown.wait_minutes !== held.wait_minutes ||
    ('whole_series' in shown && !!shown.whole_series !== !!held.whole_series) || ('keep_last' in shown && shown.keep_last !== held.keep_last);
}
// What to say after a save: from what BackTrackarr holds now (read back after saving), not from what was sent.
// Anything it didn't take is said in plain words. No held: it took the save, but couldn't be read back.
function autoDeleteSaid(title, sent, held, person) {
  if (!held) return 'Saved for ' + title + ', but BackTrackarr couldn’t be read back just now, so what it holds isn’t shown here. Open the page again to look.';
  const on = !!held.enabled, whole = !!held.whole_series;
  const said = whole ? (on ? 'Auto-delete on for ' + title + ', and the whole show goes when it is finished' : 'The whole show goes once ' + title + ' is finished') : on ? 'Auto-delete on for ' + title : 'Auto-delete off for ' + title;
  const notes = [];
  if (!!sent.enabled !== on) notes.push(on ? 'BackTrackarr still has it on.' : 'BackTrackarr did not turn it on.');
  if ('whole_series' in sent && !!sent.whole_series !== whole) notes.push(whole ? 'BackTrackarr still removes the whole show when it is finished.' : 'BackTrackarr did not take “the whole show”.');
  const dropped = (sent.users || []).filter(u => !(held.users || []).includes(u));
  if (dropped.length) notes.push('BackTrackarr doesn’t know ' + dropped.map(person || (x => x)).join(', ') + ', so ' + (dropped.length === 1 ? 'that person was' : 'they were') + ' left out.');
  if (sent.wait_minutes !== held.wait_minutes) notes.push('BackTrackarr holds another wait than the one sent.');
  if ('keep_last' in sent && sent.keep_last !== held.keep_last) notes.push('BackTrackarr keeps ' + held.keep_last + ' newest episodes, not the number sent.');
  return notes.length ? said + '. ' + notes.join(' ') : said;
}

// Auto-delete for one movie or show: set here, carried out by BackTrackarr. What is shown is what
// BackTrackarr holds: read when the page opens and again after each save.
function autoDeleteBox(c) {
  const box = h('section', { className: 'set', style: 'margin-top:30px' });
  const waits = [[0, 'Straight away'], [60, '1 hour'], [360, '6 hours'], [1440, '1 day'], [4320, '3 days'], [10080, '1 week'], [43200, '30 days']];
  const read = () => api('backtrackarr/autodelete?key=' + encodeURIComponent(c.key));
  // Not a silence: a rule that couldn't be read used to look like a title with no auto-delete.
  const load = () => read().then(draw).catch(e => box.replaceChildren(h('h2', {}, 'Auto-delete'), h('p', { className: 'dim' }, 'Auto-delete couldn’t be read from BackTrackarr just now.'),
    e && e.message ? h('p', { className: 'dim' }, e.message) : null, h('button', { onclick: load }, 'Try again')));
  const draw = d => {
    box.replaceChildren();
    if (d.names) moreNames = d.names;
    if (!d.rules || !d.rules.length) return box.append(h('h2', {}, 'Auto-delete'), h('p', { className: 'dim' }, c.type === 'movie' ? 'BackTrackarr doesn’t find this title in Radarr, so auto-delete can’t be set for it here.' : 'BackTrackarr doesn’t find this title in Sonarr, so auto-delete can’t be set for it here.'));
    const many = d.rules.length > 1;
    box.append(h('h2', {}, 'Auto-delete'), h('p', { className: 'dim' }, 'BackTrackarr deletes the files once everyone ticked has watched, after the wait.' + (d.on ? '' : ' Auto-delete is switched off in BackTrackarr, so nothing is deleted until it is on.')));
    for (const r of d.rules) {
      const on = h('input', { type: 'checkbox', checked: !!r.enabled });
      // Only a show has this, and only a BackTrackarr new enough to know it.
      const whole = c.type === 'show' && typeof r.whole_series === 'boolean' ? h('input', { type: 'checkbox', checked: r.whole_series }) : null;
      const keep = c.type === 'show' && typeof r.keep_last === 'number' ? h('input', { type: 'number', min: 0, max: 500, value: r.keep_last, style: 'width:5em', 'aria-label': 'Newest episodes to always keep' }) : null;
      const who = (d.people || []).map(p => h('input', { type: 'checkbox', value: p, checked: (r.users || []).includes(p) }));
      const list = waits.some(w => w[0] === r.wait_minutes) ? waits : [...waits, [r.wait_minutes, mins(r.wait_minutes * 60000)]].sort((x, y) => x[0] - y[0]);
      const wait = h('select', { 'aria-label': 'Wait after watching' }, ...list.map(([m, t]) => h('option', { value: m, selected: m === r.wait_minutes }, t)));
      const save = h('button', { onclick: tryIt(async () => {
        const users = who.filter(x => x.checked).map(x => x.value), names = users.map(person).join(', '), all = !!(whole && whole.checked);
        if ((on.checked || all) && !users.length) return toast('Tick who has to watch it first.');
        if (all && !r.whole_series && !confirm('Delete all of ' + c.title + ', and take it out of Sonarr, once ' + names + ' watched every episode and the show has ended?')) return;
        if (on.checked && !r.enabled && !confirm('Delete ' + c.title + "'s files after " + names + ' watched?')) return;
        const send = { instance: r.instance, arr_id: r.arr_id, enabled: on.checked, users, wait_minutes: +wait.value };
        if (whole) send.whole_series = all;
        if (keep) { const n = Number(keep.value); if (!Number.isInteger(n) || n < 0 || n > 500) return toast('Keep from 0 to 500 episodes.'); send.keep_last = n; }
        save.disabled = true;
        try {
          await api('backtrackarr/autodelete', send);
          // What BackTrackarr holds now is read back and shown: the ticks follow it, not what was clicked.
          const now = await read().catch(() => null);
          const held = now && (now.rules || []).find(x => x.instance === r.instance && x.arr_id === r.arr_id);
          const said = autoDeleteSaid(c.title, send, held, person);
          toast(said, said.includes('. ') ? 12000 : 0); // longer when BackTrackarr left something out
          if (held) return draw(now);
          Object.assign(r, send); unsaved(); showWaiting();
        } finally { save.disabled = false; }
      }) }, 'Save');
      // Nothing is sent until Save: said as soon as what is on screen differs from what BackTrackarr holds.
      const note = h('p', { className: 'dim', role: 'status', hidden: true }, 'Not saved yet. Press Save to send this to BackTrackarr.');
      const unsaved = () => {
        const shown = { enabled: on.checked, users: who.filter(x => x.checked).map(x => x.value), wait_minutes: +wait.value };
        if (whole) shown.whole_series = whole.checked;
        if (keep) shown.keep_last = Number(keep.value);
        note.hidden = !autoDeleteUnsaved(r, shown);
      };
      for (const x of [on, whole, keep, wait, ...who]) if (x) { x.addEventListener('change', unsaved); x.addEventListener('input', unsaved); }
      // What would go, each with Keep. An older BackTrackarr has no such list.
      const waiting = h('div', {});
      const showWaiting = () => (typeof d.keep_in_playlists !== 'boolean' ? Promise.resolve() : api('backtrackarr/autodelete/waiting?instance=' + encodeURIComponent(r.instance) + '&arr_id=' + r.arr_id).then(w => {
        const files = w.files || [];
        waiting.replaceChildren(...(files.length ? [h('div', { className: 'dim', style: 'margin-top:8px' }, w.on ? 'Waiting to be deleted:' : 'Would be deleted if auto-delete were on in BackTrackarr:'),
          ...files.map(f => h('div', { className: 'bar' }, h('span', {}, f.item || c.title), h('span', { className: 'dim' }, f.kept ? 'Kept' : f.due * 1000 > Date.now() ? 'after ' + new Date(f.due * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }) : 'at the next check'),
            h('button', { onclick: tryIt(async () => {
              await api('backtrackarr/autodelete/keep', { instance: r.instance, arr_id: r.arr_id, key: f.key, keep: !f.kept });
              toast(f.kept ? 'It can be deleted again' : 'Kept: it won’t be deleted'); showWaiting();
            }) }, f.kept ? 'Allow again' : 'Keep')))] : []));
      }).catch(() => waiting.replaceChildren(h('p', { className: 'dim' }, 'What is waiting to be deleted isn’t known right now.'))));
      showWaiting();
      box.append(h('div', { className: 'set', style: 'margin:10px 0' }, many ? h('b', {}, 'In ' + r.instance.replace('_', ' ')) : null,
        h('div', {}, h('label', {}, on, ' Delete after watching')),
        whole ? h('div', {}, h('label', {}, whole, ' Delete the whole show when finished'), h('p', { className: 'dim', style: 'margin:2px 0 8px' }, 'Takes the show out of Sonarr, with every file, once everyone ticked has watched every episode and the show has ended. Until then no episode is deleted, unless “Delete after watching” is on too.')) : null,
        who.length ? h('div', { className: 'bar' }, h('span', { className: 'dim' }, 'Once these have watched:'), ...who.map(x => h('label', {}, x, ' ' + person(x.value)))) : h('p', { className: 'dim' }, 'No one to choose yet.'),
        h('div', { className: 'bar' }, h('label', {}, h('span', { className: 'dim' }, 'Then wait '), wait), keep && h('label', {}, h('span', { className: 'dim' }, 'Always keep the newest '), keep, h('span', { className: 'dim' }, ' episodes (0: none)')), save),
        note, d.keep_in_playlists ? h('p', { className: 'dim' }, 'Anything in a Plex playlist stays too.') : null, waiting,
        r.tagged ? h('p', { className: 'dim' }, 'Also chosen by its tag in ' + (c.type === 'movie' ? 'Radarr' : 'Sonarr') + '.') : null));
    }
  };
  load();
  return box;
}

// BackTrackarr's Calendar as a grid: what airs, comes out or releases each day.
async function btCalendar(path) {
  // Your recordings go on the same days, beside what Sonarr and Radarr expect.
  const [d, rec] = await Promise.all([api('backtrackarr/page?data=1&path=' + encodeURIComponent(path)), me.live ? api('recordings').catch(() => null) : null]);
  const dayKey = t => { const x = new Date(t * 1000); return x.getFullYear() + '-' + String(x.getMonth() + 1).padStart(2, '0') + '-' + String(x.getDate()).padStart(2, '0'); };
  const recs = {};
  for (const a of (rec && rec.scheduled) || []) (recs[dayKey(a.begins)] = recs[dayKey(a.begins)] || []).push(a);
  const q = new URLSearchParams(path.split('?')[1] || ''), mine = q.get('mine') === '1';
  const withMine = (u, on) => { if (!u) return u; const [p, s] = u.split('?'), x = new URLSearchParams(s || ''); if (on) x.set('mine', '1'); else x.delete('mine'); return p + (x.toString() ? '?' + x : ''); };
  const go = u => h('a', { className: 'btn', href: btLink(withMine(u, mine)) });
  // Week opens on this week when it's in view, not the month's first week.
  const weekOf = (d.Days || []).some(x => x.Today) && d.Today ? d.Today.split('?')[0] + '?' + new URLSearchParams({ ...Object.fromEntries(new URLSearchParams(d.Today.split('?')[1] || '')), view: 'week' }) : d.Week;
  const nav = h('div', { className: 'bar' }, Object.assign(go(d.Prev), { textContent: '← Earlier' }), Object.assign(go(d.Today), { textContent: 'Today' }), Object.assign(go(d.Next), { textContent: 'Later →' }),
    h('a', { className: 'btn' + (d.View === 'month' ? ' main-btn' : ''), href: btLink(withMine(d.Month, mine)) }, 'Month'), h('a', { className: 'btn' + (d.View === 'week' ? ' main-btn' : ''), href: btLink(withMine(weekOf, mine)) }, 'Week'),
    h('a', { className: 'btn' + (mine ? ' main-btn' : ''), href: btLink(withMine(path, !mine)), title: 'Only shows you watch and titles on your watchlist' }, '★ Only mine'));
  const time = at => at ? new Date(at * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) : '';
  const item = x => h('a', { className: 'bt-cal-item' + (x.Mine ? ' mine' : ''), href: '#/search/' + encodeURIComponent(x.title), title: [x.title, x.detail, x.from && 'from ' + x.from].filter(Boolean).join(' · ') },
    h('b', {}, (x.Mine ? '★ ' : '') + x.title), h('small', {}, [x.detail, x.kind === 'episode' || x.what === 'airs' ? time(x.at) : x.what, x.here ? '✓ ready' : ''].filter(Boolean).join(' · ')));
  const days = d.Days || [];
  const head = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].map(n => h('div', { className: 'bt-cal-head' }, n));
  const cells = days.map(x => { const dt = new Date(x.Date); return h('div', { className: 'bt-cal-day' + (x.InMonth === false ? ' out' : '') + (x.Today ? ' today' : '') }, h('div', { className: 'bt-cal-num' }, String(dt.getDate())), ...(x.Items || []).map(item), ...(recs[String(x.Date).slice(0, 10)] || []).map(a => h('a', { className: 'bt-cal-item rec', href: '#/dvr', title: [a.show || a.title, a.show && a.title !== a.show ? a.title : '', a.channel, 'recording'].filter(Boolean).join(' · ') }, h('b', {}, '⏺ ' + (a.show || a.title)), h('small', {}, [a.season ? epNo(a) : '', time(a.begins), 'recording'].filter(Boolean).join(' · '))))); });
  return [h('h1', {}, d.Label || 'Calendar'), nav, d.Problem && h('p', { className: 'bad' }, d.Problem), d.NoArr && h('p', { className: 'dim' }, 'Connect Sonarr or Radarr in BackTrackarr to see what comes out.'),
    h('div', { className: 'bt-cal' + (d.View === 'week' ? ' week' : '') }, ...head, ...cells)].filter(Boolean);
}
