"""Writes a synthetic 2027 observation log and the reference program's
answer for it, which paper_test.go holds the Go replay to.

    python3 gen.py ../../../docs/HHF2026-Agent-Manual.md

The prices are invented (a seeded random walk steered so that gold steps
switch on and off, stocks go weak, CPIGuided adopts new targets and the
monthly selection changes hands). Nothing here is market data.
"""
import json, math, random, sys
from pathlib import Path
here = Path(__file__).parent
sys.path.insert(0, str(here))
import hhf_replay as ref

manual = sys.argv[1]
s = ref.seed(manual)
cal = ref.schedule(s)
DRIFT_A = {  # month -> daily drift for VTI, QQQ, GLD
    '2026-12': (0.0, 0.0, 0.0), '2027-01': (0.004, 0.005, -0.004), '2027-02': (0.004, 0.004, -0.005),
    '2027-03': (0.003, 0.004, -0.003), '2027-04': (-0.006, -0.008, 0.004), '2027-05': (-0.006, -0.007, 0.006),
    '2027-06': (-0.004, -0.005, 0.005), '2027-07': (0.001, 0.001, 0.004), '2027-08': (0.005, 0.006, -0.002),
    '2027-09': (0.004, 0.005, -0.004), '2027-10': (0.002, 0.002, 0.0), '2027-11': (-0.002, -0.003, 0.003),
    '2027-12': (0.003, 0.004, -0.002),
}
DRIFT_B = {  # gold surges while stocks sag, then the reverse
    '2026-12': (0.0, 0.0, 0.0), '2027-01': (-0.004, -0.005, 0.007), '2027-02': (-0.004, -0.005, 0.007),
    '2027-03': (-0.002, -0.002, 0.005), '2027-04': (0.0, 0.0, 0.003), '2027-05': (0.001, 0.001, 0.002),
    '2027-06': (0.004, 0.005, -0.005), '2027-07': (0.006, 0.007, -0.007), '2027-08': (0.006, 0.008, -0.007),
    '2027-09': (0.006, 0.008, -0.006), '2027-10': (0.005, 0.006, -0.004), '2027-11': (0.004, 0.005, -0.003),
    '2027-12': (0.003, 0.004, -0.002),
}


def run(name, drift, seed_no):
    rng = random.Random(seed_no)
    px = list(s['closes'])
    cpi = dict(s['cpi'])
    level = cpi['2026-11']
    rows = []
    for d, c in cal.items():
        if d > '2027-12-31':
            break
        ym = d[:7]
        mu = drift[ym] + (0.0002 if ym > '2027-03' and ym < '2027-08' else -0.0003, 0.00015)
        prev = px[:]
        px = [round(p * math.exp(m + rng.gauss(0, sd)), 2 if i < 4 else 3)
              for i, (p, m, sd) in enumerate(zip(px, mu, (0.009, 0.012, 0.010, 0.007, 0.0003)))]
        div = [0.0] * 5
        month, dom = int(d[5:7]), int(d[8:10])
        if month in (3, 6, 9, 12) and 20 <= dom <= 23 and not any(r[0][:7] == ym and (r[6] or r[7]) for r in rows):
            div[0], div[1] = 1.1246, 1.1812
        if c['f']:
            div[3] = 0.29
        opens = ['', '', '']
        if c['f']:
            opens = [round(a * math.exp(rng.gauss(0, 0.004)), 2) for a in prev[:3]]
        now = old = ''
        if c['m']:
            y, m = int(ym[:4]), int(ym[5:7])
            k = f'{y if m > 1 else y - 1:04d}-{m - 1 if m > 1 else 12:02d}'
            if k not in cpi:
                # Inflation that falls through the spring and climbs again.
                step = {'2026-12': 0.001, '2027-01': -0.003, '2027-02': -0.004, '2027-03': -0.004, '2027-04': -0.003,
                        '2027-05': 0.004, '2027-06': 0.006, '2027-07': 0.006, '2027-08': 0.005, '2027-09': 0.004,
                        '2027-10': 0.003, '2027-11': 0.002}[k]
                level = round(level * (1 + step), 3)
                cpi[k] = level
            ago = f'{int(k[:4]) - 1:04d}-{k[5:]}'
            now, old = cpi[k], cpi[ago]
        rows.append([d] + px + div + opens + [now, old])

    (here / ('observations-' + name + '.csv')).write_text(
        ','.join(ref.HEADER) + '\n' + ''.join(','.join(str(x) for x in r) + '\n' for r in rows))
    out = ref.replay(manual, str(here / ('observations-' + name + '.csv')), '2027-12-31')
    (here / ('reference-' + name + '.json')).write_text(json.dumps(out, indent=1) + '\n')
    ev = [e for e in out['events'] if e['event'] == 'MONTH_END']
    print('month-ends', [(e['session'], e['action'], e['model'], round(e['gap_pp'], 3), round(e['v2_candidate'], 4), e['v2_change']) for e in ev])
    print('cycles', [(e['session'], e['changed'], e['target']) for e in out['events'] if e['event'] == 'V4_CLOSE'])
    print(out['paper_values'], out['flags'])


run('a', DRIFT_A, 2027)
run('b', DRIFT_B, 1906)
