// The keyboard and game controller rules in web/keys.js. From the repo's folder:
//   /System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/keys_test.js
load('web/keys.js'); // top-level const isn't on globalThis, but load shares the lexical scope
let bad = 0; const eq = (a, b, n) => { if (JSON.stringify(a) !== JSON.stringify(b)) { bad++; print('FAIL ' + n + ': ' + JSON.stringify(a) + ' want ' + JSON.stringify(b)); } };
const mine = { search: 's', play: 'X', mute: '', next: 'ab', help: 'g' }, K = KEYS;
eq(K.table(mine).search, 's', 'own'); eq(K.table(mine).play, 'x', 'lower'); eq([K.table(mine).mute, K.table(mine).next, K.table(mine).help], ['m', 'n', '?'], 'falls back'); eq(K.table(undefined).play, 'k', 'none');
eq(K.decide('/', undefined), 'search', 'slash'); eq(K.decide('?', undefined), 'help', '?'); eq(K.decide('g', undefined), 'go', 'g'); eq(K.decide('L', undefined, true), '#/live', 'g l'); eq(K.decide('l', undefined), '', 'l alone'); eq(K.decide('x', undefined, true), '', 'g x'); eq(K.decide('s', mine), 'search', 'own search'); eq(K.decide('/', mine), '', 'old search free'); eq(K.decide('s', mine, true), '#/settings', 'g s beats own');
eq(K.standard('x', mine), 'k', 'x is play'); eq(K.standard('k', mine), '', 'k is free'); eq(K.standard('k', undefined), 'k', 'k'); eq(K.standard('K', undefined), 'k', 'K'); eq(K.standard('ArrowUp', undefined), 'ArrowUp', 'other');
eq(K.clash('play', 'J', undefined), 'Back 10 seconds', 'clash'); eq(K.clash('play', 'k', undefined), '', 'itself'); eq([K.good('g'), K.good(' '), K.good('Enter'), K.good('é'), K.good('7')], [false, false, false, true, true], 'good');
eq([K.stick(0.2, 0.3), K.stick(-0.9, 0.1), K.stick(0.6, 0.9), K.stick(0.1, -1)], ['', 'ArrowLeft', 'ArrowDown', 'ArrowUp'], 'stick');
const pad = (on, x = 0, y = 0) => ({ axes: [x, y], buttons: Array.from({ length: 17 }, (_, i) => ({ pressed: on.includes(i), value: 0 })) }), was = {};
eq(K.presses(pad([0]), was, 0), ['Enter'], 'A'); eq(K.presses(pad([0]), was, 5000), [], 'A held once'); eq(K.presses(pad([]), was, 5001), [], 'up'); eq(K.presses(pad([0]), was, 5002), ['Enter'], 'A again');
eq(K.presses(pad([15]), was, 6000), ['ArrowRight'], 'right'); eq(K.presses(pad([15]), was, 6300), [], 'not yet'); eq(K.presses(pad([15]), was, 6430), ['ArrowRight'], 'repeats'); eq(K.presses(pad([15], 1), was, 6440), [], 'stick and pad are one');
print(bad ? bad + ' failed' : 'keys: all pass');
