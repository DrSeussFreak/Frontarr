'use strict';
// The lock on an account: a PIN, a password or a passkey, on top of the Plex
// sign-in. Off unless someone turns it on. The server keeps the door (lock.go);
// this asks, and says when nobody is here any more.
let lockIs = { on: false };
const secretName = () => lockIs.kind === 'password' ? 'password' : 'PIN';
const stored = (box, k, v) => { try { if (v === undefined) return box.getItem(k); box.setItem(k, v); } catch { return null; } };
async function readLock() { lockIs = await api('lock'); return lockIs; }

// ---- opening ----
// Frontarr was opened when no other tab of it is alive and this one isn't just
// loading its page again.
const tabsAlive = () => Date.now() - (+stored(localStorage, 'frontarr_alive') || 0) < 90000;
const alive = () => stored(localStorage, 'frontarr_alive', Date.now());
let told = !!stored(sessionStorage, 'frontarr_tab') || tabsAlive();
async function lockOnOpening() {
  if (!told) await api('lock/now', { opened: true }).catch(e => { if (!e.signedOut) throw e; });
  told = true; stored(sessionStorage, 'frontarr_tab', 1); alive();
}
setInterval(alive, 20000);
addEventListener('pagehide', () => stored(localStorage, 'frontarr_alive', 0));

// ---- away ----
let lastHere = 0;
const hereNow = () => { const n = Date.now(); if (n - lastHere > 5000) { lastHere = n; stored(localStorage, 'frontarr_here', n); } };
for (const e of ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart']) addEventListener(e, hereNow, { passive: true, capture: true });
async function lockIfAway() {
  if (!lockIs.on || lockIs.locked || !lockIs.when.away || !me || !me.signedIn) return;
  if (Date.now() - Math.max(lastHere, +stored(localStorage, 'frontarr_here') || 0) > lockIs.when.away * 60000) await lockNow();
}
setInterval(() => lockIfAway().catch(() => { }), 10000);
document.addEventListener('visibilitychange', () => { if (!document.hidden) lockIfAway().catch(() => { }); });
// Starting the page over leaves nothing of it on screen or in memory.
async function lockNow() { document.body.classList.add('locking'); try { await api('lock/now', {}); } finally { lockIs.locked = true; location.reload(); } }
function wasLocked() { if (lockIs.locked || !me || me.locked) return; lockIs.locked = true; location.reload(); }

// ---- passkeys ----
const canPasskey = () => !!(isSecureContext && window.PublicKeyCredential && navigator.credentials);
const bytes64 = b => { let s = ''; for (const x of new Uint8Array(b)) s += String.fromCharCode(x); return btoa(s); };
const from64 = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
const hereKeys = () => canPasskey() ? (lockIs.keys || []).filter(k => k.kind === 'passkey' && k.here) : [];
const passkeyErr = e => new Error(e.name === 'NotAllowedError' ? 'The passkey wasn’t used.' : e.name === 'InvalidStateError' ? 'This device has a passkey for Frontarr already.' : e.message);
async function usePasskey() {
  const c = await api('lock/challenge', {});
  const r = await navigator.credentials.get({ publicKey: { challenge: from64(c.challenge), rpId: c.rp, userVerification: 'required', allowCredentials: c.keys.filter(k => k.kind === 'passkey').map(k => ({ type: 'public-key', id: from64(k.id) })) } }).catch(e => { throw passkeyErr(e); });
  await api('lock/sign', { id: r.id, client: bytes64(r.response.clientDataJSON), auth: bytes64(r.response.authenticatorData), signature: bytes64(r.response.signature) });
}
async function addPasskey(current) {
  const c = await api('lock/challenge', {});
  const r = await navigator.credentials.create({ publicKey: { challenge: from64(c.challenge), rp: { id: c.rp, name: 'Frontarr' }, user: { id: new TextEncoder().encode('frontarr-' + c.user), name: c.name, displayName: person(c.name) },
    pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }], attestation: 'none', authenticatorSelection: { userVerification: 'required', residentKey: 'preferred' },
    excludeCredentials: c.keys.filter(k => k.kind === 'passkey').map(k => ({ type: 'public-key', id: from64(k.id) })) } }).catch(e => { throw passkeyErr(e); });
  const pub = r.response.getPublicKey && r.response.getPublicKey();
  if (!pub) throw new Error('This browser can’t make a passkey Frontarr can use.');
  const on = (navigator.userAgentData && navigator.userAgentData.platform) || (/Android|iPhone|iPad|Mac|Windows|Linux/.exec(navigator.userAgent) || ['this device'])[0];
  await api('lock/key', { current, id: r.id, name: 'Passkey made on ' + on, public: bytes64(pub), client: bytes64(r.response.clientDataJSON), auth: bytes64(r.response.getAuthenticatorData()) });
}

