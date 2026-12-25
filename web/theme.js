// Themes: the ready-made ones, a person's own, and the page to make them.
// Loaded before app.js, which has h, field, keep, toast and the rest.
//
// An own theme: {id:"own-…", name, group:"Dark"|"Light", bg, panel, line, text,
// dim, accent, side, button, radius, gap, font, css}. The Mac and Android apps
// read them from the same place (the settings, "themes") and use the colours.
const themeColors = [['bg', 'Background'], ['side', 'Sidebar'], ['panel', 'Cards'], ['text', 'Text'], ['dim', 'Dim text'], ['button', 'Buttons'], ['accent', 'Highlight'], ['line', 'Borders']];
const themeFonts = { '': ['The usual', ''], rounded: ['Rounded', 'ui-rounded,"SF Pro Rounded","Arial Rounded MT Bold",system-ui,sans-serif'], serif: ['Serif', 'ui-serif,Georgia,"Times New Roman",serif'], mono: ['Fixed width', 'ui-monospace,Menlo,Consolas,monospace'] };
const themeCssMost = 16000, themesMost = 30;
const isHex = v => typeof v === 'string' && /^#[0-9a-f]{6}$/i.test(v);
const plumTheme = { id: 'plum', name: 'Plum', group: 'Dark', bg: '#17121f', panel: '#231c2e', line: '#3a3048', text: '#f4eef8', dim: '#b0a4be', accent: '#a9c7ff' };
// All ready-made themes are in themes.json, which the Mac and Android apps read too.
let readyThemes = [plumTheme];
const themesReady = fetch('themes.json').then(r => r.json()).then(l => { readyThemes = l; }).catch(() => {});

// ---- colours ----
const rgbOf = c => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16));
const hexOf = a => '#' + a.map(v => Math.round(Math.min(255, Math.max(0, v))).toString(16).padStart(2, '0')).join('');
const lumOf = c => { const [r, g, b] = rgbOf(c).map(v => v / 255).map(v => v <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); return .2126 * r + .7152 * g + .0722 * b; };
const contrast = (a, b) => { const x = lumOf(a), y = lumOf(b); return (Math.max(x, y) + .05) / (Math.min(x, y) + .05); };
const blend = (a, b, n) => { const y = rgbOf(b); return hexOf(rgbOf(a).map((v, i) => v + (y[i] - v) * n)); };
const onColor = c => lumOf(c) > .18 ? '#000000' : '#ffffff'; // whichever is easier to read
// readable moves a colour towards black or white until it can be read on all of these.
function readable(c, on, least) {
  const worst = x => Math.min(...on.map(o => contrast(x, o)));
  if (worst(c) >= least) return c;
  for (let n = .05; n <= 1.001; n += .05) for (const to of ['#ffffff', '#000000']) if (worst(blend(c, to, n)) >= least) return blend(c, to, n);
  return worst('#ffffff') > worst('#000000') ? '#ffffff' : '#000000';
}
const themeChecks = t => [['text', 'Text', 4.5, ['bg', 'panel', 'side', 'button']], ['dim', 'Dim text', 3, ['bg', 'panel', 'side']], ['accent', 'The highlight', 3, ['bg', 'panel']]]
  .map(([k, name, least, on]) => ({ k, name, least, on: on.filter(o => contrast(t[k], t[o] || t.bg) < least), all: on.map(o => t[o] || t.bg) })).filter(x => x.on.length);

