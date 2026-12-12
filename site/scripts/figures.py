"""The figures of the guides: writes docs/img/<name>.svg and <name>-narrow.svg.

    python3 -I site/scripts/figures.py           # writes them
    python3 -I site/scripts/figures.py --check   # fails if one differs

Each figure comes twice: wide (860 wide, for the text of a page) and narrow
(360 wide, for a phone). GitHub shows the wide one; the website puts both
into the page and shows one by the width (src/lib/guides.mjs). A file
carries its own colors, the website's (read from src/styles/site.css),
light or dark as the reader's system is; in the website's page, the page's
colors and its switch count. What a figure shows, for a screen reader, is
the alt text in the guide. The text in a figure is English and names no
laptop, as the text for both laptops in a guide (site/README.md). Icons:
Lucide 1.89.0 (lucide.dev, ISC License, Copyright (c) 2026 Lucide Icons
and Contributors).
"""
import html
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
IMG = ROOT / "docs" / "img"
SITE_CSS = ROOT / "site" / "src" / "styles" / "site.css"

ICONS = {
    "ban": '<circle cx="12" cy="12" r="10" /> <path d="M4.929 4.929 19.07 19.071" />',
    "bot": '<path d="M12 8V4H8" /> <rect width="16" height="12" x="4" y="8" rx="2" /> <path d="M2 14h2" /> <path d="M20 14h2" /> <path d="M15 13v2" /> <path d="M9 13v2" />',
    "boxes": '<path d="M2.97 12.92A2 2 0 0 0 2 14.63v3.24a2 2 0 0 0 .97 1.71l3 1.8a2 2 0 0 0 2.06 0L12 19v-5.5l-5-3z" /> <path d="m7 16.5-4.74-2.85" /> <path d="m7 16.5 5-3" /> <path d="M7 16.5v5.17" /> <path d="M12 13.5V19l3.97 2.38a2 2 0 0 0 2.06 0l3-1.8a2 2 0 0 0 .97-1.71v-3.24a2 2 0 0 0-.97-1.71L17 10.5z" /> <path d="m17 16.5-5-3" /> <path d="m17 16.5 4.74-2.85" /> <path d="M17 16.5v5.17" /> <path d="M7.97 4.42A2 2 0 0 0 7 6.13v4.37l5 3 5-3V6.13a2 2 0 0 0-.97-1.71l-3-1.8a2 2 0 0 0-2.06 0z" /> <path d="M12 8 7.26 5.15" /> <path d="m12 8 4.74-2.85" /> <path d="M12 13.5V8" />',
    "brain": '<path d="M12 18V5" /> <path d="M15 13a4.17 4.17 0 0 1-3-4 4.17 4.17 0 0 1-3 4" /> <path d="M17.707 6.294A3 3 0 1 0 12 5a3 3 0 1 0-5.707 1.294" /> <path d="M17.996 5.125a4 4 0 0 1 2.526 5.77" /> <path d="M18 18a4 4 0 0 0 2-7.465" /> <path d="M19.967 17.482a4 4 0 1 1-7.967.517 4 4 0 1 1-7.967-.517" /> <path d="M6 18a4 4 0 0 1-2-7.465" /> <path d="M6.004 5.125a4 4 0 0 0-2.526 5.77" />',
    "circle-check": '<circle cx="12" cy="12" r="10" /> <path d="m16 9-5.5 5.5L8 12" />',
    "eye": '<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" /> <circle cx="12" cy="12" r="3" />',
    "fingerprint": '<path d="M12 10a2 2 0 0 0-2 2c0 1.02-.1 2.51-.26 4" /> <path d="M14 13.12c0 2.38 0 6.38-1 8.88" /> <path d="M17.29 21.02c.12-.6.43-2.3.5-3.02" /> <path d="M2 12a10 10 0 0 1 18-6" /> <path d="M2 16h.01" /> <path d="M21.8 16c.2-2 .131-5.354 0-6" /> <path d="M5 19.5C5.5 18 6 15 6 12a6 6 0 0 1 .34-2" /> <path d="M8.65 22c.21-.66.45-1.32.57-2" /> <path d="M9 6.8a6 6 0 0 1 9 5.2v2" />',
    "folder": '<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" />',
    "folder-open": '<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2" />',
    "globe": '<circle cx="12" cy="12" r="10" /> <path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20" /> <path d="M2 12h20" />',
    "hourglass": '<path d="M5 22h14" /> <path d="M5 2h14" /> <path d="M17 22v-4.172a2 2 0 0 0-.586-1.414L12 12l-4.414 4.414A2 2 0 0 0 7 17.828V22" /> <path d="M7 2v4.172a2 2 0 0 0 .586 1.414L12 12l4.414-4.414A2 2 0 0 0 17 6.172V2" />',
    "key-round": '<path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z" /> <circle cx="16.5" cy="7.5" r=".5" class="dot" />',
    "laptop": '<path d="M18 5a2 2 0 0 1 2 2v8.526a2 2 0 0 0 .212.897l1.068 2.127a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45l1.068-2.127A2 2 0 0 0 4 15.526V7a2 2 0 0 1 2-2z" /> <path d="M20.054 15.987H3.946" />',
    "lock": '<rect width="18" height="11" x="3" y="11" rx="2" ry="2" /> <path d="M7 11V7a5 5 0 0 1 10 0v4" />',
    "package": '<path d="M11 21.73a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73z" /> <path d="M12 22V12" /> <polyline points="3.29 7 12 12 20.71 7" /> <path d="m7.5 4.27 9 5.15" />',
    "refresh-cw": '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" /> <path d="M21 3v5h-5" /> <path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" /> <path d="M8 16H3v5" />',
    "save": '<path d="M15.2 3a2 2 0 0 1 1.4.6l3.8 3.8a2 2 0 0 1 .6 1.4V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z" /> <path d="M17 21v-7a1 1 0 0 0-1-1H8a1 1 0 0 0-1 1v7" /> <path d="M7 3v4a1 1 0 0 0 1 1h7" />',
    "shield-check": '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" /> <path d="m9 12 2 2 4-4" />',
    "square-terminal": '<path d="m7 11 2-2-2-2" /> <path d="M11 13h4" /> <rect width="18" height="18" x="3" y="3" rx="2" ry="2" />',
    "stamp": '<path d="M14 13V8.5C14 7 15 7 15 5a3 3 0 0 0-6 0c0 2 1 2 1 3.5V13" /> <path d="M20 15.5a2.5 2.5 0 0 0-2.5-2.5h-11A2.5 2.5 0 0 0 4 15.5V17a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1z" /> <path d="M5 22h14" />',
    "triangle-alert": '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3" /> <path d="M12 9v4" /> <path d="M12 17h.01" />',
    "user": '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2" /> <circle cx="12" cy="7" r="4" />',
    "wallet": '<path d="M19 7V4a1 1 0 0 0-1-1H5a2 2 0 0 0 0 4h15a1 1 0 0 1 1 1v4h-3a2 2 0 0 0 0 4h3a1 1 0 0 0 1-1v-2a1 1 0 0 0-1-1" /> <path d="M3 5v14a2 2 0 0 0 2 2h15a1 1 0 0 0 1-1v-4" />',
    "workflow": '<rect width="8" height="8" x="3" y="3" rx="2" /> <path d="M7 11v4a2 2 0 0 0 2 2h4" /> <rect width="8" height="8" x="13" y="13" rx="2" />',
}

