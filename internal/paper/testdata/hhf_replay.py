"""HHF2026 | offline model replay, 2026-12-18 to 2027-12-31."""
import csv, json, math, re, sys
from datetime import date, timedelta
from pathlib import Path
from statistics import fmean

K = ['VTI', 'QQQ', 'GLD', 'TLT', 'BOXX']
HEADER = (['date'] + [k + '_close' for k in K] + [k + '_dividend' for k in K]
          + [k + '_open' for k in K[:3]] + ['CPI_latest', 'CPI_year_ago'])
A, B = 'Split V2', 'V4'
ENTER = [1.150, 1.175, 1.200, 1.225, 1.250]
EXIT = [1.050, 1.075, 1.100, 1.125, 1.150]

def require(ok, msg):
    if not ok:
        raise ValueError(msg)

def model(gap_pp, previous):
    # Tolerances only absorb binary representation error at equality.
    if gap_pp > 1 + 1e-10:
        return A
    if gap_pp < -1 - 1e-10:
        return B
    return previous

def rebalance(marked, target):
    total = sum(marked)
    cost = .001 * sum(abs(v - total*w) for v, w in zip(marked, target))
    return [(total-cost)*w for w in target]

def weekly(r, flags, weak, bond):
    flags = [True if r >= hi else False if r <= lo else old
             for old, hi, lo in zip(flags, ENTER, EXIT)]
    defense = .05 if weak else 0
    gold = max(.10*sum(flags), defense)
    half = (1-gold-defense)/2
    return flags, [half, half, gold, defense if bond else 0, 0 if bond else defense]

def monthly(r, avg, inflation, previous):
    raw = .70 - math.log(r) + (.25 if r > avg else -.25) + .20*(3-inflation)
    stock = max(.50, min(1, raw))
    change = abs(stock - 2*previous[0]) >= .10-1e-10
    return stock, change, [stock/2, stock/2, 1-stock, 0, 0] if change else previous

def different(w, t):
    return any(abs(x-y) >= 1e-10 for x, y in zip(w, t))

def seed(path):
    text = Path(path).read_text(encoding='utf-8')
    data = re.search(r'<!-- HHF2026_SEED -->\s*`{3}json\s*(.*?)\s*`{3}', text, re.S)
    require(data, 'Missing embedded starting state')
    return json.loads(data.group(1))

def schedule(s):
    # The following session after the final day resolves its week and month.
    dt = date.fromisoformat(s['date'])
    end = date.fromisoformat(s['calendar_next'])
    days = []
    while dt <= end:
        if dt.weekday() < 5 and str(dt) not in s['closed_weekdays']:
            days.append(dt)
        dt += timedelta(days=1)
    out = {}
    for p, d, n in zip(days, days[1:], days[2:]):
        f = d.month != p.month
        w = d.isocalendar()[:2] != n.isocalendar()[:2]
        m = d.month != n.month
        fri = d + timedelta(days=4-d.weekday())
        v = w and (fri - date(2017, 1, 6)).days % 28 == 0
        out[str(d)] = dict(f=f, w=w, m=m, v=v, next=str(n),
                           due=f or w or m or str(d) in s['known_ex_dates'])
    return out

def compare(vals):
    old, new = vals[-13], vals[-1]
    a, b = new[1]/old[1]-1, new[2]/old[2]-1
    return dict(month=new[0], r2=a, r4=b, gap_pp=100*(a-b))

