#!/usr/bin/env python3
"""Draws the charts of the README: python3 charts.py

The numbers are middle values of what run.sh printed. Each group is a machine of its own:
1 core: shared server, AMD EPYC Rome, 3 rounds. 2 cores: dedicated server, AMD EPYC Milan, 2 rounds.
4 cores: desktop PC, AMD Ryzen 9 9900X, 3 rounds. Players who switched: 500, 1000, 2000. Players who
received chunks: 8, 32, 16.
"""
import pathlib

NAMES = ["gate-blood", "Gate 0.88.5", "Velocity 4.4.2"]
ONE, TWO, FOUR = "1 core", "2 cores", "4 cores"
LOAD = ["1,000 players, 1 core", "3,000 players, 2 cores", "5,000 players, 4 cores"]
CHARTS = {
    "speed": [
        ("Logins", "per second, more is better", [ONE, TWO, FOUR], [(1056, 275, 396), (4465, 1200, 1633), (10190, 2786, 3906)]),
        ("Server switches", "per second, more is better", [ONE, TWO, FOUR], [(1444, 409, 848), (6066, 1908, 3733), (12610, 4381, 8758)]),
        ("Chunk data", "MB per second, more is better", [ONE, TWO, FOUR], [(34.9, 18.7, 9.7), (175, 83, 38), (275, 154, 89)]),
    ],
    "load": [
        ("Typical delay", "milliseconds, less is better", LOAD, [(0.8, 59, 147), (0.1, 41, 72), (0.2, 2.2, 0.3)]),
        ("CPU", "% of the cores, less is better", LOAD, [(76, 100, 100), (70, 98, 100), (36, 72, 75)]),
        ("Memory", "MB, less is better", LOAD, [(37, 1856, 1745), (94, 5086, 2743), (137, 8850, 3738)]),
    ],
}
THEMES = {
    "light": dict(text="#1f2328", soft="#59636e", line="#d1d9e0", bars=["#257de0", "#f47230", "#00b894"]),
    "dark": dict(text="#f0f6fc", soft="#9198a1", line="#3d444d", bars=["#338ced", "#e76624", "#00a888"]),
}
WIDTH, GAP, LABEL, BAR, STEP, GROUP, TOP = 270, 35, 52, 14, 16, 76, 92


def number(v):
    return f"{v:,.0f}" if v >= 10 else f"{v:g}"


def draw(panels, c):
    width, height = 3 * WIDTH + 2 * GAP, TOP + 3 * GROUP - 8
    said = "; ".join(f"{t}, {u}: " + ", ".join(f"{g} " + " / ".join(map(number, v)) for g, v in zip(gs, vs)) for t, u, gs, vs in panels)
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" width="{width}" height="{height}" role="img"'
           ' font-family="-apple-system,BlinkMacSystemFont,\'Segoe UI\',\'Noto Sans\',Helvetica,Arial,sans-serif" font-size="13">',
           f"<title>{' / '.join(NAMES)}. {said}</title>"]

    def text(x, y, s, color, more=""):
        out.append(f'<text x="{x:g}" y="{y:g}" fill="{color}"{more}>{s}</text>')

    x = 0
    for name, color in zip(NAMES, c["bars"]):
        out.append(f'<rect x="{x}" y="4" width="11" height="11" rx="3" fill="{color}"/>')
        text(x + 17, 14, name, c["text"])
        x += 122
    for i, (title, unit, groups, rows) in enumerate(panels):
        x, top = i * (WIDTH + GAP), max(map(max, rows))
        text(x, 50, title, c["text"], ' font-size="16" font-weight="600"')
        text(x, 68, unit, c["soft"], ' font-size="12"')
        for j, (group, values) in enumerate(zip(groups, rows)):
            y = TOP + j * GROUP
            text(x, y + 2, group, c["soft"], ' font-size="12"')
            for k, v in enumerate(values):
                w, b = max(2, v / top * (WIDTH - LABEL)), y + 10 + k * STEP
                r = min(4, w)
                out.append(f'<path d="M{x + 1} {b}h{w - r:.1f}q{r:g} 0 {r:g} {r:g}v{BAR - 2 * r:g}q0 {r:g} -{r:g} {r:g}h-{w - r:.1f}z" fill="{c["bars"][k]}"/>')
                text(round(x + w + 8, 1), b + 11.5, number(v), c["text"], ' font-size="12"' + (' font-weight="600"' if k == 0 else ""))
            out.append(f'<path d="M{x + .5} {y + 8}v{3 * STEP + 2}" stroke="{c["line"]}"/>')
    return "\n".join(out + ["</svg>\n"])


for name, panels in CHARTS.items():
    for theme, colors in THEMES.items():
        pathlib.Path(__file__).with_name(f"{name}-{theme}.svg").write_text(draw(panels, colors))