// cleanTheme keeps what a theme may hold, from a file, a paste or another device.
function cleanTheme(x) {
  if (!x || typeof x !== 'object' || !['bg', 'panel', 'line', 'text', 'dim', 'accent'].every(k => isHex(x[k]))) return null;
  const t = { id: /^own-[a-z0-9]{4,20}$/.test(x.id) ? x.id : newThemeId(), name: String(x.name || 'My theme').trim().slice(0, 40) || 'My theme', group: lumOf(x.bg) > .18 ? 'Light' : 'Dark' };
  for (const [k] of themeColors) if (isHex(x[k])) t[k] = x[k].toLowerCase();
  if (x.radius != null && +x.radius >= 0 && +x.radius <= 28) t.radius = Math.round(+x.radius);
  if (x.gap != null && +x.gap >= 4 && +x.gap <= 40) t.gap = Math.round(+x.gap);
  if (x.font && Object.hasOwn(themeFonts, x.font)) t.font = x.font;
  if (typeof x.css === 'string' && x.css.trim()) t.css = x.css.slice(0, themeCssMost);
  return t;
}
const newThemeId = () => 'own-' + Array.from(crypto.getRandomValues(new Uint8Array(6)), v => (v % 36).toString(36)).join('') + Date.now().toString(36).slice(-4);
const ownThemes = () => (Array.isArray(prefs().themes) ? prefs().themes : []).map(cleanTheme).filter(Boolean);
const findTheme = id => ownThemes().find(t => t.id === id) || readyThemes.find(t => t.id === id) || null;
// With "Follow this device", the light theme takes over while the device is light.
const deviceLight = matchMedia('(prefers-color-scheme: light)');
const usingLight = () => !!prefs().followDevice && deviceLight.matches;
const themeNow = () => (usingLight() ? findTheme(prefs().themeLight) || findTheme('paper') : findTheme(prefs().theme)) || plumTheme;
deviceLight.addEventListener('change', () => { if (me && me.signedIn && prefs().followDevice) { look(); const b = document.querySelector('.theme-part'); if (b && b.querySelector('.themes')) b.redraw(); } });
let themeDraft = null; // the one being changed, shown before it's saved

const safeLook = () => new URLSearchParams(location.search).has('safe');
function paintTheme() {
  const p = prefs(), t = safeLook() ? plumTheme : themeDraft || themeNow(), r = document.documentElement;
  const set = (k, v) => v === '' || v == null ? r.style.removeProperty(k) : r.style.setProperty(k, v);
  const accent = !themeDraft && !usingLight() && !safeLook() && isHex(p.accent) ? p.accent : t.accent;
  for (const k of ['bg', 'panel', 'line', 'text', 'dim', 'side', 'button']) set('--' + k, t[k]);
  set('--accent', accent); set('--on-accent', onColor(accent));
  set('--radius', t.radius == null ? '' : t.radius + 'px'); set('--gap', t.gap == null ? '' : t.gap + 'px'); set('--font', t.font ? themeFonts[t.font][1] : '');
  set('color-scheme', t.group === 'Light' ? 'light' : 'dark');
  paintCss();
}

