'use strict';
// Live TV guide and the DVR: the guide as a grid or one channel's list,
// search, filters, favourite and hidden channels; recording one showing or a
// series with its choices; the DVR page with what's recording, the schedule,
// the series rules (change, priority, remove), recorded and failed ones.
(() => {
  const guidePic = p => '/img?k=guide&p=' + encodeURIComponent(p);
  const logoImg = (p, cls) => p ? h('img', { className: cls || '', src: guidePic(p), alt: '', loading: 'lazy', onerror: e => e.target.remove() }) : null;
  const t = s => new Date(s * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  const midnight = s => new Date(new Date(s * 1000).setHours(0, 0, 0, 0)).getTime() / 1000;
  const dayName = (s, now) => { const diff = Math.round((midnight(s) - midnight(now || Date.now() / 1000)) / 86400); return diff === 0 ? 'Today' : diff === 1 ? 'Tomorrow' : diff === -1 ? 'Yesterday' : new Date(s * 1000).toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric' }); };
  const longDay = s => new Date(s * 1000).toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' });
  const name = a => a.show || a.title;
  // "7.1 WLSDT (ABC)" already starts with its number.
  const chName = a => a.channel && a.number && a.channel.startsWith(a.number + ' ') ? a.channel : [a.number, a.channel].filter(Boolean).join(' ');
  const about = a => [a.show && a.season && a.episode ? epNo(a) : '', a.show && a.title !== a.show ? a.title : '', a.new ? 'New' : '', a.kind === 'film' ? 'Film' : ''].filter(Boolean).join(' · ');
  const store = (k, v) => { try { if (v === undefined) return JSON.parse(localStorage.getItem('guide.' + k)); localStorage.setItem('guide.' + k, JSON.stringify(v)); } catch { return null; } };
  const watch = (c, a) => play('', 0, { dvr: c.dvr, channel: c.id, title: c.number + ' ' + c.name + (a ? ' · ' + name(a) : '') });

  // ---- choices for recording, or for changing a rule ----
  // Each of Plex's settings in plain words: a list, a number or yes/no.
  function choiceForm(o, libs) {
    const inputs = {};
    const one = s => {
      let el;
      if (s.options) el = pickList(s.label, s.options, s.value);
      else if (s.type === 'bool') { el = h('input', { type: 'checkbox', checked: s.value === 'true' }); return h('label', { className: 'check' }, inputs[s.id] = el, ' ' + s.label); }
      else el = field(s.label, h('input', { type: s.type === 'int' ? 'number' : 'text', value: s.value, min: s.type === 'int' ? 0 : null, max: s.type === 'int' ? 180 : null, style: 'width:7em' }));
      inputs[s.id] = el;
      return h('label', { className: 'rec-choice' }, h('span', {}, s.label), el);
    };
    const main = o.settings.filter(s => !s.more), more = o.settings.filter(s => s.more);
    const lib = libs.length ? pickList('Library', libs.map(l => [String(l.id), l.title]), String(o.library || libs[0].id), () => drawFolders()) : null;
    const folderBox = h('span');
    let folder = null;
    const drawFolders = () => { const l = libs.find(x => String(x.id) === lib.value) || libs[0]; folder = pickList('Folder', l.folders.map(f => [String(f.id), f.path]), String(l.folders.some(f => f.id === o.folder) ? o.folder : (l.folders[0] || {}).id)); folderBox.replaceChildren(folder); };
    if (lib) drawFolders();
    const box = h('div', { className: 'rec-form' }, main.map(one),
      lib && h('label', { className: 'rec-choice' }, h('span', {}, 'Where it goes'), h('span', { className: 'bar', style: 'margin:0' }, lib, folderBox)),
      more.length ? h('details', {}, h('summary', {}, 'More choices'), more.map(one)) : null);
    const value = () => {
      const prefs = {};
      for (const s of o.settings) { const el = inputs[s.id]; if (!el) continue; const v = el.type === 'checkbox' ? String(el.checked) : String(el.value); if (v !== s.value) prefs[s.id] = v; }
      return { prefs, library: lib ? +lib.value : 0, folder: folder ? +folder.value : 0 };
    };
    return [box, value];
  }

  // recordDialog records a programme: this one or the series, with choices.
  async function recordDialog(a, series, done) {
    const d = await api('dvr/options?guid=' + encodeURIComponent(a.guid));
    const o = d.choices.find(x => x.series === series);
    if (!o) throw new Error(series ? 'Plex can only record this one showing, not a series.' : 'Plex can’t record this.');
    const [form, value] = choiceForm(o, d.libraries);
    const dlg = ask(series ? 'Record the series: ' + (d.title || name(a)) : 'Record ' + name(a),
      h('p', { className: 'dim' }, series ? 'Every episode that comes on, with these choices. You can change them later on the DVR page.' : 'Just this showing.'), form,
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async e => { e.target.disabled = true; try { const r = await api('record', { guid: a.guid, series, ...value() }); dlg.close(); toast(r.message); (done || route)(); } finally { e.target.disabled = false; } }) }, series ? 'Record the series' : 'Record')));
  }

  // ruleDialog changes a series rule.
  async function ruleDialog(r) {
    const d = await api('dvr/options?sub=' + r.sub);
    const [form, value] = choiceForm(d.choices[0], d.libraries);
    const dlg = ask('Change “' + (d.title || r.title) + '”', form,
      h('div', { className: 'bar' }, h('button', { className: 'main-btn', onclick: tryIt(async () => { await api('dvr/rule', { sub: r.sub, ...value() }); dlg.close(); toast('Changed.'); route(); }) }, 'Save'),
        h('button', { className: 'danger', onclick: removeRule(r, () => dlg.close()) }, 'Stop recording it')));
  }
  const removeRule = (r, before) => tryIt(async () => {
    if (!confirm('Stop recording “' + r.title + '”? What is already recorded stays.')) return;
    if (before) before();
    await api('unrecord', { sub: r.sub }); toast('“' + r.title + '” won’t record any more.'); route();
  });
  const skip = a => tryIt(async () => { if (!confirm('Don’t record ' + name(a) + (a.season ? ' ' + epNo(a) : '') + ' on ' + dayName(a.begins) + ' at ' + t(a.begins) + '? The rest of the series still records.')) return; const r = await api('dvr/skip', { op: a.op }); toast(r.message); route(); });
  const dontRecord = a => tryIt(async () => { if (!confirm('Don’t record ' + name(a) + '?')) return; await api('unrecord', { sub: a.sub }); toast('It won’t record.'); route(); });

  // otherShowings lists the other times a programme is on, to record one
  // of them instead of one that clashes.
  async function otherShowings(a) {
    const d = await api('dvr/showings?guid=' + encodeURIComponent(a.guid));
    const l = d.showings.filter(x => !(x.begins === a.begins && x.channelId === a.channelId));
    const dlg = ask('Other showings of ' + name(a) + (a.season ? ' ' + epNo(a) : ''),
      l.length ? l.map(x => h('div', { className: 'plan' }, h('span', { className: 'time' }, dayName(x.begins) + ' ' + t(x.begins)), h('div', {}, h('b', {}, chName(x)), h('div', { className: 'dim' }, about(x))),
        x.sub ? h('span', { className: 'mark rec', style: 'position:static;display:inline-block' }, 'Set to record') : h('button', { onclick: tryIt(async () => { await api('record', { guid: x.guid, series: false, at: x.begins, channel: x.channelId }); if (a.op && confirm('Recording that showing. Also skip the one that clashes?')) await api('dvr/skip', { op: a.op }); dlg.close(); toast('It will record then.'); route(); }) }, 'Record this one instead')))
        : h('p', {}, 'The guide has no other showing of it. To keep it, skip another recording at that time, or move this series up on the Series rules tab.'));
  }

  // details is a programme's box: what it is, Watch, record or stop.
  function details(c, a, now, may) {
    now = now || Date.now() / 1000;
    const on = a.begins <= now && a.ends > now, over = a.ends <= now;
    let d;
    const close = fn => tryIt(async e => { d.close(); await fn(e); });
    d = ask(name(a),
      h('p', { className: 'dim' }, about(a)),
      h('p', {}, logoImg(c.logo, 'ch-logo'), ' ', c.number + ' ' + c.name + ' · ' + dayName(a.begins, now) + ', ' + t(a.begins) + ' to ' + t(a.ends)),
      a.summary && h('p', {}, a.summary),
      a.sub && h('p', {}, h('span', { className: 'mark rec', style: 'position:static;display:inline-block' }, a.series ? 'The series is set to record' : 'Set to record')),
      h('div', { className: 'bar' },
        on && c.dvr && h('button', { className: 'main-btn', onclick: () => { d.close(); watch(c, a); } }, 'Watch'),
        may && !over && a.guid && !a.sub && h('button', { className: on ? '' : 'main-btn', onclick: close(() => api('record', { guid: a.guid, series: false }).then(r => { toast(r.message); route(); })) }, on ? 'Record the rest' : 'Record this one'),
        may && !over && a.guid && !a.sub && a.show && h('button', { onclick: close(() => recordDialog(a, true)) }, 'Record the series…'),
        may && a.sub && a.series && a.op && !on && h('button', { onclick: close(skip(a)) }, 'Skip this one'),
        may && a.sub && a.sub !== '?' && !a.series && h('button', { onclick: close(dontRecord(a)) }, 'Don’t record'),
        may && a.sub && a.sub !== '?' && a.series && h('button', { onclick: close(() => ruleDialog({ sub: a.sub, title: name(a) })) }, 'Change the series…'),
        !on && !over && h('span', { className: 'dim' }, 'Starts ' + (dayName(a.begins, now) === 'Today' ? 'at ' : dayName(a.begins, now) + ' at ') + t(a.begins))));
    return d;
  }

  // ---- the guide ----
  const filters = [['', 'Everything'], ['fav', '★ Favourites'], ['film', 'Films'], ['sport', 'Sport'], ['news', 'News'], ['new', 'New episodes'], ['rec', 'Set to record']];
  const fits = (f, a) => !f || f === 'fav' || (f === 'new' ? a.new && a.type !== 'movie' : f === 'rec' ? !!a.sub : a.kind === f);

  async function setChannel(c, what) { const x = await api('guide/channel', { id: c.id, ...what }); Object.assign(c, { fav: x.fav.includes(c.id), hidden: x.hidden.includes(c.id) }); }

  // channelsDialog: every channel, with ★ for a favourite and Show or Hide.
  function channelsDialog(chs) {
    const rows = chs.map(c => {
      const star = h('button', { className: 'fav' + (c.fav ? ' on' : ''), 'aria-pressed': c.fav ? 'true' : 'false', title: 'Favourite', onclick: tryIt(async () => { await setChannel(c, { fav: !c.fav }); star.classList.toggle('on', c.fav); star.setAttribute('aria-pressed', c.fav); }) }, '★');
      const shown = h('input', { type: 'checkbox', checked: !c.hidden, onchange: tryIt(async () => { await setChannel(c, { hidden: !shown.checked }); }) });
      return h('div', { className: 'ch-pick' }, star, logoImg(c.logo, 'ch-logo'), h('b', {}, c.number), h('span', {}, c.name), h('label', { className: 'check' }, shown, ' Show'));
    });
    const d = ask('Your channels', h('p', { className: 'dim' }, '★ puts a channel at the top. Untick Show to leave it out of the guide. Only you see these.'), h('div', { className: 'ch-list' }, rows));
    d.addEventListener('close', () => route());
  }

  async function search(q, box, may) {
    if (!q.trim()) { box.replaceChildren(); return; }
    box.replaceChildren(h('p', { className: 'dim' }, 'Looking in the guide…'));
    const d = await api('guide/search?q=' + encodeURIComponent(q));
    if (!d.results.length) { box.replaceChildren(h('p', {}, 'Nothing in the guide called “' + q + '”.')); return; }
    box.replaceChildren(h('div', {}, h('h2', {}, 'Found in the guide'), h('button', { className: 'link', onclick: () => box.replaceChildren() }, 'Close'), d.results.map(r => h('section', { className: 'g-found' },
      h('div', { className: 'g-found-head' }, h('b', {}, r.title), r.year ? h('span', { className: 'dim' }, ' ' + r.year) : null, r.type === 'movie' ? h('span', { className: 'badge' }, 'Film') : null, r.sub ? h('span', { className: 'mark rec', style: 'position:static;display:inline-block' }, 'Series set to record') : null,
        may && !r.sub && r.type === 'show' && r.showings.length ? h('button', { onclick: tryIt(() => recordDialog(r.showings[0], true)) }, 'Record the series…') : null),
      r.showings.length ? r.showings.slice(0, 8).map(a => h('button', { className: 'g-found-row' + (a.sub ? ' rec' : ''), onclick: () => details({ id: a.channelId, number: a.number, name: a.channel, logo: a.logo, dvr: '' }, a, null, may) },
        h('span', { className: 'time' }, dayName(a.begins) + ' ' + t(a.begins)), h('span', {}, chName(a)), h('span', { className: 'dim' }, about(a)), a.sub ? h('span', { className: 'rec-dot' }, a.series ? 'Series' : 'Rec') : null))
        : h('p', { className: 'dim' }, 'Not on in the coming days.')))));
  }

  async function live(at, chosen) {
    const view = chosen ? 'list' : store('view') || 'grid', filter = store('filter') || '';
    if (chosen) store('view', 'list');
    if (view === 'list' && !chosen) chosen = store('channel');
    const span = 6 * 3600, hours = 6, start = s => s - s % 1800 - 1800; // half an hour before, so what's on now shows whole
    const nowS = Math.floor(Date.now() / 1000);
    const listMode = view === 'list' && chosen;
    const from0 = +at || (listMode ? start(nowS) : start(nowS));
    const g = await api('guide?days=1&hours=' + (listMode ? 24 : hours) + '&from=' + from0 + (listMode ? '&channel=' + encodeURIComponent(chosen) : ''));
    const now = g.now, from = g.from, may = g.owner;
    const timer = setTimeout(() => { if (!document.querySelector('.player') && !document.querySelector('dialog[open]')) route(); }, 300000); leave = () => clearTimeout(timer);
    if (!g.channels.length && !listMode) return [h('h1', {}, 'Live TV'), h('p', {}, 'Plex has no channels set up.')];
    const days = Array.from({ length: g.days || 1 }, (_, i) => midnight(now) + i * 86400), dayOf = midnight(from + 1);
    const go = s => { location.hash = '#/live/' + Math.round(s) + (listMode ? '/' + encodeURIComponent(chosen) : ''); };
    const setView = v => { store('view', v); location.hash = '#/live'; route(); };
    const find = h('input', { type: 'search', placeholder: 'Find a show or film', 'aria-label': 'Find a show or film in the guide', onkeydown: e => { if (e.key === 'Enter') tryIt(() => search(find.value, found, may))(); } });
    const found = h('div', { className: 'g-results' });
    const viewBar = h('div', { className: 'bar g-view', role: 'group', 'aria-label': 'How to show the guide' },
      h('button', { className: view === 'grid' ? 'on' : '', 'aria-pressed': String(view === 'grid'), onclick: () => setView('grid') }, 'Grid'),
      h('button', { className: view === 'list' ? 'on' : '', 'aria-pressed': String(view === 'list'), onclick: () => setView('list') }, 'One channel'),
      h('span', { className: 'g-find' }, find, h('button', { onclick: tryIt(() => search(find.value, found, may)) }, 'Find')));
    const filterBar = h('div', { className: 'bar g-filter', role: 'group', 'aria-label': 'Show only' }, filters.map(([k, n]) => h('button', { className: filter === k ? 'on' : '', 'aria-pressed': String(filter === k), onclick: () => { store('filter', k); route(); } }, n)),
      h('button', { className: 'link', onclick: () => channelsDialog(g.channels) }, 'Your channels…'));
    const dayBar = h('div', { className: 'bar g-days' }, days.map(s => h('button', { className: s === dayOf ? 'on' : '', 'aria-pressed': s === dayOf ? 'true' : 'false', onclick: () => go(s === midnight(now) ? start(now) : s + (listMode ? 0 : 18 * 3600)) }, dayName(s, now))));

    if (view === 'list') {
      // One channel's list, a day at a time.
      const all = g.channels, c = all[0];
      if (!listMode || !c) {
        const g2 = listMode ? await api('guide?hours=1') : g;
        return [h('h1', {}, 'Live TV'), viewBar, found, h('h2', {}, 'Pick a channel'), h('div', { className: 'ch-list' }, g2.channels.filter(x => !x.hidden).sort((a, b) => !!b.fav - !!a.fav).map(x => h('a', { className: 'ch-pick', href: '#/live/0/' + encodeURIComponent(x.id), onclick: () => store('channel', x.id) }, h('span', { className: 'fav' + (x.fav ? ' on' : '') }, x.fav ? '★' : ''), logoImg(x.logo, 'ch-logo'), h('b', {}, x.number), h('span', {}, x.name))))];
      }
      store('channel', c.id);
      const list = c.airings.filter(a => fits(filter, a));
      return [h('div', { className: 'g-top' }, h('h1', {}, logoImg(c.logo, 'ch-logo'), ' ', c.number + ' ' + c.name), h('span', { className: 'dim' }, dayName(from, now) + ' ' + t(from) + ' to ' + dayName(g.until, now) + ' ' + t(g.until))), viewBar, found,
        h('div', { className: 'bar' }, h('a', { className: 'btn', href: '#/live', onclick: () => store('channel', null) }, '← Other channels'), h('button', { className: 'main-btn', onclick: () => watch(c, c.airings.find(a => a.begins <= now && a.ends > now)) }, 'Watch ' + c.name),
          h('button', { onclick: tryIt(async () => { await setChannel(c, { fav: !c.fav }); route(); }) }, c.fav ? '★ Favourite' : '☆ Make a favourite')),
        dayBar, filterBar,
        h('div', { className: 'bar' }, h('button', { onclick: () => go(from - 86400), disabled: from <= now - 6 * 3600 }, '← Earlier'), h('button', { onclick: () => go(start(now)) }, 'Now'), h('button', { onclick: () => go(from + 86400), disabled: from + 86400 > days[days.length - 1] + 86400 }, 'Later →')),
        list.length ? list.map(a => { const on = a.begins <= now && a.ends > now; return h('button', { className: 'g-list-row' + (on ? ' on' : '') + (a.ends <= now ? ' past' : '') + (a.sub ? ' rec' : ''), onclick: () => details(c, a, now, may) },
          h('span', { className: 'time' }, (midnight(a.begins) !== midnight(from) ? dayName(a.begins, now) + ' ' : '') + t(a.begins)), h('span', {}, h('b', {}, a.sub ? h('span', { className: 'rec-dot' }, a.series ? 'Series' : 'Rec') : null, name(a)), h('small', { className: 'dim' }, about(a))), on ? h('span', { className: 'mark', style: 'position:static;display:inline-block' }, 'On now') : null); })
          : h('p', { className: 'dim' }, filter ? 'Nothing of that kind on this channel then.' : 'The guide has nothing for this channel then.')];
    }

    // The grid: channels down, time across; favourites first, hidden left out.
    const pos = s => Math.max(0, Math.min(100, (s - from) / span * 100));
    let chs = g.channels.filter(c => !c.hidden);
    if (filter === 'fav') chs = chs.filter(c => c.fav);
    else if (filter) chs = chs.filter(c => c.airings.some(a => fits(filter, a) && a.ends > from));
    chs.sort((a, b) => !!b.fav - !!a.fav);
    const hidden = g.channels.filter(c => c.hidden).length;
    const ticks = Array.from({ length: hours * 2 }, (_, i) => from - from % 1800 + i * 1800).filter(s => s >= from);
    const nowLine = now >= from && now < from + span ? h('div', { className: 'g-now', style: 'left:' + pos(now) + '%', title: 'Now, ' + t(now) }) : null;
    return [h('div', { className: 'g-top' }, h('h1', {}, 'Live TV'), h('span', { className: 'dim' }, dayName(from, now) + ', ' + t(from) + ' to ' + t(from + span))),
      viewBar, found, dayBar, filterBar,
      h('div', { className: 'bar' }, h('button', { onclick: () => go(Math.max(now - 6 * 3600, from - 3 * 3600)), disabled: from <= now - 6 * 3600 }, '← Earlier'), h('button', { onclick: () => go(start(now)) }, 'Now'), h('button', { onclick: () => go(from + 3 * 3600), disabled: from + 3 * 3600 > days[days.length - 1] + 86400 }, 'Later →'),
        h('span', { className: 'dim' }, 'Tap a programme to watch or record it.' + (hidden ? ' ' + plural(hidden, 'channel') + ' hidden.' : ''))),
      chs.length ? h('div', { className: 'guide' }, h('div', { className: 'g-row g-head' }, h('span'), h('div', { className: 'g-line' }, ticks.map(s => h('span', { style: 'left:' + pos(s) + '%' }, t(s))), nowLine && h('div', { className: 'g-now', style: 'left:' + pos(now) + '%' }, h('b', {}, 'Now')))),
        chs.map(c => {
          const on = c.airings.find(a => a.begins <= now && a.ends > now), label = c.number + ' ' + c.name;
          return h('div', { className: 'g-row' }, h('div', { className: 'g-ch-box' }, h('button', { className: 'g-ch', onclick: () => watch(c, on), 'aria-label': 'Watch ' + label, title: 'Watch ' + label }, logoImg(c.logo), h('b', {}, c.number), h('span', {}, c.name)),
            h('button', { className: 'fav g-fav' + (c.fav ? ' on' : ''), 'aria-pressed': c.fav ? 'true' : 'false', 'aria-label': (c.fav ? 'Not a favourite: ' : 'Make a favourite: ') + label, title: c.fav ? 'Favourite' : 'Make a favourite', onclick: tryIt(async () => { await setChannel(c, { fav: !c.fav }); route(); }) }, '★')),
            h('div', { className: 'g-line' }, nowLine && nowLine.cloneNode(), c.airings.map(a => { const l = pos(a.begins), w = pos(a.ends) - l; return w > 0 && h('button', { className: 'g-show' + (a === on ? ' on' : '') + (a.ends <= now ? ' past' : '') + (a.sub ? ' rec' : '') + (fits(filter, a) ? '' : ' dimmed'), style: 'left:' + l + '%;width:' + w + '%', title: (a.show ? a.show + ': ' : '') + a.title + ', ' + t(a.begins) + ' to ' + t(a.ends), onclick: () => details(c, a, now, may) }, h('b', {}, a.sub ? h('span', { className: 'rec-dot', title: a.series ? 'The series is set to record' : 'Set to record' }, a.series ? 'Series' : 'Rec') : null, name(a)), h('small', {}, a.show ? a.title : t(a.begins))); })));
        })) : h('p', {}, filter === 'fav' ? 'No favourite channels yet. Tap ★ beside a channel, or use Your channels.' : 'Nothing of that kind on now. Try Later, or Everything.')];
  }

  // ---- the DVR page ----
  const tabs = [['now', 'Recording now'], ['planned', 'Scheduled'], ['rules', 'Series rules'], ['done', 'Recorded'], ['failed', 'Failed']];
  async function dvr(tab) {
    const d = await api('recordings'), may = d.canRecord;
    tab = tabs.some(x => x[0] === tab) ? tab : 'planned';
    const on = d.scheduled.filter(r => r.begins <= d.now && r.ends > d.now), soon = d.scheduled.filter(r => r.begins > d.now), clash = d.scheduled.filter(r => r.clash && r.ends > d.now);
    const count = { now: on.length, planned: soon.length, rules: d.rules.length, done: d.recorded.length, failed: d.failed.length };
    const thumb = (p, n) => { const x = h('div', { className: 'pic' }, n); if (p) x.append(h('img', { src: guidePic(p), alt: '', loading: 'lazy', onerror: e => e.target.remove() })); return x; };
    const date = x => new Date(x * 1000).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' });
    const chLogo = p => h('span', { className: 'ch-logo' }, logoImg(p));
    const line = r => h('div', { className: 'plan' + (r.clash ? ' clash' : '') }, h('span', { className: 'time' }, t(r.begins)),
      h('div', { className: 'plan-what' }, chLogo(r.logo), h('div', {}, h('b', {}, name(r)), h('div', { className: 'dim' }, [about(r), chName(r), r.series ? 'Series' : 'Just this one'].filter(Boolean).join(' · ')),
        r.clash ? h('div', { className: 'bad' }, '⚠ Clash: more recordings at this time than tuners (' + d.tuners + '). One will be missed.') : null)),
      h('div', { className: 'bar', style: 'margin:0' },
        r.begins <= d.now ? h('span', { className: 'mark rec', style: 'position:static;display:inline-block' }, 'Recording until ' + t(r.ends)) : null,
        may && r.clash && r.guid ? h('button', { onclick: tryIt(() => otherShowings(r)) }, 'Other showings') : null,
        may && r.begins > d.now && r.series && r.op ? h('button', { onclick: skip(r) }, 'Skip this one') : null,
        may && r.begins > d.now && r.sub && !r.series ? h('button', { onclick: dontRecord(r) }, 'Don’t record') : null));
    const tunerText = d.tuners ? on.length + ' of ' + plural(d.tuners, 'tuner') + ' recording now' : (on.length ? plural(on.length, 'recording') + ' now' : 'Nothing recording now');
    const out = [h('h1', {}, 'DVR'),
      h('div', { className: 'bar' }, h('a', { className: 'btn', href: '#/live' }, 'Open the guide'), h('span', { className: 'dim' }, tunerText + '.' + (clash.length ? '' : ' No clashes.')), clash.length ? h('a', { className: 'bad', href: '#/dvr/planned' }, '⚠ ' + plural(clash.length, 'recording') + ' clash') : null),
      h('div', { className: 'bar g-days', role: 'tablist' }, tabs.map(([k, n]) => h('a', { className: 'btn' + (k === tab ? ' on' : ''), role: 'tab', 'aria-selected': String(k === tab), href: '#/dvr/' + k }, n + (count[k] ? ' (' + count[k] + ')' : ''))))];
    if (tab === 'now') out.push(on.length ? on.map(line) : h('p', {}, 'Nothing is recording now.'));
    if (tab === 'planned') {
      if (!soon.length) out.push(h('p', {}, 'Nothing is set to record. Find something in the guide and tap Record.'));
      let last = '';
      for (const r of soon) { if (longDay(r.begins) !== last) out.push(h('h3', { style: 'margin:18px 0 4px' }, last = longDay(r.begins))); out.push(line(r)); }
    }
    if (tab === 'rules') {
      const rules = d.rules.slice().sort((a, b) => a.order - b.order), old = rules.filter(r => r.state === 'old' && r.sub);
      const move = (r, i, up) => tryIt(async () => { const after = up ? (i >= 2 ? rules[i - 2].sub : '') : rules[i + 1].sub; await api('dvr/move', { sub: r.sub, after }); route(); });
      out.push(h('p', { className: 'dim' }, 'In order of priority: when two clash, the one higher up records. Active: something is planned. Waiting: nothing planned, but there were episodes in the last year. Old: nothing for over a year.'));
      if (may && old.length) out.push(h('div', { className: 'bar' }, h('button', { className: 'danger', onclick: tryIt(async e => { if (!confirm('Remove all ' + old.length + ' old rules? ' + old.map(r => r.title).join(', ') + '. What is already recorded stays.')) return; e.target.disabled = true; for (const r of old) await api('unrecord', { sub: r.sub }); toast('Removed ' + plural(old.length, 'old rule') + '.'); route(); }) }, 'Remove the ' + plural(old.length, 'old rule'))));
      if (!rules.length) out.push(h('p', {}, 'No series rules yet. In the guide, tap a show and choose Record the series.'));
      out.push(h('div', { className: 'rule-list' }, rules.map((r, i) => h('div', { className: 'rule-row ' + r.state }, thumb(r.thumb, r.title),
        h('div', {}, h('b', {}, r.title), ' ', h('span', { className: 'badge' + (r.state === 'active' ? ' warn' : '') }, { active: 'Active', waiting: 'Waiting', old: 'Old' }[r.state]),
          h('div', { className: 'dim' }, [r.airings, r.state === 'active' ? 'Next: ' + dayName(r.next, d.now) + ' ' + t(r.next) : r.last ? 'Last episode ' + date(r.last) : 'Nothing in your library yet'].filter(Boolean).join(' · ')),
          h('div', { className: 'dim' }, 'Goes to ' + (r.library || 'Plex’s choice') + (r.folder ? ' · ' + r.folder : ''))),
        may && r.sub ? h('div', { className: 'bar', style: 'margin:0' },
          h('button', { onclick: move(r, i, true), disabled: i === 0, 'aria-label': 'Higher priority: ' + r.title, title: 'Higher priority' }, '↑'),
          h('button', { onclick: move(r, i, false), disabled: i === rules.length - 1, 'aria-label': 'Lower priority: ' + r.title, title: 'Lower priority' }, '↓'),
          h('button', { onclick: tryIt(() => ruleDialog(r)) }, 'Change…'), h('button', { className: 'danger', onclick: removeRule(r) }, 'Remove')) : null))));
      if (d.owner) {
        const ppl = await api('dvr/people').catch(() => ({ people: [] }));
        if (ppl.people.length) out.push(h('section', { className: 'set' }, h('h2', {}, 'Who else can record'), h('p', { className: 'dim' }, 'They can set, change and remove recordings, using your DVR.'),
          ppl.people.map(p => { const box = h('input', { type: 'checkbox', checked: p.may, onchange: tryIt(async () => { await api('dvr/people', { id: p.id, may: box.checked }); toast(box.checked ? person(p.name) + ' can record.' : person(p.name) + ' can’t record any more.'); }) }); return h('label', { className: 'check', style: 'display:block' }, box, ' ' + person(p.name)); })));
      }
    }
    if (tab === 'done') {
      out.push(h('p', { className: 'dim' }, 'What came into your library for these rules in the last 30 days. Open one to watch it, or to delete it (that always asks first).'));
      out.push(d.recorded.length ? h('div', { className: 'grid' }, d.recorded.map(x => card({ key: x.key, type: x.type, title: x.title, show: x.show, season: x.season, episode: x.episode, thumb: x.thumb }))) : h('p', {}, 'Nothing in the last 30 days.'));
    }
    if (tab === 'failed') out.push(d.failed.length ? d.failed.map(r => h('div', { className: 'plan' }, h('span', { className: 'time' }, dayName(r.begins, d.now) + ' ' + t(r.begins)), h('div', {}, h('b', {}, name(r)), h('div', { className: 'dim' }, [about(r), r.channel, 'Plex says: ' + r.status].filter(Boolean).join(' · '))), r.guid && may ? h('button', { onclick: tryIt(() => otherShowings(r)) }, 'Find another showing') : null)) : h('p', {}, 'Nothing has failed lately.'));
    return out;
  }

  // The page is a list of nodes; parts above are lists of lists.
  const flat = fn => async (...args) => [await fn(...args)].flat(9).filter(x => x != null && x !== false);
  Object.assign(pages, { live: flat(live), dvr: flat(dvr) });
})();
