'use strict';
// Keyboard shortcuts and game controllers. The same keys work in the Mac and
// Android apps. They can be changed under Customize, and are kept with the
// other settings, so they follow the person to every device.
const KEYS = (() => {
  // name, the key it has out of the box, what it does, only while a video plays
  const list = [
    ['search', '/', 'Search'], ['help', '?', 'Show this list'],
    ['play', 'k', 'Play or pause', 1], ['back', 'j', 'Back 10 seconds', 1], ['forward', 'l', 'Forward 30 seconds', 1], ['mute', 'm', 'Sound off and on', 1],
    ['next', 'n', 'Next episode', 1], ['previous', 'p', 'Start again', 1], ['fullscreen', 'f', 'Full screen', 1]];
  // After G: where to go.
  const places = [['h', '#/', 'Home'], ['l', '#/live', 'Live TV'], ['d', '#/dvr', 'Recordings'], ['w', '#/lists/watchlist', 'Watchlist'], ['n', '#/notices', 'Notices'], ['s', '#/settings', 'Settings']];
  // One character, and not G (which starts "go to") or a space (which plays and pauses).
  const good = v => typeof v === 'string' && [...v.trim()].length === 1 && v.trim().toLowerCase() !== 'g';
  // table is the person's own keys over the standard ones.
  const table = own => Object.fromEntries(list.map(([n, k]) => [n, own && good(own[n]) ? own[n].trim().toLowerCase() : k]));
  const named = (key, own) => { const t = table(own), k = String(key).toLowerCase(), x = list.find(([n]) => t[n] === k); return x ? x[0] : ''; };
  // standard turns a key pressed in the player into the one it stands for: with
  // Play or pause on "x", x becomes k, and k (now free) becomes nothing.
  const standard = (key, own) => { const n = named(key, own); return n ? list.find(x => x[0] === n)[1] : list.some(x => x[1] === String(key).toLowerCase()) ? '' : key; };
  // decide says what a key means outside the player: 'search', 'help', 'go', or a place's address.
  function decide(key, own, afterG) {
    const k = String(key).toLowerCase();
    if (afterG) { const p = places.find(x => x[0] === k); if (p) return p[1]; }
    const n = named(k, own);
    return n === 'search' || n === 'help' ? n : k === 'g' ? 'go' : '';
  }
  // clash says what else already uses a key, or ''.
  const clash = (name, key, own) => { const t = table(own); return (list.find(([n]) => n !== name && t[n] === key.toLowerCase()) || [])[2] || ''; };

  // A controller's buttons, by the standard numbering, as keys. 'Enter' chooses,
  // 'Escape' goes back; names are looked up in the person's own keys.
  const buttons = { 0: 'Enter', 1: 'Escape', 2: 'MediaPlayPause', 3: 'ContextMenu', 4: 'back', 5: 'forward', 6: 'previous', 7: 'next', 8: 'search', 9: 'MediaPlayPause', 12: 'ArrowUp', 13: 'ArrowDown', 14: 'ArrowLeft', 15: 'ArrowRight' };
  const repeats = { 4: 1, 5: 1, 12: 1, 13: 1, 14: 1, 15: 1 };
  // stick is the arrow the left stick points to, or '' near the middle.
  const stick = (x, y) => Math.max(Math.abs(x), Math.abs(y)) < 0.55 ? '' : Math.abs(x) >= Math.abs(y) ? (x < 0 ? 'ArrowLeft' : 'ArrowRight') : (y < 0 ? 'ArrowUp' : 'ArrowDown');
  // presses compares a controller with how it was and returns the keys to press now.
  // was: {name: when it presses again}, changed in place.
  function presses(pad, was, now) {
    const held = {}, out = [];
    pad.buttons.forEach((b, i) => { if (buttons[i] && (b.pressed || b.value > 0.5)) held[buttons[i]] = held[buttons[i]] || repeats[i] || 0; });
    const s = stick(pad.axes[0] || 0, pad.axes[1] || 0); if (s) held[s] = 1;
    for (const k of Object.keys(was)) if (!(k in held)) delete was[k];
    for (const [k, again] of Object.entries(held)) {
      if (!(k in was)) { out.push(k); was[k] = again ? now + 420 : Infinity; } else if (now >= was[k]) { out.push(k); was[k] = now + 160; }
    }
    return out;
  }
  return { list, places, table, named, standard, decide, clash, good, stick, presses };
})();

