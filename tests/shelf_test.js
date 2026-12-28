// Audiobookshelf's libraries in the menu, web/abs.js. From the repo's folder:
//   /System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/shelf_test.js
var me = { id: 1, sections: [] }, drawn = 0, answer = null;
var drawTop = () => { drawn++; }, api = async () => { if (!answer) throw new Error('no'); return answer; };
var h = () => ({}), routes = {}, pages = {}, page = {};
let bad = 0; const eq = (a, b, n) => { if (JSON.stringify(a) !== JSON.stringify(b)) { bad++; print('FAIL ' + n + ': ' + JSON.stringify(a) + ' want ' + JSON.stringify(b)); } };
load('web/abs.js');
const menu = () => shelfSide().map(x => x.title);
(async () => {
  // The owner has two; someone else then signs in on the same page.
  shelfFor(1); answer = { libraries: [{ id: 'a', name: 'Books' }, { id: 'b', name: 'Comics' }] }; await loadShelf();
  eq(menu(), ['Books', 'Comics'], 'the owner');
  shelfFor(1); eq(menu(), ['Books', 'Comics'], 'the same person keeps them while they load');
  shelfFor(2); eq(menu(), [], 'gone at once for another person');
  answer = { connected: false, libraries: [] }; await loadShelf(); eq(menu(), [], 'none of their own');
  // Taken away from the same person: the menu is drawn again without them.
  answer = { libraries: [{ id: 'a', name: 'Books' }] }; await loadShelf(); drawn = 0; answer = { libraries: [] }; await loadShelf();
  eq([menu(), drawn], [[], 1], 'taken away');
  print(bad ? bad + ' failed' : 'shelf: ok');
})();
