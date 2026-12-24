# HHF Portfolio

A portfolio visualizer and profit tracker for the **HHF2026** strategy: enter
your trades, see what you hold and what you have made, compare it with the
strategy on paper and with simply holding the funds, and plan around tax.

It is one Go binary that serves a web app you can install on a phone or a
desktop (a PWA), plus an Android app that carries the same binary inside it.
Your record lives in one JSON file on your own machine.

![The home page: value, gains, holdings against target](docs/screenshots/home.jpg)

*The screenshots show invented prices and trades, not market data or a real account.*

## Quickstart

**Linux, as a service.** One command builds the tracker and installs it as a
systemd service on port 8127, which you can open from that machine, your
phone or another computer on your network:

```bash
curl -fsSL https://raw.githubusercontent.com/chinmay28/HHF/main/scripts/quickstart.sh | sudo bash
```

It ends by printing the address, such as `http://192.168.1.20:8127`. Run the
install again to upgrade: your record is copied aside first, and the previous
version is put back if the new one does not start. To uninstall, the same
command with a flag — it removes the service and the program and **keeps your
record**, printing the command that deletes that too:

```bash
curl -fsSL https://raw.githubusercontent.com/chinmay28/HHF/main/scripts/quickstart.sh | sudo bash -s -- --uninstall
```

**No password is asked for.** Anyone who can reach that port on your network
can read and change the record, which suits a home network you trust and
nothing wider. A password is optional: set, change or remove it in the app
under **Settings → Password**. If you forget it, on that machine:
`sudo rm /var/lib/hhf/hhf.auth.json && sudo systemctl restart hhf`. To keep
the tracker on that machine only, add `HOST=127.0.0.1` after `sudo`
(`… | sudo HOST=127.0.0.1 bash`); the choice is remembered on later upgrades,
so an install made that way needs `HOST=0.0.0.0` once to open it up again.

The installer needs systemd, and installs git, curl and a private copy of Go
only where they are missing. Its other settings are listed at the top of
[scripts/quickstart.sh](scripts/quickstart.sh).

