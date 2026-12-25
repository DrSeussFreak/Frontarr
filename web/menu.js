// The menu's groups, in one place: which entry sits in which group, the order
// a group shows them in, and what a saved order, a hidden entry or a folded
// group does to that. Nothing here touches the page or asks the server, so
// tests/menu_test.js can try it by itself. The Android and Mac apps hold the
// same table (MenuGroups.kt, MenuGroups.swift): change all three together.
const MENU = (() => {
  const GROUPS = [['movies', 'Movies'], ['tv', 'TV'], ['live', 'Live TV'], ['books', 'Books'], ['music', 'Music'], ['photos', 'Photos'], ['other', 'Other libraries'], ['lists', 'Playlists'], ['discover', 'Discover'], ['yours', 'Yours'], ['manage', 'Manage']];
  // A library goes by its kind (media): films, shows, music, audiobooks, photos. Audiobookshelf's are books.
  const MEDIA = { movie: 'movies', show: 'tv', artist: 'music', audiobook: 'books', photo: 'photos' };
  // Every entry any Frontarr app has, in the order its group shows it.
  // Pinned lists come last in Playlists.
  // BackTrackarr's three pages have one id on the web and another in the apps.
  const IN = {
    live: ['live', 'dvr'], movies: [], tv: [], books: [], music: [], photos: [], other: [],
    lists: ['watchlist', 'fixed', 'smart', 'collection'],
    discover: ['foryou', 'explore', 'requests', 'add'],
    yours: ['notices', 'bthistory', 'bt/history', 'btcalendar', 'bt/calendar', 'year', 'btyear', 'bt/year', 'reports', 'downloads', 'together', 'remote'],
    manage: ['activity', 'arr', 'apps', 'checkup', 'libraries', 'copy', 'hooks'],
  };
  // Only the owner ever sees these, whatever a saved order says.
  const OWNER = new Set([...IN.manage, 'add']);
  // Folded until somebody opens it.
  const START_SHUT = ['manage'];
  const named = {}, rankOf = {};
  GROUPS.forEach(([g]) => IN[g].forEach((id, i) => { named[id] = g; rankOf[id] = 10 + i; }));

  // groupOf says where an entry goes: 'top', a group's id, 'bottom', or '' for
  // the groups and dividers people once made themselves, which are gone.
  function groupOf(x) {
    const id = String(x.id || '');
    if (x.kind || id.startsWith('g:') || id.startsWith('d:')) return '';
    if (id === 'home' || id === 'search') return 'top';
    if (id === 'settings') return 'bottom';
    if (named[id]) return named[id];
    if (x.pin) return 'lists';
    if (id.startsWith('abs')) return 'books';
    if (id.startsWith('lib')) return MEDIA[x.media] || 'other';
    return 'yours';
  }
  const rank = x => rankOf[x.id] || (x.id === 'home' ? 0 : x.id === 'search' ? 1 : String(x.id).startsWith('lib') ? 2 : String(x.id).startsWith('abs') ? 3 : 99);

  // layout sorts the entries into the menu. side is what the person saved
  // (order, hidden, names); shut is the groups folded on this device.
  // all: every entry this person may have, hidden ones too, in menu order.
  function layout(items, side, owner, shut) {
    side = side || {}; shut = shut || [];
    const order = side.order || [], hidden = side.hidden || [], names = side.names || {};
    const at = id => { const i = order.indexOf(id); return i < 0 ? 1e6 : i; };
    const where = g => g === 'top' ? -1 : g === 'bottom' ? 99 : GROUPS.findIndex(x => x[0] === g);
    const seen = new Set(), all = [];
    (items || []).forEach((x, n) => {
      const group = groupOf(x);
      if (!group || seen.has(x.id) || (!owner && OWNER.has(x.id))) return;
      seen.add(x.id);
      all.push({ ...x, group, n, name: names[x.id] || x.title || '', off: group !== 'bottom' && hidden.includes(x.id) });
    });
    all.sort((a, b) => where(a.group) - where(b.group) || at(a.id) - at(b.id) || rank(a) - rank(b) || a.n - b.n);
    const of = g => all.filter(x => x.group === g && !x.off);
    return {
      all, top: of('top'), bottom: of('bottom'), hidden: all.filter(x => x.off),
      // A group with one entry is just that entry: no heading over a lone child, and nothing to fold.
      groups: GROUPS.map(([id, title]) => { const items = of(id), single = items.length === 1; return { id, title, items, single, shut: !single && shut.includes(id) }; }).filter(g => g.items.length),
    };
  }

  // moved gives the order to save after an entry is put before or after
  // another one of its own group; null when the two aren't in the same group.
  function moved(items, side, owner, id, target, after) {
    const all = layout(items, side, owner).all, a = all.find(x => x.id === id), t = all.find(x => x.id === target);
    if (!a || !t || a === t || a.group !== t.group) return null;
    const ids = all.map(x => x.id).filter(x => x !== id);
    ids.splice(ids.indexOf(target) + (after ? 1 : 0), 0, id);
    return ids;
  }

  // Which groups are folded is one of the person's settings, kept on the server so
  // it is the same in every app: menuShut = { at: when it changed, shut: [group ids] }.
  // The server keeps the newest (shared.go).
  const shutOf = v => v && Array.isArray(v.shut) ? v.shut.filter(x => typeof x === 'string') : [...START_SHUT];
  function folded(v, group, at) {
    const now = shutOf(v);
    return { at, shut: now.includes(group) ? now.filter(x => x !== group) : [...now, group] };
  }
  // Before that, each device kept its own note. carry gives that note as folds to
  // send up once (at: 1 only counts while the server has none), or null when there
  // is nothing to carry; forget drops the note.
  const key = who => 'menuShut:' + (who || '');
  function carry(store, who, v) {
    if (v || store[key(who)] == null) return null;
    try { const l = JSON.parse(store[key(who)]); if (Array.isArray(l)) return { at: 1, shut: l.filter(x => typeof x === 'string') }; } catch { }
    return null;
  }
  const forget = (store, who) => { delete store[key(who)]; };
  return { GROUPS, IN, OWNER, groupOf, layout, moved, shutOf, folded, carry, forget };
})();