// ---- asking ----
// Password managers leave a PIN alone: it isn't a sign-in, and saving it would hand it to whoever is at the browser.
const noManager = { autocomplete: 'off', 'data-1p-ignore': true, 'data-lpignore': 'true', 'data-bwignore': true, 'data-form-type': 'other' };
const secretBox = (kind, label, fresh) => field(label, h('input', { type: 'password', maxlength: 200, placeholder: label, ...(kind === 'pin' ? { inputmode: 'numeric', ...noManager } : { autocomplete: fresh ? 'new-password' : 'off' }) }));
// unlockForm asks for the PIN or password, or a passkey, and calls done when the server agrees.
function unlockForm(done) {
  const kind = lockIs.kind, box = secretBox(kind, kind === 'pin' ? 'PIN' : 'Password'), msg = h('p', { className: 'bad', role: 'alert' });
  const go = h('button', { className: 'main-btn', type: 'submit' }, 'Unlock');
  const attempt = async f => { go.disabled = true; msg.textContent = ''; try { await f(); await done(); } catch (e) { msg.textContent = e.message; box.value = ''; box.focus(); } finally { go.disabled = false; } };
  const key = hereKeys().length ? h('button', { type: 'button', onclick: () => attempt(usePasskey) }, 'Use a passkey') : null;
  const form = h('form', { className: 'unlock', onsubmit: e => { e.preventDefault(); attempt(() => api('lock/unlock', { secret: box.value })); } }, box, msg, h('div', { className: 'bar' }, go, key));
  if (lockIs.wait > 0) msg.textContent = 'Too many wrong tries. The next one is possible in ' + (lockIs.wait < 90 ? lockIs.wait + ' seconds' : Math.ceil(lockIs.wait / 60) + ' minutes') + '.';
  setTimeout(() => box.focus());
  return form;
}
async function lockScreen() {
  topbar.hidden = true; paintCss();
  await Promise.all([readLock(), loadDevice()]);
  if (!lockIs.locked) return start();
  const others = device.accounts.filter(x => !x.on);
  const gate = h('div', { className: 'gate wide' }, face(here(), me.name), h('h1', {}, person(me.name)), h('p', { className: 'dim' }, 'Frontarr is locked.'),
    unlockForm(start), h('button', { className: 'link', onclick: () => forgot() }, 'Forgot it?'),
    others.length ? h('div', {}, h('p', { className: 'dim' }, 'Or switch to'), faces(others.map(x => ({ ...x, go: pin => api('accounts/switch', { id: x.id, pin }) })), start)) : null,
    h('div', { className: 'bar' }, h('button', { onclick: () => signIn(true) }, 'Add account'), h('button', { onclick: tryIt(signOut) }, 'Sign out ' + person(me.name))));
  main.replaceChildren(gate);
}
function forgot() {
  const who = person(me.name);
  const d = ask('Forgot the ' + secretName() + '?', h('p', {}, 'Sign in to Plex again as ' + who + ' and the lock comes off. You can put a new one on afterwards. Nothing else changes: history, lists and settings stay.'),
    h('p', { className: 'dim' }, 'A child, or anyone without a Plex sign-in of their own: the owner of the server can sign in instead.'),
    h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: () => { d.close(); signIn(true, true); } }, 'Sign in to Plex again')));
}
// again asks once more before settings, deleting and managing libraries.
let asking = null;
function again() {
  return asking = asking || (async () => {
    try {
      await readLock();
      if (!lockIs.on || lockIs.proved) return;
      if (lockIs.locked) { location.reload(); throw new Error('Frontarr is locked.'); }
      await new Promise((ok, no) => {
        let fine = false;
        const d = ask('Is it you?', h('p', { className: 'dim' }, 'Your ' + secretName() + ' is asked for before settings, deleting and managing libraries.'), unlockForm(() => { fine = true; d.close(); }));
        d.addEventListener('close', () => fine ? ok() : no(new Error('Not without your ' + secretName() + '.')));
      });
    } finally { asking = null; }
  })();
}
const lockedPages = ['settings', 'arr', 'hooks', 'libraries'];
const beforePage = page => lockIs.on && !lockIs.locked && lockIs.when.danger && lockedPages.includes(page) ? again() : null;
const beforeRisk = () => lockIs.on && lockIs.when.danger ? again() : null;

