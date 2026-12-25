// The menu's groups in web/menu.js. From the repo's folder:
//   /System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/menu_test.js
load('web/menu.js');
let bad = 0; const eq = (a, b, n) => { if (JSON.stringify(a) !== JSON.stringify(b)) { bad++; print('FAIL ' + n + ': ' + JSON.stringify(a) + ' want ' + JSON.stringify(b)); } };
const M = MENU, it = id => ({ id, title: id });
// What the web builds for an owner with everything connected, in its old flat order.
const flat = ['home', 'search', 'lib1', 'lib2', 'lib3', 'abs9', 'live', 'dvr', 'watchlist', 'smart', 'fixed', 'collection', 'activity', 'arr', 'add', 'apps', 'checkup', 'libraries', 'foryou', 'explore', 'notices', 'requests', 'bthistory', 'btcalendar', 'btyear', 'reports', 'together', 'remote', 'year', 'downloads', 'copy', 'settings'];
const media = { lib1: 'movie', lib2: 'show', lib3: 'movie' }, items = flat.map(id => ({ id, title: id, media: media[id] })), ids = l => l.map(x => x.id), groups = l => Object.fromEntries(l.groups.map(g => [g.id, ids(g.items)]));

// Every entry lands in exactly one place, and nothing is lost.
let l = M.layout(items, {}, true, []);
const placed = [...ids(l.top), ...l.groups.flatMap(g => ids(g.items)), ...ids(l.bottom)];
eq([...placed].sort(), [...flat].sort(), 'every entry once');
eq(new Set(placed).size, flat.length, 'none twice');
eq(ids(l.top), ['home', 'search'], 'top'); eq(ids(l.bottom), ['settings'], 'bottom');
eq(groups(l), { movies: ['lib1', 'lib3'], tv: ['lib2'], live: ['live', 'dvr'], books: ['abs9'], lists: ['watchlist', 'fixed', 'smart', 'collection'], discover: ['foryou', 'explore', 'requests', 'add'],
  yours: ['notices', 'bthistory', 'btcalendar', 'year', 'btyear', 'reports', 'downloads', 'together', 'remote'], manage: ['activity', 'arr', 'apps', 'checkup', 'libraries', 'copy'] }, 'the groups as they come');
eq(l.groups.map(g => g.title), ['Movies', 'TV', 'Live TV', 'Books', 'Playlists', 'Discover', 'Yours', 'Manage'], 'headings in order');
// By kind of media; a group with one entry has no heading of its own and can't be folded.
eq(['movie', 'show', 'artist', 'audiobook', 'photo', 'clip', undefined].map(m => M.groupOf({ id: 'lib9', media: m })), ['movies', 'tv', 'music', 'books', 'photos', 'other', 'other'], 'libraries by kind');
eq(l.groups.filter(g => g.single).map(g => g.id), ['tv', 'books'], 'single groups'); eq(M.layout(items, {}, true, ['tv', 'movies']).groups.filter(g => g.shut).map(g => g.id), ['movies'], 'a single group is never folded');
// The apps' ids for BackTrackarr's pages and Webhooks go to the same groups.
eq([M.groupOf(it('bt/history')), M.groupOf(it('bt/calendar')), M.groupOf(it('bt/year')), M.groupOf(it('hooks'))], ['yours', 'yours', 'yours', 'manage'], 'app ids');
eq([M.groupOf(it('libraries')), M.groupOf(it('lib7')), M.groupOf({ id: 'list:4', pin: true }), M.groupOf(it('something-new')), M.groupOf(it('abs3'))], ['manage', 'other', 'lists', 'yours', 'books'], 'by kind');
for (const [g, list] of Object.entries(M.IN)) for (const id of list) eq(M.groupOf(it(id)), g, 'table: ' + id);

// Owner-only entries never show for anyone else, even when their saved order names them.
const everyone = M.layout(items, { order: ['activity', 'add', 'copy', 'home'] }, false, []);
eq(everyone.all.filter(x => M.OWNER.has(x.id)), [], 'owner-only left out');
eq(everyone.groups.map(g => g.id), ['movies', 'tv', 'live', 'books', 'lists', 'discover', 'yours'], 'no Manage for others');
eq(groups(everyone).discover, ['foryou', 'explore', 'requests'], 'no Add titles for others');
// A group with nothing in it for this person isn't shown.
eq(M.layout(['home', 'watchlist', 'settings'].map(it), {}, false, []).groups.map(g => g.id), ['lists'], 'empty groups gone');

