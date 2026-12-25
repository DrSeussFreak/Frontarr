'use strict';
// Whole lists: no "Show more" anywhere. A list has its full length from the
// start, so the scrollbar and the letters are right, and only the titles near
// the screen exist on the page. See whole.go for the server's side.

// ---- pictures: a few at a time, nearest first ----
// A picture is asked for shortly before it comes into view, never more than
// a handful at once. One scrolled past before it came is dropped. One that
// didn't come (a busy proxy, a dropped connection) is asked for again for as
// long as it's near the screen, so no box stays empty.
const pictures = (() => {
  const most = 6, giveUp = 15000, waits = [800, 2500, 6000, 15000, 30000, 60000];
  const of = new WeakMap(), queue = new Set(), busy = new Map();
  const drop = i => { queue.delete(i); const t = busy.get(i); if (t) { clearTimeout(t); busy.delete(i); i.removeAttribute('src'); } };
  const failed = i => {
    const p = of.get(i); if (!p || !busy.has(i)) return;
    drop(i); clearTimeout(p.timer);
    p.timer = setTimeout(() => { if (p.near && i.isConnected) { queue.add(i); next(); } }, waits[Math.min(p.tries++, waits.length - 1)] * (.8 + Math.random() * .4));
    next();
  };
  const far = i => { const r = i.getBoundingClientRect(), y = r.top > innerHeight ? r.top - innerHeight : r.bottom < 0 ? -r.bottom : 0, x = r.left > innerWidth ? r.left - innerWidth : r.right < 0 ? -r.right : 0; return x + y; };
  let soon = 0;
  const next = () => { if (!soon) soon = setTimeout(() => {
    soon = 0;
    for (const i of queue) if (!i.isConnected) queue.delete(i);
    if (busy.size >= most || !queue.size) return;
    const near = [...queue].map(i => [far(i), i]).sort((a, b) => a[0] - b[0]);
    for (const [, i] of near) {
      if (busy.size >= most) break;
      queue.delete(i); busy.set(i, setTimeout(() => failed(i), giveUp)); i.src = of.get(i).src;
    }
  }, 0); };
  const seen = new IntersectionObserver(es => {
    for (const e of es) {
      const i = e.target, p = of.get(i); if (!p) continue;
      p.near = e.isIntersecting;
      if (p.near) { p.tries = 0; if (!busy.has(i)) queue.add(i); } else { clearTimeout(p.timer); drop(i); }
    }
    next();
  }, { rootMargin: '500px 300px', scrollMargin: '300px' });
  return {
    // add gives an <img> that fetches src when it's near the screen.
    add(src) {
      const i = document.createElement('img'); i.alt = ''; i.decoding = 'async';
      of.set(i, { src, tries: 0, near: false, timer: 0 });
      i.addEventListener('load', () => { const t = busy.get(i); if (t === undefined) return; clearTimeout(t); busy.delete(i); queue.delete(i); of.delete(i); seen.unobserve(i); next(); });
      i.addEventListener('error', () => failed(i));
      seen.observe(i);
      return i;
    },
    // left lets go of pictures inside something taken off the page.
    left(e) { for (const i of e.querySelectorAll('img')) if (of.has(i)) { clearTimeout(of.get(i).timer); seen.unobserve(i); drop(i); } next(); },
    now: () => ({ asking: busy.size, waiting: queue.size })
  };
})();

