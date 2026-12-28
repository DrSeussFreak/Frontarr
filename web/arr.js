'use strict';
// The connected apps in full: any number of each (Radarr and "Radarr 4K"),
// each with its own name; the queue, calendar, missing and history of one or
// of all together; and on a title's own page what each copy has of it, with
// monitor, search, choosing a release by hand, quality, delete and subtitles.
(() => {
  const cap = s => s ? s[0].toUpperCase() + s.slice(1) : s;
  const post = (path, body, done) => tryIt(async ev => { const b = ev && ev.currentTarget; if (b) b.disabled = true; try { await api(path, body); if (done) await done(); } finally { if (b && b.isConnected) b.disabled = false; } });
  const day = s => { if (!s) return ''; const d = new Date(s); return isNaN(d) ? '' : d.toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric', year: d.getFullYear() === new Date().getFullYear() ? undefined : 'numeric' }); };
  const dayTime = s => { if (!s) return ''; const d = new Date(s); return isNaN(d) ? '' : d.toLocaleString([], { year: d.getFullYear() === new Date().getFullYear() ? undefined : 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }); };
  const rowTitle = r => r.key ? h('a', { href: '#/title/' + r.key }, h('b', {}, r.title)) : h('b', {}, r.title);
  const dim = (...t) => h('div', { className: 'dim', style: 'overflow-wrap:anywhere' }, t.flat().filter(Boolean).join(' · '));
  // sure asks before something that can't be undone.
  const sure = (title, text, yes, run, ...more) => { const d = ask(title, h('p', {}, text), ...more, h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async () => { await run(); d.close(); }) }, yes))); return d; };

  // ---- choosing a release by hand ----
  function releases(app, q, what) {
    const box = h('div', {}, h('p', { className: 'dim' }, 'Asking the indexers. This can take a minute…'));
    const d = ask('Releases for ' + what, box);
    d.style.width = 'min(96vw,900px)';
    api('arr/releases?' + new URLSearchParams({ app, ...q })).then(r => {
      if (!r.releases.length) return box.replaceChildren(h('p', {}, 'The indexers have nothing for this right now.'));
      box.replaceChildren(h('p', { className: 'dim' }, plural(r.total, 'release') + (r.total > r.releases.length ? ', the first ' + r.releases.length + ' shown' : '') + '. The ones the app would take itself come first; the others say why not.'),
        ...r.releases.map(x => h('div', { className: 'plan', style: 'grid-template-columns:minmax(0,1fr) auto' }, h('div', {}, h('div', { style: 'overflow-wrap:anywhere' }, x.title),
          dim(x.quality, x.size, x.indexer, x.age != null && plural(x.age, 'day') + ' old', x.protocol === 'torrent' && x.seeders != null && plural(x.seeders, 'seeder'), x.score ? 'score ' + x.score : ''),
          x.rejected && h('div', { className: 'bad' }, x.why.join(' · ') || 'Not wanted')),
          h('button', { onclick: tryIt(async e => { const b = e.currentTarget; b.disabled = true; try { await api('arr/grab', { app, guid: x.guid, indexerId: x.indexerId }); b.textContent = 'Sent'; toast('Sent to the download client.'); } catch (err) { b.disabled = false; throw err; } }) }, x.rejected ? 'Get it anyway' : 'Get this one'))));
    }).catch(e => box.replaceChildren(h('p', { className: 'bad' }, e.message)));
  }

  function history(app, id, what) {
    const box = h('div', {}, h('p', { className: 'dim' }, 'Loading…')), d = ask('History of ' + what, box);
    d.style.width = 'min(96vw,820px)';
    api('arr/list/history?' + new URLSearchParams({ app, id })).then(r => box.replaceChildren(...(r.items.length ? r.items.map(histRow) : [h('p', {}, 'Nothing has happened to it yet.')]), ...r.problems.map(p => h('p', { className: 'bad' }, p)))).catch(e => box.replaceChildren(h('p', { className: 'bad' }, e.message)));
  }
  const histRow = r => h('div', { className: 'plan' }, h('span', { className: 'dim time' }, dayTime(r.when)), h('div', {}, rowTitle(r), r.sub && dim(r.sub), dim(r.said, r.quality, r.appTitle), r.release && dim(r.release)), h('span', { className: r.failed ? 'bad' : 'dim' }, r.failed ? 'Failed' : ''));

  // ---- a title's own page ----
  function titleBox(key) {
    const box = h('section', { className: 'set', style: 'margin-top:30px' });
    let c = { key };
    const load = () => api('arr/title/' + encodeURIComponent(key)).then(d => {
      if (!d.apps.length) return box.replaceChildren();
      c = { key, type: d.type, title: d.title, show: d.show };
      const name = c.show && c.type !== 'show' ? c.show + ' · ' + c.title : c.title;
      box.replaceChildren(h('h2', {}, 'In your apps'), ...d.apps.map(x => appPart(x, d, name)), ...d.subs.map(s => subPart(s, name)));
    }).catch(() => { });
    const appPart = (x, d, name) => {
      if (x.error) return h('div', { className: 'group' }, h('h3', {}, x.title), h('p', { className: 'bad' }, x.error));
      if (!x.have) {
        if (!x.folders || !x.profiles.length) return h('div', { className: 'group' }, h('h3', {}, x.title), h('p', { className: 'dim' }, 'Not in ' + x.title + '.'));
        const prof = pickList('Quality in ' + x.title, x.profiles.map(p => [String(p.id), p.name]), ''), dir = pickList('Folder in ' + x.title, x.folders.map(f => [String(f.id), f.name]), ''), now = h('input', { type: 'checkbox', checked: true, style: 'min-height:0' });
        return h('div', { className: 'group' }, h('h3', {}, x.title), h('p', { className: 'dim' }, 'Not in ' + x.title + (x.default && d.apps.length > 1 ? '. New titles here go to it.' : '.')),
          d.ref ? h('div', { className: 'bar' }, prof, dir, h('label', { className: 'btn' }, now, 'Start searching for it'), h('button', { className: x.default ? 'main-btn' : '', onclick: tryIt(async e => { const b = e.currentTarget; b.disabled = true; try { await api('arr/add', { app: x.name, q: d.term, ref: d.ref, profile: +prof.value, folder: +dir.value, search: now.checked }); toast('Added to ' + x.title + '.'); load(); } catch (err) { b.disabled = false; throw err; } }) }, 'Add to ' + x.title))
            : h('a', { className: 'btn', href: '#/add/' + encodeURIComponent(d.term || c.title) }, 'Search ' + x.title + ' for it'));
      }
      const p = x.part, act = (doing, extra, said) => post('arr/do', { app: x.name, do: doing, id: x.id, ...extra }, () => { if (said) toast(said); return load(); });
      const partArgs = p ? (p.what === 'episode' ? { episodes: [p.id] } : p.what === 'album' ? { album: p.id } : { season: p.season }) : {};
      const partQ = p ? (p.what === 'episode' ? { episode: p.id, id: x.id } : p.what === 'album' ? { album: p.id, id: x.id } : { season: p.season, id: x.id }) : { id: x.id };
      const partName = p ? { episode: 'this episode', season: 'this season', album: 'this album' }[p.what] : '';
      const whole = { sonarr: 'the show', radarr: 'the film', lidarr: 'the artist', readarr: 'the author' }[x.kind];
      const byHand = x.kind !== 'readarr' && (x.kind !== 'sonarr' && x.kind !== 'lidarr' || p);
      const out = [h('h3', {}, x.title), dim(x.monitored ? 'Monitored' : 'Not monitored', ...x.facts)];
      if (p) out.push(dim(cap(partName) + ': ' + (p.monitored ? 'monitored' : 'not monitored'), p.note || (p.have ? 'on disk' : '')),
        h('div', { className: 'bar' }, h('button', { onclick: act('monitor', { ...partArgs, on: !p.monitored }) }, p.monitored ? 'Stop monitoring ' + partName : 'Monitor ' + partName),
          h('button', { className: 'main-btn', onclick: act('search', partArgs, x.title + ' is searching for ' + partName + '.') }, 'Search for ' + partName), byHand && h('button', { onclick: () => releases(x.name, partQ, name) }, 'Choose a release')));
      out.push(h('div', { className: 'bar' }, h('button', { onclick: act('monitor', { on: !x.monitored }) }, x.monitored ? 'Stop monitoring ' + whole : 'Monitor ' + whole),
        h('button', { className: p ? '' : 'main-btn', onclick: act('search', {}, x.title + ' is searching.') }, p ? 'Search for all of ' + whole : 'Search now'),
        !p && byHand && h('button', { onclick: () => releases(x.name, { id: x.id }, name) }, 'Choose a release'),
        x.profiles.length > 0 && pickList('Quality in ' + x.title, x.profiles.map(q => [String(q.id), q.name]), String(x.profile), tryIt(async e => { await api('arr/do', { app: x.name, do: 'profile', id: x.id, profile: +e.target.value }); toast('Quality changed in ' + x.title + '.'); })),
        h('button', { onclick: () => history(x.name, x.id, c.show || c.title) }, 'History'),
        h('button', { onclick: () => { const files = h('input', { type: 'checkbox', style: 'min-height:0' }); sure('Remove from ' + x.title + '?', cap(whole) + ' is taken out of ' + x.title + ', so it stops looking for it.', 'Remove', async () => { await api('arr/do', { app: x.name, do: 'delete', id: x.id, files: files.checked }); toast('Removed from ' + x.title + '.'); load(); }, h('label', { className: 'tick' }, files, h('span', {}, 'Delete the files too', h('small', { className: 'dim' }, 'They are gone from the disk and from Plex. This can’t be undone.')))); } }, 'Remove…')));
      if (x.seasons && x.seasons.length && c.type === 'show') out.push(h('details', {}, h('summary', { className: 'dim' }, 'Seasons'), x.seasons.map(s => h('div', { className: 'plan', style: 'grid-template-columns:minmax(0,1fr) auto' }, h('div', {}, h('b', {}, s.season ? 'Season ' + s.season : 'Specials'), dim(s.monitored ? 'Monitored' : 'Not monitored', s.have + ' of ' + plural(s.total, 'episode'))),
        h('div', { className: 'bar', style: 'margin:0' }, h('button', { onclick: act('monitor', { season: s.season, on: !s.monitored }) }, s.monitored ? 'Stop monitoring' : 'Monitor'), h('button', { onclick: act('search', { season: s.season }, x.title + ' is searching for season ' + s.season + '.') }, 'Search'), h('button', { onclick: () => releases(x.name, { id: x.id, season: s.season }, c.title + ' season ' + s.season) }, 'Choose a release'))))));
      return h('div', { className: 'group' }, out);
    };
    const subPart = (s, name) => {
      const lang = m => m.name + (m.hi ? ' (for the deaf)' : '') + (m.forced ? ' (forced)' : '');
      const get = m => tryIt(async e => { const b = e.currentTarget; b.disabled = true; b.textContent = 'Searching…'; try { await api('arr/subs', { app: s.app, kind: s.kind, id: s.id, series: s.series, lang: m.code, hi: m.hi, forced: m.forced }); toast('Searched. If one was found it is there now.'); } finally { load(); } });
      const byHand = () => {
        const box = h('div', {}, h('p', { className: 'dim' }, 'Asking the subtitle providers…')), d = ask('Subtitles for ' + name, box); d.style.width = 'min(96vw,860px)';
        api('arr/subs/find?' + new URLSearchParams({ app: s.app, kind: s.kind, id: s.id })).then(r => box.replaceChildren(...(r.found.length ? r.found.map(f => h('div', { className: 'plan', style: 'grid-template-columns:minmax(0,1fr) auto' }, h('div', {}, h('div', { style: 'overflow-wrap:anywhere' }, f.release || f.provider), dim(f.lang, f.hi && 'for the deaf', f.forced && 'forced', f.provider, f.score != null && 'match ' + f.score, f.uploader)),
          h('button', { onclick: tryIt(async e => { const b = e.currentTarget; b.disabled = true; try { await api('arr/subs/get', { app: s.app, kind: s.kind, id: s.id, series: s.series, provider: f.provider, subtitle: f.subtitle, format: f.format, hi: f.hi, forced: f.forced }); b.textContent = 'Downloaded'; load(); } catch (err) { b.disabled = false; throw err; } }) }, 'Get this one'))) : [h('p', {}, 'The providers have nothing for it.')]))).catch(e => box.replaceChildren(h('p', { className: 'bad' }, e.message)));
      };
      const out = [h('h3', {}, 'Subtitles (' + s.title + ')')];
      if (s.kind === 'series') out.push(dim(s.count ? plural(s.count, 'episode') + ' missing subtitles' : 'No subtitles missing'), s.count > 0 && h('div', { className: 'bar' }, h('button', { onclick: post('arr/subs', { app: s.app, kind: 'series', id: s.id }, () => toast(s.title + ' is searching for the missing subtitles.')) }, 'Search for all missing'), h('span', { className: 'dim' }, 'Open an episode to choose one by hand.')));
      else out.push(dim(s.have && s.have.length ? 'Has ' + s.have.join(', ') : 'Has none yet', s.missing.length ? 'Missing ' + s.missing.map(lang).join(', ') : 'None missing'),
        h('div', { className: 'bar' }, s.missing.map(m => h('button', { onclick: get(m) }, 'Search and download ' + lang(m))), h('button', { onclick: byHand }, 'Choose by hand')));
      return h('div', { className: 'group' }, out);
    };
    load();
    return box;
  }

  // ---- queue, calendar, missing and history ----
  async function apps(what, only) {
    what = ['queue', 'calendar', 'missing', 'history'].includes(what) ? what : 'queue';
    if (only === 'all') only = '';
    const d = await api('arr/list/' + what + '?' + new URLSearchParams({ app: only || '' }));
    if (!d.apps.length) return [h('h1', {}, 'Queue and calendar'), h('p', {}, 'Connect Sonarr, Radarr, Lidarr or Readarr first.'), h('a', { className: 'btn main-btn', href: '#/arr' }, 'Connect an app')];
    if (what === 'queue') { const timer = setTimeout(() => { if (!document.querySelector('dialog[open]') && !document.querySelector('.player')) route(); }, 15000); leave = () => clearTimeout(timer); }
    const link = (w, a) => '#/apps/' + w + (a ? '/' + a : '');
    const tabs = h('div', { className: 'bar' }, [['queue', 'Queue'], ['calendar', 'Calendar'], ['missing', 'Missing'], ['history', 'History']].map(([k, t]) => h('a', { className: 'btn' + (k === what ? ' main-btn' : ''), href: link(k, only) }, t)),
      d.apps.length > 1 && pickList('Which app', [['', 'All together'], ...d.apps.map(a => [a.name, a.title])], only || '', e => { location.hash = link(what, e.target.value); }));
    const tag = r => !only && d.apps.length > 1 ? r.appTitle : '';
    const reload = () => route();
    let rows = [];
    if (what === 'queue') rows = d.items.map(r => h('div', { className: 'plan', style: 'grid-template-columns:minmax(0,1fr) auto' }, h('div', {}, rowTitle(r), r.sub && dim(r.sub), h('progress', { max: 1, value: r.done, 'aria-label': 'Progress', style: 'width:100%' }),
      dim(Math.round(r.done * 100) + '%', r.status, r.left && r.left + ' left', r.size, r.client, tag(r)), (r.why || []).map(w => h('div', { className: 'bad' }, w))),
      h('button', { onclick: () => { const block = h('input', { type: 'checkbox', style: 'min-height:0' }), keepIt = h('input', { type: 'checkbox', style: 'min-height:0' }); sure('Take this out of the queue?', r.title + (r.sub ? ' · ' + r.sub : ''), 'Remove', async () => { await api('arr/queue/remove', { app: r.app, id: r.id, blocklist: block.checked, keep: keepIt.checked }); toast('Removed from the queue.'); reload(); },
        h('label', { className: 'tick' }, block, h('span', {}, 'Never take this release again', h('small', { className: 'dim' }, 'It goes on the blocklist, and the app looks for another.'))), h('label', { className: 'tick' }, keepIt, h('span', {}, 'Leave it in the download client'))); } }, 'Remove…')));
    if (what === 'calendar') { let last = ''; d.items.forEach(r => { const dn = day(r.when); if (dn !== last) { rows.push(h('h3', { style: 'margin-top:18px' }, dn || 'No date yet')); last = dn; } rows.push(h('div', { className: 'plan', style: 'grid-template-columns:minmax(0,1fr) auto' }, h('div', {}, rowTitle(r), dim(r.sub, tag(r))), h('span', { className: 'dim' }, r.have ? 'On disk' : ''))); }); }
    const rowOf = what === 'history' ? histRow : r => { const kind = (d.apps.find(a => a.name === r.app) || {}).kind, args = kind === 'sonarr' ? { episodes: [r.episode] } : kind === 'lidarr' ? { album: r.album } : {}, q = kind === 'sonarr' ? { id: r.series, episode: r.episode } : kind === 'lidarr' ? { id: r.series, album: r.album } : { id: r.series };
      return h('div', { className: 'plan', style: 'grid-template-columns:minmax(0,1fr) auto' }, h('div', {}, rowTitle(r), dim(r.sub, day(r.when), tag(r))), h('div', { className: 'bar', style: 'margin:0' }, h('button', { onclick: post('arr/do', { app: r.app, do: 'search', id: r.series, ...args }, () => toast(r.appTitle + ' is searching.')) }, 'Search'), kind !== 'readarr' && h('button', { onclick: () => releases(r.app, q, r.title + (r.sub ? ' · ' + r.sub : '')) }, 'Choose a release'))); };
    if (what === 'missing' || what === 'history') rows = d.items.map(rowOf);
    const empty = { queue: 'Nothing is downloading.', calendar: 'Nothing is due in the next 30 days.', missing: 'Nothing monitored is missing.', history: 'Nothing has happened yet.' }[what];
    // Missing and History can be long and come a part at a time: the rest loads as it's scrolled to.
    const list = h('div', {}, rows), long = (what === 'missing' || what === 'history') && d.items.length >= 50;
    let shown = d.items.length, full = d.total;
    const more = long && endless(list, async n => { const x = await api('arr/list/' + what + '?' + new URLSearchParams({ app: only || '', page: n })); if (!x.items.length) return null; shown += x.items.length; full = x.total; return x.items.map(rowOf); }, () => full - shown);
    return [h('h1', {}, 'Queue and calendar'), tabs, ...d.problems.map(p => h('p', { className: 'bad' }, p)), rows.length ? list : h('p', {}, empty), more];
  }

  // ---- Connections: every copy, its name, its order, where new titles go ----
  async function connections(how, btUrl, invite) {
    const [l, more] = await Promise.all([api('arr'), api('arr/apps')]);
    const timer = setTimeout(() => { if (!main.querySelector('input:focus') && !main.querySelector('details[open]') && !main.querySelector('.pairing') && !document.querySelector('.player') && !document.querySelector('dialog[open]')) route(); }, 20000); leave = () => clearTimeout(timer);
    const on = l.filter(x => x.connected), kinds = k => on.filter(x => x.kind === k);
    const order = on.map(x => x.name);
    const move = (name, by) => tryIt(async () => { const i = order.indexOf(name), j = i + by; if (j < 0 || j >= order.length) return; [order[i], order[j]] = [order[j], order[i]]; await api('arr/prefs', { order }); route(); });
    const form = (x, fresh) => {
      const t = x.title || cap(x.name), u = field('Address of ' + t, h('input', { value: x.url || '', type: 'url', placeholder: 'http://192.168.1.20:8989' })), k = field('API key of ' + t, h('input', { type: 'password', autocomplete: 'off', placeholder: x.connected ? 'Key saved; needed again for a new address' : 'API key' })),
        nm = field('Name of ' + t, h('input', { value: fresh ? '' : t, placeholder: 'Name, such as ' + cap(x.kind) + ' 4K', maxLength: 40 }));
      const save = (url, done) => tryIt(async () => { await api('arr/connect', { name: x.name, url, key: url ? k.value : '', ...(url && nm.value.trim() && nm.value.trim() !== t ? { title: nm.value.trim() } : {}) }); toast((url && nm.value.trim() || t) + done); route(); });
      return h('details', {}, h('summary', { className: 'dim' }, fresh ? 'Add another ' + cap(x.kind) : x.connected ? 'Change name or connection' : 'Connect'), h('div', { className: 'bar' }, nm, u, k, h('button', { className: 'main-btn', onclick: e => save(u.value, ' is connected.')(e) }, 'Save'),
        x.connected && !fresh && h('button', { onclick: () => sure('Disconnect ' + t + '?', more.shared ? 'It is removed from BackTrackarr too, which keeps it. ' + t + ' itself isn’t touched.' : t + ' itself isn’t touched.', 'Disconnect', async () => { await api('arr/connect', { name: x.name, url: '' }); toast(t + ' was disconnected.'); route(); }) }, 'Disconnect…')));
    };
    const sections = l.sort((a, b) => b.connected - a.connected).map(x => { const t = x.title || cap(x.name), many = kinds(x.kind).length > 1, i = order.indexOf(x.name);
      return h('section', { className: 'set' }, h('h2', {}, t),
        x.error && h('p', { className: 'bad' }, x.error), x.connected && !x.error && h('p', { className: 'dim' }, [...x.facts, many && x.default && x.canAdd ? 'New titles go here' : '', x.kind === 'prowlarr' ? '' : plural(x.missing, x.kind === 'bazarr' ? 'missing subtitle' : x.kind === 'mylar' ? 'wanted issue' : 'missing title')].filter(Boolean).join(' · ')),
        x.health.map(tx => h('p', { className: 'bad' }, tx)), x.queue.length > 0 && h('p', {}, h('a', { href: '#/apps/queue/' + x.name }, plural(x.queue.length, 'download') + ' in its queue')),
        x.connected && h('div', { className: 'bar' }, x.canAdd && h('a', { className: 'btn', href: '#/apps/queue/' + x.name }, 'Queue'), x.canAdd && h('a', { className: 'btn', href: '#/apps/calendar/' + x.name }, 'Calendar'), x.canAdd && h('a', { className: 'btn', href: '#/apps/missing/' + x.name }, 'Missing'), x.canAdd && h('a', { className: 'btn', href: '#/apps/history/' + x.name }, 'History'),
          many && x.canAdd && !x.default && h('button', { onclick: post('arr/prefs', { def: { [x.kind]: x.name } }, () => { toast('New titles go to ' + t + '.'); route(); }) }, 'Send new titles here'),
          on.length > 1 && h('button', { disabled: i <= 0, 'aria-label': 'Move ' + t + ' up', onclick: move(x.name, -1) }, '↑'), on.length > 1 && h('button', { disabled: i < 0 || i >= order.length - 1, 'aria-label': 'Move ' + t + ' down', onclick: move(x.name, 1) }, '↓')),
        form(x), x.connected && x.next && h('div', {}, form({ name: x.next, kind: x.kind, title: 'another ' + cap(x.kind), connected: false }, true))); });
    const libs = more.libraries.filter(b => more.apps.filter(a => a.kind === b.kind).length > 1);
    const libBox = libs.length ? h('section', { className: 'set' }, h('h2', {}, 'Where new titles go, by library'), h('p', { className: 'dim' }, 'A title added from a library’s page goes to the app chosen here. “The usual” is the one marked “New titles go here”.'),
      libs.map(b => h('div', { className: 'bar' }, h('span', { style: 'min-width:160px' }, b.title), pickList('App for ' + b.title, [['', 'The usual'], ...more.apps.filter(a => a.kind === b.kind).map(a => [a.name, a.title])], b.app || '', tryIt(async e => { await api('arr/prefs', { lib: { [b.id]: e.target.value } }); toast('Saved.'); }))))) : null;
    return [h('h1', {}, 'Connections'), await btkBox(how === 'pairbt' && btUrl && invite ? { url: btUrl, invite } : null), me.backtrackarr && h('p', {}, h('a', { className: 'btn', href: '#/watches' }, 'Where your watches go: Trakt, Simkl and others')), more.shared && on.length > 0 && h('p', { className: 'dim' }, 'These apps are kept in BackTrackarr: it holds their keys and Frontarr uses them through it. A change here is saved there.'), ...sections, libBox, me.owner && workBox()];
  }

  // Add titles: every copy can be chosen, the usual one first.
  const oldAdd = pages.add;
  async function add(q0) {
    const out = await oldAdd(q0), sel = out.map(n => n && n.querySelector && n.querySelector('select')).find(Boolean);
    if (sel) { const d = await api('arr/apps').catch(() => null), first = d && [...sel.options].find(o => (d.apps.find(a => a.name === o.value) || {}).default); if (first) sel.value = first.value; }
    return out;
  }

  const oldTitle = pages.title;
  async function title(key) {
    const out = await oldTitle(key);
    // Above "Trailers and extras" (the last, still empty part) when it's there.
    if (me.owner && Array.isArray(out)) { const end = out[out.length - 1], box = titleBox(key); if (end && end.tagName === 'DIV' && !end.childNodes.length) out.splice(out.length - 1, 0, box); else out.push(box); }
    return out;
  }

  const flat = fn => async (...args) => [await fn(...args)].flat(9).filter(x => x != null && x !== false);
  Object.assign(pages, { arr: flat(connections), apps: flat(apps), add, title });
})();
