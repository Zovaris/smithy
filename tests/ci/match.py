"""Prints the check.yml buckets for the paths given, read from .github/ci-paths.yml like the
scope job does (dorny/paths-filter): picomatch globs, YAML anchors flattened, unknown -> all."""
import re, sys

def load(path):
    filters, anchors, cur = {}, {}, None
    for line in open(path):
        line = line.split(' #')[0].rstrip() if not line.lstrip().startswith('#') else ''
        if not line:
            continue
        m = re.match(r"^([\w-]+):\s*(?:&([\w-]+))?$", line)
        if m:
            cur = filters.setdefault(m.group(1), [])
            if m.group(2):
                anchors[m.group(2)] = cur
            continue
        m = re.match(r"^\s+-\s+(?:\*([\w-]+)|'([^']*)')$", line)
        if not m or cur is None:
            sys.exit(f"ci-paths: cannot parse {line!r}")
        cur.append(anchors[m.group(1)] if m.group(1) else m.group(2))
    flat = lambda xs: [p for x in xs for p in (flat(x) if isinstance(x, list) else [x])]
    return {k: flat(v) for k, v in filters.items()}

def regex(glob):
    out, i = '', 0
    while i < len(glob):
        if glob.startswith('**/', i): out += '(?:.*/)?'; i += 3
        elif glob.startswith('**', i): out += '.*'; i += 2
        elif glob[i] == '*': out += '[^/]*'; i += 1
        elif glob[i] == '?': out += '[^/]'; i += 1
        else: out += re.escape(glob[i]); i += 1
    return re.compile(out + r'\Z')

filters = {k: [regex(g) for g in v] for k, v in load(sys.argv[1]).items()}
paths = sys.argv[2:]
count = lambda k: sum(any(r.match(p) for r in filters[k]) for p in paths)
other = count('all') != count('known')
for b in ('go', 'web', 'skills', 'launcher'):
    print(f"{b}={'true' if other or count(b) else 'false'}")