# The website's colors that the figures use. svg:root is the figure as a
# file of its own; in the website's page, the page's own variables and its
# light/dark switch count.
COLORS = ["bg", "bg-soft", "ink", "muted", "rule", "rule-soft", "accent", "accent-soft", "code", "line", "green"]


def palette():
    found = dict(re.findall(r"--([\w-]+): (light-dark\([^;]+\));", SITE_CSS.read_text(encoding="utf-8")))
    return "\n  ".join(f"--{c}: {found[c]};" for c in COLORS)


STYLE = """
svg:root { color-scheme: light dark;
  PALETTE
  --sans: "Atkinson Hyperlegible Next", system-ui, -apple-system, "Segoe UI", sans-serif;
  --mono: "Atkinson Hyperlegible Mono", ui-monospace, Menlo, monospace; }
.fig .paper { fill: none; }
svg:root .paper { fill: var(--bg); }
.fig text { font-family: var(--sans); fill: var(--ink); }
.fig .t { font-size: 16.5px; font-weight: 800; }
.fig .tm { font-family: var(--mono); font-size: 15.5px; fill: var(--accent); }
.fig .s { font-size: 14px; fill: var(--muted); }
.fig .s.ink { fill: var(--ink); }
.fig .m { font-family: var(--mono); font-size: 13px; fill: var(--accent); }
.fig .box { fill: var(--bg-soft); stroke: var(--line); stroke-width: 2; }
.fig .box.soft { fill: var(--accent-soft); stroke: var(--rule); }
.fig .row { fill: var(--code); }
.fig .laptop { fill: none; stroke: var(--rule); stroke-width: 2; }
.fig .sandbox { fill: none; stroke: var(--accent); stroke-width: 2; stroke-dasharray: 8 6; }
.fig .icon { fill: none; stroke: var(--line); stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
.fig .icon .dot { fill: var(--line); }
.fig .icon.mute { stroke: var(--muted); }
.fig .arr { fill: none; stroke: var(--line); stroke-width: 2.2; }
.fig .arr.if { stroke-dasharray: 6 5; }
.fig .ahp { fill: var(--line); }
.fig .brace { fill: none; stroke: var(--rule); stroke-width: 2; }
.fig .num circle { fill: var(--green); stroke: var(--bg); stroke-width: 3; }
.fig .num text { fill: #0b1a2e; font-size: 14px; font-weight: 800; }
.fig .seal circle { fill: var(--green); stroke: var(--bg-soft); stroke-width: 2.5; }
.fig .seal path { fill: none; stroke: #0b1a2e; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
.fig .gauge { fill: var(--rule-soft); }
.fig .gaugefill { fill: var(--green); }
.fig .lockback { fill: var(--bg-soft); stroke: var(--line); stroke-width: 2; }
.fig .code { font-family: var(--mono); font-size: 20px; font-weight: 700; fill: var(--accent); }
.fig .box.opt { stroke-dasharray: 6 5; }
.fig .tl { fill: none; stroke: var(--rule); stroke-width: 4; stroke-linecap: round; }
.fig .saved { fill: var(--green); stroke: var(--bg-soft); stroke-width: 3; }
.fig .ring { fill: var(--bg-soft); stroke: var(--line); stroke-width: 3; }
.fig .sess { fill: var(--accent-soft); stroke: var(--line); stroke-width: 1.5; }
""".replace("PALETTE", palette())


def icon(name, x, y, size=32, cls="icon"):
    return f'<g class="{cls}" transform="translate({x:g},{y:g}) scale({size / 24:g})">{ICONS[name]}</g>'


def rich(s):
    """Text with `code` parts in the mono font."""
    out = []
    for i, part in enumerate(s.split("`")):
        if part:
            p = html.escape(part)
            out.append(f'<tspan class="m">{p}</tspan>' if i % 2 else p)
    return "".join(out)


def text(x, y, s, cls="s", anchor="middle"):
    return f'<text x="{x:g}" y="{y:g}" class="{cls}" text-anchor="{anchor}">{rich(s)}</text>'


# A box and the texts in it are one <g class="node">, so that a check in
# the browser can find the box of a text.

def node(x, y, w, h, ic, title, subs, *, narrow=False, cls="box", tcls="t", badge=False):
    """A box: icon on top and the text centered (wide), or icon left and text left (narrow)."""
    g = ['<g class="node">', f'<rect class="{cls}" x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="14"/>']
    if narrow:
        top = y + h / 2 - 11 * len(subs) + 2
        g.append(icon(ic, x + 18, y + h / 2 - 16))
        if badge:
            g.append(seal(x + 46, y + h / 2 + 12))
        g.append(text(x + 66, top, title, tcls, "start"))
        g += [text(x + 66, top + 22 * (i + 1), s, "s", "start") for i, s in enumerate(subs)]
    else:
        cx = x + w / 2
        g.append(icon(ic, cx - 16, y + 16))
        if badge:
            g.append(seal(cx + 14, y + 44))
        g.append(text(cx, y + 76, title, tcls))
        g += [text(cx, y + 100 + 21 * i, s) for i, s in enumerate(subs)]
    g.append("</g>")
    return "\n".join(g)