// ---- its settings ----
// oneSecret asks for the current PIN or password, for changes to the lock itself.
const oneSecret = (title, then) => {
  const box = secretBox(lockIs.kind, 'Your ' + secretName() + ' now'), msg = h('p', { className: 'bad', role: 'alert' });
  const d = ask(title, h('form', { className: 'unlock', onsubmit: async e => { e.preventDefault(); try { await then(box.value); d.close(); } catch (x) { msg.textContent = x.message; box.value = ''; box.focus(); } } }, box, msg, h('button', { className: 'main-btn', type: 'submit' }, 'Go on')));
  box.focus();
};
function newSecret(then) {
  const change = lockIs.on, now = change && secretBox(lockIs.kind, 'Your ' + secretName() + ' now'), msg = h('p', { className: 'bad', role: 'alert' });
  const holder = h('div', { className: 'unlock' }); let one, two;
  const draw = () => { const k = kind.value, n = k === 'pin' ? 'PIN' : 'password'; one = secretBox(k, 'New ' + n, true); two = secretBox(k, 'The same ' + n + ' again', true); holder.replaceChildren(one, two, h('p', { className: 'dim' }, k === 'pin' ? '4 digits or more. Longer is harder to guess.' : '6 characters or more.')); };
  const kind = pickList('Kind', [['pin', 'PIN'], ['password', 'Password']], lockIs.kind || 'pin', () => draw());
  draw();
  const d = ask(change ? 'Change the lock' : 'Lock Frontarr', h('form', { className: 'unlock', onsubmit: async e => {
    e.preventDefault();
    if (one.value !== two.value) { msg.textContent = 'Those two aren’t the same.'; return; }
    try { await api('lock/set', { kind: kind.value, secret: one.value, current: now ? now.value : '' }); d.close(); await then(); } catch (x) { msg.textContent = x.message; }
  } }, now, kind, holder, msg, h('button', { className: 'main-btn', type: 'submit' }, change ? 'Change it' : 'Turn the lock on')),
    change ? null : h('p', { className: 'dim' }, 'Your other devices ask for it from now on too. Frontarr apps have to be up to date for that; an older one can only sign out.'));
}
async function lockSettings() {
  await readLock();
  const body = h('div'), d = ask('Lock', body);
  const redraw = async () => { await readLock(); draw(); };
  const draw = () => {
    if (!lockIs.on) {
      body.replaceChildren(h('p', {}, 'Off. Turned on, Frontarr asks for a PIN, a password or a passkey before anyone can use it as ' + person(me.name) + ', on every device.'),
        h('p', { className: 'dim' }, 'If you forget it, signing in to Plex again takes it off. So it’s only as safe as your Plex sign-in: someone using a browser that is signed in to your Plex account could do that too.'),
        h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: () => newSecret(redraw) }, 'Turn on…')));
      return;
    }
    const w = lockIs.when, tick = (on, t, s) => { const i = h('input', { type: 'checkbox', checked: on }); return { i, el: h('label', { className: 'tick' }, i, h('span', {}, t, s ? h('small', { className: 'dim', style: 'display:block' }, s) : null)) }; };
    const open = tick(w.open, 'When Frontarr opens', 'Half an hour without use counts as opening it again.'), danger = tick(w.danger, 'Before settings, deleting and managing libraries', 'Then not again for ten minutes.'), all = tick(false, 'Use these on all my devices');
    const mins = [...new Set([0, 1, 5, 15, 30, 60, 240, w.away])].sort((a, b) => a - b);
    const away = pickList('After being away', mins.map(m => [String(m), !m ? 'Never' : m < 60 ? plural(m, 'minute') : m % 60 ? m + ' minutes' : plural(m / 60, 'hour')]), String(w.away));
    const keys = lockIs.keys.map(k => h('div', { className: 'bar' }, h('span', {}, k.name, h('span', { className: 'dim' }, ' · added ' + ago(k.at))), h('button', { onclick: tryIt(async () => { await api('lock/key/remove', { id: k.id }); await redraw(); }) }, 'Remove')));
    body.replaceChildren(h('p', {}, 'On, with a ' + secretName() + '.'),
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(lockNow) }, 'Lock now'), h('button', { onclick: () => newSecret(redraw) }, 'Change…'), h('button', { onclick: () => oneSecret('Turn the lock off?', async current => { await api('lock/off', { current }); await redraw(); toast('The lock is off.'); }) }, 'Turn off…')),
      h('h3', {}, 'When it asks on this device'), open.el, h('label', { className: 'slide' }, h('span', {}, 'After being away for'), away), danger.el, h('p', { className: 'dim' }, 'It always asks when someone switches to ' + person(me.name) + ', so nobody else on this device can.'), all.el,
      h('div', { className: 'bar' }, h('button', { onclick: tryIt(async () => { await api('lock/when', { open: open.i.checked, away: +away.value, danger: danger.i.checked, all: all.i.checked }); await redraw(); toast('Saved.'); }) }, 'Save when it asks')),
      h('h3', {}, 'Touch ID, fingerprint, face, Windows Hello'), ...keys,
      canPasskey() ? h('div', { className: 'bar' }, h('button', { onclick: () => oneSecret('Add a passkey', async current => { await addPasskey(current); await redraw(); toast('Passkey added.'); }) }, 'Add a passkey for this browser…'))
        : h('p', { className: 'dim' }, 'Passkeys work in browsers that have them, at Frontarr’s https address.'),
      h('p', { className: 'dim' }, 'Your ' + secretName() + ' always works as well. Your finger and face never leave the device.'));
  };
  draw();
}