**Anywhere Go runs** (macOS, Windows, Linux without systemd). With
[Go](https://go.dev/dl/) 1.25 or later:

```bash
go install github.com/chinmay28/HHF/cmd/hhf@main    # install, or upgrade
hhf serve                                           # run it; Ctrl-C stops it
rm "$(go env GOPATH)/bin/hhf"                       # uninstall
```

The record is `hhf.json` in your user configuration directory
(`~/.config/hhf/` on Linux, `~/Library/Application Support/hhf/` on macOS,
`%AppData%\hhf\` on Windows) and stays until you delete it.

**From a clone**, with nothing installed:

```bash
git clone https://github.com/chinmay28/HHF.git
cd HHF
go run ./cmd/hhf serve
```

The web app is already built and embedded in all three.

Open <http://127.0.0.1:8127>, then:

1. **Settings.** Under **Tax rates**, set your own federal and state rates;
   under **Account**, the lots a sale takes at your broker. Every tax figure
   in the app is worked out from these.
2. **Prices fetch themselves** when the app opens; **Prices → Fetch latest
   prices** does it on demand. This brings in closes for VTI, QQQ, GLD,
   TLT and BOXX, which move the two paper models on from the guide's
   snapshot, and for QQQM and GLDM, which value what you hold. They come from your Tickers server if one is
   running on the same machine, and otherwise from Yahoo. If the fetch is refused, use **Enter a session**
   or **Import observation log** on the same page.
3. **Trades → Add a transaction.** Start with a deposit, then the purchases
   you made with it (or **Import CSV**). Sales, dividends and the rest go in
   the same form; a sale can **Preview tax** before you record it.
4. **Home** now shows your value and profit, **Compare** sets them against the
   strategy and the funds, and **Strategy** says which model is selected and
   what to hold.

**Starting on any day.** The guide's example funds the account on December
22, 2026, in the middle of a month; an earlier edition planned the January 4,
2027 open. The app assumes neither. Whenever you fund the account, Home and
Strategy show the model selected and the target in force that day; record the
deposit and **Strategy → Rebalance** turns it into orders. The paper
portfolios on Compare begin on your first day. The month you fund in is month
one of the 36-month review, so an account begun in December 2026 is reviewed
at the November 2029 month-end, as the guide says. The next month-end decision
then applies to you like any other: if it keeps the model, hold and let the
positions drift; if it selects the other one, that is one net adjustment at
the next month's first open, never a repeat of the first purchase.

Come back after each trading day the rules run on — Home's alerts name the
date and what is missing — and fetch or enter that session's prices.

To make it an app, use "Install" (Chrome, Edge) or "Add to Home Screen"
(Safari). To use it from your phone, either reach the server over your
network (the installer above sets that up; see also [Run it](#run-it)), or build the Android app, which
runs the tracker on the phone itself ([Android](#android); it also needs a JDK
and the Android SDK):

```bash
cd apps/android && ./gradlew :app:assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```

Your record is one file, `hhf.json`; **Settings → Backup** downloads a copy.

## What it does

| Page | |
|---|---|
| **Home** | Value, total and unrealized gain, realized gain and income this year, time-weighted and money-weighted return, deepest fall. Two rings — what you hold now and the selected model's target — with each fund's share against its target, largest holding first. Alerts for what the strategy needs you to do or enter next. |
| **Trades** | Buys, sells, dividends (with a reinvested purchase in one step), interest, deposits, withdrawals, fees and splits. A sale can preview its tax under each lot method before you record it. CSV import and export. Open lots. |
| **Compare** | Your return against paper portfolios begun on your first day — HHF2026, the 70/30 and equal-weight versions it replaced, and each model alone — each fund bought and held, and fixed mixes, with what your own deposits would be worth in each fund. Drawdown. Monthly returns a calendar year to a page: HHF2026, your account, the strategy with QQQM and GLDM, each model alone, and VTI, the Nasdaq-100 and gold. The guide's simulated history, 2005–2026, with HHF2026 itself drawn from its published monthly returns, gold bought and held drawn from fetched prices, and the simulated target allocation at each year's end as stacked bars. Every chart zooms: buttons for the usual spans, From and To dates for any other, closer / wider / earlier / later, or drag across it with a mouse (double-click for everything). In a window the comparison lines restart at its first day, and a table gives each one's gain over it. |
| **Tax** | The year netted the way Schedule D does it: short-term, long-term and gold (collectibles, 28%), the $3,000 loss limit, carryovers, wash sales, net investment income tax and state tax. Each lot's tax if sold today against waiting for long-term treatment. A sale simulator. Losses worth harvesting. How much extra short-term gain the stock mix's historical lead can absorb. |
| **Strategy** | Which model is selected and the target to invest in (70% of its stocks in QQQM, 5% in VTI, 25% in the quarter's momentum winner, gold in GLDM). The momentum sleeve: the winner, the ranking behind it and the next ranking date. The target allocation over time as a stacked chart. Both paper models' values, the month-end record with the gap that drives selection, WeeklyRatio's gold steps and trend checks, the dates the rules run on, rebalance orders for your account with the tax each sale adds, a calculator for each model, and the 36-month review with its comparisons. |
| **Prices** | Closing prices for the five funds the models read, the two traded in place of QQQ and GLD and the three momentum candidates (and opens and dividends on the sessions that need them), by hand, by CSV, in the tracker's observation-log format, or fetched. Monthly CPI. |

![Compare: the account against the models and the funds](docs/screenshots/compare.jpg)

## Run it

```bash
go run ./cmd/hhf serve        # or: make build && ./hhf serve
```

Open <http://127.0.0.1:8127>. In Chrome, Edge or Safari, "Install" (or "Add to
Home Screen") makes it an app.

The data file is `hhf.json` in your user configuration directory
(`~/.config/hhf/` on Linux, `~/Library/Application Support/hhf/` on macOS);
`--data FILE` puts it elsewhere. Settings → Backup downloads the whole record
as one file and restores from one.

```
hhf serve [flags]
  --host ADDR           address to listen on (default 127.0.0.1)
  --port N              port to listen on (default 8127; 0 picks a free one)
  --data FILE           the data file
  --password-file FILE  fix the password to the one in FILE
  --tickers URL         a Tickers server to read prices from first
                        (default http://127.0.0.1:8797; "off" for none)
  --no-fetch            do not fetch prices at all
```

Each flag has an environment variable: `HHF_HOST`, `HHF_PORT`, `HHF_DATA`,
`HHF_PASSWORD_FILE`, `HHF_TICKERS`, `HHF_NO_FETCH`.

**On your own computer only**, the server listens on the loopback address,
answers only requests addressed to it by a loopback name, and refuses changes
sent from another site's page. **To reach it from your phone or another
computer**, give it an address to listen on:

```bash
./hhf serve --host 0.0.0.0
```

**The password is optional.** None is asked for until you set one in
**Settings → Password**, where you can also change or remove it. It is kept as
a salted key, not as the password, in `hhf.auth.json` beside the record;
deleting that file and restarting removes a forgotten one. Without a password,
anyone who can reach the port can read and change the record, so set one if
other people use your network, and put the server behind HTTPS (a reverse
proxy, or a private network such as Tailscale) before going beyond it: on
plain http a password crosses the network in the clear.

While no password is set, the server answers only when addressed by an IP
address, `localhost`, or the machine's own host name (and that name with
`.local`), so that a web page elsewhere cannot read it through a DNS name of
its own. `HHF_HOSTS=name1,name2` adds other names you use for it.

`HHF_PASSWORD` or `--password-file` fixes a password from outside instead;
Settings then cannot change it. The Android app runs its own server this way.

## Android

`apps/android` is the phone app: a thin shell around the same web client that
either runs the `hhf` server on the phone itself (your data stays on the
phone) or connects to a server you run elsewhere. See
[apps/android/README.md](apps/android/README.md) for building it.

## The strategy, and what the app runs

HHF2026 holds whichever of two rule-based models led over the last twelve
months, switching only when the lead is more than one point. Whatever share
the selected model gives to stocks is invested **70% in QQQM, 5% in VTI and
25% in the quarter's momentum winner**; gold (in **GLDM**), bonds and BOXX are
held at the model's own weights.

**The momentum sleeve ("Momentum 25").** At each quarter's final close five
funds are ranked on their total return over the last 126 sessions: SOXX, XLK,
QQQ, VTI and QUAL. The winner holds the sleeve from the next session's open
until the next quarter-end, even if every fund fell; an exact tie goes to the
first in that order. A QQQ win is bought as QQQM (95% of the stocks in QQQM,
5% in VTI) and a VTI win leaves 30% of the stocks in VTI. The sleeve changes
the stock funds only: which model is selected, the stock total, gold and the
defense are untouched. It started once, off-calendar, at the December 24,
2026 close with QUAL, from the December 23 ranking printed in the guide. If
the closes a ranking needs are not on file the app says so, keeps the last
winner, and makes the ranking on its original cutoff once they are.

**Trade QQQM and GLDM. QQQ and GLD are reference funds.** The models, their
paper accounts and every backtest are worked out in QQQ and GLD, whose
histories reach back to 2004; those two are used for backtesting and paper
signals only and never go on an order ticket. Orders, targets, holdings
and the live comparisons use QQQM and GLDM, which hold the same things at
a lower fee. The app keeps the two apart:

- Targets and rebalance orders name VTI, QQQM, SOXX, XLK, QUAL, GLDM, TLT
  and BOXX.
- The models' gold ratio is always VTI ÷ GLD. GLDM trades near a fifth of
  GLD's price, so a GLDM price there would switch every gold step on.
- QQQ or GLD already held counts as the same exposure: a change of ticker
  alone asks for no sale and no second purchase.
- GLDM is taxed as a collectible, as GLD is. A record made before this
  change gains GLDM and QQQM in its tax settings when it is next opened.
- In backtest tables an asterisk (QQQM\*, GLDM\*) marks a figure worked
  out in the reference fund.

- **CPIGuided** — a monthly stock-and-gold split set from the VTI/GLD price
  ratio, its 18-month trend and inflation; trades at the next month's first
  open, and only when its stock target moves by 10 points or more.
- **WeeklyRatio** — adds gold in five 10% steps as stocks grow expensive
  against gold, with a small bond-or-cash defense when stocks are weak; it
  reads the ratio weekly and trades on a four-week schedule.

The selection itself is made from two **paper accounts**, one per model,
that hold VTI and QQQ equally and pay 0.10% on every dollar traded. The
momentum sleeve, deposits and withdrawals never enter that comparison.

The full description is the investor guide, included as
[docs/HHF2026-Momentum25-Investor-Guide.pdf](docs/HHF2026-Momentum25-Investor-Guide.pdf)
and opened with the **Guide** button at the top of every page. The fund
review, [docs/HHF2026-2027-Fund-Review.pdf](docs/HHF2026-2027-Fund-Review.pdf),
sets out why orders use QQQM and GLDM and is opened from the monthly
returns table on Compare; it was written for the earlier 70/30 stock mix. Two companion documents are in `docs/` as
supplied: the agent manual and the single-file tracker.

**Names and editions.** The guide and this app say CPIGuided and WeeklyRatio.
The agent manual and the tracker in `docs/` were written for the earlier
edition: they call the models "Split V2" and "V4" (and the hybrid "V5"), and
they invest the stocks equally. The app takes from them only what the
Momentum 25 edition leaves unchanged — the paper accounts, their snapshot and the
observation-log format — and reads either set of names. The guide's own
tracker file is not in this repository.

The app runs both models itself. It starts from the manual's snapshot
(December 18, 2026) and replays every session since from the prices on file,
so the selected model, its target, and the paper values are always derived,
never typed in. The replay of the two paper accounts is a Go port of the
reference program in the manual, and is tested against that program session
by session.

From the day your account is funded the app also runs seven **paper
portfolios** by the guide's trading rules, for the comparisons its review
asks for: HHF2026 as invested, the legacy HHF2026 at 70/30, the original
HHF2026 with equal stock funds, each model alone with the momentum sleeve,
and CPIGuided alone at 70/30 and with equal stock funds. The Compare page
draws them; the Strategy page's review sets your account against the five
the guide names. The portfolios that hold the sleeve need SOXX, XLK and QUAL
closes for every session; where one is missing they stop there and the page
says so.

The **simulated history** on the Compare page is the guide's: its tables of
results, HHF2026's own monthly returns from 2005 (pages 35 and 36, printed
to one decimal, so the line they compound to ends within half a percent of
the published $412,189), the 70/30 portfolio it replaced from the previous
guide's returns, the month-by-month values of the original equal-weight
study, the target allocation at each year's final close (page 34), and the
returns of the same strategy with QQQM and GLDM since those funds' histories
allow it (page 37, from January 2021).

For this the models need the **five reference funds' closes** (VTI, QQQ, GLD, TLT,
BOXX; never QQQM's or GLDM's) on the sessions their rules run on — each week's last session, each
month's first and last, and distribution ex-dates — plus **opens** for VTI,
QQQ and GLD on a month's first session, **dividends** on ex-dates, and the
monthly **CPI-U** level. The momentum ranking needs, for each of its five
funds, the **127 session closes** up to the quarter's end and any dividends
between them (the first fetch reaches back about six months for them). The
Prices page says exactly which session is needed next. If a required session is missing the models stop there and say so; they
never guess.

![Strategy: month-end decisions and WeeklyRatio's reading](docs/screenshots/strategy.jpg)

## Getting data in

- **Trades**: the form, or a CSV with a header row. Columns, in any order:
  `date, kind, symbol, shares, price, amount, fee, method, qualified, note`
  (`kind` is buy, sell, dividend, interest, deposit, withdrawal, fee or
  split; `type`, `ticker`, `quantity` and similar headings are understood).
- **Prices and CPI fetch themselves.** When the app opens, and every half
  hour while it stays open and in view, it brings prices and CPI up to date
  and says so at the foot of the page. An automatic fetch takes only
  sessions whose close is final (4 pm in New York, 1 pm on an early close,
  plus 20 minutes), so a price in passing is never recorded as a close, and
  it asks nothing when those closes are already on file. **Fetch latest
  prices** on the Prices page does the same on demand, through today.
- **CPI** comes from the Bureau of Labor Statistics' public API (series
  CUUR0000SA0: CPI-U, all items, not seasonally adjusted). It is asked for
  only while last month's level is missing, a few times a day at most, and
  it fills gaps without replacing a level already on file.
- **Prices**: a fetch asks two sources in turn, for the five
  funds and any extra comparison funds, and says which one answered:
  1. A [Tickers](https://github.com/chinmay28/tickers) server, if one is
     running — by default on the same machine at port 8797; `--tickers URL`
     or `HHF_TICKERS` names another, and `off` skips it. Daily opens and
     closes come from its archive (`GET /api/archive/symbols/{symbol}/bars`),
     and distributions from its read-only SQL tool (`query_sql` at `/mcp`,
     over the archive's `dividends` table). A fund is taken from Tickers only
     if both answer and it has something for the dates asked.
  2. Yahoo Finance's public chart endpoint, for anything Tickers is not
     there for or does not have. It is an unofficial source that can change
     or refuse without notice.

  When neither answers, enter the session by hand or import a CSV (`date,
  close` and optionally `symbol, open, dividend`). Start the server with
  `--no-fetch` to never call out. Whatever the source, verify the closes and
  distributions that decide a trade against the fund's own page.
- **The tracker's observation log** (`date, VTI_close, … , CPI_year_ago`)
  imports and exports unchanged, so the app and the tracker can be kept in
  step.

## What to keep in mind

- **Tax figures are estimates** at the marginal rates you set in Settings.
  They do not work out brackets, the alternative minimum tax, or anything
  about the rest of your return. Your broker's Form 1099-B is the record.
- **Paper results are not real results.** The models pay a modeled 0.10% on
  each trade and no tax.
- **Splits**: record a split of a fund you hold as a Split transaction. The
  models do not adjust prices for splits; if one of the funds they read splits,
  the replay stops at the jump rather than misread it.
- Nothing here is investment or tax advice.

## How it is built

Go with no third-party dependencies; React for the web client.

```
cmd/hhf             the command: flags, the listener, shutdown
internal/day        calendar dates
internal/dec        fixed-point decimals for money and shares
internal/market     the NYSE calendar, by rule: sessions, week and month closes
internal/ledger     transactions → cash, tax lots, realized sales, wash sales
internal/tax        a year's tax, lot planning, sale simulation, switching budget
internal/prices     the price book, CSV, the sources prices are fetched from
internal/cpi        the monthly CPI, from the Bureau of Labor Statistics
internal/auth       the optional password
internal/strategy   the two models' rules, the rule calendar, rebalancing
internal/paper      the paper models: snapshot, session-by-session replay,
                    the tracker's CSV, the guide's simulated history
internal/perf       time-weighted and money-weighted return, drawdown,
                    comparisons
internal/store      the JSON data file: atomic writes, one writer
internal/app        the views the pages show, and every change to the record
internal/server     the HTTP API, sessions, static files
internal/hostenv    what the server needs told on Android (DNS)
internal/web        the built web client, embedded
web/                the web client's source
apps/android        the Android app
docs/               the guide, the agent manual, the tracker
```

```bash
make test           # Go tests and the web client's unit tests
make check          # vet, tests and a gofmt check, as CI runs them
make build          # rebuild the web client and the binary
cd web && npm run dev   # the web client with live reload, against `hhf serve`
```

`internal/web/dist` is committed, so `go build` works without Node; rebuild
it with `make build-web` after changing anything under `web/`.
