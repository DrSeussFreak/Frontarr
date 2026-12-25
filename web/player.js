'use strict';
// The fuller player: subtitles drawn here (so they can be styled and shifted),
// pictures while scrubbing, sound options, lyrics. The plain parts at the top
// have no page in them, so they can be tested on their own.

// stamp reads 01:02:03,456 or 02:03.45 or 1:02:03.45 as seconds.
function subStamp(s) {
  const m = /^\s*(?:(\d+):)?(\d+):(\d+(?:[.,]\d+)?)\s*$/.exec(s);
  return m ? (+(m[1] || 0)) * 3600 + (+m[2]) * 60 + parseFloat(m[3].replace(',', '.')) : NaN;
}
const subClean = t => t.replace(/\{\\[^}]*\}/g, '').replace(/<\/?[a-zA-Z][^>]*>/g, '').replace(/\\[Nn]/g, '\n').replace(/\\h/g, ' ').trim();

// parseSubs turns an SRT, WebVTT or ASS/SSA file into [{start,end,text}], in seconds, in order.
function parseSubs(text, codec) {
  text = String(text || '').replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
  const out = [];
  if (/^(ass|ssa)$/.test(codec) || /^\[Script Info\]/m.test(text)) {
    let cols = null;
    for (const line of text.split('\n')) {
      if (/^Format:/.test(line) && /Text\s*$/.test(line)) cols = line.slice(7).split(',').map(c => c.trim().toLowerCase());
      const m = /^Dialogue:\s*(.*)$/.exec(line);
      if (!m || !cols) continue;
      const p = m[1].split(','), f = p.slice(0, cols.length - 1).concat(p.slice(cols.length - 1).join(','));
      const start = subStamp(f[cols.indexOf('start')]), end = subStamp(f[cols.indexOf('end')]), words = subClean(f[cols.length - 1] || '');
      if (isFinite(start) && isFinite(end) && words) out.push({ start, end, text: words });
    }
  } else {
    for (const block of text.split(/\n{2,}/)) {
      const lines = block.split('\n'), i = lines.findIndex(l => l.includes('-->'));
      if (i < 0) continue;
      const [a, b] = lines[i].split('-->'), start = subStamp(a), end = subStamp((b || '').trim().split(/\s+/)[0]), words = subClean(lines.slice(i + 1).join('\n'));
      if (isFinite(start) && isFinite(end) && words) out.push({ start, end, text: words });
    }
  }
  return out.sort((x, y) => x.start - y.start);
}
// subsAt: the lines to show at a moment, shifted by delay seconds (plus = later).
const subsAt = (cues, t, delay) => cues.filter(c => t >= c.start + (delay || 0) && t < c.end + (delay || 0)).map(c => c.text).join('\n');