if (typeof document !== 'undefined') (() => {
  const own = () => prefs().keys, inside = () => me && me.signedIn && !me.locked && !document.querySelector('.gate');
  const typing = e => { const t = e.target; return !!t && (t.isContentEditable || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.tagName === 'INPUT' && !['checkbox', 'radio', 'button', 'submit', 'range', 'file', 'color'].includes(t.type)); };
  const cap = k => h('kbd', {}, k.length === 1 ? k.toUpperCase() : k);
  const row = (what, ...keys) => h('div', { className: 'keyline' }, h('span', { className: 'keycaps' }, ...keys.flatMap((k, i) => i ? [' ', k] : [k])), h('span', {}, what));
  const or = () => h('small', { className: 'dim' }, 'or');

  function help() {
    if (document.querySelector('.keyhelp')) return;
    const t = KEYS.table(own()), part = (name, ...rows) => h('section', {}, h('h3', {}, name), ...rows);
    const d = ask('Keyboard and controller', h('div', { className: 'keyhelp' },
      part('Everywhere', row('Search', cap(t.search)), ...KEYS.places.map(([k, , name]) => row(name, cap('g'), cap(k))), row('Move', cap('←'), cap('↑'), cap('↓'), cap('→')), row('Show this list', cap(t.help))),
      part('While a video plays', row('Play or pause', cap('Space'), or(), cap(t.play)), row('Back 10 seconds', cap('←'), or(), cap(t.back)), row('Forward 30 seconds', cap('→'), or(), cap(t.forward)),
        ...['mute', 'next', 'previous', 'fullscreen'].map(n => row(KEYS.list.find(x => x[0] === n)[2], cap(t[n]))), row('Close', cap('Esc'))),
      part('Game controller', row('Move', cap('Stick'), or(), cap('D-pad')), row('Choose', cap('A')), row('Back', cap('B')), row('Play or pause', cap('X'), or(), cap('Start')), row('More actions for a title', cap('Y')),
        row('Back 10 seconds', cap('L1')), row('Forward 30 seconds', cap('R1')), row('Start again', cap('L2')), row('Next episode', cap('R2')), row('Search', cap('Select'))),
      h('p', { className: 'dim' }, 'The letters can be changed under Customize, Keyboard shortcuts.')));
    d.style.width = 'min(94vw,1040px)'; d.scrollTop = 0;
    const f = document.fullscreenElement; if (f) f.append(d); // seen over a film that fills the screen
  }
  KEYS.help = help;

  function search() {
    const box = main.querySelector('input[type=search]');
    if (location.hash.startsWith('#/search') && box) { box.focus(); return box.select(); }
    location.hash = '#/search';
    let n = 0; const wait = setInterval(() => { const b = location.hash.startsWith('#/search') && main.querySelector('input[type=search]'); if (b) b.focus(); if (b || ++n > 40) clearInterval(wait); }, 50);
  }

  let gAt = -1e9;
  addEventListener('keydown', e => {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.isComposing || typing(e) || !inside() || document.querySelector('dialog[open]')) return;
    if (['Shift', 'CapsLock'].includes(e.key)) return;
    const player = document.querySelector('.player'), afterG = e.timeStamp - gAt < 1500; gAt = -1e9;
    const what = KEYS.decide(e.key, own(), afterG && !player);
    if (!what || player && what !== 'help') return;
    e.preventDefault();
    if (what === 'go') gAt = e.timeStamp; else if (what === 'search') search(); else if (what === 'help') help(); else location.hash = what;
  });

  // ---- game controllers: their buttons press the keys above ----
  const was = {}; let looking = false;
  function press(k) {
    const player = document.querySelector('.player'), dialog = document.querySelector('dialog[open]'), at = document.activeElement || document.body;
    const send = (key, on) => (on || at).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
    if (typeof autoRun !== 'undefined') autoRun = 0; // somebody is there
    if (k === 'Enter') { if (at !== document.body && at !== main) at.click(); else send('ArrowDown'); }
    else if (k === 'Escape') { if (dialog) dialog.close(); else if (player) send('Escape'); else if (location.hash && location.hash !== '#/') history.back(); }
    else if (k === 'MediaPlayPause') { if (player) send(k); else if (playing && playing.media) playing.media.paused ? playing.media.play() : playing.media.pause(); }
    else if (k === 'ContextMenu') { const r = at.getBoundingClientRect(); at.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: r.left + 20, clientY: r.top + 20 })); }
    else if (k === 'search') { if (inside() && !player && !dialog) search(); }
    else if (k.startsWith('Arrow')) send(k);
    else if (player) send(KEYS.table(own())[k]);
  }
  function look() {
    const pads = [...(navigator.getGamepads ? navigator.getGamepads() : [])].filter(p => p && p.connected);
    if (!pads.length) { looking = false; return; }
    if (document.hasFocus()) for (const p of pads) for (const k of KEYS.presses(p, was[p.index] = was[p.index] || {}, performance.now())) press(k);
    requestAnimationFrame(look);
  }
  addEventListener('gamepadconnected', () => { if (!looking) { looking = true; requestAnimationFrame(look); } });
  addEventListener('gamepaddisconnected', e => { delete was[e.gamepad.index]; });

  // section is the part of Customize where the letters are changed.
  KEYS.section = () => {
    const box = h('div');
    const draw = () => {
      const t = KEYS.table(own());
      box.replaceChildren(...KEYS.list.map(([n, , what]) => {
        const b = h('button', { className: 'keycap', 'aria-label': what + ': ' + t[n] + '. Change', onclick: () => {
          b.textContent = 'Press a key…';
          const stop = () => { b.removeEventListener('keydown', take); b.removeEventListener('blur', undo); }, undo = () => { stop(); b.textContent = t[n].toUpperCase(); };
          const take = e => {
            if (['Shift', 'Tab', 'CapsLock', 'Control', 'Alt', 'Meta'].includes(e.key)) return;
            e.preventDefault(); e.stopPropagation();
            if (e.key === 'Escape') return undo();
            if (!KEYS.good(e.key)) return toast('Choose one letter, number or sign. G is taken: it starts “go to”.');
            const other = KEYS.clash(n, e.key, own()); if (other) return toast('That key is already used for: ' + other);
            stop(); keep({ keys: { ...(own() || {}), [n]: e.key.toLowerCase() } }); draw(); box.querySelectorAll('button.keycap')[KEYS.list.findIndex(x => x[0] === n)].focus();
          };
          b.addEventListener('keydown', take); b.addEventListener('blur', undo);
        } }, t[n].toUpperCase());
        return h('div', { className: 'keyline' }, b, h('span', {}, what));
      }));
    };
    draw();
    return [h('p', { className: 'dim' }, 'Choose a key, then press the new one. They work in the Mac and Android apps too.'), box,
      h('div', { className: 'bar' }, h('button', { onclick: help }, 'All keys and buttons'), h('button', { onclick: () => { keep({ keys: undefined }); draw(); toast('The usual keys are back.'); } }, 'Use the usual keys'))];
  };
})();