def target_height(subs):
    return 50 + 22 * len(subs)


def target(x, y, w, ic, title, subs, indent, *, cls="box", h=None, more=""):
    """A box with a small icon and the title on top, then a line each, and
    what more goes into it: where a group of folders goes, or a folder."""
    g = ['<g class="node">', f'<rect class="{cls}" x="{x:g}" y="{y:g}" width="{w:g}" height="{h or target_height(subs):g}" rx="14"/>',
         icon(ic, x + 14, y + 12, 26), text(x + 50, y + 31, title, "t", "start")]
    g += [text(x + indent, y + 56 + 22 * i, s, "s ink", "start") for i, s in enumerate(subs)]
    g += [more, "</g>"]
    return "\n".join(g)


def seal(cx, cy, r=10):
    """The green seal of a signed package: a disc with a check."""
    return (f'<g class="seal"><circle cx="{cx:g}" cy="{cy:g}" r="{r:g}"/>'
            f'<path d="M{cx - r * .45:g} {cy:g} l{r * .32:g} {r * .32:g} l{r * .6:g} -{r * .62:g}"/></g>')


def step_badge(cx, cy, n):
    """A green step number, on an arrow or on a box."""
    return (f'<g class="num"><circle cx="{cx:g}" cy="{cy:g}" r="13"/>'
            f'<text x="{cx:g}" y="{cy + 5:g}" text-anchor="middle">{n}</text></g>')


def along(d, cls="arr", both=False):
    """An arrow along the path d, with a head at its end, or at both ends."""
    start = ' marker-start="url(#AH)"' if both else ""
    return f'<path class="{cls}" d="{d}"{start} marker-end="url(#AH)"/>'


def arrow(x1, y1, x2, y2, step=None, curve=False, cls="arr", both=False):
    """An arrow, straight or curved, with a green number on it for a step."""
    if curve:
        mx = (x1 + x2) / 2
        d = f"M{x1:g} {y1:g} C{mx:g} {y1:g} {mx:g} {y2:g} {x2:g} {y2:g}"
    else:
        d = f"M{x1:g} {y1:g} L{x2:g} {y2:g}"
    out = [along(d, cls, both)]
    if step is not None:
        out.append(step_badge((x1 + x2) / 2, (y1 + y2) / 2, step))
    return "\n".join(out)


def chain(items, narrow, w, h, gap, x0, y0, *, cls="box", steps=False, badges=False):
    """Boxes in a row (wide) or a column (narrow), with an arrow from each
    to the next; for steps, numbered on the arrows, or with badges on the
    boxes. Gives the figure's height and body."""
    body = []
    for i, (ic, title, subs, badge, tcls) in enumerate(items):
        x, y = (x0, y0 + i * (h + gap)) if narrow else (x0 + i * (w + gap), y0)
        body.append(node(x, y, w, h, ic, title, subs, narrow=narrow, cls=cls, tcls=tcls, badge=badge))
        if badges:
            body.append(step_badge(x + 22, y + 22, i + 1))
        if i:
            step = i if steps else None
            if narrow:
                body.append(arrow(x + w / 2, y - gap + 4, x + w / 2, y - 4, step=step))
            else:
                body.append(arrow(x - gap + 4, y + h / 2, x - 4, y + h / 2, step=step))
    n = len(items)
    return (y0 + n * h + (n - 1) * gap + 8 if narrow else 2 * y0 + h), "\n".join(body)


def svg(name, w, h, body):
    """The file: its colors, and a marker for the arrows, named after it
    (two figures in one page need two names)."""
    return (f'<svg xmlns="http://www.w3.org/2000/svg" class="fig" width="{w:g}" height="{h:g}" viewBox="0 0 {w:g} {h:g}">\n'
            "<!-- made by site/scripts/figures.py: change it there. Icons: Lucide (lucide.dev, ISC License) -->\n"
            f"<style>{STYLE}</style>\n"
            f'<rect class="paper" width="{w:g}" height="{h:g}" rx="12"/>\n'
            f'<defs><marker id="ah-{name}" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" '
            'orient="auto-start-reverse"><path class="ahp" d="M0,0 L10,5 L0,10 z"/></marker></defs>\n'
            + body.replace("url(#AH)", f"url(#ah-{name})") + "\n</svg>\n")


# Each figure below gives its height and its body: wide, or narrow=True.

# The overview: course folder → package → web → students ------------------------

OVERVIEW = [
    ("folder", "Your course folder", ["material, AI briefing,", "skills and apps"], False, "t"),
    ("package", "ai-mba-2027.kp", ["`kp course build` makes", "it and signs it"], True, "t tm"),
    ("globe", "The web", ["your website, or", "a GitHub release"], False, "t"),
    ("laptop", "Your students", ["`kp install <address>`", "on each laptop"], False, "t"),
]


def overview(narrow):
    if narrow:
        return chain(OVERVIEW, True, 320, 104, 46, 20, 8, steps=True)
    return chain(OVERVIEW, False, 180, 152, 40, 10, 14, steps=True)


# The signing key: stamp, seal, fingerprint -------------------------------------

KEY = ("stamp", "Your signing key", ["is the stamp:", "only you have it"])
SIGNATURE = ("package", "The signature", ["is the seal on each package you build"])
FINGERPRINT = ("fingerprint", "The fingerprint", ["of your key, `3ab7 c9af 6bc1 …`:", "share it with your students"])


