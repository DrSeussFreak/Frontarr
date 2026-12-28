'use strict';
// Reports and dashboards. BackTrackarr keeps the history and works each
// report out for whoever is looking (the owner sees everyone, anyone else
// their own, nobody a library hidden from them); this page draws it.
// A dashboard is a name, dates and the panels in your order; they are saved
// to your account with the rest of your settings.
(() => {
  const day = d => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
  const ago = n => { const d = new Date(); d.setDate(d.getDate() - n); return d; };
  const ranges = [['7', 'Last 7 days'], ['30', 'Last 30 days'], ['90', 'Last 90 days'], ['year', 'This year'], ['lastyear', 'Last year'], ['all', 'All time'], ['custom', 'Choose dates…']];
  function dates(b) {
    const now = new Date(), y = now.getFullYear();
    switch (b.range) {
      case '7': case '90': return [day(ago(+b.range - 1)), day(now)];
      case 'year': return [y + '-01-01', day(now)];
      case 'lastyear': return [(y - 1) + '-01-01', (y - 1) + '-12-31'];
      case 'all': return [(y - 20) + '-01-01', day(now)];
      case 'custom': if (b.from && b.to) return [b.from, b.to];
    }
    return [day(ago(29)), day(now)];
  }
  const allPanels = [['when', 'When'], ['people', 'By person'], ['libraries', 'By library'], ['top', 'Most watched'], ['devices', 'By device'], ['clock', 'Time of day and day of the week'],
    ['streams', 'Direct or converted'], ['never', 'Never watched'], ['added', 'Added'], ['storage', 'Storage']];
  const panelName = Object.fromEntries(allPanels);
  const fresh = name => ({ name, range: '30', panels: allPanels.map(p => p[0]) });
  // What is saved, made safe: at least one dashboard, only panels that exist.
  function saved() {
    const r = prefs().reports || {}, boards = (Array.isArray(r.boards) ? r.boards : []).filter(b => b && typeof b.name === 'string' && Array.isArray(b.panels))
      .map(b => ({ name: b.name, range: ranges.some(x => x[0] === b.range) ? b.range : '30', from: b.from || '', to: b.to || '', panels: b.panels.filter(p => panelName[p]) }));
    if (!boards.length) boards.push(fresh('Everything'));
    return { boards, at: Math.min(Math.max(0, r.at | 0), boards.length - 1) };
  }
  const size = n => n >= 1e12 ? (n / 1e12).toFixed(2) + ' TB' : n >= 1e9 ? (n / 1e9).toFixed(1) + ' GB' : n >= 1e6 ? Math.round(n / 1e6) + ' MB' : Math.round(n / 1e3) + ' KB';
  const hrs = n => n.toLocaleString(undefined, { maximumFractionDigits: 1 }) + ' h';
  const when = s => s ? new Date(s * 1000).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' }) : '';
  // Text made of several parts is translated part by part; names of titles,
  // libraries, people and devices are marked so they are never translated.
  const tr = I18N.tr, kindWord = { movie: tr('Film'), show: tr('TV show'), artist: tr('Artist') };
  const num = (n, one) => n.toLocaleString() + ' ' + tr(n === 1 ? one : one + 's');
  const raw = t => h('span', { 'data-keep': '' }, t);
  const known = n => n === 'Unknown' ? tr(n) : n;
  // Lines with a bar: name, bar by share of the biggest, the numbers.
  function lines(rows, value, text) {
    const top = Math.max(1, ...rows.map(value));
    return h('div', { className: 'rep-lines', role: 'list' }, rows.map(r => h('div', { role: 'listitem' }, h('span', { className: 'rep-name', title: r.name, 'data-keep': '' }, r.name),
      h('span', { className: 'rep-bar' }, h('i', { style: 'width:' + Math.max(1, Math.round(value(r) / top * 100)) + '%' })), h('span', { className: 'rep-num' }, text(r)))));
  }
  const playLines = rows => lines(rows, r => r.plays, r => num(r.plays, 'play') + ' · ' + hrs(r.hours));
  const sizeLines = rows => lines(rows, r => r.bytes, r => size(r.bytes) + ' · ' + num(r.files, 'file'));
  const bars = (vals, names, tip) => { const top = Math.max(1, ...vals); return h('div', { className: 'yr-bars', role: 'list' }, vals.map((v, i) => h('div', { role: 'listitem', title: (tip ? tip[i] : names[i]) + ': ' + num(v, 'play') }, h('i', { style: 'height:' + Math.round(v / top * 100) + '%' }), h('small', {}, names[i] || '\u00a0')))); };
  const table = (head, rows) => h('table', { className: 'bt-table' }, h('thead', {}, h('tr', {}, head.map(x => h('th', {}, x)))), h('tbody', {}, rows.map(r => h('tr', {}, r.map(x => h('td', {}, x))))));
  function saveCsv(name, head, rows) {
    const cell = v => { v = v == null ? '' : String(v); return /[",\n]/.test(v) ? '"' + v.replace(/"/g, '""') + '"' : v; };
    const a = h('a', { href: URL.createObjectURL(new Blob(['\ufeff' + [head.map(tr), ...rows].map(r => r.map(cell).join(',')).join('\r\n') + '\r\n'], { type: 'text/csv' })), download: name + '.csv' });
    a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }
  // Plays per day, or per month when the dates are long, per year when longer still.
  // Days without plays count too, from the first day asked for (or the first play, for all time).
  function overTime(days, from, to, all) {
    const first = all ? days[0].day : from, m = new Map(), end = new Date(to + 'T12:00');
    const span = Math.round((end - new Date(first + 'T12:00')) / 864e5) + 1, cut = span > 1100 ? 4 : span > 62 ? 7 : 10;
    for (const x = new Date(first + 'T12:00'); x <= end; x.setDate(x.getDate() + 1)) m.set(day(x).slice(0, cut), 0);
    for (const d of days) m.set(d.day.slice(0, cut), (m.get(d.day.slice(0, cut)) || 0) + d.plays);
    const keys = [...m.keys()], step = Math.ceil(keys.length / 12);
    const label = k => cut === 10 ? String(+k.slice(8)) : cut === 7 ? new Date(k + '-15').toLocaleDateString([], { month: 'short' }) : k;
    return { names: keys.map((k, i) => i % step ? '' : label(k)), vals: keys.map(k => m.get(k)), tip: keys };
  }

  async function reports(who) {
    const st = saved(), b = st.boards[st.at], [from, to] = dates(b);
    const d = await api('reports?' + new URLSearchParams({ from, to, who: who || '' })), r = d.report;
    const store = () => keep({ reports: st }), again = () => { store(); route(); };
    const go = w => { location.hash = '#/reports' + (w ? '/' + encodeURIComponent(w) : ''); };
    let arranging = !!reports.arranging; reports.arranging = false;
    const redraw = () => { reports.arranging = arranging; store(); route(); };
    const file = n => 'frontarr-' + n + '-' + d.from + '-to-' + d.to;

    // Each panel: what it shows, and its rows for a CSV file.
    const draw = {
      when: () => { const o = r.days.length && overTime(r.days, d.from, d.to, b.range === 'all'); return { body: o ? bars(o.vals, o.names, o.tip) : null, csv: [['Day', 'Plays', 'Hours'], r.days.map(x => [x.day, x.plays, x.hours])] }; },
      people: () => ({ skip: !d.everyone && r.people.length < 2, body: r.people.length ? playLines(r.people.map(x => ({ ...x, name: person(x.name) }))) : null, csv: [['Person', 'Plays', 'Hours'], r.people.map(x => [person(x.name), x.plays, x.hours])] }),
      libraries: () => ({ body: r.libraries.length ? playLines(r.libraries) : null, csv: [['Library', 'Plays', 'Hours'], r.libraries.map(x => [x.name, x.plays, x.hours])] }),
      top: () => ({ body: r.top.length ? table(['', 'Title', 'Kind', 'Plays', 'Hours', d.user ? null : 'People'].filter(x => x != null), r.top.map((x, i) => [i + 1, raw(x.title + (x.year ? ' (' + x.year + ')' : '')), kindWord[x.kind] || '', x.plays, hrs(x.hours), d.user ? null : x.people].filter(x => x != null))) : null,
        csv: [['Title', 'Year', 'Kind', 'Plays', 'Hours', 'People'], r.top.map(x => [x.title, x.year || '', kindWord[x.kind] || '', x.plays, x.hours, x.people])] }),
      devices: () => ({ body: r.devices.length ? [playLines(r.devices.map(x => ({ ...x, name: known(x.name) }))), r.apps.length ? [h('h3', {}, 'By app'), playLines(r.apps.map(x => ({ ...x, name: known(x.name) })))] : null] : null,
        csv: [['Device or app', 'Kind', 'Plays', 'Hours'], [...r.devices.map(x => [known(x.name), tr('Device'), x.plays, x.hours]), ...r.apps.map(x => [known(x.name), tr('App'), x.plays, x.hours])]] }),
      clock: () => { const hn = r.byHour.map((_, i) => i % 3 ? '' : new Date(2000, 0, 1, i).toLocaleTimeString([], { hour: 'numeric' }).replace(/\s/g, '').toLowerCase()), ht = r.byHour.map((_, i) => new Date(2000, 0, 1, i).toLocaleTimeString([], { hour: 'numeric' })), wd = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].map(tr);
        return { body: r.plays ? [bars(r.byHour, hn, ht), h('div', { style: 'height:18px' }), bars(r.byWeekday, wd)] : null, csv: [['When', 'Plays'], [...r.byHour.map((v, i) => [ht[i], v]), ...r.byWeekday.map((v, i) => [wd[i], v])]] }; },
      streams: () => { const n = Object.fromEntries(r.streams.map(x => [x.name, x.plays])), total = r.streams.reduce((t, x) => t + x.plays, 0), pct = v => total ? Math.round((v || 0) / total * 100) + '%' : '';
        const rows = [['direct', 'Sent as it is', 'The file went to the device untouched. Best picture, least work for the server.'], ['repack', 'Repackaged', 'Same picture and sound, put in a wrapper the device can open. Hardly any work.'], ['converted', 'Converted', 'The server re-made the picture or sound while playing. Uses the most power, and can look worse.']];
        return { body: total ? [lines(rows.map(x => ({ name: tr(x[1]), plays: n[x[0]] || 0 })), x => x.plays, x => num(x.plays, 'stream') + ' · ' + pct(x.plays)), h('ul', { className: 'dim rep-notes' }, rows.map(x => h('li', {}, h('b', {}, tr(x[1]) + ': '), x[2]))),
          r.streamsByPerson.length > 1 ? table(['Person', 'As it is', 'Repackaged', 'Converted'], r.streamsByPerson.map(x => [raw(person(x.name)), x.direct, x.repack, x.converted])) : null] : null,
          empty: 'Nothing noted in these dates. BackTrackarr notes how each stream is sent while it plays, starting from the day it was updated to do so; older plays can’t be told apart.',
          csv: [['Person', 'Sent as it is', 'Repackaged', 'Converted'], r.streamsByPerson.map(x => [person(x.name), x.direct, x.repack, x.converted])] }; },
      never: () => ({ body: r.never.items.length ? [h('p', {}, (!d.user ? 'Nobody has played: ' : d.everyone ? 'Never played by ' + person(d.user) + ': ' : 'You have never played: ') + num(r.never.movies, 'film') + ' and ' + num(r.never.shows, 'show') + '.', ' ', h('span', {}, 'The ones in the library longest come first. This doesn’t go by the dates above.'), ' ', r.never.movies + r.never.shows > r.never.items.length ? h('span', {}, 'Only the first ' + r.never.items.length + ' are listed.') : null),
        table(['Title', 'Kind', 'Library', 'In the library since'], r.never.items.map(x => [raw(x.title + (x.year ? ' (' + x.year + ')' : '')), kindWord[x.kind] || '', raw(x.library), when(x.added)]))] : null, empty: 'Everything has been played at least once.',
        csv: [['Title', 'Year', 'Kind', 'Library', 'In the library since'], r.never.items.map(x => [x.title, x.year || '', kindWord[x.kind] || '', x.library, x.added ? day(new Date(x.added * 1000)) : ''])] }),
      added: () => { const a = r.added, n = a.movies + a.episodes + a.tracks;
        return { body: n ? [h('p', {}, 'Added: ' + [a.movies && num(a.movies, 'film'), a.episodes && num(a.episodes, 'episode'), a.tracks && num(a.tracks, 'song')].filter(Boolean).join(', ') + '.'), lines(a.libraries, x => x.plays, x => x.plays.toLocaleString() + ' ' + tr('added')),
          a.recent.length ? [h('h3', {}, 'Newest'), table(['Title', 'Library', 'Added'], a.recent.map(x => [raw(x.title + (x.year ? ' (' + x.year + ')' : '') + (x.count ? ' · ' + num(x.count, 'episode') : '')), raw(x.library), when(x.added)]))] : null] : null, empty: 'Nothing was added in these dates.',
          csv: [['Title', 'Year', 'Kind', 'Episodes', 'Library', 'Added'], a.recent.map(x => [x.title, x.year || '', kindWord[x.kind] || '', x.count || '', x.library, x.added ? day(new Date(x.added * 1000)) : ''])] }; },
      storage: () => { const s = d.storage;
        if (!d.storageReady || !s) return { body: [h('p', {}, 'Adding up the size of every file. This takes a minute the first time.'), h('button', { onclick: route }, 'Look again')] };
        return { body: [h('p', {}, size(s.bytes) + ' in ' + num(s.files, 'file') + ', as Plex lists them. This doesn’t go by the dates above.'), h('h3', {}, 'By library'), sizeLines(s.libraries), h('h3', {}, 'By quality'), sizeLines(s.qualities),
          d.disks.length ? [h('h3', {}, 'Room left on the disks'), lines(d.disks.map(x => ({ name: x.path, used: x.total - x.free, ...x })), x => x.used / x.total * 100, x => size(x.free) + ' free of ' + size(x.total)), h('p', { className: 'dim' }, 'The bar is how full each disk is, as Sonarr and Radarr see it.')] : null],
          csv: [['Library or quality', 'Kind', 'Bytes', 'Files'], [...s.libraries.map(x => [x.name, tr('Library'), x.bytes, x.files]), ...s.qualities.map(x => [x.name, tr('Quality'), x.bytes, x.files])]] }; },
    };

    const move = (i, by) => { const p = b.panels, j = i + by; if (j < 0 || j >= p.length) return; [p[i], p[j]] = [p[j], p[i]]; redraw(); };
    const panels = b.panels.map((id, i) => {
      const p = draw[id](); if (p.skip) return null;
      const tools = arranging ? h('span', { className: 'rep-tools' }, h('button', { disabled: i === 0, 'aria-label': 'Move ' + tr(panelName[id]) + ' up', onclick: () => move(i, -1) }, '↑'), h('button', { disabled: i === b.panels.length - 1, 'aria-label': 'Move ' + tr(panelName[id]) + ' down', onclick: () => move(i, 1) }, '↓'), h('button', { onclick: () => { b.panels.splice(i, 1); redraw(); } }, 'Hide'))
        : p.csv && p.csv[1].length ? h('span', { className: 'rep-tools' }, h('button', { title: 'Save these rows as a file a spreadsheet opens', onclick: () => saveCsv(file(id), p.csv[0], p.csv[1]) }, 'Save as CSV')) : null;
      return h('section', { className: 'set rep-panel' }, h('h2', {}, panelName[id], tools), p.body || h('p', { className: 'dim' }, p.empty || 'Nothing played in these dates.'));
    });
    const off = allPanels.filter(p => !b.panels.includes(p[0]));

    const customDates = b.range === 'custom' && [field('From', h('input', { type: 'date', value: from, max: to, onchange: e => { if (e.target.value) { b.from = e.target.value; b.to = b.to || to; again(); } } })), 'to', field('To', h('input', { type: 'date', value: to, min: from, max: day(new Date()), onchange: e => { if (e.target.value) { b.to = e.target.value; b.from = b.from || from; again(); } } }))];
    const picks = h('div', { className: 'bar' },
      st.boards.length > 1 ? pickList('Dashboard', st.boards.map((x, i) => [String(i), x.name]), String(st.at), e => { st.at = +e.target.value; again(); }) : null,
      pickList('Dates', ranges, b.range, e => { b.range = e.target.value; if (b.range === 'custom') { b.from = from; b.to = to; } again(); }), customDates,
      d.people.length > 1 ? pickList('Person', [['', 'Everyone'], ...d.people.map(n => [n, person(n)])], d.user || '', e => go(e.target.value)) : null);
    const named = (ask, start) => { const n = (prompt(ask, start) || '').trim().slice(0, 60); return n; };
    const manage = h('div', { className: 'bar' },
      h('button', { 'aria-pressed': String(arranging), onclick: () => { arranging = !arranging; redraw(); } }, arranging ? 'Done arranging' : 'Arrange panels'),
      h('button', { title: 'Keep these dates and panels under a name of their own', onclick: () => { const n = named('Name for the new dashboard', ''); if (n) { st.boards.push({ ...b, name: n, panels: [...b.panels] }); st.at = st.boards.length - 1; again(); toast('“' + n + '” saved. Pick it under Dashboard.'); } } }, 'Save as a new dashboard'),
      st.boards.length > 1 || b.name !== 'Everything' ? h('button', { onclick: () => { const n = named('New name', b.name); if (n && n !== b.name) { b.name = n; again(); } } }, 'Rename') : null,
      st.boards.length > 1 ? h('button', { onclick: () => { if (confirm('Remove the dashboard “' + b.name + '”? The plays themselves stay.')) { st.boards.splice(st.at, 1); st.at = 0; again(); } } }, 'Remove this dashboard') : null);

    return [h('h1', {}, 'Reports' + (st.boards.length > 1 ? ': ' + (b.name === 'Everything' ? tr(b.name) : b.name) : '')), picks,
      d.unlinked ? h('p', { className: 'bad' }, 'BackTrackarr doesn’t know which plays are yours yet. Ask the owner to link you to your Plex name there.') : null,
      h('p', { className: 'dim' }, (d.user && d.everyone ? person(d.user) + '’s plays' : d.everyone ? 'All plays' : 'Your plays') + ', ' + new Date(d.from + 'T12:00').toLocaleDateString([], { dateStyle: 'medium' }) + ' to ' + new Date(d.to + 'T12:00').toLocaleDateString([], { dateStyle: 'medium' }) + '.'),
      h('div', { className: 'stats' }, [[r.plays, r.plays === 1 ? 'play' : 'plays'], [r.hours, r.hours === 1 ? 'hour' : 'hours'], [r.titles, r.titles === 1 ? 'film, show or artist' : 'films, shows and artists']].map(([n, t]) => h('div', { className: 'stat' }, h('b', {}, n.toLocaleString(undefined, { maximumFractionDigits: 1 })), h('span', { className: 'dim' }, t)))),
      manage,
      arranging && off.length ? h('p', { className: 'bar' }, 'Hidden: ', off.map(p => h('button', { onclick: () => { b.panels.push(p[0]); redraw(); } }, tr('Show') + ' ' + tr(p[1])))) : null,
      h('div', { className: 'rep-grid' }, panels)].flat(9).filter(x => x != null && x !== false);
  }
  pages.reports = reports;
})();
