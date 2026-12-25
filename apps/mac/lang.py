#!/usr/bin/env python3
"""Turns the website's dictionaries (web/lang/*.json) into the Mac app's own
kind: <language>.lproj/Localizable.strings. SwiftUI looks a sentence up by its
English words, so the screens need no changes.

  lang.py <folder with the .json files> <the app's Resources folder>

A sentence with a value in it is written "{}" in the dictionary. SwiftUI asks
for it as "%@" (words) or "%lld" (a whole number), so each such sentence is
written out both ways."""
import itertools, json, os, sys

def esc(s):
    return s.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n')

def main(src, out):
    for name in sorted(os.listdir(src)):
        if not name.endswith('.json'):
            continue
        d = json.load(open(os.path.join(src, name), encoding='utf-8'))
        lines = {}
        for group in ('pieces', 'strings'):
            for k, v in d.get(group, {}).items():
                n = k.count('{}')
                if n == 0:
                    lines[k] = v
                elif n <= 3 and v.count('{}') == n:
                    for kinds in itertools.product(('@', 'lld'), repeat=n):
                        key, val = k.replace('%', '%%'), v.replace('%', '%%')
                        for i, kind in enumerate(kinds, 1):
                            key = key.replace('{}', '%' + kind, 1)
                            val = val.replace('{}', '%%%d$%s' % (i, kind), 1)
                        lines[key] = val
        folder = os.path.join(out, d.get('code', name[:-5]) + '.lproj')
        os.makedirs(folder, exist_ok=True)
        with open(os.path.join(folder, 'Localizable.strings'), 'w', encoding='utf-8') as f:
            for k in sorted(lines):
                f.write('"%s" = "%s";\n' % (esc(k), esc(lines[k])))
    # English is what the code says; the empty folder tells the system it is there.
    os.makedirs(os.path.join(out, 'en.lproj'), exist_ok=True)
    open(os.path.join(out, 'en.lproj', 'Localizable.strings'), 'a').close()

if __name__ == '__main__':
    main(sys.argv[1], sys.argv[2])