// An older saved order (one flat list, with ids that no longer exist) still shows everything; it is used inside each group.
const old = { order: ['settings', 'dvr', 'collection', 'gone-long-ago', 'g:abc', 'home', 'lib3', 'watchlist', 'lib1', 'search', 'checkup', 'live'], extra: [{ id: 'g:abc', kind: 'group', title: 'Mine' }, { id: 'd:x', kind: 'divider' }] };
l = M.layout([...items, ...old.extra], old, true, []);
eq([...ids(l.top), ...l.groups.flatMap(g => ids(g.items)), ...ids(l.bottom)].sort(), [...flat].sort(), 'old order loses nothing');
eq(ids(l.top), ['home', 'search'], 'old order: top'); eq(ids(l.bottom), ['settings'], 'old order: Settings stays last');
eq(groups(l).movies, ['lib3', 'lib1'], 'old order inside Movies'); eq(groups(l).live, ['dvr', 'live'], 'old order inside Live TV');
eq(groups(l).lists, ['collection', 'watchlist', 'fixed', 'smart'], 'old order inside Lists');
eq(groups(l).manage[0], 'checkup', 'old order inside Manage');

// Hidden entries leave the menu but stay known; Settings can't be hidden; names are used.
l = M.layout(items, { hidden: ['dvr', 'settings', 'watchlist', 'fixed', 'smart', 'collection'], names: { live: 'Telly' } }, true, []);
eq(ids(l.hidden), ['dvr', 'watchlist', 'fixed', 'smart', 'collection'], 'hidden kept'); eq(ids(l.bottom), ['settings'], 'Settings always there');
eq(l.groups.some(g => g.id === 'lists'), false, 'a group that is all hidden goes'); eq(l.all.find(x => x.id === 'live').name, 'Telly', 'own name');
// A pinned list goes last in Lists.
eq(groups(M.layout([...items, { id: 'list:4', title: 'Friday', pin: true }], {}, true, [])).lists, ['watchlist', 'fixed', 'smart', 'collection', 'list:4'], 'pins');