def signing_key(narrow):
    """The key makes the signature and has the fingerprint: an arrow from it to each."""
    if narrow:
        x, w = 20, 320
        return 346, "\n".join([
            node(x, 8, w, 84, *KEY, narrow=True, cls="box soft"),
            arrow(180, 96, 180, 122),
            node(x, 126, w, 96, *SIGNATURE[:2], ["is the seal on each", "package you build"], narrow=True, badge=True),
            along(f"M{x + w + 1} 50 H{x + w + 9} V290 H{x + w + 4}"),
            node(x, 242, w, 96, *FINGERPRINT, narrow=True)])
    return 208, "\n".join([
        node(10, 31, 240, 146, *KEY, cls="box soft"),
        node(380, 10, 470, 76, *SIGNATURE, narrow=True, badge=True),
        node(380, 102, 470, 96, *FINGERPRINT, narrow=True),
        arrow(254, 104, 376, 48, curve=True),
        arrow(254, 104, 376, 150, curve=True)])


# The password: what stays readable, what needs it --------------------------------

READABLE = ("eye", "Readable without it", ["the course's name, its", "version, its fingerprint"])
LOCKED = ("lock", "Needs the password", ["everything else: the", "material, data and apps"])


def lock_parcel(cx, cy):
    """The package with the seal and a lock on it."""
    return "\n".join([
        icon("package", cx - 36, cy - 36, 72),
        seal(cx + 30, cy + 26, 12),
        f'<rect class="lockback" x="{cx - 18:g}" y="{cy + 6:g}" width="36" height="34" rx="7"/>',
        icon("lock", cx - 15, cy + 8, 30),
    ])


def password(narrow):
    if narrow:
        return 342, "\n".join([lock_parcel(180, 60),
                               node(20, 126, 320, 96, *READABLE, narrow=True, cls="box soft"),
                               node(20, 236, 320, 96, *LOCKED, narrow=True)])
    return 142, "\n".join([lock_parcel(430, 66),
                           node(20, 16, 300, 110, *READABLE, narrow=True, cls="box soft"),
                           node(540, 16, 300, 110, *LOCKED, narrow=True),
                           arrow(322, 71, 378, 71),
                           arrow(538, 71, 482, 71)])


# The course folder: what goes where -------------------------------------------

GROUPS = [
    (["course-material/", "ai-briefing/", "ai-skills/"],
     ("folder-open", "Each student's project", ["`course-material/` read only", "`ai-briefing/from-kingo-pod/`", "`ai-skills/from-kingo-pod/`"])),
    (["course-data/", "app-templates/", "mail-case/"],
     ("boxes", "The course's apps", ["tables in the database `classroom`", "workflows in n8n, flows in Langflow", "the mailbox of the mail app"])),
    (["kingo-pod-course.toml", "commands/"],
     ("square-terminal", "kingo-pod itself", ["title, version, keys and apps", "`kp <command>` in the terminal"])),
]


def folder_row(x, y, w, h, name):
    """A row for a folder or a file; words with a space, such as "your own
    files", are no name of one, and not in the mono font."""
    label = name if " " in name else f"`{name}`"
    return (f'<rect class="row" x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="6"/>'
            + text(x + 12, y + h / 2 + 5, label, "s ink", "start"))


def folder_map(ic, title, groups, footer=(), aside=""):
    """A folder's rows on the left, in groups; from each group a brace and
    an arrow to a box on the right that says where it goes, or whose it is."""
    row, ggap, lx, lw, top = 33, 16, 10, 300, 70
    body, spans, y = [], [], top
    for rows, _ in groups:
        y0 = y
        for r in rows:
            body.append(folder_row(lx + 14, y, lw - 28, row - 6, r))
            y += row
        spans.append((y0, y - 6))
        y += ggap
    body += [text(lx + 26, y + 14 + 20 * i, s, "s", "start") for i, s in enumerate(footer)]
    bottom = y - 8 + (20 * len(footer) + 18 if footer else 0)
    body.insert(0, target(lx, 14, lw, ic, title, [], 0, h=bottom - 14, more=aside))
    rx, rw, right = 470, 380, 0
    for (y0, y1), (_, (tic, t, subs)) in zip(spans, groups):
        mid, h = (y0 + y1) / 2, target_height(subs)
        by = max(mid - h / 2, 14, right + 14)
        right = by + h
        body += [target(rx, by, rw, tic, t, subs, 52),
                 f'<path class="brace" d="M{lx + lw + 6} {y0:g} h8 V{y1:g} h-8"/>',
                 arrow(lx + lw + 16, mid, rx - 5, by + h / 2, curve=True)]
    return max(bottom, right) + 14, "\n".join(body)


def course_folder(narrow):
    if narrow:
        return course_folder_narrow()
    return folder_map("folder", "Your course folder", GROUPS, footer=["other files and hidden", "files stay out"])


def course_folder_narrow():
    x, w = 20, 320
    body = [target(x, 8, w, "folder", "Your course folder", [], 0, cls="box soft")]
    y = 70
    for rows, (ic, t, subs) in GROUPS:
        for r in rows:
            body.append(folder_row(x + 10, y, w - 20, 27, r))
            y += 32
        body.append(arrow(x + w / 2, y, x + w / 2, y + 30))
        y += 36
        body.append(target(x, y, w, ic, t, subs, 16))
        y += target_height(subs) + 24
    body.append(text(x + 10, y + 4, "Other files and hidden files stay out.", "s", "start"))
    return y + 18, "\n".join(body)


# Keys: one per student, and where it goes on the laptop ---------------------------

def key_chip(x, y, name, fill):
    return (f'<g class="node"><rect class="box soft" x="{x:g}" y="{y:g}" width="150" height="40" rx="10"/>'
            + icon("key-round", x + 10, y + 9, 22) + text(x + 40, y + 20, name, "s ink", "start")
            + f'<rect class="gauge" x="{x + 40:g}" y="{y + 27:g}" width="96" height="5" rx="2.5"/>'
            + f'<rect class="gaugefill" x="{x + 40:g}" y="{y + 27:g}" width="{96 * fill:g}" height="5" rx="2.5"/></g>')