// parseLyrics reads LRC ("[01:02.50]words") into [{at,text}]; plain words come back as lines with no times.
function parseLyrics(text) {
  const lines = String(text || '').replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').split('\n'), out = [];
  let timed = false, shift = 0;
  for (const line of lines) {
    const off = /^\[offset:\s*([+-]?\d+)\]/i.exec(line); if (off) { shift = -off[1] / 1000; continue; }
    const stamps = []; let rest = line, m;
    while ((m = /^\s*\[(\d+):(\d+(?:[.:]\d+)?)\]/.exec(rest))) { stamps.push(+m[1] * 60 + parseFloat(m[2].replace(':', '.'))); rest = rest.slice(m[0].length); }
    if (stamps.length) { timed = true; for (const at of stamps) out.push({ at, text: rest.replace(/<\d+:\d+(?:\.\d+)?>/g, '').trim() }); }
    else if (!/^\s*\[[a-z#]+:.*\]\s*$/i.test(line)) out.push({ at: -1, text: line.trim() });
  }
  if (!timed) return { synced: false, lines: out.filter((l, i) => l.text || (i && out[i - 1].text)) };
  return { synced: true, lines: out.filter(l => l.at >= 0).map(l => ({ at: Math.max(0, l.at + shift), text: l.text })).sort((a, b) => a.at - b.at) };
}
// lyricAt: which line is being sung at t seconds (-1 before the first).
function lyricAt(lines, t) { let k = -1; for (let i = 0; i < lines.length && lines[i].at <= t; i++) k = i; return k; }

// evenVolume: how far to turn a song down so every song sounds as loud as the
// next. Plex gives the change in dB; a browser can only turn down, never up.
function evenVolume(loud, mode) {
  if (!loud || !mode || mode === 'off') return 1;
  const db = mode === 'album' && loud.albumGain ? loud.albumGain : loud.gain;
  return isFinite(db) && db ? Math.max(0.05, Math.min(1, Math.pow(10, db / 20))) : 1;
}

if (typeof module !== 'undefined') module.exports = { parseSubs, subsAt, parseLyrics, lyricAt, evenVolume, subStamp };

// ---- the page parts ----

const SUB_SIZES = [['0.75', 'Small'], ['1', 'Medium'], ['1.3', 'Large'], ['1.7', 'Very large']];
const SUB_COLOURS = [['#ffffff', 'White'], ['#ffe14d', 'Yellow'], ['#7dffb0', 'Green'], ['#8fd3ff', 'Blue'], ['#d0d0d0', 'Grey']];
const SUB_BACKS = [['shadow', 'Shadow only'], ['outline', 'Outline'], ['box', 'Dark box'], ['solid', 'Black box']];
const subStyle = () => ({ size: '1', colour: '#ffffff', back: 'shadow', place: 'bottom', delay: 0, ...(prefs().subs || {}) });

// subLayer draws the film's subtitles over the picture. set() takes the cues; tick(t) shows the right ones.
function subLayer() {
  const el = h('div', { className: 'subs', 'aria-live': 'off' }), line = h('span'); el.append(line);
  let cues = [], last = null;
  const look = () => {
    const s = subStyle();
    el.dataset.back = s.back; el.dataset.place = s.place;
    line.style.color = s.colour; line.style.fontSize = 'calc(' + s.size + ' * clamp(16px, 3.4vw, 44px))';
  };
  look();
  return { el, look, has: () => cues.length > 0, set(c) { cues = c || []; last = null; line.textContent = ''; },
    tick(t) { const words = cues.length ? subsAt(cues, t, subStyle().delay / 1000) : ''; if (words !== last) { last = words; line.textContent = words; el.hidden = !words; } } };
}

// soundChain puts the film's sound through the browser's mixer, only once an
// option needs it: a delay (sound later than the picture) and an even level
// (quiet speech up, loud bangs down).
function soundChain(media) {
  let ctx, delay, squash, src;
  const want = () => { const p = prefs(); return (+localStorage.soundDelay > 0) || p.nightSound === true; };
  function apply() {
    if (!ctx && !want()) return;
    try {
      if (!ctx) {
        const AC = window.AudioContext || window.webkitAudioContext; if (!AC) return;
        ctx = new AC(); src = ctx.createMediaElementSource(media); delay = ctx.createDelay(2); squash = ctx.createDynamicsCompressor();
        squash.threshold.value = -32; squash.knee.value = 24; squash.ratio.value = 6; squash.attack.value = 0.01; squash.release.value = 0.4;
      }
      const p = prefs(); src.disconnect(); delay.disconnect(); squash.disconnect();
      delay.delayTime.value = Math.max(0, Math.min(2, (+localStorage.soundDelay || 0) / 1000));
      src.connect(delay); if (p.nightSound === true) { delay.connect(squash); squash.connect(ctx.destination); } else delay.connect(ctx.destination);
      if (ctx.state === 'suspended') ctx.resume();
    } catch (e) { toast('This browser can’t change the sound here: ' + e.message); }
  }
  return { apply, end() { if (ctx) ctx.close().catch(() => { }); } };
}

// scrubPictures shows Plex's small picture of the moment under the pointer on the position bar.
function scrubPictures(seek, base, total) {
  const img = h('img', { alt: '' }), when = h('span'), tip = h('div', { className: 'scrub', hidden: true }, img, when);
  let url = base, wait = 0, okay = true;
  const show = (frac, x) => {
    if (!url || !okay || !(total() > 0)) return;
    const t = Math.max(0, Math.min(total(), frac * total()));
    when.textContent = clock(t); tip.hidden = false;
    const w = seek.getBoundingClientRect(); tip.style.left = Math.max(90, Math.min(w.width - 90, x - w.left)) + 'px';
    clearTimeout(wait); wait = setTimeout(() => { img.src = url + Math.round(t * 1000); }, 60);
  };
  img.onerror = () => { okay = false; tip.hidden = true; };
  seek.addEventListener('mousemove', e => { const w = seek.getBoundingClientRect(); show((e.clientX - w.left) / w.width, e.clientX); });
  seek.addEventListener('input', () => { const w = seek.getBoundingClientRect(), f = +seek.value / (+seek.max || 1); show(f, w.left + f * w.width); });
  const hide = () => { tip.hidden = true; }; seek.addEventListener('mouseleave', hide); seek.addEventListener('change', hide); seek.addEventListener('blur', hide);
  return { el: tip, set(u) { url = u || ''; okay = true; if (!url) tip.hidden = true; } };
}

// playerOptions: one window for everything about subtitles and sound in a film.
function playerOptions(o) {
  const s = subStyle(), set = ch => { keep({ subs: { ...subStyle(), ...ch } }); o.subs.look(); say(); };
  const note = h('p', { className: 'dim' }), delayOut = h('output'), soundOut = h('output');
  const say = () => {
    const d = subStyle().delay, sd = +localStorage.soundDelay || 0;
    delayOut.textContent = d ? (d > 0 ? 'Subtitles ' + d / 1000 + ' s later' : 'Subtitles ' + -d / 1000 + ' s earlier') : 'Subtitles on time';
    soundOut.textContent = sd ? 'Sound ' + sd + ' ms later' : 'Sound on time';
    note.textContent = o.text ? 'These subtitles are drawn here, so every choice applies straight away.' : o.burnt ? 'These subtitles are part of the picture (they are pictures, or are kept inside the film’s file), so Plex draws them. Style and delay only apply to subtitles that come as their own text file.' : 'No subtitles are on.';
  };
  const row = (label, el) => h('label', { className: 'opt' }, h('span', {}, label), el);
  const nudge = by => () => set({ delay: Math.max(-10000, Math.min(10000, subStyle().delay + by)) });
  const d = ask('Subtitles and sound', h('h3', {}, 'Subtitle style'), note,
    row('Size', pickList('Subtitle size', SUB_SIZES, s.size, e => set({ size: e.target.value }))),
    row('Colour', pickList('Subtitle colour', SUB_COLOURS, s.colour, e => set({ colour: e.target.value }))),
    row('Behind the words', pickList('Behind the words', SUB_BACKS, s.back, e => set({ back: e.target.value }))),
    row('Place', pickList('Subtitle place', [['bottom', 'Bottom'], ['low', 'A little higher'], ['top', 'Top']], s.place, e => set({ place: e.target.value }))),
    h('h3', {}, 'Timing'),
    h('div', { className: 'bar' }, h('button', { onclick: nudge(-250), 'aria-label': 'Subtitles a quarter second earlier' }, '− 0.25 s'), h('button', { onclick: nudge(250), 'aria-label': 'Subtitles a quarter second later' }, '+ 0.25 s'), h('button', { onclick: () => set({ delay: 0 }) }, 'Reset'), delayOut),
    h('div', { className: 'bar' }, h('button', { onclick: () => { localStorage.soundDelay = Math.max(0, (+localStorage.soundDelay || 0) - 50); o.sound.apply(); say(); }, 'aria-label': 'Sound 50 milliseconds earlier' }, '− 50 ms'), h('button', { onclick: () => { localStorage.soundDelay = Math.min(2000, (+localStorage.soundDelay || 0) + 50); o.sound.apply(); say(); }, 'aria-label': 'Sound 50 milliseconds later' }, '+ 50 ms'), h('button', { onclick: () => { localStorage.soundDelay = 0; o.sound.apply(); say(); } }, 'Reset'), soundOut),
    h('p', { className: 'dim' }, 'A browser can only make the sound later than the picture, not earlier. The Android app does both.'),
    h('h3', {}, 'Sound'),
    h('label', { className: 'opt tick' }, h('input', { type: 'checkbox', checked: prefs().nightSound === true, onchange: e => { keep({ nightSound: e.target.checked }); o.sound.apply(); } }), h('span', {}, ' Even loudness: quiet speech up, loud moments down')),
    h('p', { className: 'dim' }, 'Not in a browser: matching the screen’s refresh rate to the film, and passing Dolby or DTS sound untouched to a receiver. Browsers don’t allow either. The Android app does both.'));
  say(); return d;
}

// lyricsPanel shows a song's words, following the song when Plex has timed lyrics.
function lyricsPanel(o) {
  const box = h('div', { className: 'lyrics', role: 'region', 'aria-label': 'Lyrics' }), list = h('div', { className: 'lyrics-lines' }), head = h('b', {}, 'Lyrics');
  box.append(h('div', { className: 'bar', style: 'margin:0;justify-content:space-between' }, head, h('button', { onclick: () => panel.close() }, 'Close')), list);
  let data = null, on = -1, forKey = '';
  const panel = {
    el: box, open: false,
    close() { panel.open = false; box.remove(); },
    async show(key, info) {
      panel.open = true; if (!box.isConnected) document.body.append(box);
      if (forKey === key && data) return; forKey = key; data = null; on = -1; list.scrollTop = 0;
      head.textContent = 'Lyrics · ' + info.title;
      if (!info.lyrics) { list.replaceChildren(h('p', { className: 'dim' }, 'Plex has no lyrics for this song. Plex finds lyrics for music with a Plex Pass, or reads a .lrc or .txt file kept next to the song.')); return; }
      list.replaceChildren(h('p', { className: 'dim' }, 'Getting the lyrics…'));
      try {
        const d = await api('text/' + key + '/' + info.lyrics.id); if (forKey !== key) return;
        data = parseLyrics(d.text);
        if (!data.lines.length) { list.replaceChildren(h('p', { className: 'dim' }, 'The lyrics file is empty.')); return; }
        list.replaceChildren(...(data.synced ? [] : [h('p', { className: 'dim' }, 'These lyrics have no timing, so they don’t follow the song.')]),
          ...data.lines.map(l => data.synced ? h('button', { className: 'lyric', onclick: () => o.seek(l.at) }, l.text || '♪') : h('p', { className: 'lyric' }, l.text || ' ')));
      } catch (e) { if (forKey === key) list.replaceChildren(h('p', { className: 'dim' }, e.message)); }
    },
    tick(t) {
      if (!panel.open || !data || !data.synced) return;
      const k = lyricAt(data.lines, t + 0.2); if (k === on) return; on = k;
      const kids = list.querySelectorAll('.lyric'); kids.forEach((el, i) => { el.classList.toggle('on', i === k); if (i === k) el.setAttribute('aria-current', 'true'); else el.removeAttribute('aria-current'); });
      if (kids[k]) kids[k].scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
    },
  };
  return panel;
}

const MUSIC_QUALITY = [['', 'Original quality'], ['320', '320 kbps'], ['192', '192 kbps'], ['128', '128 kbps'], ['96', '96 kbps (least data)']];
const MUSIC_EVEN = [['off', 'Loudness as recorded'], ['track', 'Even loudness, song by song'], ['album', 'Even loudness, album by album']];
const MUSIC_FADE = [['0', 'No gap, no fade'], ['2', 'Fade over 2 s'], ['4', 'Fade over 4 s'], ['8', 'Fade over 8 s'], ['gap', 'Leave the gap']];

// instantMix plays songs like this one.
async function instantMix(key) {
  const d = await api('mix/' + key);
  if (!d.tracks.length) return toast('There’s nothing to mix from here.');
  listen(d.tracks, 0);
  toast(d.sonic ? 'Instant Mix: ' + d.tracks.length + ' songs that sound alike.' : 'Instant Mix: ' + d.tracks.length + ' songs, this artist and others at random. Plex hasn’t analysed how this music sounds, so it can’t pick by sound.', 8000);
}
