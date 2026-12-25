'use strict';
// Translations. The pages are written in English; this turns what is shown
// into the chosen language as it goes on screen, from one dictionary per
// language in /lang (English sentence -> translated sentence). Text with no
// translation stays in English. Names of films, shows and people are left
// alone. The same dictionaries are used by the Mac and Android apps.
//
// The language is kept on this device: "auto" follows the browser.
const I18N = (() => {
  const langs = [['en', 'English'], ['es', 'Español']];
  let exact = null, pats = [], frag = {}, byFirst = {};
  const seen = new WeakMap(), cache = new Map();
  const letter = c => c !== undefined && /[\p{L}\p{N}]/u.test(c);
  const choice = () => { try { return localStorage.getItem('lang') || 'auto'; } catch (e) { return 'auto'; } };
  const current = () => {
    const c = choice();
    if (c !== 'auto') return langs.some(l => l[0] === c) ? c : 'en';
    for (const n of navigator.languages || [navigator.language || 'en']) {
      const two = String(n).slice(0, 2).toLowerCase();
      if (langs.some(l => l[0] === two)) return two;
    }
    return 'en';
  };

  // use takes a dictionary: {"English": "Translated", …}. A key with {} in it
  // stands for a sentence with values in those places.
  // pieces are parts of sentences that a value is joined to ("12 " + "results").
  function use(strings, parts) {
    exact = {}; pats = []; frag = {}; byFirst = {}; cache.clear();
    const piece = (key, val) => { if (!frag[key]) (byFirst[key[0]] = byFirst[key[0]] || []).push(key); frag[key] = val; };
    for (const [k, v] of Object.entries(parts || {})) { const key = k.trim(), val = String(v).trim(); if (key && val) { exact[key] = val; if (/[^\p{L}]/u.test(key)) piece(key, val); } } // a lone word is only for "12 results"
    for (const [k, v] of Object.entries(strings)) {
      const key = k.trim(), val = String(v).trim();
      if (!key || !val) continue;
      if (key.includes('{}')) {
        const re = new RegExp('^' + key.split('{}').map(p => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('([\\s\\S]+?)') + '$');
        pats.push([re, val]);
        continue;
      }
      exact[key] = val;
      // Also part of a longer sentence ("Added to " + a name): only when it
      // is plainly a piece, so a film's name is never changed word by word.
      if ((key.length >= 10 && key.includes(' ')) || (key.length >= 4 && /[:.,]$/.test(key))) piece(key, val);
    }
    for (const l of Object.values(byFirst)) l.sort((a, b) => b.length - a.length);
    pats.sort((a, b) => b[0].source.length - a[0].source.length);
  }
  function pieces(s) {
    let out = '', i = 0, hit = false;
    while (i < s.length) {
      const list = (i === 0 || !letter(s[i - 1]) || !letter(s[i])) && byFirst[s[i]];
      let m = null;
      if (list) for (const k of list) if (s.startsWith(k, i) && !(letter(k[k.length - 1]) && letter(s[i + k.length]))) { m = k; break; }
      if (m) { out += frag[m]; i += m.length; hit = true; } else out += s[i++];
    }
    return hit ? out : null;
  }
  function one(s) {
    if (cache.has(s)) return cache.get(s);
    let t = exact[s];
    if (t === undefined) {
      const n = /^(\d[\d.,\s]*) (.+)$/.exec(s); // "12 results"
      if (n && exact[n[2]] !== undefined) t = n[1] + ' ' + exact[n[2]];
    }
    if (t === undefined) for (const [re, to] of pats) { const x = re.exec(s); if (x) { let i = 1; t = to.replace(/\{\}/g, () => { const v = x[i++]; return pieces(v) || v; }); break; } }
    if (t === undefined) t = pieces(s);
    if (cache.size > 4000) cache.clear();
    cache.set(s, t == null ? null : t);
    return t;
  }
  // tr translates one piece of text, keeping the spaces around it.
  function tr(s) {
    if (!exact || typeof s !== 'string' || !/[A-Za-z]{2}/.test(s)) return s;
    const m = /^(\s*)([\s\S]*?)(\s*)$/.exec(s), t = one(m[2]);
    return t == null ? s : m[1] + t + m[3];
  }

  // What isn't the app's own words: titles on posters and title pages, what
  // someone is typing, code.
  const skip = el => !el || !!el.closest('a.card, .pic, .hero h1, .hero a.dim, script, style, textarea, code, pre, [contenteditable], [data-keep]');
  const attrs = ['placeholder', 'title', 'aria-label', 'alt'];
  function text(n) {
    if (seen.get(n) === n.nodeValue || skip(n.parentElement)) return;
    const t = tr(n.nodeValue);
    seen.set(n, t);
    if (t !== n.nodeValue) n.nodeValue = t;
  }
  function attr(el, a) {
    const v = el.getAttribute(a);
    if (!v || skip(el)) return;
    const k = 'tr' + a.replace(/-/g, ''), t = tr(v);
    if (el.dataset[k] === v) return;
    el.dataset[k] = t;
    if (t !== v) el.setAttribute(a, t);
  }
  function walk(root) {
    if (root.nodeType === 3) return text(root);
    if (root.nodeType !== 1) return;
    const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
    for (let n = root; n; n = w.nextNode()) {
      if (n.nodeType === 3) text(n);
      else for (const a of attrs) if (n.hasAttribute(a)) attr(n, a);
    }
  }
  function watch() {
    walk(document.body);
    new MutationObserver(list => {
      for (const m of list) {
        if (m.type === 'characterData') text(m.target);
        else if (m.type === 'attributes') attr(m.target, m.attributeName);
        else m.addedNodes.forEach(walk);
      }
    }).observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: attrs });
    // The browser's own question boxes.
    for (const f of ['confirm', 'alert', 'prompt']) { const was = window[f].bind(window); window[f] = (msg, ...rest) => was(tr(String(msg)), ...rest); }
  }

  const lang = current();
  document.documentElement.lang = lang;
  const ready = lang === 'en' ? Promise.resolve() : fetch('/lang/' + lang + '.json').then(r => r.ok ? r.json() : Promise.reject()).then(j => {
    use(j.strings || {}, j.pieces);
    if (document.body) watch(); else addEventListener('DOMContentLoaded', watch);
  }).catch(() => { });

  // picker is the choice of language, for Customize. Changing it loads the page again.
  function picker() {
    const s = document.createElement('select');
    s.setAttribute('aria-label', 'Language');
    s.dataset.keep = '';
    for (const [v, n] of [['auto', 'Same as this device'], ...langs]) { const o = document.createElement('option'); o.value = v; o.textContent = v === 'auto' ? tr(n) : n; s.append(o); }
    s.value = choice();
    s.onchange = () => { try { localStorage.setItem('lang', s.value); } catch (e) { } location.reload(); };
    return s;
  }
  return { tr, use, lang, langs, picker, ready };
})();
if (typeof module !== 'undefined') module.exports = I18N;