def replay(manual, observations, through):
    s = seed(manual)
    cal = schedule(s)
    require(through == s['date'] or through in cal, 'Use a covered completed trading session')
    with open(observations, encoding='utf-8-sig', newline='') as f:
        reader = csv.DictReader(f)
        require(reader.fieldnames == HEADER, 'Wrong CSV header or order')
        rows = list(reader)
    dates = [x['date'] for x in rows]
    require(dates == sorted(set(dates)), 'Duplicates or out-of-order dates')
    require(all(d in cal and d <= through for d in dates), 'Future or invalid session')
    required = {d for d, c in cal.items() if d <= through and c['due']}
    require(required <= set(dates), 'Missing checkpoints '+str(sorted(required-set(dates))))
    previous, a, b = s['closes'], s['v2'], s['v4']
    t2, t4, weekly_target = s['adopted2'], s['adopted4'], s['w4']
    weeks, flags, tlt = s['weeks'], s['flags'], s['tlt']
    ratios, vals = s['ratios'], s['vals']
    active = chosen = s['active']
    open2 = False
    events, marks, decision = [], [], None
    last_week = s['date']
    for row in rows:
        d = row['date']
        c = cal[d]
        require(None not in row and None not in row.values(), d+' malformed row')
        def numbers(keys):
            y = [float(row[k]) for k in keys]
            require(all(math.isfinite(x) for x in y), d+' nonfinite value')
            return y
        close = numbers(HEADER[1:6])
        div = numbers(HEADER[6:11])
        require(all(.50 < x/p < 1.80 and 0 <= v < .50*x
                    for x,p,v in zip(close, previous, div)), d+' check prices and cash')
        if c['f']:
            active = chosen
        gross = [(x+v)/p for x,p,v in zip(close, previous, div)]
        if c['f'] and open2:
            op = numbers(HEADER[11:14])
            require(all(.50 < x/p < 1.80 for x,p in zip(op,previous)), d+' check opens')
            g = [(x+v)/p for x,p,v in zip(op,previous,div)] + [1,1]
            a = rebalance([u*z for u,z in zip(a,g)], t2)
            a = [u*x/z for u,x,z in zip(a,gross,g)]
            open2 = False
        else:
            a = [u*x for u,x in zip(a,gross)]
        b = [u*x for u,x in zip(b,gross)]
        tlt *= gross[3]
        if c['v']:
            change = different(t4, weekly_target)
            if change:
                t4 = weekly_target[:]
                b = rebalance(b, t4)
            events.append(dict(session=d, event='V4_CLOSE', signal=last_week,
                changed=change, model=active, target=t4,
                applies_to_strategy=change and active==B and d>='2027-01-04'))
        r = close[0]/close[2]
        if c['w']:
            last_week = d
            weeks = (weeks + [[close[0], tlt]])[-40:]
            vma, bma = [fmean(col) for col in zip(*weeks)]
            flags, weekly_target = weekly(r, flags, close[0] < vma, tlt >= bma)
        if c['m']:
            ratios = (ratios + [r])[-18:]
            now, year = numbers(HEADER[-2:])
            require(100 <= now < 10000 and 100 <= year < 10000 and
                    .65 <= now/year <= 1.5, d+' check CPI levels')
            inflation = 100*(now/year-1)
            stock, open2, t2 = monthly(r, fmean(ratios), inflation, t2)
            vals.append([d[:7],sum(a),sum(b)])
            ret = compare(vals)
            chosen = model(ret['gap_pp'], active)
            action = ('INITIAL_ALLOCATION' if d=='2026-12-31' else
                      'SWITCH' if chosen!=active else
                      'REBALANCE_V2' if chosen==A and open2 else 'HOLD')
            decision = dict(session=d, event='MONTH_END', effective_open=c['next'],
                action=action, previous=active, model=chosen, target=t2 if chosen==A else t4,
                v2_candidate=stock, v2_change=open2, R=r, M=fmean(ratios),
                inflation_pp=inflation, **ret)
            events.append(decision)
        previous = close
        for wt in (t2,t4,weekly_target):
            require(abs(sum(wt)-1)<1e-9 and min(wt)>=-1e-12 and
                    wt[0]==wt[1] and wt[3]*wt[4]==0, 'Bad target')
        marks.append([d,sum(a),sum(b)])
    pending = decision if decision and decision['effective_open'] > through else None
    next_v = next((d for d,c in cal.items() if d>through and c['v']), None)
    next_w = next((d for d,c in cal.items() if d>through and c['w']), None)
    close_review = None
    if next_v and next_w == next_v:
        # A month-end still ahead of this close may change the selected model.
        unknown = any(through < d < next_v and c['m'] for d,c in cal.items())
        on_date = None if unknown else chosen
        change = different(weekly_target,t4)
        upcoming = ('PAPER_ONLY' if next_v < '2027-01-04' else
                    'PENDING_SELECTION' if unknown else 'PAPER_ONLY' if on_date!=B
                    else 'REBALANCE_V4' if change else 'HOLD')
        close_review = dict(session=next_v,signal=last_week,model=on_date,
            action=upcoming,change=change,target=weekly_target)
    return dict(through=through, last_mark=dates[-1] if dates else s['date'],
        scope='SIMULATION_ONLY', order=K, active_at_close=active, selected_next=chosen,
        comparison=compare(vals), investor_setup='CASH' if through<'2026-12-31'
        else 'INITIAL_TARGET_READY' if through<'2027-01-04' else 'CHECK_ACTUAL_LEDGER',
        pending_open=pending, next_eligible_close=next_v, ready_close=close_review,
        next_required=next((d for d,c in cal.items() if d>through and c['due']),None),
        paper_values=[sum(a),sum(b)], adopted2=t2, adopted4=t4, open2=open2,
        flags=flags, last_week=last_week, weekly_target=weekly_target,
        sma40=[fmean(col) for col in zip(*weeks)], marks=marks, events=events)

if __name__ == '__main__':
    try:
        result = replay(*sys.argv[1:])
        print(json.dumps(result, indent=2, allow_nan=False))
    except (OSError, KeyError, IndexError, TypeError, ValueError) as error:
        print(json.dumps(dict(status='DATA_REQUIRED',reason=str(error))))
        sys.exit(2)