// ---- own CSS ----
// It never applies to signing in, the lock or Customize, so a mistake can
// always be undone there, and "?safe" in the address turns it off everywhere.
// It's read by the browser first and refused if it asks for anything from
// elsewhere; the page's Content-Security-Policy refuses that as well.
const cssSheet = new CSSStyleSheet();
let cssOn = '';
function paintCss() {
  const page = location.hash.replace(/^#\/?/, '').split('/')[0];
  const t = me && me.signedIn && !me.locked && !topbar.hidden && !safeLook() && page !== 'settings' ? themeNow() : {};
  const css = t.css && !checkCss(t.css).some(x => x.stop) ? t.css : '';
  if (css === cssOn) return;
  cssOn = css; cssSheet.replaceSync(css);
  document.adoptedStyleSheets = css ? [cssSheet] : [];
}
// checkCss gives [{line, text, stop}]: stop means none of it is used.
function checkCss(css) {
  const out = [], say = (line, text, stop) => out.push({ line, text, stop: !!stop });
  // Comments and quoted text go, line breaks stay, so the line numbers are right.
  const blank = s => s.replace(/[^\n]/g, ' ');
  let src = css.replace(/\/\*[\s\S]*?\*\//g, blank);
  const open = src.indexOf('/*');
  if (open >= 0) { say(src.slice(0, open).split('\n').length, 'This comment is never closed with */', true); src = src.slice(0, open); }
  const bare = src.replace(/"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'/g, s => '"' + ' '.repeat(s.length - 2) + '"');
  let line = 1, start = 0, startLine = 1;
  const stack = [];
  const decl = (a, b, at) => {
    const s = src.slice(a, b).trim(); if (!s) return;
    const n = at + (src.slice(a, b).match(/^\s*/)[0].match(/\n/g) || []).length, i = s.indexOf(':');
    if (i < 1) return say(n, '“' + s.slice(0, 40) + '” isn’t a setting. It needs a name, a colon and a value.');
    const k = s.slice(0, i).trim(), v = s.slice(i + 1).replace(/!\s*important\s*$/i, '').trim();
    if (!v) return say(n, k + ' has no value.');
    if (!k.startsWith('--') && !CSS.supports(k, v)) say(n, CSS.supports(k, 'inherit') ? 'This browser doesn’t understand “' + v.slice(0, 40) + '” for ' + k + '.' : 'There is no setting called “' + k.slice(0, 40) + '”.');
  };
  for (let i = 0; i < bare.length; i++) {
    const c = bare[i];
    if (c === '{') {
      const head = src.slice(start, i).trim(), n = startLine + (src.slice(start, i).match(/^\s*/)[0].match(/\n/g) || []).length;
      const at = head.startsWith('@'), frames = stack.length && stack[stack.length - 1].frames;
      if (!head) say(n, 'There is no selector before {.');
      else if (at && !/^@(media|supports|keyframes|-webkit-keyframes|layer|container)\b/i.test(head)) say(n, head.split(/[\s{]/)[0] + ' can’t be used here.', true);
      else if (!at && !frames && !stack.some(x => x.rule) && !CSS.supports('selector(' + head.split(',')[0].trim() + ')')) say(n, 'This browser doesn’t understand the selector “' + head.slice(0, 40) + '”.');
      stack.push({ line, rule: !at, frames: /^@(-webkit-)?keyframes/i.test(head) }); start = i + 1; startLine = line;
    } else if (c === '}') {
      if (!stack.length) { say(line, 'This } closes nothing.', true); start = i + 1; startLine = line; continue; }
      if (stack[stack.length - 1].rule) decl(start, i, startLine);
      stack.pop(); start = i + 1; startLine = line;
    } else if (c === ';') {
      if (stack.length && stack[stack.length - 1].rule) decl(start, i, startLine);
      else if (/^\s*@import/i.test(src.slice(start, i))) say(line, '@import can’t be used: a theme can’t load anything.', true);
      else if (src.slice(start, i).trim()) say(line, 'This is outside any { }.');
      start = i + 1; startLine = line;
    } else if (c === '\n') line++;
  }
  if (stack.length) say(stack[stack.length - 1].line, 'This { is never closed.', true);
  else if (src.slice(start).trim()) say(startLine, 'This is outside any { }.');
  // What the browser made of it: names written with escapes are plain here.
  const loads = /url\(|image-set\(|(^|[^-\w])(src|image)\(/i;
  if (loads.test(bare)) say(bare.slice(0, bare.search(loads) + 1).split('\n').length, 'A theme can’t load pictures, fonts or anything else.', true);
  else try {
    const s = new CSSStyleSheet(); s.replaceSync(css);
    const text = [...s.cssRules].map(x => x.cssText).join('\n').replace(/"(?:\\.|[^"\\])*"/g, '""');
    if (loads.test(text)) say(1, 'A theme can’t load pictures, fonts or anything else.', true);
  } catch { say(1, 'This browser can’t read it.', true); }
  return out.sort((a, b) => a.line - b.line);
}

// ---- Customize > Theme ----
function saveThemes(l, more) { keep({ themes: l, ...more }); }
function themePart() {
  const box = h('div', { className: 'theme-part' });
  let find = '';
  const draw = focus => {
    const p = prefs(), now = themeNow(), own = ownThemes(), light = usingLight(), at = light ? 'themeLight' : 'theme';
    const list = h('div', { className: 'swatches', role: 'radiogroup', 'aria-label': 'Theme' });
    const pick = t => { themeDraft = null; keep(light ? { themeLight: t.id } : { theme: t.id, accent: '' }); draw(t.id); };
    const swatch = t => { const b = h('button', { role: 'radio', 'aria-checked': String(now.id === t.id), style: 'background:' + t.bg + ';color:' + t.text + ';border-color:' + t.line, onclick: () => pick(t) }, h('i', { style: 'background:' + t.accent }), t.name); if (focus === t.id) setTimeout(() => b.focus({ preventScroll: true })); return b; };
    const fill = () => {
      const f = find.trim().toLowerCase(), hit = t => !f || (t.name + ' ' + t.group).toLowerCase().includes(f);
      const groups = [['Yours', own], ...['Dark', 'True black', 'Light'].map(g => [g, readyThemes.filter(t => t.group === g)])].map(([g, l]) => [g, l.filter(hit)]).filter(([, l]) => l.length);
      list.replaceChildren(...groups.length ? groups.flatMap(([g, l]) => [h('h3', {}, g), ...l.map(swatch)]) : [h('p', { className: 'dim' }, 'No theme is called that.')]);
    };
    fill();
    const mine = own.find(t => t.id === now.id);
    const accent = field('Accent colour', h('input', { type: 'color', value: isHex(p.accent) ? p.accent : now.accent, oninput: e => keep({ accent: e.target.value }) }));
    const followed = h('label', { className: 'tick' }, h('input', { type: 'checkbox', checked: !!p.followDevice, onchange: e => { keep({ followDevice: e.target.checked }); draw(); } }), h('span', {}, 'Follow this device’s light or dark', h('small', { className: 'dim' }, 'A light theme while the device is light, and the usual one while it’s dark')));
    const lights = [...own, ...readyThemes].filter(t => t.group === 'Light');
    const all = h('details', { className: 'rules themes', open: box.dataset.open === '1', ontoggle: e => { box.dataset.open = e.target.open ? '1' : ''; } },
      h('summary', {}, h('i', { className: 'dot', style: 'background:' + now.accent }), now.name + (light ? ' (light)' : '')),
      field('Find a theme', h('input', { type: 'search', placeholder: 'Find a theme', value: find, oninput: e => { find = e.target.value; fill(); } })), list);
    box.replaceChildren(...[all,
      h('div', { className: 'bar' }, mine ? h('button', { className: 'main-btn', onclick: () => edit(mine) }, 'Change “' + mine.name + '”') : null,
        h('button', { onclick: () => edit({ ...now, id: newThemeId(), name: freeName(now.name + (own.length || now.id.startsWith('own-') ? ' copy' : ', my way')), ...(!light && isHex(p.accent) ? { accent: p.accent } : {}) }, true) }, 'Make my own from “' + now.name + '”'),
        h('button', { onclick: () => bringIn() }, 'Bring in a theme')),
      light || mine ? null : h('label', { className: 'slide' }, h('span', {}, 'Accent colour'), accent),
      followed, p.followDevice ? h('label', { className: 'slide' }, h('span', {}, 'While the device is light'), pickList('Theme while the device is light', lights.map(t => [t.id, t.name]), (findTheme(p.themeLight) || findTheme('paper') || lights[0]).id, e => { keep({ themeLight: e.target.value }); draw(); })) : null].filter(Boolean));
  };
  const freeName = n => { const has = new Set(ownThemes().map(t => t.name)); let x = n.slice(0, 36), i = 2; while (has.has(x)) x = n.slice(0, 33) + ' ' + i++; return x; };
  const room = () => { if (ownThemes().length >= themesMost) throw new Error('That’s ' + themesMost + ' themes of your own, the most there can be. Delete one first.'); };

  function bringIn() {
    const text = field('Theme text', h('textarea', { rows: 6, placeholder: 'Paste a theme here', style: 'width:100%' }));
    const take = s => {
      let v; try { v = JSON.parse(s); } catch { throw new Error('That isn’t a Frontarr theme.'); }
      const t = cleanTheme(v && v.frontarrTheme); if (!t) throw new Error('That isn’t a Frontarr theme.');
      room(); edit({ ...t, id: newThemeId(), name: freeName(t.name) }, true);
      if (t.css) toast('This theme has CSS of its own. Look through it before you save.', 7000);
    };
    box.replaceChildren(h('h3', {}, 'Bring in a theme'), h('p', { className: 'dim' }, 'Paste what someone copied for you, or choose the file.'), text,
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async () => take(text.value)) }, 'Look at it'),
        h('label', { className: 'btn' }, 'Choose a file', h('input', { type: 'file', accept: '.json', className: 'sr', onchange: tryIt(async e => { const f = e.target.files[0]; if (f) take(await f.text()); }) })),
        h('button', { onclick: () => draw() }, 'Cancel')));
    text.focus();
  }

  function edit(from, fresh) {
    const t = cleanTheme(from); t.side ||= t.bg; t.button ||= t.panel;
    const was = leave; leave = () => { themeDraft = null; if (was) was(); };
    themeDraft = t;
    const warn = h('div', { role: 'status' }), errors = h('ul', { className: 'css-errors' }), inputs = {};
    const sampleSheet = new CSSStyleSheet();
    const name = field('Name', h('input', { value: t.name, maxlength: 40, style: 'padding:8px 14px', oninput: () => { t.name = name.value; } }));
    const paint = () => {
      t.group = lumOf(t.bg) > .18 ? 'Light' : 'Dark'; look();
      const bad = themeChecks(t);
      warn.replaceChildren(...bad.map(x => h('p', { className: 'bad' }, x.name + ' is hard to read on ' + x.on.map(o => themeColors.find(c => c[0] === o)[1].toLowerCase()).join(' and ') + '. ',
        h('button', { onclick: () => { t[x.k] = readable(t[x.k], x.all, x.least); inputs[x.k].value = t[x.k]; paint(); } }, 'Make it readable'))));
    };
    const css = field('CSS', h('textarea', { rows: 8, spellcheck: 'false', maxlength: themeCssMost, className: 'code', placeholder: '.pic { box-shadow: 0 6px 18px #0008; }', oninput: () => { clearTimeout(css.wait); css.wait = setTimeout(checked, 250); } }));
    css.value = t.css || '';
    const checked = () => {
      const v = css.value; if (v.trim()) t.css = v; else delete t.css;
      const bad = v.trim() ? checkCss(v) : [];
      errors.replaceChildren(...bad.map(x => h('li', { className: 'bad' }, 'Line ' + x.line + ': ' + x.text)), ...(bad.some(x => x.stop) ? [h('li', { className: 'dim' }, 'None of the CSS is used until this is fixed.')] : []));
      sampleSheet.replaceSync(v.trim() && !bad.some(x => x.stop) ? '@scope (.theme-sample) {\n' + v + '\n}' : '');
      document.adoptedStyleSheets = [sampleSheet];
    };
    const slider = (k, label, min, max, def) => { const v = h('span', { className: 'time' }, (t[k] ?? def) + ' px'); return h('label', { className: 'slide' }, h('span', {}, label), h('input', { type: 'range', min, max, value: t[k] ?? def, oninput: e => { t[k] = +e.target.value; v.textContent = t[k] + ' px'; paint(); } }), v); };
    const done = () => { leave = was; themeDraft = null; document.adoptedStyleSheets = []; cssOn = ''; look(); };
    const flip = () => { // the same hues, dark for light
      const turn = c => { const [r, g, b] = rgbOf(c).map(v => v / 255), hi = Math.max(r, g, b), lo = Math.min(r, g, b), d = hi - lo, l = 1 - (hi + lo) / 2, s = d ? d / (1 - Math.abs(hi + lo - 1)) : 0;
        const H = !d ? 0 : hi === r ? ((g - b) / d + 6) % 6 : hi === g ? (b - r) / d + 2 : (r - g) / d + 4, C = (1 - Math.abs(2 * l - 1)) * s, X = C * (1 - Math.abs(H % 2 - 1)), m = l - C / 2;
        return hexOf([[C, X, 0], [X, C, 0], [0, C, X], [0, X, C], [X, 0, C], [C, 0, X]][Math.floor(H) % 6].map(v => (v + m) * 255)); };
      const n = { ...t, id: newThemeId() }; for (const [k] of themeColors) n[k] = turn(t[k]);
      for (const x of themeChecks(n)) n[x.k] = readable(n[x.k], x.all, x.k === 'text' ? 7 : 4.5);
      return n;
    };
    const store = tryIt(async () => {
      const x = cleanTheme({ ...t, name: name.value }), l = ownThemes(), i = l.findIndex(y => y.id === x.id);
      if (i < 0) room();
      if (i < 0) l.push(x); else l[i] = x;
      const light = usingLight(); done(); saveThemes(l, light && x.group === 'Light' ? { themeLight: x.id } : { theme: x.id, accent: '' }); draw(); toast('“' + x.name + '” is saved, on all your devices.');
    });
    const asText = () => JSON.stringify({ frontarrTheme: (({ id, ...x }) => x)(cleanTheme({ ...t, name: name.value })) }, null, 1);
    const poster = (n, c) => h('div', { className: 'card' }, h('div', { className: 'pic' }, n), h('div', { className: 'card-title' }, n), h('div', { className: 'dim' }, c));
    box.replaceChildren(
      h('label', { className: 'slide' }, h('span', {}, 'Name'), name),
      h('div', { className: 'theme-edit' },
        h('div', { className: 'theme-colors' }, themeColors.map(([k, label]) => h('label', {}, inputs[k] = field(label, h('input', { type: 'color', value: t[k], oninput: e => { t[k] = e.target.value; paint(); } })), label))),
        h('div', { className: 'theme-sample', 'aria-label': 'What it looks like' }, h('div', { className: 'bar', style: 'margin-top:0' }, h('button', { className: 'main-btn', type: 'button' }, 'Play'), h('button', { type: 'button' }, 'Trailer'), h('span', {}, 'Text'), h('span', { className: 'dim' }, 'Dim text')), h('div', { className: 'strip' }, poster('First film', '2024'), poster('Second film', '1999'), poster('Third film', '2011')))),
      warn,
      slider('radius', 'Corners', 0, 28, 8), slider('gap', 'Space between posters', 4, 40, 16),
      h('label', { className: 'slide' }, h('span', {}, 'Letters'), pickList('Letters', Object.entries(themeFonts).map(([k, v]) => [k, v[0]]), t.font || '', e => { if (e.target.value) t.font = e.target.value; else delete t.font; paint(); })),
      h('details', { className: 'rules', open: !!t.css }, h('summary', {}, 'CSS, for more'),
        h('p', { className: 'dim' }, 'Works on the web only: the Mac and Android apps don’t use CSS. They take the colours and letters above. You can use --bg, --side, --panel, --text, --dim, --button, --accent, --line, --radius, --gap and --card (poster width).'),
        h('p', { className: 'dim' }, 'It shows in the sample above as you type, and on the other pages once saved. This page and signing in never use it. If something goes wrong, come back here, or put ?safe in the address before the #.'),
        css, errors),
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: store }, 'Save'), h('button', { onclick: () => { done(); draw(); } }, 'Cancel'),
        h('button', { onclick: tryIt(async () => { const n = flip(); done(); edit({ ...n, name: freeName(name.value.replace(/ \((light|dark)\)$/, '') + (n.group === 'Light' || lumOf(n.bg) > .18 ? ' (light)' : ' (dark)')) }, true); }) }, t.group === 'Light' ? 'Make a dark version' : 'Make a light version'),
        h('button', { onclick: tryIt(async () => { try { await navigator.clipboard.writeText(asText()); } catch { throw new Error('This browser didn’t let Frontarr copy it. Save it as a file instead.'); } toast('Copied. Whoever gets it can paste it under “Bring in a theme”.'); }) }, 'Copy'),
        h('button', { onclick: () => { const a = h('a', { href: URL.createObjectURL(new Blob([asText()], { type: 'application/json' })), download: 'frontarr-theme.json' }); a.click(); URL.revokeObjectURL(a.href); } }, 'Save as a file'),
        fresh ? null : h('button', { onclick: () => { if (!confirm('Delete “' + t.name + '”?')) return; const l = ownThemes().filter(y => y.id !== t.id), p = prefs(); done(); saveThemes(l, { ...(p.theme === t.id ? { theme: 'plum' } : {}), ...(p.themeLight === t.id ? { themeLight: '' } : {}) }); draw(); } }, 'Delete')));
    paint(); checked(); name.focus({ preventScroll: true });
  }
  box.redraw = () => draw();
  draw(); return box;
}