def laptop(x, y, w, h, label="a student's laptop", lx=None):
    """A laptop's frame, its label at the top, from lx on (or the left)."""
    lx = x + 14 if lx is None else lx
    return "\n".join([f'<rect class="laptop" x="{x}" y="{y}" width="{w}" height="{h}" rx="18"/>',
                      icon("laptop", lx, y + 10, 24, "icon mute"),
                      text(lx + 32, y + 28, label, "s", "start")])


def keys(narrow):
    if narrow:
        return keys_narrow()
    body = [node(10, 92, 170, 150, "wallet", "OpenRouter", ["the course's", "account, yours"], cls="box soft"),
            text(305, 42, "one key per student,"), text(305, 62, "each with a limit")]
    for i, (n, f) in enumerate([("student 1", .35), ("student 2", .7), ("student 3 …", .15)]):
        body.append(key_chip(230, 92 + i * 52, n, f))
    lx, ly = 432, 10
    kx, ky, kw, kh = lx + 59, ly + 42, 300, 84
    ax, aw, ay, ah = lx + 14, 190, ly + 176, 160
    bx = ax + aw + 10
    body += [arrow(182, 167, 226, 167),
             laptop(lx, ly, 418, 352),
             node(kx, ky, kw, kh, "key-round", "OpenRouter ai-mba-2027 key", ["`kp install` asks for it and", "keeps it outside the project"], narrow=True),
             arrow(382, 167, kx - 4, ky + kh / 2, curve=True),
             f'<rect class="sandbox" x="{ax - 2}" y="{ay - 2}" width="{aw + 4}" height="{ah + 4}" rx="15"/>',
             node(ax, ay, aw, ah, "shield-check", "The agents", ["Claude Code, OpenCode", "and Codex use it", "and never see it"]),
             node(bx, ay, aw, ah, "workflow", "n8n, Langflow", ["hold it if the course", "gives it to them, and", "the agent can get at it"]),
             icon("triangle-alert", bx + aw - 30, ay + 10, 20),
             arrow(kx + 90, ky + kh + 2, ax + aw / 2, ay - 6),
             arrow(kx + kw - 90, ky + kh + 2, bx + aw / 2, ay - 6, cls="arr if")]
    return 372, "\n".join(body)


def keys_narrow():
    x, w, ly = 20, 320, 206
    body = [node(x, 8, w, 84, "wallet", "OpenRouter", ["the course's account, yours:", "one key per student"], narrow=True, cls="box soft"),
            arrow(180, 96, 180, 122)]
    for i, (n, f) in enumerate([("student 1", .35), ("student 2", .7)]):
        body.append(key_chip(x + i * 170, 126, n, f))
    body += [text(180, 190, "each with a credit limit"),
             laptop(8, ly, 344, 474),
             arrow(180, 194, 180, ly + 44),
             node(x, ly + 48, w, 84, "key-round", "OpenRouter ai-mba-2027 key", ["`kp install` asks for it, and", "keeps it outside the project"], narrow=True),
             arrow(180, ly + 136, 180, ly + 164),
             f'<rect class="sandbox" x="{x - 2}" y="{ly + 166}" width="{w + 4}" height="108" rx="15"/>',
             node(x, ly + 168, w, 104, "shield-check", "The agents", ["Claude Code, OpenCode and", "Codex use it, never see it"], narrow=True),
             # the key goes to the apps too, not through the agents: along the right side
             along(f"M{x + w + 1} {ly + 90} H{x + w + 7} V{ly + 385} H{x + w + 4}", "arr if"),
             node(x, ly + 310, w, 150, "workflow", "n8n, Langflow", ["hold it if the course gives", "it to them: n8n as a credential,", "Langflow as a global variable.", "The agent can get at it there."], narrow=True),
             icon("triangle-alert", x + w - 32, ly + 320, 20)]
    return ly + 488, "\n".join(body)


# A new version: your three steps, then what kingo-pod does --------------------------

YOU = ["`1` raise the version", "`2` `kp course build`", "`3` upload it to the", "    same address"]
LOOK = ("refresh-cw", "At each start", ["of an agent, kingo-pod", "looks at the address"])
NOW = ("circle-check", "It puts it in first", ["a file of `course-material/`", "that the student changed", "goes to `kingo-saved/`"])
WAIT = ("hourglass", "It waits for `kp update`", ["when it needs a newer kingo-pod,", "a new key or a new password, or", "changes apps, data or commands"])


def you(x, y, w, h, lines):
    """Your steps; a line that starts with spaces goes on the step above."""
    g = ['<g class="node">', f'<rect class="box soft" x="{x}" y="{y}" width="{w}" height="{h}" rx="14"/>',
         icon("user", x + 16, y + 16, 26), text(x + 52, y + 35, "You", "t", "start")]
    for i, s in enumerate(lines):
        indent = 21 if s.startswith("    ") else 0
        g.append(text(x + 18 + indent, y + 72 + 26 * i, s.strip(), "s ink", "start"))
    g.append("</g>")
    return "\n".join(g)


def new_version(narrow):
    if narrow:
        x, w = 20, 320
        return 580, "\n".join([you(x, 8, w, 150, YOU[:2] + ["`3` upload it to the same address"]),
                               arrow(180, 162, 180, 190),
                               node(x, 194, w, 84, *LOOK, narrow=True),
                               arrow(180, 282, 180, 310),
                               node(x, 314, w, 110, *NOW, narrow=True),
                               text(180, 446, "or"),
                               node(x, 460, w, 110, *WAIT, narrow=True, cls="box soft")])
    return 320, "\n".join([you(10, 70, 220, 190, YOU),
                           node(290, 95, 190, 140, *LOOK),
                           arrow(234, 165, 286, 165),
                           node(540, 10, 310, 140, *NOW, narrow=True),
                           node(540, 170, 310, 140, *WAIT, narrow=True, cls="box soft"),
                           arrow(484, 150, 536, 80, curve=True),
                           arrow(484, 180, 536, 240, curve=True)])



# The guide for students --------------------------------------------------------

def key_badge(cx, cy):
    """The key that kingo-pod adds on the way out."""
    return f'<circle class="lockback" cx="{cx:g}" cy="{cy:g}" r="17"/>' + icon("key-round", cx - 10, cy - 10, 20)


