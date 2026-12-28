'use strict';
// Audiobookshelf's books and podcasts, beside the Plex audiobooks: its
// libraries in the sidebar, covers, series, a book's chapters and bookmarks,
// a podcast's episodes, and listening in the bar at the bottom. It all comes
// through BackTrackarr. The owner's place is Audiobookshelf's own, both ways;
// anyone else's is kept in Frontarr.
let shelf = { libraries: [] };
async function loadShelf() {
  const had = shelf.libraries.length;
  try { shelf = await api('abs'); } catch { shelf = { libraries: [] }; }
  if (!shelf.libraries) shelf.libraries = [];
  if (had || shelf.libraries.length) drawTop();
}
// Another person signed in: the last one's libraries go at once, before theirs are asked for.
let shelfOf = null;
function shelfFor(who) {
  if (who !== shelfOf) shelf = { libraries: [] };
  shelfOf = who;
}
// What each Audiobookshelf library is called in the menu and on its page, given the Plex libraries' names.
// Its own name while that is free. When a Plex library has the name already: just "Audiobookshelf" if it is
// the only one that clashes, and "Audiobookshelf: <name>" when several do. Nothing in brackets.
function shelfTitles(plex, names) {
  const taken = new Set(plex.map(t => t.toLowerCase())), low = names.map(n => n.toLowerCase());
  const clashes = low.filter(n => taken.has(n)).length;
  const alone = clashes === 1 && !taken.has('audiobookshelf') && !low.includes('audiobookshelf');
  return names.map((n, i) => !taken.has(low[i]) ? n : alone ? 'Audiobookshelf' : 'Audiobookshelf: ' + n);
}
function shelfNames() {
  const t = shelfTitles(((me && me.sections) || []).map(s => s.title), shelf.libraries.map(l => l.name));
  return Object.fromEntries(shelf.libraries.map((l, i) => [l.id, t[i]]));
}
// The sidebar's entries: one for each Audiobookshelf library.
function shelfSide() {
  const t = shelfNames();
  return shelf.libraries.map(l => ({ id: 'abs' + l.id, href: '#/shelf/' + l.id, icon: 'audiobook', title: t[l.id] }));
}
(() => {
  const cover = (id, w) => '/api/abs/cover/' + id + '?w=' + (w || 400);
  const coverPic = (id, name, w) => { const p = h('div', { className: 'pic' }, name); if (id) p.append(pictures.add(cover(id, w))); return p; };
  const long = s => { s = Math.round(s || 0); if (s < 60) return s + ' s'; const H = Math.floor(s / 3600), M = Math.round(s % 3600 / 60); return H ? H + ' h ' + M + ' min' : M + ' min'; };
  const day = t => new Date(t * 1000).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' });
  // Called on its page what it is called in the menu.
  const libOf = id => { const l = shelf.libraries.find(l => l.id === id); return l ? { ...l, name: shelfNames()[id] || l.name } : { id, name: 'Audiobookshelf', kind: 'book' }; };
  const leftText = c => c.done ? 'Finished' : c.at > 30 && c.duration ? long(c.duration - c.at) + ' left' : '';

  function bookCard(c) {
    const p = coverPic(c.id, c.title);
    if (c.done) p.append(h('span', { className: 'mark', title: 'Finished' }, '✓'));
    else if (c.progress > 0) p.append(h('div', { className: 'prog' }, h('i', { style: 'width:' + Math.min(100, c.progress * 100) + '%' })));
    const under = c.episodeTitle || (c.kind === 'podcast' ? [c.author, c.episodes ? c.episodes + (c.episodes === 1 ? ' episode' : ' episodes') : ''].filter(Boolean).join(' · ') : c.author || c.series || c.year || '');
    return h('a', { className: 'card square', href: '#/book/' + c.id, title: [c.title, c.author, c.series].filter(Boolean).join(' · ') }, p, h('b', {}, c.title), h('small', {}, under));
  }
  const seriesCard = (lib, s) => h('a', { className: 'card square', href: '#/shelfseries/' + lib + '/' + s.id, title: s.name }, coverPic(s.cover, s.name), h('b', {}, s.name), h('small', {}, s.count + (s.count === 1 ? ' book' : ' books')));

  // ---- a library: everything, or its series ----
  const view = { sort: 'title', show: '' }, absPart = 60; // absPageSize in abs.go
  async function library(id, tab) {
    if (!shelf.libraries.length) await loadShelf();
    if (!shelf.connected) return [h('h1', {}, 'Audiobookshelf'), h('p', {}, 'Audiobookshelf isn’t connected. The owner connects it in BackTrackarr, under Settings, with its address and API token; it then shows here by itself.')];
    const lib = libOf(id), books = lib.kind !== 'podcast';
    const box = h('div'), count = h('span', { className: 'dim', role: 'status' });
    const tabs = books ? h('div', { className: 'bar g-view', role: 'group', 'aria-label': 'What to show' }, h('button', { className: tab !== 'series' ? 'on' : '', 'aria-pressed': String(tab !== 'series'), onclick: () => location.hash = '#/shelf/' + id }, 'Books'), h('button', { className: tab === 'series' ? 'on' : '', 'aria-pressed': String(tab === 'series'), onclick: () => location.hash = '#/shelf/' + id + '/series' }, 'Series')) : null;
    if (tab === 'series') {
      const get = async (n, signal) => { const d = await api('abs/library/' + id + '/series?page=' + n, undefined, undefined, signal); return { total: d.total, cards: d.series }; }, d = await get(0);
      return [h('h1', {}, lib.name), tabs, d.total ? whole({ first: d, again: () => get(0), part: get, size: absPart, klass: 'grid', tile: s => seriesCard(id, s) }).el : h('p', {}, 'No series here.')];
    }
    let q = '', turn = 0;
    const draw = async () => {
      const my = ++turn;
      const get = async (page, signal) => { const d = await api('abs/library/' + id + '?' + new URLSearchParams(q ? { q } : { page, sort: view.sort, show: view.show }), undefined, undefined, signal); return { ...d, cards: d.items }; };
      const d = await get(0);
      if (my !== turn) return;
      const only = h('div');
      // Plex's own audiobooks come after the last of these, so they're asked for with the last part.
      if (!q && !view.show && books) api('abs/library/' + id + '?' + new URLSearchParams({ page: Math.max(0, d.pages - 1), sort: view.sort, plex: 1 })).then(x => { if (x.plexOnly && x.plexOnly.length) only.append(h('h2', { style: 'margin-top:28px' }, 'Only in Plex'), wholeCards(x.plexOnly)); }).catch(() => { });
      count.textContent = q ? d.items.length + (d.series && d.series.length ? ' and ' + d.series.length + ' series' : '') + ' found' : d.total + (books ? (d.total === 1 ? ' book' : ' books') : (d.total === 1 ? ' podcast' : ' podcasts'));
      box.replaceChildren(...[q && d.series && d.series.length ? [h('h2', {}, 'Series'), h('div', { className: 'grid' }, d.series.map(s => seriesCard(id, s))), h('h2', {}, books ? 'Books' : 'Podcasts')] : null,
        d.items.length ? whole({ ...(q ? { all: d.items } : { first: d, again: () => get(0), part: get, size: absPart }), klass: 'grid', tile: bookCard }).el : h('p', {}, q ? 'Nothing found.' : 'Nothing here yet.'), only].flat(3).filter(Boolean));
    };
    let wait;
    const search = field('Search ' + lib.name, h('input', { type: 'search', placeholder: 'Search ' + lib.name, oninput: e => { clearTimeout(wait); wait = setTimeout(tryIt(() => { q = e.target.value.trim(); return draw(); }), 300); } }));
    const again = tryIt(draw);
    const bar = h('div', { className: 'bar' }, search,
      pickList('Sort by', [['title', 'By title'], ['author', 'By author'], ['added', 'Newest first'], ['year', 'By year'], ['length', 'Longest first']], view.sort, e => { view.sort = e.target.value; again(); }),
      pickList('Show', [['', 'Everything'], ['started', 'Started'], ['new', 'Not started'], ['finished', 'Finished']], view.show, e => { view.show = e.target.value; again(); }), count);
    const going = h('div');
    api('abs/continue').then(c => { const mine = c.items.filter(x => (x.kind === 'podcast') === !books); if (mine.length) going.replaceChildren(h('section', { className: 'row' }, h('h2', {}, 'Carry on listening'), h('div', { className: 'strip' }, mine.map(bookCard)))); }).catch(() => { });
    await draw();
    return [h('h1', {}, lib.name), tabs, going, bar, box];
  }

  // The Plex copy of the same book, played by the music bar.
  const playPlex = key => tryIt(async () => { const d = await api('title/' + key), t = d.tracks || [], at = Math.max(0, t.findIndex(x => x.key === d.resume)); if (!t.length) return toast('Plex has no files for this one.'); listen(t, d.resume ? at : 0); });
  async function series(lib, id) {
    const d = await api('abs/series/' + lib + '/' + id);
    return [h('a', { className: 'dim', href: '#/shelf/' + lib + '/series' }, libOf(lib).name + ' · Series'), h('h1', {}, d.name || 'Series'),
      whole({ all: d.items, klass: 'grid', tile: c => { const e = bookCard(c); if (c.series) e.querySelector('small').textContent = c.series; return e; } }).el];
  }

  // ---- one book or podcast ----
  async function book(id) {
    const d = await api('abs/item/' + id), pod = d.kind === 'podcast';
    const facts = [d.year, !pod && d.duration ? long(d.duration) : '', pod && d.parts ? plural(d.parts.length, 'episode') : '', d.publisher, ...(d.genres || []).slice(0, 3)].filter(Boolean);
    const started = d.at > 30 && !d.done;
    const mark = (state, said, episode) => tryIt(async () => { await api('abs/place', { item: id, episode: episode || '', state }); toast(said); route(); });
    const bar = pod ? null : h('div', { className: 'bar' },
      (d.tracks || []).length ? h('button', { className: 'main-btn', onclick: () => listenShelf(d, null, started ? d.at : 0) }, started ? 'Carry on at ' + clock(d.at) : d.done ? 'Listen again' : 'Play') : h('span', { className: 'dim' }, 'There’s nothing to listen to in this one.'),
      started && h('button', { onclick: () => listenShelf(d, null, 0) }, 'Start over'),
      d.plex && h('button', { onclick: playPlex(d.plex) }, 'Play the Plex copy'),
      d.done ? h('button', { onclick: mark('unfinished', 'Marked not finished.') }, 'Mark not finished') : h('button', { onclick: mark('finished', 'Marked finished.') }, 'Mark finished'));
    const head = h('div', { className: 'hero square' }, coverPic(id, d.title, 600), h('div', {},
      h('a', { className: 'dim', href: '#/shelf/' + d.library }, libOf(d.library).name), h('h1', {}, d.title), d.subtitle && h('p', { className: 'dim' }, d.subtitle),
      h('p', {}, [d.author && 'By ' + d.author, d.narrator && 'Read by ' + d.narrator].filter(Boolean).join(' · ')),
      (d.inSeries || []).length ? h('p', {}, d.inSeries.map((s, i) => [i ? ', ' : '', h('a', { href: '#/shelfseries/' + d.library + '/' + s.id }, s.name + (s.sequence ? ', book ' + s.sequence : ''))])) : null,
      h('div', { className: 'facts' }, facts.map(f => h('span', {}, f))),
      !pod && (started || d.done) ? h('p', { className: 'dim' }, d.done ? 'Finished.' : Math.round(d.progress * 100) + '% heard, ' + leftText(d) + '.') : null,
      bar,
      h('p', { className: 'dim' }, d.savesPlace ? 'Your place is kept in Audiobookshelf, so its own apps carry on where you stop here, and Frontarr where you stop there.' : 'Your place is kept in Frontarr. Audiobookshelf itself only knows the owner’s.'),
      d.plex && h('p', { className: 'dim' }, 'This book is in Plex too. Each copy keeps its own place. ', h('a', { href: '#/title/' + d.plex }, 'Open it in Plex’s library')),
      d.description && h('p', { style: 'white-space:pre-line' }, d.description)));
    const out = [head];
    if (pod) {
      out.push(h('h2', { style: 'margin-top:28px' }, 'Episodes'), (d.parts || []).length ? h('div', { className: 'tracks' }, d.parts.map(e => {
        const on = e.at > 30 && !e.done;
        return h('div', { className: 'plan far' }, h('span', { className: 'time dim' }, e.published ? day(e.published) : ''),
          h('div', {}, h('b', {}, e.title), h('div', { className: 'dim' }, [e.number, long(e.duration), e.done ? 'Finished' : on ? long(e.duration - e.at) + ' left' : ''].filter(Boolean).join(' · ')), e.description && h('details', {}, h('summary', { className: 'dim' }, 'About this episode'), h('p', { style: 'white-space:pre-line' }, e.description))),
          h('span', { className: 'bar', style: 'margin:0' }, h('button', { className: 'main-btn', onclick: () => listenShelf(d, e, on ? e.at : 0) }, on ? 'Carry on' : 'Play'), e.done ? h('button', { onclick: mark('unfinished', 'Marked not finished.', e.id) }, 'Not finished') : h('button', { onclick: mark('finished', 'Marked finished.', e.id) }, 'Finished')));
      })) : h('p', {}, 'No episodes have been downloaded to Audiobookshelf yet.'));
      return out;
    }
    if ((d.bookmarks || []).length) out.push(h('h2', { style: 'margin-top:28px' }, 'Bookmarks'), h('div', { className: 'tracks' }, d.bookmarks.map(b => h('button', { className: 'track', onclick: () => listenShelf(d, null, b.time) }, h('span', { className: 'dim' }, '★'), h('span', {}, b.title || 'Bookmark'), h('span', { className: 'time dim' }, clock(b.time))))));
    if ((d.chapters || []).length) out.push(h('h2', { style: 'margin-top:28px' }, 'Chapters'), h('div', { className: 'tracks' }, d.chapters.map((c, i) => {
      const here = started && d.at >= c.start && d.at < c.end;
      return h('button', { className: 'track', 'aria-current': here ? 'true' : null, onclick: () => listenShelf(d, null, here ? d.at : c.start) }, h('span', { className: 'dim' }, here ? '▶' : i + 1), h('span', {}, c.title || 'Chapter ' + (i + 1)), h('span', { className: 'time dim' }, clock(c.end - c.start)));
    })));
    return out;
  }

  // ---- listening: the same bar as music, across a book's files ----
  // A book can be many files; the bar shows one line of time for the whole
  // book and the chapter you are in.
  function listenShelf(d, ep, from) {
    stopSound(); bedFrom(d.bedtimeIn);
    const files = ep ? [{ ino: ep.ino, start: 0, duration: ep.duration }] : d.tracks, total = ep ? ep.duration : d.duration || files.reduce((n, t) => n + t.duration, 0);
    const chapters = ep ? [] : d.chapters || [];
    const audio = new Audio(); let dead = false, no = -1, session = '', lastAt = 0, heard = 0, sending = Promise.resolve();
    const whole = () => no < 0 ? from : files[no].start + audio.currentTime;
    const chapterAt = t => chapters.findIndex(c => t >= c.start && t < c.end);
    const name = h('a', { href: '#/book/' + d.id }, ep ? ep.title : d.title), who = h('small'), time = h('span', { className: 'time dim' }), seek = field('Position', h('input', { type: 'range', min: 0, max: total, value: from }));
    const toggle = h('button', { className: 'main-btn', onclick: () => audio.paused ? audio.play() : audio.pause() }, 'Pause');
    const speed = pickList('Speed', [['0.8', '0.8×'], ['1', '1×'], ['1.1', '1.1×'], ['1.25', '1.25×'], ['1.5', '1.5×'], ['1.75', '1.75×'], ['2', '2×'], ['2.5', '2.5×'], ['3', '3×']], localStorage.bookSpeed || '1', e => { audio.playbackRate = +e.target.value; localStorage.bookSpeed = e.target.value; });
    const hop = by => { const i = chapterAt(whole()); if (i < 0) return; const c = chapters[by < 0 ? (whole() - chapters[i].start > 5 ? i : Math.max(0, i - 1)) : i + 1]; if (c) go(c.start); };
    const bar = h('div', { className: 'now', role: 'region', 'aria-label': 'Now playing' }, coverPic(d.id, '', 120), h('div', { className: 'now-name' }, name, who),
      h('div', { className: 'bar' }, chapters.length > 1 && h('button', { onclick: () => hop(-1) }, 'Chapter back'), h('button', { onclick: () => go(whole() - 15) }, '−15 s'), toggle, h('button', { onclick: () => go(whole() + 30) }, '+30 s'), chapters.length > 1 && h('button', { onclick: () => hop(1) }, 'Next chapter'), speed, sleepPick(ep ? 'episode' : 'chapter'), h('button', { onclick: stopSound }, 'Stop')), seek, time);
    document.body.append(bar); document.body.classList.add('listening');
    // go moves to a place in the whole book, changing file when it has to.
    function go(t, keep) {
      t = Math.max(0, Math.min(t, total - 1));
      let n = files.findIndex(f => t < f.start + f.duration); if (n < 0) n = files.length - 1;
      const inFile = t - files[n].start;
      if (n === no) { audio.currentTime = inFile; return; }
      const wasOn = keep || no < 0 || !audio.paused; no = n;
      audio.onloadedmetadata = () => { if (inFile > 0) audio.currentTime = inFile; audio.playbackRate = +speed.value; };
      audio.src = '/api/abs/audio/' + d.id + '/' + files[n].ino;
      if (wasOn) audio.play().catch(e => { if (!dead && e.name !== 'AbortError') toast(e.name === 'NotSupportedError' ? 'This file couldn’t be played in this browser.' : e.message); });
    }
    const body = state => ({ item: d.id, episode: ep ? ep.id : '', session, state, time: Math.round(whole() * 10) / 10, duration: total, listened: Math.round(heard), device: /Edg\//.test(navigator.userAgent) ? 'Edge' : /Chrome\//.test(navigator.userAgent) ? 'Chrome' : /Firefox\//.test(navigator.userAgent) ? 'Firefox' : /Safari\//.test(navigator.userAgent) ? 'Safari' : 'Web' });
    // One report at a time, in order, so a session is opened once.
    const report = state => { if (no < 0) return; const b = body(state); heard = 0; sending = sending.then(() => api('abs/place', { ...b, session }).then(r => { session = r.session || ''; }).catch(() => { })); };
    let drag = false, endOfChapter = -1;
    seek.oninput = () => { drag = true; time.textContent = clock(+seek.value) + ' / ' + clock(total); }; seek.onchange = () => { drag = false; go(+seek.value); };
    audio.ontimeupdate = () => {
      const t = whole(), i = chapterAt(t);
      if (!audio.paused && t > lastAt && t - lastAt < 5) heard += (t - lastAt) / (audio.playbackRate || 1);
      lastAt = t;
      if (!drag) { seek.value = t; time.textContent = clock(t) + ' / ' + clock(total); }
      who.textContent = [i >= 0 ? chapters[i].title : '', ep ? d.title : d.author].filter(Boolean).join(' · ');
      if (sleep.end && i >= 0) { if (endOfChapter < 0) endOfChapter = i; else if (i !== endOfChapter) { sleepOff(); stopSound(); } } else endOfChapter = -1;
    };
    audio.onplay = () => { toggle.textContent = 'Pause'; report('playing'); }; audio.onpause = () => { toggle.textContent = 'Play'; if (!dead && !audio.ended) report('paused'); };
    audio.onended = () => { if (no < files.length - 1) return go(files[no + 1].start, true); report('stopped'); report('finished'); stopSound(); toast(ep ? 'That’s the end of the episode.' : 'That’s the end of the book.'); };
    audio.onerror = () => { if (!dead && audio.error && audio.src) toast('Audiobookshelf didn’t give that file. Try again in a moment.'); };
    const beat = setInterval(() => { if (!audio.paused) report('playing'); }, 15000);
    const gone = () => no >= 0 && navigator.sendBeacon('/api/abs/place', new Blob([JSON.stringify(body('stopped'))], { type: 'application/json' }));
    addEventListener('pagehide', gone);
    if (navigator.mediaSession) {
      navigator.mediaSession.metadata = new MediaMetadata({ title: ep ? ep.title : d.title, artist: d.author || '', album: ep ? d.title : d.series || '', artwork: [{ src: cover(d.id, 600) }] });
      navigator.mediaSession.setActionHandler('seekbackward', () => go(whole() - 15)); navigator.mediaSession.setActionHandler('seekforward', () => go(whole() + 30));
      navigator.mediaSession.setActionHandler('previoustrack', chapters.length > 1 ? () => hop(-1) : null); navigator.mediaSession.setActionHandler('nexttrack', chapters.length > 1 ? () => hop(1) : null);
    }
    playing = { media: audio, left: () => total - whole(), stop: stopSound };
    sound = { end() { if (playing && playing.media === audio) playing = null; const ended = audio.ended; dead = true; clearInterval(beat); removeEventListener('pagehide', gone); if (!ended) report('stopped'); audio.pause(); audio.removeAttribute('src'); bar.remove(); document.body.classList.remove('listening'); if (/^#\/(book|shelf)/.test(location.hash)) sending.then(route); } };
    go(from || 0);
  }

  const flat = fn => async (...args) => [await fn(...args)].flat(9).filter(x => x != null && x !== false);
  Object.assign(pages, { shelf: flat(library), shelfseries: flat(series), book: flat(book) });
})();