// ---- the list itself ----
// whole({ first, again, all, tile, klass, one, tag, root, label })
//   first  what the server sent with whole=1: { view, total, cards }
//   again  asks for that once more, when the server no longer knows the list
//   all    or: everything, already here
//   tile   (item, place) => element
//   klass  the class whose CSS says how wide the columns are (grid, lists…)
//   one    one title on each line
//   part   (n, signal) => { total, cards }, for a list that comes in numbered
//          parts of size from somewhere else
//   root   the box that scrolls, when it isn't the page
function whole(o) {
  const size = o.size || 100, atOnce = 3, keepNear = 8, waits = [400, 1200, 3000, 8000, 20000, 40000];
  const el = h(o.tag || 'div', { className: 'whole ' + (o.klass || ''), 'aria-label': o.label });
  const tiles = new Map(); // place -> element on the page
  let all = o.all || null, view = '', total = 0, pages = new Map(), asking = new Map(), tries = new Map();
  let cols = 1, colW = 0, gapX = 0, rowH = 0, width = 0, lo = 0, hi = 0, down = true, lastTop = 0, listening = false, frame = 0, pumpAt = 0, again = null, against = 0;

  // sure asks a few times before giving up, for something a press is waiting for.
  const sure = async path => { for (let n = 0; ; n++) try { return await api(path); } catch (e) { if (n > 2 || e.status === 410 || e.status === 401) throw e; await new Promise(r => setTimeout(r, 400 * 2 ** n)); } };
  const get = i => all ? all[i] : (pages.get(Math.floor(i / size)) || [])[i % size];
  const rootTop = () => o.root ? o.root.getBoundingClientRect().top : 0, rootH = () => o.root ? o.root.clientHeight : innerHeight;
  const blank = () => { const p = h('div', { className: 'wait', 'aria-hidden': 'true' }); if (!o.one) p.append(h('div', { className: 'pic' })); return p; };
  const make = i => { const c = get(i), e = c ? o.tile(c, i) : blank(); e.dataset.i = i; return e; };
  const put = (e, i) => { e.style.position = 'absolute'; e.style.top = Math.floor(i / cols) * rowH + 'px'; e.style.left = i % cols * (colW + gapX) + 'px'; e.style.width = colW + 'px'; if (e.classList.contains('wait')) e.style.height = rowH - 1 + 'px'; };
  const held = e => e.contains(document.activeElement) || e.classList.contains('dragging'); // not taken from under someone
  const away = (i, e) => { tiles.delete(i); pictures.left(e); e.remove(); };

  // The page's own CSS says how many fit beside each other and how tall one is.
  const measure = () => {
    const w = el.clientWidth; if (!w || !total) { el.style.height = total ? el.style.height : '0'; return false; }
    const kinds = new Map(); for (let i = 0; i < Math.min(total, size) && kinds.size < 6; i++) { const c = get(i); if (c && !kinds.has(c.type)) kinds.set(c.type, i); }
    for (const [i] of tiles) { const c = get(i); if (c && !kinds.has(c.type)) kinds.set(c.type, i); }
    const probe = h('div', { className: o.klass || '', style: 'position:absolute;left:0;right:0;top:0;visibility:hidden' }, [...kinds.values()].map(make));
    el.append(probe);
    const cs = getComputedStyle(probe), grid = !o.one && cs.display === 'grid' ? cs.gridTemplateColumns.split(' ') : [];
    cols = Math.max(1, grid.length); gapX = cols > 1 ? parseFloat(cs.columnGap) || 0 : 0; colW = (w - gapX * (cols - 1)) / cols;
    const tall = Math.max(0, ...[...probe.children].map(e => e.getBoundingClientRect().height));
    if (tall) rowH = Math.max(8, tall + (o.one ? 0 : parseFloat(cs.rowGap) || 0));
    pictures.left(probe); probe.remove();
    if (!rowH) return false;
    width = w; el.style.height = Math.ceil(total / cols) * rowH + 'px';
    return true;
  };
  const draw = () => {
    frame = 0;
    if (!el.isConnected || !rowH || !total) return;
    const top = rootTop() - el.getBoundingClientRect().top, vh = rootH(), over = vh * .6;
    if (top !== lastTop) { down = top > lastTop; lastTop = top; }
    if (top + vh + over < 0 || top - over > el.offsetHeight) lo = hi = 0;
    else { lo = Math.max(0, Math.floor((top - over) / rowH)) * cols; hi = Math.min(total, Math.ceil((top + vh + over) / rowH) * cols); }
    for (const [i, e] of tiles) if ((i < lo || i >= hi) && !held(e)) away(i, e);
    let after = null; for (const [i, e] of tiles) if (i >= hi && (!after || i < +after.dataset.i)) after = e;
    for (let i = hi - 1; i >= lo; i--) {
      let e = tiles.get(i);
      if (!e) { e = make(i); put(e, i); tiles.set(i, e); el.insertBefore(e, after); }
      after = e;
    }
    if (!all && !pumpAt) pumpAt = setTimeout(pump, 40);
    if (o.moved) o.moved(Math.min(total - 1, api_.at() + cols - 1)); // the first line can start with the end of the letter before
  };
  const redraw = () => { if (!frame) frame = requestAnimationFrame(draw); };

  // Which parts to ask for: what's on screen first, then what comes next the
  // way the reader is going. Anything else still being asked for is dropped.
  const pump = () => {
    pumpAt = 0;
    if (all || !el.isConnected || hi <= lo) { asking.forEach(c => c.abort()); asking.clear(); return; }
    const last = Math.floor((total - 1) / size), a = Math.floor(lo / size), b = Math.floor((hi - 1) / size), want = [];
    for (let p = a; p <= b; p++) want.push(p);
    want.push(down ? b + 1 : a - 1, down ? a - 1 : b + 1);
    const wanted = want.filter(p => p >= 0 && p <= last);
    for (const [p, c] of asking) if (!wanted.includes(p)) { c.abort(); asking.delete(p); }
    for (const p of pages.keys()) if (p < a - keepNear || p > b + keepNear) pages.delete(p);
    for (const p of tries.keys()) if (!wanted.includes(p)) tries.delete(p);
    for (const p of wanted) {
      if (asking.size >= atOnce) break;
      if (pages.has(p) || asking.has(p) || (tries.get(p) || {}).until > Date.now()) continue;
      ask(p);
    }
  };
  const ask = async p => {
    const stop = new AbortController(), mine = view; asking.set(p, stop);
    const late = setTimeout(() => stop.abort('late'), 20000);
    try {
      const d = o.part ? await o.part(p, stop.signal) : await api('whole/' + view + '?' + new URLSearchParams({ offset: p * size, limit: size }), undefined, undefined, stop.signal);
      if (view !== mine || asking.get(p) !== stop) return;
      if (d.total !== total || d.cards.length !== Math.min(size, total - p * size)) return void stale();
      pages.set(p, d.cards); tries.delete(p); fill(p);
    } catch (e) {
      if (view !== mine || asking.get(p) !== stop) return; // scrolled past, or another list by now
      if (e.status === 410) return void stale();
      const n = ((tries.get(p) || {}).n || 0) + 1, wait = waits[Math.min(n, waits.length) - 1];
      tries.set(p, { n, until: Date.now() + wait });
      if (n === 3) toast('Some titles didn’t load. Still trying.');
      setTimeout(() => { if (!pumpAt) pumpAt = setTimeout(pump, 0); }, wait + 10);
    } finally { clearTimeout(late); if (asking.get(p) === stop) asking.delete(p); if (!pumpAt) pumpAt = setTimeout(pump, 0); }
  };
  const fill = p => { for (const [i, e] of tiles) if (Math.floor(i / size) === p && e.classList.contains('wait')) { const n = make(i); put(n, i); tiles.set(i, n); e.replaceWith(n); } };
  // The server no longer has this list, or something in it is gone: ask the
  // page again and stay where the reader is.
  const stale = () => {
    if (again || !o.again) return again;
    asking.forEach(c => c.abort()); asking.clear();
    return again = (async () => {
      await new Promise(r => setTimeout(r, Math.min(30000, against * 1000))); against = against ? against * 2 : 1;
      try { await swap(await o.again()); } catch (e) { if (el.isConnected) setTimeout(() => { if (el.isConnected) stale(); }, 5000); } finally { again = null; }
      setTimeout(() => { against = 0; }, 60000);
    })();
  };
  // swap puts a newer answer in the list's place without a flash: what's on
  // screen is fetched from it first.
  const swap = async d => {
    const more = new Map(), a = Math.floor(lo / size), b = Math.floor(Math.max(lo, Math.min(hi, d.total) - 1) / size);
    if (!Array.isArray(d) && !o.part && hi > lo) await Promise.all(Array.from({ length: b - a + 1 }, (_, k) => a + k).filter(p => p && p * size < d.total).map(async p => { more.set(p, (await sure('whole/' + d.view + '?' + new URLSearchParams({ offset: p * size, limit: size }))).cards); }));
    set(d, more);
  };
  const set = (d, more) => {
    const f = [...tiles].find(([, e]) => e.contains(document.activeElement));
    asking.forEach(c => c.abort()); asking.clear(); tries.clear(); pages.clear();
    [...tiles].forEach(([i, e]) => away(i, e));
    if (Array.isArray(d)) { all = d; total = d.length; }
    else { all = null; view = d.view; total = d.total; for (let i = 0; i < d.cards.length; i += size) pages.set(i / size, d.cards.slice(i, i + size)); if (more) more.forEach((cs, p) => pages.set(p, cs)); }
    lo = hi = 0;
    if (el.isConnected && measure()) { draw(); const e = f && tiles.get(Math.min(f[0], total - 1)), b = e && (e.matches('a,button') ? e : e.querySelector('a,button')); if (b) b.focus({ preventScroll: true }); }
  };
  const settle = () => {
    if (!el.isConnected) {
      listening = false;
      (o.root || window).removeEventListener('scroll', redraw); removeEventListener('resize', redraw);
      asking.forEach(c => c.abort()); asking.clear();
      return;
    }
    if (!listening) { listening = true; (o.root || window).addEventListener('scroll', redraw, { passive: true }); addEventListener('resize', redraw); }
    if (el.clientWidth === width && rowH) return draw();
    // Another width: other columns, the same title at the top.
    const was = rowH && rootTop() - el.getBoundingClientRect().top > 0 ? api_.at() : 0;
    if (!measure()) return;
    tiles.forEach(put); if (was) api_.jump(was); draw();
  };
  new ResizeObserver(settle).observe(el);

  const api_ = {
    el, set, swap, settle, get,
    get total() { return total; },
    // the place of the first title in view
    at() { const top = rootTop() - el.getBoundingClientRect().top; return Math.max(0, Math.min(total - 1, Math.floor((top + (o.root ? 4 : 90)) / rowH) * cols)); },
    jump(i) { const y = el.getBoundingClientRect().top - rootTop() + Math.floor(i / cols) * rowH - (o.root ? 0 : 80); if (o.root) o.root.scrollTop += y; else scrollBy({ top: y, behavior: 'instant' }); draw(); },
    // item gives one title, asking for it if it isn't here.
    async item(i) { if (i < 0 || i >= total) return null; return get(i) || (await sure('whole/' + view + '?' + new URLSearchParams({ offset: i, limit: 1 }))).cards[0]; },
    // some gives key and kind of every title from one place to another.
    async some(from, to) { return all ? all.slice(from, to) : (await sure('whole/' + view + '/keys?' + new URLSearchParams({ from, to }))).cards; },
    place: e => { const t = e.closest('[data-i]'); return t && el.contains(t) ? +t.dataset.i : -1; },
    tile: i => tiles.get(i),
    now: () => ({ tiles: tiles.size, pages: pages.size, asking: asking.size, lo, hi, cols, rowH })
  };
  whole.of.set(el, api_);
  set(all || o.first);
  return api_;
}
// settle works out every list's length at once, before the page is scrolled to a place.
whole.settle = () => { document.querySelectorAll('.whole').forEach(e => { const l = whole.of.get(e); if (l) l.settle(); }); };
whole.of = new WeakMap();
// wholeOf shows cards already here as a whole list.
const wholeCards = (cs, klass) => whole({ all: cs, tile: card, klass: klass || 'grid' }).el;