def other_files(x, y, w, h, words):
    """The rest of the laptop: a box with a ban sign."""
    return ('<g class="node">' + f'<rect class="box soft" x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="14"/>'
            + icon("ban", x + 14, y + (h - 24) / 2, 24, "icon mute") + words + "</g>")


# The student's laptop: the sandbox, the project, the apps, the web and the model ------

THE_AGENT = ("bot", "The agent", ["Claude Code, OpenCode", "or Codex"])
THE_MODEL = ("brain", "The model", ["at OpenRouter, such", "as GLM 5.3 Flash"])
THE_WEB = ("globe", "The web", ["the agent looks", "things up there"])
OUT_OF_REACH = "out of reach, unless you give the agent a folder"


def your_project(x, y, w):
    return target(x, y, w, "folder-open", "Your project", ["`~/ai-mba-2027`", "the agent reads and changes it"], 16,
                  h=142, more=folder_row(x + 12, y + 96, w - 24, 30, "files-for-apps/"))


def student_laptop(narrow):
    if narrow:
        return student_laptop_narrow()
    body = [laptop(10, 10, 606, 452, "your laptop"),
            '<rect class="sandbox" x="28" y="56" width="312" height="310" rx="15"/>',
            icon("shield-check", 42, 66, 20), text(70, 82, "the sandbox", "s", "start"),
            node(44, 96, 280, 96, *THE_AGENT, narrow=True),
            your_project(44, 206, 280),
            node(376, 236, 222, 140, "boxes", "The course's apps", ["n8n, Langflow and", "the database"]),
            arrow(314, 319, 372, 319, both=True),
            arrow(324, 172, 372, 280, curve=True),
            arrow(324, 112, 636, 46, curve=True),
            arrow(324, 144, 636, 144),
            key_badge(478, 144),
            text(478, 184, "kingo-pod adds your key"), text(478, 204, "on the way out"),
            node(640, 6, 214, 80, *THE_WEB, narrow=True),
            node(640, 100, 214, 88, *THE_MODEL, narrow=True),
            other_files(28, 390, 570, 56, text(80, 424, "Your other files", "t", "start")
                        + text(226, 424, OUT_OF_REACH, "s", "start"))]
    return 472, "\n".join(body)


def student_laptop_narrow():
    reach = OUT_OF_REACH.split(", ")
    body = [node(12, 8, 164, 136, *THE_MODEL),
            node(184, 8, 164, 136, *THE_WEB),
            arrow(94, 310, 94, 148),
            arrow(266, 310, 266, 148),
            key_badge(94, 190),
            text(118, 180, "kingo-pod adds", "s", "start"), text(118, 200, "your key on", "s", "start"),
            text(118, 220, "the way out", "s", "start"),
            laptop(8, 230, 344, 548, "your laptop", lx=120),
            '<rect class="sandbox" x="16" y="272" width="328" height="300" rx="15"/>',
            icon("shield-check", 120, 282, 20), text(146, 298, "the sandbox", "s", "start"),
            node(28, 312, 304, 84, *THE_AGENT, narrow=True),
            your_project(28, 410, 304),
            arrow(180, 540, 180, 602, both=True),
            node(28, 606, 304, 84, "boxes", "The course's apps", ["n8n, Langflow and the", "database"], narrow=True),
            # the agent reaches the apps: along the right side, past the project
            along("M332 354 H348 V648 H336"),
            other_files(20, 704, 320, 84, text(70, 730, "Your other files", "t", "start")
                        + text(70, 752, reach[0] + ",", "s", "start") + text(70, 774, reach[1], "s", "start"))]
    return 810, "\n".join(body)


# Install: kingo-pod, then the course, then kpc ------------------------------------------

INSTALL = [("square-terminal", "kingo-pod", ["one line, the same for", "everyone: `curl … | sh`", "then open a new", "terminal window"], False, "t"),
           ("package", "Your course", ["the line from your teacher:", "`kp install <address>`", "it asks for the course's", "OpenRouter key"], True, "t"),
           ("bot", "kpc", ["starts the agent in", "your course's folder:", "`kpc ~/ai-mba-2027`"], False, "t tm")]


def student_install(narrow):
    if narrow:
        return chain(INSTALL, True, 320, 124, 36, 20, 14, badges=True)
    return chain(INSTALL, False, 250, 178, 40, 15, 14, badges=True)


# What happens at every start of an agent ---------------------------------------------
# (internal/cli/agent.go: the key, the apps and the course's new version, then
# the save of the project, of every project, then the agent)

START = [("key-round", "Your key", ["kingo-pod finds it", "and checks it"], False, "t"),
         ("boxes", "The apps", ["it starts the", "course's apps"], False, "t"),
         ("refresh-cw", "New files", ["it puts in the", "course's new files"], False, "t"),
         ("save", "A save", ["of your project,", "for `kp undo`"], False, "t"),
         ("bot", "The agent", ["starts in your", "project"], False, "t")]


def student_start(narrow):
    if narrow:
        h, body = chain(START, True, 312, 80, 36, 28, 40)
        return h, "\n".join([text(20, 24, "At every start of an agent:", "s ink", "start"),
                             '<path class="brace" d="M20 156 h-8 V352 h8"/>',
                             text(28, 144, "in a course's project:", "s", "start"), body])
    _, body = chain(START, False, 152, 134, 20, 10, 50)
    return 194, "\n".join([text(10, 26, "At every start of an agent:", "s ink", "start"),
                           '<path class="brace" d="M182 44 V36 H506 V44"/>',
                           text(344, 26, "in a course's project"), body])


# The sixteen commands: kp, the agent, y, l, r ------------------------------------------
# (internal/shortcut: the letters in this order, l only with c)

# a part of a command: as the wide figure writes it, as the narrow one does,
# what the wide one says under it, what the narrow one's list says, and
# whether it may be left out
PARTS = [("kp", "kp", "kingo-pod", "kingo-pod", False),
         ("c · o · x", "c·o·x", "the agent", "Claude Code, OpenCode, Codex", False),
         ("y", "y", "acts without asking", "acts without asking", True),
         ("l", "l", "Claude login, only c", "your Claude login, only with c", True),
         ("r", "r", "your last session", "goes on with your last session", True)]
