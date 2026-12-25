'use strict';
// Explore: what's trending, popular and coming on Plex Discover, Trakt,
// Simkl, AniList, MyAnimeList and TMDB, all through BackTrackarr. Any title
// can be opened when it's in the library, put on the watchlist, or asked
// for. Also "Where your watches go", and the extra scores on a title page.
(() => {
  const remember = (k, v) => { try { if (v === undefined) return localStorage.getItem('explore.' + k) || ''; localStorage.setItem('explore.' + k, v); } catch { return ''; } };
  const enc = (...p) => '#/explore/' + p.map(encodeURIComponent).join('/');
  const nameOf = x => x.title + (x.year ? ' (' + x.year + ')' : '');
  const ids = x => ({ kind: x.kind, title: x.title, year: x.year || 0, imdb: x.imdb || '', tmdb: x.tmdb || 0, tvdb: x.tvdb || 0 });
  const scoreBadge = s => { const t = s.label + ' ' + s.value, title = s.votes ? plural(s.votes, 'vote') : t; return s.link ? h('a', { className: 'badge', href: s.link, target: '_blank', rel: 'noreferrer', title }, t) : h('span', { className: 'badge', title }, t); };

  // ---- one title, opened from Explore ----
  function details(x, src, can, seerr, redraw) {
    const d = h('dialog', { className: 'x-dialog' }), scores = h('div', { className: 'facts' });
    if (x.score) scores.append(scoreBadge({ label: src.label, value: x.score.toFixed(1), votes: x.votes }));
    if (x.imdb || x.tmdb) api('explore/scores?' + new URLSearchParams({ kind: x.kind, imdb: x.imdb || '', tmdb: x.tmdb || '' })).then(r => { const l = r.scores.filter(s => s.label !== src.label || !x.score); scores.append(...l.map(scoreBadge)); }).catch(() => { });
    const wl = h('button', {}, '');
    const paint = () => { wl.textContent = x.on_watchlist ? 'Take off the watchlist' : 'Add to watchlist'; };
    wl.addEventListener('click', tryIt(async () => {
      wl.disabled = true;
      try { const on = !x.on_watchlist; await api('explore/watchlist', { op: on ? 'add' : 'remove', ...ids(x) }); x.on_watchlist = on; toast(on ? nameOf(x) + ' is on your watchlist.' : nameOf(x) + ' is off your watchlist.'); paint(); redraw(); } finally { wl.disabled = false; }
    }));
    paint();
    const ask = h('button', { className: x.lib_key ? '' : 'main-btn', onclick: tryIt(async () => { ask.disabled = true; try { const r = await api('explore/request', ids(x)); toast(r.message || 'Requested.'); ask.textContent = 'Requested'; } catch (e) { ask.disabled = false; throw e; } }) }, 'Request it');
    d.append(h('div', { className: 'x-detail' }, poster(x), h('div', {}, h('h2', { 'data-keep': '' }, nameOf(x)), h('p', { className: 'dim' }, x.kind === 'movie' ? 'Film' : 'TV show', x.note && ' · ', x.note), scores,
      h('p', { className: 'x-about', 'data-keep': x.overview ? '' : null }, x.overview || 'No description.'),
      h('div', { className: 'bar' }, x.lib_key && h('a', { className: 'btn main-btn', href: '#/title/' + x.lib_key, onclick: () => d.close() }, 'Open in your library'),
        can.watchlist && wl,
        !x.lib_key && (can.request && seerr ? ask : can.ask && center.requests && h('button', { className: 'main-btn', onclick: () => { d.close(); askFor('title', nameOf(x)); } }, 'Ask for this')),
        x.link && h('a', { className: 'btn', href: x.link, target: '_blank', rel: 'noreferrer' }, 'On ' + src.label),
        h('button', { onclick: () => d.close() }, 'Close')))));
    d.addEventListener('close', () => d.remove());
    d.addEventListener('click', e => { if (e.target === d) d.close(); });
    document.body.append(d); d.showModal();
  }
  function poster(x) {
    if (x.lib_thumb) return pic(x.lib_thumb, 'poster', x.title);
    const p = h('div', { className: 'pic' }, x.title);
    if (x.poster) p.append(h('img', { src: x.poster, alt: '', loading: 'lazy', onerror: e => e.target.remove() }));
    return p;
  }

  // ---- the page: service, then list, then films or shows ----
  async function explore(source, list, kind, query) {
    const d = await api('explore/sources'), all = d.sources, can = d.can || {};
    const src = all.find(s => s.id === (source || remember('source'))) || all.find(s => s.ready && s.lists.length) || all[0];
    if (!src) return [h('h1', {}, 'Explore'), h('p', {}, 'BackTrackarr has nothing to explore yet.')];
    const searching = list === 'search', l = !searching && (src.lists.find(x => x.id === list) || src.lists[0]) || null;
    const kinds = searching || !l ? ['movie', 'show'] : l.kinds;
    kind = kinds.includes(kind) ? kind : kinds.includes(remember('kind')) ? remember('kind') : kinds[0];
    remember('source', src.id); remember('kind', kind);
    const find = field('Search ' + src.label, h('input', { type: 'search', placeholder: 'Search ' + src.label, value: searching ? query || '' : '', maxlength: 100 }));
    const form = h('form', { className: 'bar', onsubmit: e => { e.preventDefault(); const q = find.value.trim(); location.hash = q ? enc(src.id, 'search', kind, q) : enc(src.id); } }, find, h('button', {}, 'Search'));
    const tab = (href, on, text, title) => h('a', { className: 'btn' + (on ? ' main-btn' : ''), role: 'tab', 'aria-selected': String(on), href, title }, text);
    const head = [h('h1', {}, 'Explore'),
      h('div', { className: 'bar', role: 'tablist', 'aria-label': 'Service' }, all.map(s => tab(enc(s.id), s === src, s.label + (s.ready ? '' : ' (off)'), s.why))),
      src.ready && h('div', { className: 'bar' }, src.lists.length > 0 && h('div', { className: 'bar', style: 'margin:0', role: 'tablist', 'aria-label': 'List' }, src.lists.map(x => tab(enc(src.id, x.id, kind), x === l, x.label))), src.search && form),
      src.ready && kinds.length > 1 && h('div', { className: 'bar', role: 'tablist', 'aria-label': 'Films or shows' }, kinds.map(k => tab(searching ? enc(src.id, 'search', k, query || '') : enc(src.id, l ? l.id : '', k), k === kind, k === 'movie' ? 'Films' : 'Shows')))].filter(Boolean);
    if (!src.ready) return [...head, h('p', {}, src.why || 'That service isn’t set up in BackTrackarr.')];
    if (!searching && !l || searching && !query) return [...head, h('p', { className: 'dim' }, 'Search for a title above.')];
    const box = h('div', { className: 'grid' }), items = [], more = h('button', {}, 'Show more');
    let page = 1;
    const tile = x => {
      const p = poster(x);
      if (x.lib_key) p.append(h('span', { className: 'mark', title: 'In your library' }, '✓'));
      if (x.on_watchlist) p.append(h('span', { className: 'x-star', title: 'On your watchlist' }, '★'));
      return h('button', { className: 'card x-card', 'data-keep': '', title: x.title, onclick: () => details(x, src, can, d.seerr, draw) }, p, h('b', {}, x.title), h('small', {}, [x.year, x.score && '★ ' + x.score.toFixed(1)].filter(Boolean).join(' · ')));
    };
    const draw = () => box.replaceChildren(...items.map(tile));
    const load = async () => {
      const q = { source: src.id, kind, page };
      if (searching) q.q = query; else q.list = l.id;
      const r = await api('explore?' + new URLSearchParams(q)), had = new Set(items.map(x => x.title + '|' + x.year));
      items.push(...r.items.filter(x => !had.has(x.title + '|' + x.year))); more.hidden = !r.more; draw();
    };
    more.addEventListener('click', tryIt(async () => { more.disabled = true; page++; try { await load(); } catch (e) { page--; throw e; } finally { more.disabled = false; } }));
    try { await load(); } catch (e) { return [...head, h('p', { className: 'bad' }, e.message)]; }
    return [...head, items.length ? box : h('p', {}, searching ? 'Nothing found.' : 'Nothing here.'), h('div', { className: 'bar' }, more)];
  }

  // ---- where your watches go ----
  async function watches() {
    const d = await api('watches'), r = d.reported, on = d.services.filter(s => s.connected);
    const line = s => h('section', { className: 'set' }, h('h2', {}, s.label), h('p', { className: s.problem ? 'bad' : 'dim' }, s.problem || (s.connected ? 'Connected · ' + s.takes : 'Not connected. The owner can connect it in BackTrackarr, under Sync.')),
      d.manage && s.connected && h('p', { className: 'dim' }, [plural(s.sent || 0, 'item') + ' sent in the last 30 days', s.last_sent && 'last ' + date(s.last_sent), s.waiting && s.waiting.toLocaleString() + ' waiting', s.failed && s.failed.toLocaleString() + ' failed'].filter(Boolean).join(' · ')),
      d.manage && s.last_error && s.failed ? h('p', { className: 'bad' }, s.last_error) : null,
      d.owner && s.failed ? h('button', { onclick: tryIt(async e => { e.target.disabled = true; const x = await api('watches/' + s.name + '/retry', {}); toast('Trying ' + plural(x.retrying || 0, 'item') + ' again.'); route(); }) }, 'Try the failed ones again') : null);
    const box = h('input', { type: 'checkbox', checked: d.direct, onchange: tryIt(async () => { try { await api('watches', { direct: box.checked }); toast(box.checked ? 'Frontarr tells BackTrackarr too.' : 'Only Plex tells BackTrackarr now.'); } catch (e) { box.checked = !box.checked; throw e; } }) });
    return [h('h1', {}, 'Where your watches go'),
      h('p', {}, !on.length ? 'No service is connected, so plays stay in Plex and BackTrackarr.' : d.mine_sent ? 'What you watch goes to Plex, then BackTrackarr sends it on, once, to ' + on.map(s => s.label).join(', ') + '.' : 'What you watch goes to Plex and BackTrackarr. BackTrackarr isn’t set to send your plays on to other services.'),
      ...d.services.map(line), !d.services.length && h('p', { className: 'dim' }, 'Add Trakt, Simkl and others in BackTrackarr, under Sync.'),
      d.owner && h('section', { className: 'set' }, h('h2', {}, 'Plays Plex doesn’t pass on'), h('label', { className: 'x-tick' }, box, ' Frontarr tells BackTrackarr about finished plays too'),
        h('p', { className: 'dim' }, 'Catches plays Plex’s own notice misses, such as a download watched away from home. If BackTrackarr already has the play, from Plex or anywhere else, it isn’t added or sent again.'),
        r && h('p', { className: 'dim' }, 'Since Frontarr started: ' + [plural(r.recorded, 'play') + ' only Frontarr reported or reported first', plural(r.known, 'play') + ' BackTrackarr already had', r.failed ? r.failed.toLocaleString() + ' not taken' : ''].filter(Boolean).join(' · ') + (r.last ? '. Last: ' + r.last + '.' : '.')),
        r && r.last_error && h('p', { className: 'bad' }, r.last_error))].filter(Boolean);
  }

  // The title page's own scores come from Plex; these add the ones it lacks.
  window.moreScores = (c, have) => {
    const at = h('div', { className: 'facts' }), had = (have || []).join(' ').toLowerCase();
    if (me.backtrackarr && (c.type === 'movie' || c.type === 'show')) api('explore/scores?key=' + c.key).then(r => at.append(...r.scores.filter(s => !had.includes(s.label.toLowerCase())).map(scoreBadge))).catch(() => { });
    return at;
  };
  Object.assign(pages, { explore, watches });
})();
