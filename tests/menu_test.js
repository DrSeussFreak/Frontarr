// The menu's groups in web/menu.js. From the repo's folder:
//   /System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/menu_test.js
load('web/menu.js');
let bad = 0; const eq = (a, b, n) => { if (JSON.stringify(a) !== JSON.stringify(b)) { bad++; print('FAIL ' + n + ': ' + JSON.stringify(a) + ' want ' + JSON.stringify(b)); } };
const M = MENU, it = id => ({ id, title: id });
// What the web builds for an owner with everything connected, in its old flat order.
const flat = ['home', 'search', 'lib1', 'lib2', 'abs9', 'live', 'dvr', 'watchlist', 'smart', 'fixed', 'collection', 'activity', 'arr', 'add', 'apps', 'checkup', 'libraries', 'foryou', 'explore', 'notices', 'requests', 'bthistory', 'btcalendar', 'btyear', 'reports', 'together', 'remote', 'year', 'downloads', 'copy', 'settings'];
const items = flat.map(it), ids = l => l.map(x => x.id), groups = l => Object.fromEntries(l.groups.map(g => [g.id, ids(g.items)]));

// Every entry lands in exactly one place, and nothing is lost.
let l = M.layout(items, {}, true, []);
const placed = [...ids(l.top), ...l.groups.flatMap(g => ids(g.items)), ...ids(l.bottom)];
eq([...placed].sort(), [...flat].sort(), 'every entry once');
eq(new Set(placed).size, flat.length, 'none twice');
eq(ids(l.top), ['home', 'search'], 'top'); eq(ids(l.bottom), ['settings'], 'bottom');
eq(groups(l), { library: ['lib1', 'lib2', 'abs9', 'live', 'dvr'], lists: ['watchlist', 'fixed', 'smart', 'collection'], discover: ['foryou', 'explore', 'requests', 'add'],
  yours: ['notices', 'bthistory', 'btcalendar', 'year', 'btyear', 'reports', 'downloads', 'together', 'remote'], manage: ['activity', 'arr', 'apps', 'checkup', 'libraries', 'copy'] }, 'the groups as they come');
eq(l.groups.map(g => g.title), ['Library', 'Lists', 'Discover', 'Yours', 'Manage'], 'headings in order');
// The apps' ids for BackTrackarr's pages and Webhooks go to the same groups.
eq([M.groupOf(it('bt/history')), M.groupOf(it('bt/calendar')), M.groupOf(it('bt/year')), M.groupOf(it('hooks'))], ['yours', 'yours', 'yours', 'manage'], 'app ids');
eq([M.groupOf(it('libraries')), M.groupOf(it('lib7')), M.groupOf({ id: 'list:4', pin: true }), M.groupOf(it('something-new'))], ['manage', 'library', 'lists', 'yours'], 'by kind');
for (const [g, list] of Object.entries(M.IN)) for (const id of list) eq(M.groupOf(it(id)), g, 'table: ' + id);

// Owner-only entries never show for anyone else, even when their saved order names them.
const everyone = M.layout(items, { order: ['activity', 'add', 'copy', 'home'] }, false, []);
eq(everyone.all.filter(x => M.OWNER.has(x.id)), [], 'owner-only left out');
eq(everyone.groups.map(g => g.id), ['library', 'lists', 'discover', 'yours'], 'no Manage for others');
eq(groups(everyone).discover, ['foryou', 'explore', 'requests'], 'no Add titles for others');
// A group with nothing in it for this person isn't shown.
eq(M.layout(['home', 'watchlist', 'settings'].map(it), {}, false, []).groups.map(g => g.id), ['lists'], 'empty groups gone');

// An older saved order (one flat list, with ids that no longer exist) still shows everything; it is used inside each group.
const old = { order: ['settings', 'dvr', 'collection', 'gone-long-ago', 'g:abc', 'home', 'lib2', 'watchlist', 'lib1', 'search', 'checkup'], extra: [{ id: 'g:abc', kind: 'group', title: 'Mine' }, { id: 'd:x', kind: 'divider' }] };
l = M.layout([...items, ...old.extra], old, true, []);
eq([...ids(l.top), ...l.groups.flatMap(g => ids(g.items)), ...ids(l.bottom)].sort(), [...flat].sort(), 'old order loses nothing');
eq(ids(l.top), ['home', 'search'], 'old order: top'); eq(ids(l.bottom), ['settings'], 'old order: Settings stays last');
eq(groups(l).library, ['dvr', 'lib2', 'lib1', 'abs9', 'live'], 'old order inside Library, new ones last');
eq(groups(l).lists, ['collection', 'watchlist', 'fixed', 'smart'], 'old order inside Lists');
eq(groups(l).manage[0], 'checkup', 'old order inside Manage');

// Hidden entries leave the menu but stay known; Settings can't be hidden; names are used.
l = M.layout(items, { hidden: ['dvr', 'settings', 'watchlist', 'fixed', 'smart', 'collection'], names: { live: 'Telly' } }, true, []);
eq(ids(l.hidden), ['dvr', 'watchlist', 'fixed', 'smart', 'collection'], 'hidden kept'); eq(ids(l.bottom), ['settings'], 'Settings always there');
eq(l.groups.some(g => g.id === 'lists'), false, 'a group that is all hidden goes'); eq(l.all.find(x => x.id === 'live').name, 'Telly', 'own name');
// A pinned list goes last in Lists.
eq(groups(M.layout([...items, { id: 'list:4', title: 'Friday', pin: true }], {}, true, [])).lists, ['watchlist', 'fixed', 'smart', 'collection', 'list:4'], 'pins');

// Moving: inside a group only, and the saved order then gives that order back.
eq(M.moved(items, {}, true, 'dvr', 'watchlist', false), null, 'not across groups');
let order = M.moved(items, {}, true, 'dvr', 'lib1', false);
eq(groups(M.layout(items, { order }, true, [])).library, ['dvr', 'lib1', 'lib2', 'abs9', 'live'], 'moved first');
order = M.moved(items, { order }, true, 'lib1', 'live', true);
eq(groups(M.layout(items, { order }, true, [])).library, ['dvr', 'lib2', 'abs9', 'live', 'lib1'], 'moved last');
eq(groups(M.layout(items, { order }, true, [])).lists, ['watchlist', 'fixed', 'smart', 'collection'], 'other groups untouched');

// Folding: Manage starts folded; a change is kept for that person only.
const store = {};
eq(M.shut(store, 'ann'), ['manage'], 'Manage starts folded');
eq(M.fold(store, 'ann', 'manage'), [], 'opened'); eq(M.fold(store, 'ann', 'lists'), ['lists'], 'folded');
eq(M.shut(store, 'ann'), ['lists'], 'remembered'); eq(M.shut(store, 'bob'), ['manage'], 'each person apart');
store['menuShut:bob'] = 'not json'; eq(M.shut(store, 'bob'), ['manage'], 'a broken note is ignored');
eq(M.layout(items, {}, true, ['manage']).groups.find(g => g.id === 'manage').shut, true, 'layout says folded');
print(bad ? bad + ' failed' : 'menu: all pass');