# a row: the agent; its commands for a new session (asks first, acts
# without asking) and for the last session (the same with r); whether it
# takes the Claude login
ROWS = [("Claude Code", ("kpc", "kpcy", "kpcr", "kpcyr"), False),
        ("OpenCode", ("kpo", "kpoy", "kpor", "kpoyr"), False),
        ("Codex", ("kpx", "kpxy", "kpxr", "kpxyr"), False),
        ("Claude Code", ("kpcl", "kpcyl", "kpclr", "kpcylr"), True)]
# the columns' heads: the session above, then whether the agent asks
SESSIONS = ["a new session", "your last session: r"]


def part_chip(x, y, w, h, s, opt):
    return (f'<rect class="box{" opt" if opt else ""}" x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="10"/>'
            + text(x + w / 2, y + h / 2 + 7, s, "code"))


def parts(x, y, h, widths, gap, wide):
    """The parts of a command in a row, a + between each two."""
    body = []
    for i, (part, w) in enumerate(zip(PARTS, widths)):
        body.append(part_chip(x, y, w, h, part[0 if wide else 1], part[4]))
        if wide:
            body.append(text(x + w / 2, y + h + 24, part[2]))
        if i < len(PARTS) - 1:
            body.append(text(x + w + gap / 2, y + h / 2 + 5, "+", "t"))
        x += w + gap
    return body


def row_tops(top, step, apart):
    """Where each row starts: the login row a little apart."""
    return [top + step * i + (apart if login else 0) for i, (*_, login) in enumerate(ROWS)]


def command_row(ry, h, cols, w, names, cls="code"):
    """The commands of a row, each in its box, the text on the box's middle
    (by the size of its class)."""
    down = {"code": 8, "tm": 6}[cls]
    out = []
    for cx, name in zip(cols, names):
        out += [f'<rect class="row" x="{cx - w / 2:g}" y="{ry}" width="{w}" height="{h}" rx="8"/>',
                text(cx, ry + h / 2 + down, name, cls)]
    return out


def heads(cols, top, asks_lines, half):
    """Over each two columns its session, with a brace half a column wide
    to each side; over each column whether the agent asks."""
    body = []
    for i, session in enumerate(SESSIONS):
        left, right = cols[2 * i] - half, cols[2 * i + 1] + half
        body += [text((left + right) / 2, top, session, "s ink"),
                 f'<path class="brace" d="M{left:g} {top + 14} V{top + 8} H{right:g} V{top + 14}"/>']
    for cx, lines in zip(cols, asks_lines * 2):
        body += [text(cx, top + 36 + 18 * j, line) for j, line in enumerate(lines)]
    return body


def student_commands(narrow):
    if narrow:
        return student_commands_narrow()
    body = parts(27, 14, 44, [90, 150, 170, 160, 140], 24, True)
    cols = (200, 310, 450, 560)
    body += heads(cols, 116, [["asks first"], ["without asking"]], 46)
    tops = row_tops(166, 52, 12)
    for (label, names, _), ry in zip(ROWS, tops):
        body += [text(20, ry + 28, label, "t", "start")] + command_row(ry, 44, cols, 100, names)
    key_end = tops[2] + 44
    body += [f'<path class="brace" d="M624 {tops[0]} h8 V{key_end} h-8"/>',
             text(645, (tops[0] + key_end) / 2 + 5, "with your OpenRouter key", "s ink", "start"),
             f'<path class="brace" d="M624 {tops[3]} h8 V{tops[3] + 44} h-8"/>',
             text(645, tops[3] + 27, "with your Claude login", "s ink", "start"),
             text(20, tops[3] + 82, "`kpclr`: Claude Code (c) with your Claude login (l), in your last session (r)", "s ink", "start")]
    return tops[3] + 100, "\n".join(body)


def student_commands_narrow():
    body = parts(21, 10, 40, [44, 84, 34, 34, 34], 22, False)
    for i, (s, _, _, legend, _) in enumerate(PARTS):
        body += [text(20, 78 + 22 * i, f"`{s.replace(' · ', ' ')}`", "s ink", "start"), text(70, 78 + 22 * i, legend, "s ink", "start")]
    cols = (58, 138, 222, 302)
    body += heads(cols, 210, [["asks", "first"], ["without", "asking"]], 34)
    tops = row_tops(282, 66, 12)
    for (label, names, login), ry in zip(ROWS, tops):
        body.append(text(20, ry + 14, label + (", with login" if login else ""), "s ink", "start"))
        body += command_row(ry + 22, 36, cols, 74, names, "tm")
    end = tops[3] + 58
    body += [text(20, end + 28, "Without `l`: your OpenRouter key", "s", "start"),
             text(20, end + 52, "`kpclr`: Claude Code, login, last session", "s", "start")]
    return end + 66, "\n".join(body)


# Your project folder: whose each folder is ----------------------------------------------

PROJECT_GROUPS = [
    (["your own files", "ai-briefing/team/", "ai-skills/team/", "kingo-saved/"],
     ("user", "Yours", ["your work, in git: a commit", "before and after each session;", "`kingo-saved/`: your version of", "a file that kingo-pod replaced"])),
    (["course-material/", "ai-briefing/from-kingo-pod/", "ai-skills/from-kingo-pod/"],
     ("package", "The course's", ["each new version brings new files;", "`course-material/` is read only:", "copy a file before you change it"])),
    (["ai-memory/", "ai-sessions/"],
     ("bot", "The agent's", ["its notes for the next session,", "and its conversations with you"])),
    (["files-for-apps/"],
     ("boxes", "Shared with the apps", ["n8n and Langflow read and", "write the files in it"])),
]
PROJECT_PATH = "`~/ai-mba-2027`"


def student_project_folder(narrow):
    if narrow:
        return student_project_folder_narrow()
    return folder_map("folder-open", "Your project", PROJECT_GROUPS, aside=text(182, 45, PROJECT_PATH, "s", "start"))