// dragWhole lets rows of a whole list be dragged to another place.
function dragWhole(list, moved) {
  let from = -1; const ol = list.el;
  const clear = () => ol.querySelectorAll('.drop-before,.drop-after').forEach(e => e.classList.remove('drop-before', 'drop-after'));
  const row = e => e.target.closest && e.target.closest('li[data-i]');
  ol.addEventListener('dragstart', e => { const li = row(e); if (!li) return; from = +li.dataset.i; li.classList.add('dragging'); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', String(from)); });
  ol.addEventListener('dragend', () => { ol.querySelectorAll('.dragging').forEach(e => e.classList.remove('dragging')); clear(); from = -1; });
  ol.addEventListener('dragover', e => { const li = row(e); if (from < 0 || !li || +li.dataset.i === from) return; e.preventDefault(); clear(); li.classList.add(from < +li.dataset.i ? 'drop-after' : 'drop-before'); });
  ol.addEventListener('drop', e => { const li = row(e); e.preventDefault(); clear(); const f = from; from = -1; if (li && f >= 0 && +li.dataset.i !== f) moved(f, +li.dataset.i); });
}

// endless is for lists from other services, which come a part at a time and
// don't always say how long they are: the next part loads by itself shortly
// before the end is reached. more(n) gives the rows of part n, or null when
// there are no more; left() says how many are still to come, if known.
function endless(box, more, left) {
  const end = h('div', { className: 'endless', role: 'status' }), waits = [2000, 5000, 15000, 30000];
  let n = 1, tries = 0, busy = false, over = false;
  const space = () => { const k = left ? left() : 0, some = box.children.length; end.style.height = !over && k > 0 && some ? Math.min(1e7, k * box.offsetHeight / some) + 'px' : ''; };
  const near = () => { const r = end.getBoundingClientRect(); return end.isConnected && r.top < innerHeight * 2.5; };
  const go = async () => {
    if (busy || over || !near()) return;
    busy = true; if (!end.style.height) end.textContent = 'Loading…';
    let wait = 0;
    try { const rows = await more(n + 1); n++; tries = 0; if (rows) box.append(...rows); else over = true; } catch { wait = waits[Math.min(tries++, waits.length - 1)]; }
    end.textContent = ''; busy = false; space();
    if (over) seen.disconnect(); else setTimeout(go, wait);
  };
  const seen = new IntersectionObserver(go, { rootMargin: '150% 0px' });
  seen.observe(end); setTimeout(space, 0);
  return end;
}
