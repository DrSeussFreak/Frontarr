'use strict';
// Watch together, remote control from another device, share links and
// Discord status. It leans on app.js for the player (`playing`), the pages
// table and the small helpers; app.js knows nothing about this file.
(() => {
  icons.together = 'M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM17 11a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM2 20c0-3 3-5 6-5s6 2 6 5M15.5 14.5c3 0 6.5 1.5 6.5 5';
  icons.remote = 'M8 2h8v20H8zM12 6.5v.01M10.5 11h3M10.5 15h3';
  document.head.append(h('style', {}, '.tg-chip{display:inline-block;margin-left:10px;padding:2px 10px;border-radius:999px;background:var(--accent);color:var(--bg);font-weight:600;font-size:.85rem}'
    + '.tg-code{font-size:2rem;letter-spacing:.25em;font-variant-numeric:tabular-nums;font-weight:700}'
    + '.tg-dev{border:1px solid var(--line);border-radius:12px;padding:14px;margin:12px 0}.tg-dev input[type=range]{width:100%;accent-color:var(--accent)}'
    + '.tg-link{width:100%}'));

  // What this browser is called in the lists: "Chrome on Mac".
  const myName = (() => {
    const u = navigator.userAgent;
    const b = /Edg\//.test(u) ? 'Edge' : /Firefox\//.test(u) ? 'Firefox' : /Chrome\//.test(u) ? 'Chrome' : /Safari\//.test(u) ? 'Safari' : 'Browser';
    const o = /Android/.test(u) ? 'Android' : /iPhone/.test(u) ? 'iPhone' : /iPad/.test(u) ? 'iPad' : /Mac/.test(u) ? 'Mac' : /Windows/.test(u) ? 'Windows' : /Linux/.test(u) ? 'Linux' : '';
    return o ? b + ' on ' + o : b;
  })();
  const wait = ms => new Promise(r => setTimeout(r, ms));
  // A question the server holds open. Quiet: it doesn't count as being here.
  async function held(path) {
    const r = await fetch('/api/' + path, { headers: { 'X-Frontarr-Quiet': '1', 'X-Frontarr-Device': myName } });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(j.error || 'Something went wrong.'), { status: r.status });
    return j;
  }
  const video = () => playing && !playing.sound ? playing : null;

  // ---- share links ----
  async function copyText(text, said) {
    try { await navigator.clipboard.writeText(text); toast(said); }
    catch (e) { // not allowed on a plain http address: show it to copy by hand
      const box = field('Link', h('input', { className: 'tg-link', readonly: true, value: text }));
      ask('Copy this link', box); box.focus(); box.select();
    }
  }
  async function share(key, seconds) {
    const d = await api('share/' + encodeURIComponent(key) + (seconds > 0 ? '?t=' + Math.floor(seconds) : ''));
    if (d.note) { await copyText(d.url, 'Link copied.'); toast(d.note, 9000); return; }
    if (navigator.share && matchMedia('(pointer:coarse)').matches) { try { await navigator.share({ title: d.title, url: d.url }); return; } catch (e) { if (e.name === 'AbortError') return; } }
    await copyText(d.url, 'Link to ' + d.title + ' copied. It opens for anyone who signs in to this Frontarr.');
  }

  // ---- remote control: this browser listens, and can tell the others ----
  let after = 'new'; // what was sent before this page opened was for the page before it
  function obey(c) {
    const p = playing;
    if (c.do === 'open') { if (!document.hidden || p) play(c.key, c.pos || 0); return; }
    if (!p) return;
    if (c.do === 'pause') p.media.pause();
    else if (c.do === 'play') p.media.play().catch(() => { });
    else if (c.do === 'stop') p.stop();
    else if (c.do === 'next') p.next && p.next();
    else if (c.do === 'seek' && p.goTo) p.goTo(c.pos / 1000);
    else if (c.do === 'jump' && p.goTo) p.goTo(p.now() + c.pos / 1000);
  }
  async function listenForCommands() {
    for (;;) {
      if (!me || !me.signedIn || me.locked) { await wait(4000); continue; }
      try {
        const r = await held('remote/wait?after=' + after);
        after = r.after || 0;
        r.cmds.forEach(obey);
      } catch (e) { await wait(e.status === 423 || e.status === 401 ? 15000 : 5000); }
    }
  }
  const tell = (id, body) => api('remote/' + id, body);

  function deviceBox(d, skew) {
    const p = d.playing, box = h('div', { className: 'tg-dev' });
    const at = () => !p ? 0 : (p.pos + (p.state === 'playing' ? Date.now() + skew - p.at : 0)) / 1000;
    const send = body => tryIt(async () => { await tell(d.id, body); });
    box.append(h('b', {}, d.name + (d.me ? ' (this one)' : '')));
    if (!p) { box.append(h('p', { className: 'dim' }, d.me ? 'Nothing is playing here.' : d.listening ? 'Nothing is playing. Open a title and choose “Play on another device” to start something there.' : 'Not open right now.')); return box; }
    box.append(h('p', {}, (p.state === 'paused' ? 'Paused: ' : 'Playing: ') + p.title));
    if (d.me) return box;
    if (!d.listening) { box.append(h('p', { className: 'dim' }, 'This device plays with an older Frontarr, or Frontarr is closed there, so it can’t be told what to do.')); return box; }
    const time = h('span', { className: 'time dim' });
    if (!p.live && p.duration > 0) {
      const bar = field('Position on ' + d.name, h('input', { type: 'range', min: 0, max: Math.floor(p.duration / 1000), step: 1, value: Math.floor(at()) }));
      let drag = false;
      bar.oninput = () => { drag = true; time.textContent = clock(+bar.value) + ' / ' + clock(p.duration / 1000); };
      bar.onchange = () => { drag = false; send({ do: 'seek', pos: +bar.value * 1000 })(); };
      box.tick = () => { if (!drag) { bar.value = Math.floor(at()); time.textContent = clock(at()) + ' / ' + clock(p.duration / 1000); } };
      box.tick(); box.append(bar);
    }
    box.append(h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: send({ do: p.state === 'paused' ? 'play' : 'pause' }) }, p.state === 'paused' ? 'Play' : 'Pause'),
      !p.live && h('button', { onclick: send({ do: 'jump', pos: -10000 }) }, '−10 s'), !p.live && h('button', { onclick: send({ do: 'jump', pos: 30000 }) }, '+30 s'),
      !p.live && h('button', { onclick: send({ do: 'next' }) }, 'Next'), h('button', { onclick: send({ do: 'stop' }) }, 'Stop'), time));
    return box;
  }
  pages.remote = async () => {
    const list = h('div', { 'aria-live': 'polite' });
    let shape = '', boxes = [], stop = false;
    async function draw() {
      const r = await held('remote'), skew = r.now - Date.now();
      // Redrawn only when something changed, so a button isn't swapped under a finger.
      const now = JSON.stringify(r.devices.map(d => [d.id, d.name, d.listening, d.playing && [d.playing.key, d.playing.state, Math.round((d.playing.pos - d.playing.at) / 3000)]]));
      if (now === shape) return;
      shape = now;
      const had = document.activeElement && list.contains(document.activeElement) ? [...list.querySelectorAll('button')].indexOf(document.activeElement) : -1;
      boxes = r.devices.map(d => deviceBox(d, skew));
      list.replaceChildren(...(boxes.length > 1 || (boxes.length && r.devices[0].playing) ? boxes : [...boxes, h('p', { className: 'dim' }, 'No other device is open. Open Frontarr on your TV, phone or another computer, signed in as you, and it appears here.')]));
      if (had >= 0) { const b = list.querySelectorAll('button')[had]; if (b) b.focus(); }
    }
    await draw();
    const poll = setInterval(() => { if (!stop) draw().catch(() => { }); }, 2000), tick = setInterval(() => boxes.forEach(b => b.tick && b.tick()), 1000);
    leave = () => { stop = true; clearInterval(poll); clearInterval(tick); };
    return [h('h1', {}, 'Remote'), h('p', { className: 'dim' }, 'Your devices that have Frontarr open, and what each is playing. Pause, jump or stop one from here.'), list];
  };
  async function playOn(key, from) {
    const r = await held('remote'), others = r.devices.filter(d => !d.me && d.listening);
    if (!others.length) { toast('No other device has Frontarr open. Open it there, signed in as you, and try again.', 7000); return; }
    const d = ask('Play on another device', h('div', { className: 'bar', style: 'flex-direction:column;align-items:stretch' }, others.map(o => h('button', { onclick: tryIt(async () => { await tell(o.id, { do: 'open', key, pos: from || 0 }); d.close(); toast('Starting on ' + o.name + '.'); }) }, o.name + (o.playing ? ' (playing ' + o.playing.title + ')' : '')))));
  }

  // ---- watch together ----
  // room: what the server last said. skew: its clock minus ours. quiet: until
  // when what the player does is our own doing, not the person's.
  const T = { room: null, v: -1, skew: 0, quiet: 0, mine: false, off: 0, gone: 0 };
  const roomAt = () => (T.room.pos + (T.room.state === 'playing' ? Date.now() + T.skew - T.room.at : 0)) / 1000;
  const people = n => n === 1 ? 'only you' : n + ' watching';
  function chip() {
    document.querySelectorAll('.tg-chip').forEach(e => e.remove());
    const head = document.querySelector('.player .ui b');
    if (T.room && head) head.after(h('span', { className: 'tg-chip', role: 'status' }, 'Together · ' + people(T.room.members.length)));
  }
  // send tells the room what this person did.
  async function send(body) {
    if (!T.room) return;
    const p = video();
    T.quiet = Date.now() + 2500;
    // Until the answer comes, take it as said: or the next look would undo it.
    Object.assign(T.room, { state: body.state || T.room.state, pos: body.pos, at: Date.now() + T.skew });
    try { const v = await api('together/' + T.room.id, { duration: p && p.total ? Math.round(p.total() * 1000) : 0, ...body }); if (T.room && T.room.id === v.id) take(v, true); }
    catch (e) { toast(e.message); }
  }
  function take(v, own) {
    const was = T.room;
    T.room = v; T.v = v.v; T.skew = v.now - Date.now();
    if (was && was.v !== undefined && !own) {
      const names = l => l.map(m => m.name + ' on ' + m.device), a = names(was.members), b = names(v.members);
      b.filter(n => !a.includes(n)).forEach(n => toast(n + ' joined.'));
      a.filter(n => !b.includes(n)).forEach(n => toast(n + ' left.'));
    }
    chip();
  }
  // A browser that won't start a video nobody clicked: wait for their click
  // instead of telling the room they paused.
  const blocked = e => { if (e && e.name === 'NotAllowedError') { T.blocked = true; toast('Press Play to join in.', 8000); } };
  // follow makes this player do what the room does.
  function follow(v, first) {
    const p = video(), at = roomAt();
    T.quiet = Date.now() + (p && p.key === v.key ? 2000 : 6000);
    if (!p || p.key !== v.key) { play(v.key, Math.max(0, at * 1000)); T.opened = Date.now(); T.settle = true; return; }
    if (v.state === 'paused' && !p.media.paused) p.media.pause();
    if (v.state === 'playing' && p.media.paused) p.media.play().catch(blocked);
    if (Math.abs(p.now() - at) > (v.state === 'paused' ? 0.3 : 0.6)) { T.mine = true; try { p.goTo(at); } finally { T.mine = false; } }
    if (!first && v.what && !v.byMe) toast(v.by + ({ paused: ' paused.', played: ' pressed play.', jumped: ' jumped to ' + clock(at) + '.', chose: ' chose ' + v.title + '.' }[v.what] || ' changed it.'));
  }
  async function roomLoop(id) {
    let first = true, misses = 0;
    while (T.room && T.room.id === id) {
      try {
        const v = await held('together/' + id + '?v=' + T.v);
        if (!T.room || T.room.id !== id) return;
        misses = 0;
        // Someone coming or going is news too, but nothing for the player to do.
        const acted = first || v.at !== T.room.at;
        if (v.v !== T.v || first) { take(v); if (acted && (first || !v.byMe)) follow(v, first); }
        first = false;
      } catch (e) {
        if (!T.room || T.room.id !== id) return;
        if (e.status === 404 || e.status === 403 || ++misses > 6) { toast(e.status ? e.message : 'The room can’t be reached. You’ve left it.', 7000); quit(true); return; }
        await wait(e.status === 423 ? 10000 : 3000);
      }
    }
  }
  function enter(id) {
    id = String(id || '').replace(/\s/g, '').toUpperCase();
    if (T.room && T.room.id === id) return;
    if (T.room) quit(true);
    T.room = { id, members: [], state: 'paused', pos: 0, at: 0, key: '' }; T.v = -1; T.off = 0; T.gone = 0; T.blocked = false;
    roomLoop(id);
  }
  function quit(silent, leaving) {
    const r = T.room; T.room = null; T.v = -1; chip();
    if (r && r.id) fetch('/api/together/' + r.id, { method: 'DELETE', headers: { 'Content-Type': 'application/json' }, body: '{}', keepalive: true }).catch(() => { });
    if (!silent) toast(video() ? 'You left the room. Your player carries on by itself.' : 'You left the room.');
    if (leaving) return;
    // Without this a page still named for the room would join it again.
    if ((location.hash || '').startsWith('#/together')) { history.replaceState(null, '', '#/together'); if (!video()) route(); }
  }
  addEventListener('pagehide', () => { if (T.room) quit(true, true); });
  function roomBox() {
    const r = T.room, link = r.link || location.origin + location.pathname + '#/together/' + r.id;
    const d = ask('Watching together', h('p', {}, 'Anyone who signs in to this Frontarr can join with this code, or with the link. Pause, play or jump, and it happens for everyone.'),
      h('p', { className: 'tg-code', 'aria-label': 'Room code ' + r.id.split('').join(' ') }, r.id),
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: () => copyText(link, 'Link copied.') }, 'Copy the link'), h('button', { onclick: () => { d.close(); quit(); } }, 'Leave the room')),
      h('h3', {}, 'In the room'), h('ul', {}, r.members.map(m => h('li', {}, m.name + ' on ' + m.device + (m.me ? ' (you)' : '')))));
  }
  async function startRoom(key, pos, state) {
    const v = await api('together', { key, pos: Math.round(pos * 1000), state });
    T.room = v; T.v = -1; T.off = 0; T.gone = 0; T.quiet = Date.now() + 1500;
    take(v, true); T.v = v.v; roomLoop(v.id); roomBox();
  }
  const pressed = p => { const paused = p.media.paused; T.off = 0; send({ state: paused ? 'paused' : 'playing', pos: Math.round(p.now() * 1000), what: paused ? 'paused' : 'played' }); };
  // Twice a second: is the person doing something the room should hear of?
  setInterval(() => {
    const bar = document.querySelector('.player .ui > .bar');
    const p = video();
    if (bar && p && p.key && !bar.querySelector('.tg-btn')) {
      const end = bar.lastElementChild;
      end.before(h('button', { className: 'tg-btn', onclick: tryIt(() => T.room ? roomBox() : startRoom(p.key, p.now(), p.media.paused ? 'paused' : 'playing')) }, 'Watch together'),
        h('button', { className: 'tg-btn', onclick: tryIt(() => share(p.key, p.now())) }, 'Share'));
      chip();
    }
    if (!T.room || !T.room.key) return;
    if (!p || !p.key) { // the player was closed: after a moment, that is leaving
      if (Date.now() > T.quiet && ++T.gone >= 3) quit();
      return;
    }
    T.gone = 0;
    if (!p.onJump) { // hear a click at once, without waiting for the next look
      const soon = () => setTimeout(() => { if (T.room && video() === p && p.key === T.room.key && Date.now() > T.quiet && p.ready() && !T.blocked && !T.settle && p.media.paused !== (T.room.state === 'paused')) pressed(p); }, 150);
      p.media.addEventListener('pause', soon); p.media.addEventListener('play', soon);
    }
    if (!p.onJump) p.onJump = t => { if (T.room && !T.mine && Date.now() > T.quiet - 1000 && p.key === T.room.key) send({ state: p.media.paused ? 'paused' : 'playing', pos: Math.round(t * 1000), what: 'jumped' }); };
    if (p.media.playbackRate !== 1 && p.key === T.room.key) p.media.playbackRate = p.media.defaultPlaybackRate = 1; // everyone at the same speed
    if (Date.now() < T.quiet || !p.ready()) return;
    if (p.key !== T.room.key) { send({ key: p.key, state: p.media.paused ? 'paused' : 'playing', pos: Math.round(p.now() * 1000), what: 'chose' }); return; }
    if (T.settle) { // just opened for the room: line it up once it plays
      T.settle = false;
      if (T.room.state === 'paused' && !p.media.paused) p.media.pause();
      if (T.room.state === 'playing' && p.media.paused) p.media.play().catch(blocked);
      if (Math.abs(p.now() - roomAt()) > 1.5) { T.mine = true; try { p.goTo(roomAt()); } finally { T.mine = false; } T.quiet = Date.now() + 2500; }
      return;
    }
    const paused = p.media.paused;
    if (T.blocked) { if (paused) return; T.blocked = false; }
    if (paused !== (T.room.state === 'paused')) { // seen twice running: a click, not a hiccup
      if (++T.off >= 2) pressed(p);
      return;
    }
    T.off = 0;
    // Drifted apart (a slow connection, a stall): catch up quietly.
    if (!paused && Math.abs(p.now() - roomAt()) > 4 && roomAt() < p.total() - 2) { T.mine = true; try { p.goTo(roomAt()); } finally { T.mine = false; } T.quiet = Date.now() + 3000; }
  }, 500);

  pages.together = async code => {
    if (code) enter(code);
    const box = field('Room code', h('input', { placeholder: 'ABC123', maxlength: 8, autocapitalize: 'characters', autocomplete: 'off', style: 'width:9em;text-transform:uppercase', onkeydown: e => { if (e.key === 'Enter') go(); } }));
    const go = () => { const v = box.value.replace(/\s/g, ''); if (v) location.hash = '#/together/' + encodeURIComponent(v.toUpperCase()); };
    const out = [h('h1', {}, 'Watch together'), h('p', { className: 'dim' }, 'Watch the same film or episode with someone else, each on your own screen. When one of you pauses, plays or jumps, it happens for everyone.')];
    if (T.room) out.push(h('p', { role: 'status' }, T.room.title ? 'You’re in room ' + T.room.id + ', watching ' + T.room.title + ' (' + people(T.room.members.length) + ').' : 'Joining room ' + T.room.id + '…'),
      h('div', { className: 'bar' }, T.room.title && h('button', { className: 'main-btn', onclick: () => { if (!video()) follow(T.room, true); } }, 'Open the player'), T.room.title && h('button', { onclick: roomBox }, 'Code and link'), h('button', { onclick: () => quit() }, 'Leave the room')));
    out.push(h('h2', {}, 'Start a room'), h('p', {}, 'Play something, then choose “Watch together” in the player. You get a code and a link to send.'),
      h('h2', {}, 'Join a room'), h('div', { className: 'bar' }, box, h('button', { className: 'main-btn', onclick: go }, 'Join')));
    return out;
  };

  // ---- the title page: Share, Play on another device, and "from this moment" links ----
  const titlePage = pages.title;
  pages.title = async (key, word, secs) => {
    const out = [await titlePage(key)].flat();
    const first = out.find(x => x && x.querySelector && x.querySelector('.bar')), bar = first && first.querySelector('.bar');
    // What Play would play: a show's next episode, else the title itself.
    const playable = async () => { const d = await api('title/' + encodeURIComponent(key)), c = d.card, eps = d.episodes || [], n = d.next || eps.find(e => e.offset) || eps.find(e => !e.watched && e.season) || eps[0]; return c.type === 'show' ? n && { key: n.key, from: n.offset } : ['movie', 'episode'].includes(c.type) ? { key: c.key, from: c.offset } : null; };
    // In the page's More, where it keeps a place for them; else at the end of the row.
    const slot = bar && bar.querySelector('.more-share'), both = [h('button', { onclick: tryIt(() => share(key)) }, 'Share'),
      h('button', { onclick: tryIt(async () => { const p = await playable(); if (!p) return toast('Open an episode to play it on another device.'); await playOn(p.key, p.from); }) }, 'Play on another device')];
    if (slot) slot.replaceWith(...both); else if (bar) bar.append(...both);
    const t = word === 'at' ? Math.floor(+secs) : 0;
    if (t > 0 && bar) bar.prepend(h('button', { className: 'main-btn', onclick: () => play(key, t * 1000) }, 'Play from ' + clock(t)));
    return out;
  };

  // ---- Discord status, in Settings, under Notifications ----
  async function statusBox() {
    const s = await api('status');
    if (!s.paired) return s.owner ? [h('h3', {}, 'Discord status'), h('p', { className: 'dim' }, 'Connect BackTrackarr under Connections, and Frontarr can show what you’re watching in a Discord channel.')] : [];
    const out = [h('h3', {}, 'Discord status'), h('p', { className: 'dim' }, 'A line in Discord saying what you’re watching now. It changes when you pause or pick something else, and goes away when you stop. Only people who turn it on are shown.')];
    const on = h('input', { type: 'checkbox', checked: s.on, disabled: !s.channel, onchange: tryIt(async e => { const r = await api('status', { on: e.target.checked }); toast(r.on ? 'Your watching now shows in ' + (r.channelName || 'Discord') + '.' : 'Your watching is no longer shown in Discord.'); }) });
    out.push(h('p', {}, h('label', { style: 'display:inline-flex;align-items:center;gap:8px' }, on, 'Show what I’m watching in Discord')), !s.channel && h('p', { className: 'dim' }, s.owner ? 'Choose a channel first.' : 'The owner hasn’t chosen a Discord channel yet.'), s.owner && s.problem && h('p', { className: 'bad' }, s.problem));
    if (s.owner) {
      const l = await api('hooks/channels').catch(e => ({ problem: e.message }));
      if (l.problem) out.push(h('p', { className: 'bad' }, l.problem));
      const ready = l.channels || [], more = (l.discord || []).flatMap(sv => sv.channels.filter(c => !c.channel).map(c => ['d:' + c.discord_id, '#' + c.name + (l.discord.length > 1 ? ' (' + sv.name + ')' : '')]));
      const names = Object.fromEntries([...ready.map(c => ['c:' + c.id, c.name]), ...more]);
      if (s.channel && !names['c:' + s.channel]) names['c:' + s.channel] = s.channelName || 'The channel chosen before';
      out.push(h('div', { className: 'bar' }, h('span', {}, 'Channel'), pickList('Discord channel for watching now', [['', 'Not shown in Discord'], ...Object.entries(names)], s.channel ? 'c:' + s.channel : '', tryIt(async e => {
        const v = e.target.value; let id = v.slice(2), name = names[v] || '';
        if (v[0] === 'd') { const made = await api('hooks/channels', { discord_id: id }); id = made.id; name = made.name || name; }
        await api('status', { channel: v ? id : '', channelName: name }); toast(v ? 'Watching now goes to ' + name + '.' : 'Nothing goes to Discord any more.'); route();
      }))));
    }
    return out.filter(Boolean);
  }
  const settingsPage = pages.settings;
  pages.settings = async (...a) => {
    const [out, extra] = await Promise.all([settingsPage(...a), statusBox().catch(() => [])]);
    // It belongs with the other things Frontarr tells people: the Notifications section.
    const all = [out].flat(), home = all.find(x => x && x.id === 'set-notices');
    if (!home || !extra.length) return [...all, ...extra];
    home.append(h('section', { className: 'set' }, ...extra));
    return all;
  };

  // ---- the sidebar ----
  const items = sideItems;
  sideItems = () => {
    const l = items(), at = l.findIndex(x => x.id === 'year');
    l.splice(at < 0 ? l.length - 1 : at, 0, { id: 'together', href: '#/together', icon: 'together', title: 'Watch together' }, { id: 'remote', href: '#/remote', icon: 'remote', title: 'Remote' });
    return l;
  };

  listenForCommands();
})();