def student_project_folder_narrow():
    x, w = 20, 320
    body = [target(x, 8, w, "folder-open", "Your project", [], 0, cls="box soft", h=48, more=text(x + 160, 39, PROJECT_PATH, "s", "start"))]
    y = 70
    for rows, (ic, t, subs) in PROJECT_GROUPS:
        h = 44 + 30 * len(rows) + 8 + 21 * len(subs) + 8
        sy = y + 44 + 30 * len(rows) + 22
        more = ([folder_row(x + 12, y + 44 + 30 * j, w - 24, 26, r) for j, r in enumerate(rows)]
                + [text(x + 16, sy + 21 * k, s, "s", "start") for k, s in enumerate(subs)])
        body.append(target(x, y, w, ic, t, [], 0, h=h, more="".join(more)))
        y += h + 14
    return y, "\n".join(body)


# Saved moments and kp undo ----------------------------------------------------------------
# (internal/cli/undo.go; "the beginning" is no moment: it starts the apps anew)

# a moment on the line: what it says, its dot, where it is (wide x, narrow
# y), and whether a session follows it
MOMENTS = [("before a session", "saved", 200, 140, True), ("before a session", "saved", 360, 220, True),
           ("+ Save this moment", "saved", 590, 330, False), ("now", "ring", 800, 400, False)]
GOES_BACK = ["everything, your files, n8n,", "Langflow, or one workflow,", "flow or file"]
FIRST_SAVES = ["kingo-pod first saves how it is", "now, so you can undo an undo too."]


def moment_text(cls):
    """Now stands out; the saves do not."""
    return "t" if cls == "ring" else "s ink"


def student_undo(narrow):
    if narrow:
        return student_undo_narrow()
    body = ['<circle class="saved" cx="40" cy="36" r="7"/>',
            text(56, 41, "a saved moment: your files, n8n's workflows and Langflow's flows", "s", "start"),
            '<path class="tl" d="M30 150 H830"/>']
    for label, cls, x, _, session in MOMENTS:
        if session:
            body += [f'<rect class="sess" x="{x + 14}" y="138" width="132" height="24" rx="12"/>', text(x + 80, 155, "a session", "s ink")]
        body += [f'<circle class="{cls}" cx="{x}" cy="150" r="9"/>', text(x, 124, label, moment_text(cls))]
    body += [along("M800 164 C760 250 400 250 360 166"),
             text(580, 252, "kp undo", "tm"),
             '<g class="node"><rect class="box soft" x="120" y="268" width="620" height="84" rx="14"/>'
             + text(140, 292, "You pick what goes back:", "t", "start") + text(140, 316, " ".join(GOES_BACK), "s ink", "start")
             + text(140, 338, " ".join(FIRST_SAVES), "s", "start") + "</g>"]
    return 362, "\n".join(body)


def student_undo_narrow():
    body = ['<circle class="saved" cx="30" cy="20" r="6"/>',
            text(44, 25, "saved: your files, workflows and flows", "s", "start"),
            '<path class="tl" d="M40 60 V410"/>']
    for label, cls, _, y, session in MOMENTS:
        if session:
            body += [f'<rect class="sess" x="31" y="{y + 12}" width="18" height="56" rx="9"/>', text(60, y + 45, "a session", "s", "start")]
        body += [f'<circle class="{cls}" cx="40" cy="{y}" r="9"/>', text(60, y + 5, label, moment_text(cls), "start")]
    body += [along("M100 400 C300 400 300 220 196 220"),
             text(272, 314, "kp undo", "tm", "start"),
             '<g class="node"><rect class="box soft" x="20" y="440" width="320" height="160" rx="14"/>'
             + text(36, 464, "You pick what goes back:", "t", "start")
             + "".join(text(36, 488 + 21 * i, s, "s ink", "start") for i, s in enumerate(GOES_BACK))
             + "".join(text(36, 556 + 21 * i, s, "s", "start") for i, s in enumerate(FIRST_SAVES)) + "</g>"]
    return 612, "\n".join(body)


FIGURES = {
    "teacher-overview": overview,
    "teacher-signing-key": signing_key,
    "teacher-password": password,
    "teacher-course-folder": course_folder,
    "teacher-keys": keys,
    "teacher-new-version": new_version,
    "student-laptop": student_laptop,
    "student-install": student_install,
    "student-start": student_start,
    "student-commands": student_commands,
    "student-project-folder": student_project_folder,
    "student-undo": student_undo,
}


def clashes():
    """The figures' classes that a rule of the website begins with: in the
    page, that rule would reach the figure too."""
    ours = set(re.findall(r"\.([a-z][\w-]*)", STYLE)) - {"fig"}
    site = set()
    for css in sorted((ROOT / "site" / "src" / "styles").glob("*.css")):
        rules = re.sub(r"/\*.*?\*/", "", css.read_text(encoding="utf-8"), flags=re.S)
        for selectors in re.findall(r"([^{}]+)\{", rules):
            site.update(re.findall(r"(?:^|,)\s*\.([\w-]+)", selectors))
    return sorted(ours & site)


def main():
    clash = clashes()
    if clash:
        sys.exit(f"site/src/styles has rules that begin with the figures' classes {', '.join(clash)}; rename them in figures.py")
    files = {}
    for name, draw in FIGURES.items():
        for file, w, narrow in [(name, 860, False), (f"{name}-narrow", 360, True)]:
            files[f"{file}.svg"] = svg(file, w, *draw(narrow))
    args = sys.argv[1:]
    if args not in ([], ["--check"]):
        sys.exit("usage: python3 -I site/scripts/figures.py [--check]")
    if args:
        stale = [f for f, s in files.items() if not (IMG / f).exists() or (IMG / f).read_text(encoding="utf-8") != s]
        if stale:
            sys.exit(f"docs/img: {', '.join(stale)} differ from site/scripts/figures.py; run it")
        return
    IMG.mkdir(exist_ok=True)
    for f, s in files.items():
        (IMG / f).write_text(s, encoding="utf-8")
    print(f"docs/img: {len(files)} files")


if __name__ == "__main__":
    main()