// Moving: inside a group only, and the saved order then gives that order back.
// An entry moves inside its group.
let side = M.placed(items, {}, true, 'lib3', 'lib1', false);
eq(groups(M.layout(items, side, true, [])).movies, ['lib3', 'lib1'], 'moved first'); eq(side.into, {}, 'still in its own group');
side = { ...side, ...M.placed(items, side, true, 'live', 'dvr', true) };
eq(groups(M.layout(items, side, true, [])).live, ['dvr', 'live'], 'moved last'); eq(groups(M.layout(items, side, true, [])).movies, ['lib3', 'lib1'], 'Movies kept');
// And into another group, where it stays, with the same id.
side = M.placed(items, {}, true, 'lib1', 'lib2', true);
let g = groups(M.layout(items, side, true, []));
eq(g.tv, ['lib2', 'lib1'], 'a film library under TV'); eq(g.movies, ['lib3'], 'and out of Movies'); eq(side.into, { lib1: 'tv' }, 'which group is saved');
eq(groups(M.layout(items, JSON.parse(JSON.stringify(side)), true, [])).tv, ['lib2', 'lib1'], 'the same after a reload, or in another app');
side = { ...side, ...M.sent(items, side, true, 'dvr', 'photos') };
eq(groups(M.layout(items, side, true, [])).photos, ['dvr'], 'sent to a group that was empty');
side = { ...side, ...M.placed(items, side, true, 'lib1', 'lib3', false) };
eq(side.into, { dvr: 'photos' }, 'back home: nothing kept for it'); eq(groups(M.layout(items, side, true, [])).movies, ['lib1', 'lib3'], 'and where it was put');
eq(M.placed(items, {}, true, 'home', 'lib1', true), null, 'Home stays at the top'); eq(M.placed(items, {}, true, 'lib1', 'settings', false), null, 'nothing goes below Settings');
eq(M.sent(items, {}, true, 'search', 'tv'), null, 'Search stays at the top'); eq(M.sent(items, {}, true, 'lib1', 'nowhere'), null, 'only into a real group');
l = M.layout(items, { into: { lib1: 'tv', dvr: 'photos', activity: 'yours', home: 'tv', lib2: 'gone' } }, true, []);
eq([...ids(l.top), ...l.groups.flatMap(x => ids(x.items)), ...ids(l.bottom)].sort(), [...flat].sort(), 'moved about, every entry still once');
eq(ids(l.top), ['home', 'search'], 'Home was not moved'); eq(groups(l).tv, ['lib1', 'lib2'], 'a group that is gone is ignored');
eq(ids(M.layout(items, { into: { activity: 'yours' } }, false, []).all).includes('activity'), false, 'an owner entry is still the owner’s, wherever it sits');
// The groups themselves move, single ones too.
const names = x => x.groups.map(y => y.id);
eq(names(M.layout(items, {}, true, [])).slice(0, 3), ['movies', 'tv', 'live'], 'the order they come in');
let gs = M.groupMoved({}, 'tv', 'movies', false);
eq(names(M.layout(items, { groups: gs }, true, [])).slice(0, 3), ['tv', 'movies', 'live'], 'TV before Movies'); eq(gs.length, M.GROUPS.length, 'every group is in the saved order');
gs = M.groupMoved({ groups: gs }, 'manage', 'tv', true);
eq(names(M.layout(items, { groups: gs }, true, [])).slice(0, 3), ['tv', 'manage', 'movies'], 'Manage second');
eq(M.groupMoved({}, 'tv', 'tv', true), null, 'not onto itself'); eq(M.groupMoved({}, 'tv', 'top', true), null, 'only among the groups');
eq(M.groupOrder({ groups: ['music', 'music', 'gone'] }).slice(0, 3), ['music', 'movies', 'tv'], 'an old or odd saved order still loads: the rest follow in theirs');
// An older saved state (an order only) loads as before, and a reset is the way it came.
eq(groups(M.layout(items, { order: ['lib3', 'lib1'] }, true, [])).movies, ['lib3', 'lib1'], 'an old saved order');
eq(JSON.stringify(M.layout(items, {}, true, [])), JSON.stringify(M.layout(items, { into: {}, groups: [] }, true, [])), 'reset is the default');
// A library that arrives later lands in its own group.
eq(groups(M.layout([...items, { id: 'lib7', title: 'lib7', media: 'show' }], { into: { lib1: 'tv' }, groups: gs }, true, [])).tv, ['lib1', 'lib2', 'lib7'], 'a new library in its default group');
eq(groups(M.layout(items, { order: ['lib3', 'lib1'] }, true, [])).lists, ['watchlist', 'fixed', 'smart', 'collection'], 'other groups untouched');

// Folding: Manage starts folded; the folds are the person's own setting, stamped with the time.
eq(M.shutOf(undefined), ['manage'], 'Manage starts folded'); eq(M.shutOf({ at: 5, shut: [] }), [], 'nothing folded is kept too'); eq(M.shutOf('junk'), ['manage'], 'a broken value is ignored');
eq(M.folded(undefined, 'manage', 10), { at: 10, shut: [] }, 'opened'); eq(M.folded({ at: 10, shut: [] }, 'lists', 20), { at: 20, shut: ['lists'] }, 'folded');
// What a device kept for itself before is carried up once, for that person only.
const store = { 'menuShut:ann': '["lists"]', 'menuShut:bob': 'not json' };
eq(M.carry(store, 'ann', undefined), { at: 1, shut: ['lists'] }, 'carried up'); eq(M.carry(store, 'ann', { at: 9, shut: [] }), null, 'not when the server has folds');
eq(M.carry(store, 'bob', undefined), null, 'a broken note is not carried'); eq(M.carry(store, 'cat', undefined), null, 'nothing to carry');
M.forget(store, 'ann'); eq(Object.keys(store), ['menuShut:bob'], 'forgotten for that person only');
eq(M.layout(items, {}, true, ['manage']).groups.find(g => g.id === 'manage').shut, true, 'layout says folded');
print(bad ? bad + ' failed' : 'menu: all pass');
