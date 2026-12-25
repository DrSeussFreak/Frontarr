// The plain parts of web/player.js. Run from the repo folder:
//   /System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/player_test.js
var module = { exports: {} };
// stubs for the page parts
var prefs = () => ({});
load('web/player.js');
let bad = 0; const eq = (a, b, n) => { if (JSON.stringify(a) !== JSON.stringify(b)) { bad++; print('FAIL ' + n + ': ' + JSON.stringify(a) + ' != ' + JSON.stringify(b)); } };
const srt = '\uFEFF1\r\n00:00:01,000 --> 00:00:02,500\r\n<i>Hello</i>\r\nthere\r\n\r\n2\r\n00:01:00,000 --> 00:01:02,000\r\n{\\an8}Up top\r\n';
const c = parseSubs(srt, 'srt'); eq(c, [{ start: 1, end: 2.5, text: 'Hello\nthere' }, { start: 60, end: 62, text: 'Up top' }], 'srt');
eq(parseSubs('WEBVTT\n\nNOTE x\n\ncue1\n00:01.000 --> 00:02.000 align:middle\nHi\n', 'vtt'), [{ start: 1, end: 2, text: 'Hi' }], 'vtt');
eq(parseSubs('[Script Info]\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:05.00,0:00:07.50,Default,,0,0,0,,{\\i1}Well, yes\\Nindeed\n', 'ass'), [{ start: 5, end: 7.5, text: 'Well, yes\nindeed' }], 'ass');
eq(subsAt(c, 1.2, 0), 'Hello\nthere', 'at'); eq(subsAt(c, 1.2, 0.5), '', 'later'); eq(subsAt(c, 0.7, -0.5), 'Hello\nthere', 'earlier');
const l = parseLyrics('[ar:Someone]\n[00:01.00]One\n[00:03.50][00:09.00]Two\n[00:05:20]Three\n');
eq(l.synced, true, 'synced'); eq(l.lines.map(x => x.at), [1, 3.5, 5.2, 9], 'lrc times'); eq(lyricAt(l.lines, 4), 1, 'line'); eq(lyricAt(l.lines, 0.5), -1, 'before');
const p = parseLyrics('One\nTwo\n\nThree'); eq(p.synced, false, 'plain'); eq(p.lines.length, 4, 'plain lines');
eq(evenVolume({ gain: -6.0206 }, 'track').toFixed(2), '0.50', 'down'); eq(evenVolume({ gain: 4 }, 'track'), 1, 'never up'); eq(evenVolume({ gain: -6, albumGain: -20 }, 'album').toFixed(2), '0.10', 'album'); eq(evenVolume({ gain: -6 }, 'off'), 1, 'off'); eq(evenVolume(null, 'track'), 1, 'none');
print(bad ? bad + ' failed' : 'all ok');
