# Hegday Hedge Fund 2026 (HHF2026) | Agent operating manual

**Purpose** — Determine the model allocation, explain the next decision and prepare a reviewable recommendation for a first investment in January 2027. The owner starts with cash and zero shares allocated to this strategy. The dollar budget is unspecified. Money invested elsewhere is outside its scope.

**Edition** — December 21, 2026. U.S. instruments and USD. The embedded model history is complete through the December 18, 2026 regular close. The included calendar covers the remaining December sessions and 2027. Use the strategy rules with observations verified through the requested date. Never present the starting snapshot as a current quote or a confirmed position.

## 1. Understand the two strategies first

The **monthly stock allocation** method uses inflation and the price of U.S. stocks relative to gold to set a target of 50% to 100% in stocks. The remainder goes to gold. The method retains its prior target until the formula moves at least ten percentage points away from it.

The **weekly gold and trend** method checks the stock-to-gold price ratio at the end of each trading week. Five thresholds move the allocation into or out of gold in steps. Weak stocks trigger an additional 5% defensive position. It can rebalance every fourth week using the previous completed week’s signal.

Both methods split their stock allocation equally between a broad U.S. stock fund and a Nasdaq-100 fund when setting a target. A third rule compares the two simulated portfolios over the last twelve months and chooses one to follow.

| Name used below | Meaning |
| --- | --- |
| Split V2, abbreviated V2 | Monthly stock allocation with the equal stock split. An older all-VTI equity version is excluded. |
| V4 | Weekly gold and trend method with a four-week trading schedule. |
| HHF2026, also called V5 | The overall strategy. At a month-end it changes models only when the other model leads by more than one percentage point. |

The names identify rule sets. HHF2026 has no traded ticker. An investor buys the selected holdings. There is no initial allocation to both strategies and no requirement to buy the historical portfolio. All historical results are simulations.

## 2. What an agent should do on every run

1. Identify the request time, the latest **completed** U.S. regular session, any impending open or eligible close, and the last validated observation. Use America/New_York for exchange dates and America/Los_Angeles for investor times. Convert with timezone-aware dates.
2. Read the saved observation log and the snapshot below. Check whether a later verified state, a confirmed investment or a correction exists. Reconstruct missing market data from reliable sources. Preserve original source links, data timestamps and retrieval times.
3. Run the two paper models independently. Recalculate the monthly selection, any scheduled close event, and any order due at a future open. A changed forecast between trading dates does not by itself authorize a new model trade.
4. Separate the **model’s decision** from the **investor’s possible action**. Identify the effective date, the account facts that are known and any missing inputs. Verify that a past decision has not already been executed. Never infer a fill from the date, an alert or a model trade.
5. If the inputs are sufficient, report the model, weights and reason. Give dollar or share amounts only when the necessary capital, prices and account data are available or when a clearly marked illustration is requested. Preserve the audit record.
6. This manual covers analysis and recommendations. It grants no authority to submit orders, move funds, change scheduled tasks or communicate with a broker. Keep confidential holdings and tax information out of public data queries.

### Keep three records separate

| Record | Initial condition | How it changes |
| --- | --- | --- |
| Monthly paper model | Embedded simulated dollar values and adopted target | Market returns and that model’s own costs and trades |
| Weekly paper model | Embedded simulated values, adopted target, weekly signal and flags | Market returns and its own scheduled trades and costs |
| Investor ledger | For launch planning, 100% of the strategy budget in cash and zero shares | Only confirmed deposits, withdrawals, distributions, charges and actual fills |

Paper values are index units. A value of 107 does not imply $107 in a brokerage account. An adopted target is the last allocation the rules accepted. Actual weights can drift with prices. A weekly signal can exist for weeks before an eligible trading date.

After funding, also maintain the separate performance benchmark in section 13. Keep calculating the unselected simulation. Never copy the winner’s returns into both histories, add contributions to the paper models, restart the two histories at funding, or calculate the selection from the investor’s personal profit.

## 3. Obtain and validate inputs

All vectors use **VTI, QQQ, GLD, TLT, BOXX** in that order. Use decimal weights internally, so 0.45 means 45%. A percentage point is abbreviated pp.

| Instrument | Role | Input required |
| --- | --- | --- |
| VTI | Broad U.S. stocks, half the equity target | Price for the ratio and the 40-week stock average, plus total investment return |
| QQQ | Nasdaq-100, the other half of equities | Total investment return only |
| GLD | Gold | Price for the ratio and total investment return |
| TLT | Long-dated U.S. Treasury bonds | Reinvested total-return index for the trend and investment return |
| BOXX | Short-term box-spread ETF | Investment return for the alternative defensive position |

Use official U.S. regular-session closes and any required opening prices. Use the same venue, adjustment method and share basis through the series. Record the provider, symbol, trading date, price type, distribution and any split. Avoid indicative, after-hours or stale prices. Use fresh quotes separately for share sizing.

- **Signal prices.** VTI and GLD use prices adjusted for splits only. Never use dividend-adjusted prices for the ratio or the VTI trend. Keep the share units used on December 21, 2026 fixed. After a two-for-one split, multiply subsequent raw prices and per-share cash by two for model calculations. Accumulate multiple split factors. Avoid double adjustment. Size actual shares using current tradable units.
- **Returns.** With raw prices, record cash per share on the U.S. ex-dividend date, including relevant capital gain distributions. Verify zeroes. Never count a distribution in both adjusted returns and separate cash. Pay dates and actual cash availability belong in the brokerage ledger. Verify unusual corporate actions before proceeding.
- **Inflation.** Use non-seasonally-adjusted, all-items CPI-U for the U.S. city average, series CPIAUCNS. Use the latest index pair published by the decision cutoff, exactly twelve months apart. Record the reference months and release timestamp. If a published index is genuinely missing, carry the last valid published annual comparison and disclose it. A failed lookup alone is a data problem. Never substitute a rounded news headline, a forecast or a later release.
- **Checkpoints.** Record the first session of every month, the final session of every week and month, and every ex-date of any of the five instruments. A date with several roles needs one row. Daily recording is also valid. An omitted day must have no cash event or required observation. The supplied calendar cannot discover future distributions or unscheduled closures.
- **Open data.** A pending V2 trade requires the VTI, QQQ and GLD opening prices for that first session, even if V4 is selected. The recommendation at the previous close can specify weights before those opening prices are known. The opening prices are needed to account for the trade afterward. A new investor’s actual fills go in the separate ledger.

### Observation log

Use this exact CSV schema, also exported by the companion tracker. The second line is a historical test row. Confirm it against the data source before using it as a live input. Add it once. An empty cell is allowed only for an unneeded opening price or CPI input.

```csv
date,VTI_close,QQQ_close,GLD_close,TLT_close,BOXX_close,VTI_dividend,QQQ_dividend,GLD_dividend,TLT_dividend,BOXX_dividend,VTI_open,QQQ_open,GLD_open,CPI_latest,CPI_year_ago
2026-12-21,361.91,677.99,331.29,79.98,119.505,0,1.1812,0,0,0,,,,,
```

Keep zeroes explicit in every dividend column. Give the CPI **levels** at each month-end. Use ISO dates, ascending order, one row per session, ordinary decimal numbers and no thousands separators. Use an accompanying source log for provenance, exceptional release months, revisions and split factors. A date already in the file must be reconciled, never applied twice.

## 4. Update the two simulations

The starting JSON contains per-instrument **values**, not shares or percentages. Mark each holding using its gross return factor. For each asset i, let P be the previous recorded close, O the opening price if needed, C the new close and D the ex-date cash per share. All must share the same split basis.

| Interval | Gross factor |
| --- | --- |
| From previous mark through close | (C + D) / P |
| From previous mark to a required model open | (O + D) / P |
| After that open trade through the close | (C + D) / (O + D) |

For a V2 open trade, mark old holdings through the open, apply the cost and rebalance, then apply the second factor to the new values. This reproduces the tracker’s return convention. For V4, mark through the close before any eligible close trade. Compound the TLT total-return index at every mark even when neither model owns TLT.

For any paper rebalance, use pre-trade values `v[i]`, total `N = sum(v)` and a target vector `w`. Calculate the following quantities.

```text
gross_traded = sum(abs(v[i] - N * w[i]) for i in assets)
model_cost   = 0.001 * gross_traded
new_value[i] = (N - model_cost) * w[i]
one_way_turnover = gross_traded / (2 * N)
```

Charge 0.10% per dollar purchased and per dollar sold. Charge no trading cost on a hold. Sum net changes by instrument when two instructions affect the same portfolio at the same instant. Each independent simulation pays its own costs. A separate hybrid performance series pays the costs of its own trades only. The historical test waived initial setup. A real first purchase can incur costs.

### Process events in chronological order

1. **Before the open.** Read the decision made at the last completed month-end. If it is due today, make the selected model effective at the open. Use the latest adopted target for an initial allocation or switch. Combine a switch into V2 with a V2 target change at that same open.
2. **At the open.** Process any V2 paper rebalance scheduled by the prior month-end, including when V2 is unselected. Reconcile real orders only from confirmed evidence.
3. **At the close.** Mark both paper portfolios, including distributions and any open-to-close returns. If this is an eligible V4 close, use the signal preserved from the previous completed week. Apply any V4 model cost before comparing month-end returns.
4. **After the close.** At the end of a trading week, update the weekly signal. At a month-end, calculate V2’s new candidate, save any pending V2 open trade, record both net model values and compute the selector. The new V2 target has no effect on the month just measured.
5. **Save.** Record the inputs, calculations, adopted targets, changes, effective times, outstanding orders and next checkpoint. A pending open decision expires as an instruction for that specific open. Never describe a missed open or close as still available.

## 5. Monthly stock allocation rules

At each final regular trading close of the month, compute the following using full precision.

```text
R = VTI close / GLD close
M = arithmetic mean of the most recent 18 month-end R values, including this month
C = 100 * (latest CPI-U / CPI-U twelve months earlier - 1)
trend = +0.25 if R > M, otherwise -0.25
raw = 0.70 - natural_log(R) + trend + 0.20 * (3 - C)
candidate = min(1.00, max(0.50, raw))
old = previous adopted VTI weight + previous adopted QQQ weight
```

C is in percentage points. For 3.7% inflation use 3.7. At exact equality between R and M use the negative trend adjustment. If `abs(candidate - old) >= 0.10`, adopt the candidate and schedule the paper trade for next month’s first session open. Otherwise retain the last adopted stock target. A ten-point change qualifies. Measure against the last adopted target, never the prior rejected calculation or a drifted stock weight.

For adopted stock weight S, the target is `[S/2, S/2, 1-S, 0, 0]`. When V2 is selected and unchanged, do nothing unless this is a first purchase or a switch into V2.

**Check from November 30, 2026.** R was 1.0870992, M was 0.9192783 and the last available inflation comparison was 3.7376847%. The candidate was about 71.8950% stocks. That differs by only 4.0088 pp from the adopted 75.9038345%, so the older target survived.

## 6. Weekly gold and trend rules

At the last regular session of each trading week, update the five persistent on/off flags from the same VTI/GLD closing ratio. Each flag has separate entry and exit levels. Keep its previous state when the ratio is strictly between the two values.

| Flag | Turn on at or above | Turn off at or below |
| --- | ---: | ---: |
| 1 | 1.150 | 1.050 |
| 2 | 1.175 | 1.075 |
| 3 | 1.200 | 1.100 |
| 4 | 1.225 | 1.125 |
| 5 | 1.250 | 1.150 |

Update all flags independently each week, including when V2 is selected. A large move can toggle multiple flags. A ratio by itself may be insufficient to recover the prior state.

Use arithmetic averages over the latest 40 weekly observations including the current one. For TLT use the continuous reinvested total-return index, rebased to 100 at the starting snapshot.

```text
weak = VTI close < mean(last 40 weekly VTI closes)
bond_qualifies = TLT index >= mean(last 40 weekly TLT index values)
defense = 0.05 if weak else 0
gold = max(0.10 * count(active_flags), defense)
half = (1 - gold - defense) / 2
TLT weight = defense if bond_qualifies else 0
BOXX weight = defense - TLT weight
weekly_signal = [half, half, gold, TLT weight, BOXX weight]
```

At equality VTI is strong and TLT qualifies. Zero active flags plus weak stocks means 5% gold **and** 5% defense. With five active flags and weak stocks, gold is 50%, defense is 5% and each stock fund is 22.5%.

**When it becomes tradable.** Label every trading week with its calendar Friday F. An eligible week satisfies `(F - 2017-01-06) in calendar days modulo 28 = 0`. Use the last actual session of that week, even if Friday is a holiday. Compare the **previous completed week’s** full signal with the prior adopted V4 target. If any component changed, adopt the entire vector and rebalance the paper portfolio at that close. If unchanged, let prices drift. A fresh weekly signal never supplies an order at that same close.

**Check from December 18, 2026.** VTI was 359.80 against a 363.3015 average. GLD was 333.99, so R was 1.0772778. All five flags were off. TLT stood at 100 against 101.3345156. The next eligible December 24 target remained `[0.45, 0.45, 0.05, 0, 0.05]`. This is a paper check. No December purchase is part of the launch.

## 7. Decide which strategy to follow

Use net returns including distributions and modeled costs. For month t use the stored month-end values from t and t minus 12, requiring 13 distinct consecutive month-end observations. Do not average the monthly returns.

```text
r2 = value2[t] / value2[t-12] - 1
r4 = value4[t] / value4[t-12] - 1
gap_pp = 100 * (r2 - r4)
```

| Unrounded gap in pp | Selection for the next first-session open |
| --- | --- |
| Greater than +1.00 | Split V2 |
| From −1.00 through +1.00 inclusive | Retain the previously selected model |
| Less than −1.00 | V4 |

Switching depends on the difference in **returns**, not the ratio of end balances. Round only for display. Preserve the previous selection when exactly on a boundary. Where inputs or floating point error could change a boundary call, verify the full source precision and use higher-precision arithmetic before recommending a trade.

For a new investment, use the selected model’s latest **adopted** target, even if that model had no scheduled rebalance. Use the same convention on a later switch. Do not use drifted simulation weights or an unadopted weekly forecast. On an ordinary hold, leave the real positions alone.

**November check.** Each simulation is normalized to 100 at November 2025 month-end. A year later, V2 was 105.9796647166 and V4 was 107.5394930159. The gap was −1.5598282992 pp, selecting V4 for December on paper. The December 31 comparison instead divides by the two different December 2025 values, 100.9936455770 and 99.6469773696. The first January target is still pending at publication.

## 8. Translate the decision into a recommendation

Start with the first applicable condition. Evaluate any distinct open and close events separately, even if both fall on one day.

| Condition | Status | What to recommend |
| --- | --- | --- |
| Required data are missing, stale, inconsistent or outside the verified calendar | `DATA_REQUIRED` | Withhold the affected recommendation. State the missing fields, dates and resolution. Preserve the last verified state. |
| Before completion of the December 31, 2026 close | `WAIT_FOR_LAUNCH` | Remain in cash for this strategy. Update the simulations. |
| First complete launch signal for the January 4 open | `INITIAL_ALLOCATION` | Give the selected full target. Assume zero starting shares. There are no sale instructions. |
| Later monthly choice differs from the prior choice | `SWITCH` | At the next open, reset to the incoming model’s adopted target and combine same-open changes. |
| Monthly choice stays V2 and its target changes | `REBALANCE_V2` | At the next open, reset to the adopted V2 target. |
| V4 is selected at an eligible close and its previous-week signal differs from the adopted target | `REBALANCE_V4` | At that close, reset to the previously known full vector. |
| A trade belongs only to the unselected model | `PAPER_ONLY` | Update the simulation. This event alone produces no investor order. |
| No new target or switch applies to a funded portfolio | `HOLD` | Permit drift. Give the next review and what could trigger a trade. |
| The model target is known but funding, previous fills or account facts are unclear | `ACCOUNT_REQUIRED` | Report the model’s decision separately. Withhold account-specific changes until reconciled. |

A verified model forecast can be reported before an event. Distinguish it from a completed decision. A known future V4 target is conditional if a month-end can still change which strategy is selected. If a later entrant missed January 4, do not fabricate a fill or recommend a retroactive transaction. Establish whether they actually invested and what new start date they intend. For a fresh entry on an agreed date, use the latest target effective at that time, disclose the changed start assumption and keep the two historical simulations intact.

### Calculate dollar amounts and possible shares

- **First purchase.** Available amount equals the cash committed to this strategy less costs and any cash kept aside. Multiply by each weight. If the amount is unknown, provide percentages only. Skip zero targets. Include a short reminder about execution risk and the risk of loss.
- **After funding.** Obtain actual shares, settled cash, open orders, any restrictions, planned deposits or withdrawals and current tradable prices. Value the portfolio allocated to this strategy only. For a scheduled action, subtract the current position value from each target dollar amount. Net same-instrument changes, avoid duplicating working orders, and state any assumptions on costs and tax lots.
- **Shares.** Divide the desired dollar change by a fresh execution estimate. Identify fractional-share and auction restrictions, bid/ask uncertainty and residual cash. Do not exceed available funds, open a short position, assume a fill or borrow to eliminate rounding. A limit price can leave a trade unfilled. Reconcile partial fills before recalculating the remaining orders.
- **Limits.** The base rules have no leverage, derivatives overlay, discretionary stops or two-model blend. BOXX can hold options inside the ETF. If a fund is unavailable or a constraint conflicts with the strategy, describe the issue. A substitute, extra signal or tax-based override requires a separately labeled analysis.
- **Monitoring.** Record actual net performance separately, adjusting for external flows. Compare with the two simulations, an annually reset equal blend, VTI and QQQ. Review overlap, turnover, costs, tax consequences and tracking differences. No automatic tax-lot or personal suitability decision follows from the model.

### Illustrative buy list

Suppose a verified launch signal selects the weekly method at the December 24 paper target and the investor has $10,000 after costs. These numbers illustrate the calculation only.

| Symbol | Target | Initial dollars | Starting shares | Proposed purchase |
| --- | ---: | ---: | ---: | ---: |
| VTI | 45% | $4,500 | 0 | $4,500 |
| QQQ | 45% | $4,500 | 0 | $4,500 |
| GLD | 5% | $500 | 0 | $500 |
| TLT | 0% | $0 | 0 | Skip |
| BOXX | 5% | $500 | 0 | $500 |

If the monthly method is selected at its prior 75.9038345% equity target, the same budget instead gives $3,795.19 VTI, $3,795.19 QQQ and $2,409.62 GLD. Recompute from full precision if that December target changes. Never buy both examples.

## 9. Launch and review calendar

Dates below are scheduled sessions. Verify any exchange changes. Most U.S. regular sessions open at 9:30 am Eastern and close at 4 pm Eastern, or 6:30 am and 1 pm Pacific. The marked short sessions close at 1 pm Eastern, 10 am Pacific. Confirm the broker’s earlier submission cutoffs independently.

1. **December 21 and 22, 2026.** Verify U.S. cash distributions for QQQ on December 21 and VTI on December 22. The tracker suggests $1.1812 and $1.1246 per share respectively. Verify all five instruments for additional distributions. Never carry these two amounts to another date.
2. **December 24, early close.** The December 18 signal supplies this V4 review. Mark the models and then compute the new weekly signal. No real orders for the first-time investor.
3. **December 31, after the close.** Finish the weekly and monthly records. Check November 2026 CPI-U 336.040 against November 2025 at 324.122, or 3.6770105084%. Apply the latest valid release available at that close. Save the selected January target and the evidence.
4. **January 4, 2027 open.** First scheduled allocation from cash. A first purchase may be needed even though the model selected in December remains the winner. Only a subsequent investor confirmation can establish actual holdings.

| Month in 2027 | V4 prior signal | Eligible V4 close | Month-end decision | Effective next open |
| --- | --- | --- | --- | --- |
| January | Jan 15 | Jan 22 | Jan 29 | Feb 1 |
| February | Feb 12 | Feb 19 | Feb 26 | Mar 1 |
| March | Mar 12 | Mar 19 | Mar 31 | Apr 1 |
| April | Apr 9 | Apr 16 | Apr 30 | May 3 |
| May | May 7 | May 14 | May 28 | Jun 1 |
| June | Jun 4 | Jun 11 | Jun 30 | Jul 1 |
| July | Jul 2 | Jul 9 | Jul 30 | Aug 2 |
| August | Jul 30 | Aug 6 | Aug 31 | Sep 1 |
| September | Aug 27 | Sep 3 | Sep 30 | Oct 1 |
| October | Sep 24 and Oct 22 | Oct 1 and Oct 29 | Oct 29 | Nov 1 |
| November | Nov 19 | Nov 26, early close | Nov 30 | Dec 1 |
| December | Dec 17 | Dec 23 | Dec 31 | Jan 3, 2028 |

On October 1 process the opening selection and then the separate eligible close. On October 29 apply the scheduled closing trade before measuring the annual returns. On December 23 the holiday moves the actual session to Thursday. Keep the calendar Friday as the four-week anchor. Continue updates every trading week between the listed eligible dates.

## 10. Output contract for a reviewing agent

Lead with one plain-language action. Describe the current state of the investor and the simulated decision separately. Omit unnecessary numerics when a short alert is requested. Include the following fields in a complete audit record.

| Field | Required content |
| --- | --- |
| As of | Last completed regular session, local time of the run, latest validated entry, any delay |
| Investor | Confirmed holdings and funding status, or launch assumption of cash with unknown budget |
| Model decision | Previous and chosen model, action, decision close, effective open or close, any pending condition |
| Monthly evidence | Both base and current values, returns, signed gap in pp, retained choice at equality |
| V2 evidence | R, M, CPI levels, months and availability, trend, formula result, prior and adopted equity target |
| V4 evidence | Five flags, averages, VTI close, TLT return index, prior signal date, last adopted target and eligible session |
| Action table | All five weights, optional authorized budget, target values, position differences and assumptions |
| Risks and checks | Missing data, concentration, tax or execution concerns, explicit reason for waiting if relevant |
| Next step | Next data check and next possible trading event, with time zone |
| Evidence | Links, retrieval times, version, observation log revision and any exceptions |

**Example before launch.** “The starting allocation remains 100% cash. The November simulation selected the weekly strategy for December by 1.56 percentage points. Complete the remaining December checks before calculating the January 4 purchases. The December 24 review is a simulation update only.”

**Example at a tie.** “The monthly model earned 8% and the weekly model earned 7%. The lead is exactly one percentage point. Keep the previously selected weekly model. Check its separate four-week schedule before recommending any rebalance.”

**Example with incomplete account data.** “The model selected the monthly strategy for the next open. Its target is 40% VTI, 40% QQQ and 20% GLD. The position changes remain unknown until the last trade confirmations and current cash balance are reconciled.” These figures are illustrative.

## 11. Use the embedded calculation program

This file contains the starting history and Python source for the baseline rules. The research alternatives in section 12 and the separate review in section 13 are outside this program. It can be used without a tracker installation. Copy the contents of the Python block in Appendix B into `hhf_replay.py`. Keep the complete Markdown file alongside it. Use a verified CSV from the tracker or create one from the schema in section 3.

```bash
python3 hhf_replay.py HHF2026-Agent-Manual.md observations.csv 2026-12-18
```

For that starting-state test use the CSV header alone. For a later run replace the date with the latest **completed trading session** and include the observed rows after the snapshot through that session. The date is an explicit cutoff. Do not include later rows. Before an upcoming close use the prior completed session to inspect the last available weekly signal.

- `pending_open` describes an upcoming month-opening decision. `ready_close` uses only the last completed weekly signal when the next week is eligible. If absent, check `next_eligible_close`. A pending open and a ready close can coexist.
- `active_at_close` and `selected_next` are paper selections. `investor_setup` describes the stage of the planned launch. After January 4 it asks for a ledger check. No return field proves that an order was filled.
- `events` contains historical model events. `marks` holds the date and both indexed values. `r2` and `r4` are decimal returns. `gap_pp` and `inflation_pp` are percentage points. Portfolio weights are fractions. `open2` indicates that the next first-session open requires the three stock and gold opening prices for the V2 simulation.
- The program rejects omitted scheduled rows, duplicate or future dates, nonfinite inputs and several extreme values. Check errors before continuing. Its price, cash and CPI sanity limits are input warnings, never investment signals. It cannot detect an unlisted ex-date, an incorrect source timestamp or a wrong CPI vintage on its own. Verify these externally before trusting the result.
- To correct data, retain a dated copy, fix the affected row and replay the entire log from the unchanged snapshot. Compare all later decisions with prior alerts. Report revised recommendations explicitly. If the error predates the snapshot, rebuild the affected history before using this edition.
- Refresh the exchange calendar and validate a new starting state before extending the program beyond December 31, 2027. January 3, 2028 is included only as the effective open for the final decision.

### Acceptance tests

| Test | Expected result |
| --- | --- |
| Initial snapshot, header-only CSV | Values 107.17722319 and 108.86406578. V4 selected on paper. Investor setup CASH. |
| Only the illustrative December 21 row | Values approximately 107.29347859 and 109.19813018. Next required entry December 22. |
| 8% versus 7%, prior V4 | Keep V4. Exactly +1 pp is inside the band. |
| 7% versus 8%, prior V2 | Keep V2. Exactly −1 pp is inside the band. |
| 8.01% versus 7%, prior V4 | Choose V2. The lead is 1.01 pp. |
| Current target 60%, new candidate 50% | Adopt 50%. Ten points qualifies. |
| R equals M, R = 1, inflation = 3 | Negative trend. Raw stock fraction 0.45, clipped to 0.50. |
| R = 1.150, all flags previously off | Only flag 1 on. With all previously on, flags 1 through 4 stay on and flag 5 turns off. |
| Five flags on, weak stocks, TLT qualifies | Weights 22.5%, 22.5%, 50%, 5%, 0%. |
| $6,000 VTI and $4,000 GLD reset to equal weights | Gross traded $2,000. Cost $2. Each resulting model position is $4,999. |
| December 31 complete, paper choice unchanged | Initial allocation for January 4, even if the selected simulation has no new trade. |
| Missing required week, unavailable earlier entry, or duplicate date | Withhold the affected calculation. Repair the log and replay. |

Check that each target sums to one, VTI and QQQ match at target, TLT and BOXX are never both positive and all target weights are nonnegative. These checks refer to target weights. Price drift can move actual percentages beyond the initial target limits.

## 12. What the backtest supports

Use **about 16.3–16.5% annualized** only to summarize the two historical simulations below. State the dates, methodology and worst declines alongside the headline. This is a sensitivity comparison. It sets no bounds on future returns or losses. All results run from the December 31, 2004 close to the November 30, 2026 close, including modeled transaction costs and excluding personal taxes unless specified.

| Model or replay | Annualized return | Worst daily-close drawdown | One-way turnover per year | Rebalances | Model changes |
| --- | ---: | ---: | ---: | ---: | ---: |
| HHF2026 baseline | 16.54% | −35.98% | 54.57% | 69 | 9 |
| HHF2026 with two signal changes | 16.33% | −35.98% | 55.20% | 70 | 11 |
| Split V2 alone | 15.39% | −35.98% | 39.46% | 41 | 0 |
| V4 alone | 15.37% | −48.69% | 43.87% | 70 | 0 |
| Ratio switch, research only | 16.51% | −35.98% | 57.45% | 73 | 15 |
| More gold, research only | 16.26% | −35.98% | 40.12% | 60 | 23 |

A rebalance may require several ETF orders. Annualized rebalance frequencies were 3.15 for the baseline and 1.87 for Split V2. The November 2026 choice effective December 1 is outside the performance sample.

### Borderline decisions and data conflicts

| Signal close | Guide gap in pp | Supplied comparison in pp | Consequence of that substitution |
| --- | ---: | ---: | --- |
| 2006-04-28 | +0.9587 | +1.0024 | Enter V2 on May 1, return to V4 on June 1. The 2006 gain drops from 23.34% to 18.68%. |
| 2016-12-30 | −0.9813 | −1.0006 | Enter V4 on January 3, 2017 instead of February 1. |

Replacing only these two monthly signals, with all guide prices, paper returns, costs and subsequent decision rules held fixed, changes annualized return from 16.5402% to 16.3331% and the final value of a $10,000 investment from $286,368 to $275,419. The April change alone gives 16.3354%. The December change alone gives 16.5378%. The supplied independent run reported 16.34% and 18.6% in 2006. The comparison uses two deliberately changed decisions and does not reproduce the full external data feed.

On every live comparison save the two raw return inputs and the signed gap at full precision. Report at least four decimals in pp near a boundary and give the distance to the relevant trigger. A prior V4 selection faces +1 pp. A prior V2 selection faces −1 pp. Confirm the comparison from the underlying month-end values without using rounded output.

If credible records imply different decisions, locate the earliest divergent input and check split units, ex-dates, CPI release vintage, cash proxy, opening prices, eligible V4 closes and transaction costs. Verify which input satisfies the guide, document the reconciliation and replay from the last agreed state. If unresolved, mark the affected decision DATA_REQUIRED, retain the previous verified record and withhold new orders. Do not widen the one-point hurdle or select the data feed with the best past return. A new account remains in cash while the first decision is unresolved.

### How concentrated was the advantage?

The October 31, 2007 gap of +1.9586 pp selected V2 for November 1, about ten months before September 2008. The hybrid lost 20.13% in 2008, matching Split V2. V4 lost 34.13%. That year accounts for about 87% of the hybrid’s cumulative log-return advantage over V4 and none of its advantage over Split V2. Suppressing the October signal alone still produced a December 3 entry on the next +2.99 pp signal and a worst decline of 36.25%. The exact October switch was not the sole route to a better outcome.

HHF2026 held V4 during the 2020 crash and switched to V2 in June. In calendar 2020 it earned 37.51%, trailing both parents. From January 2017 through November 2026, carrying the previous portfolio forward, V4 returned 21.12% annualized, HHF2026 20.45% and Split V2 18.74%. Excluding the 2008 return observations while preserving later decisions leaves HHF2026 at 18.66% versus V4 at 18.51% and V2 at 17.43%.

### Settings sensitivity

Hold the one-point hurdle fixed. Each test uses V4 until its own comparison window is full. The baseline remains 12 months. Changes to this setting belong to research only.

| Months | Annualized return | Worst daily-close drawdown | Turnover per year | Model changes |
| ---: | ---: | ---: | ---: | ---: |
| 6 | 15.33% | −43.81% | 62.54% | 16 |
| 7 | 15.38% | −43.14% | 62.48% | 16 |
| 8 | 15.59% | −41.82% | 63.65% | 18 |
| 9 | 16.30% | −36.25% | 62.71% | 12 |
| 10 | 16.12% | −36.25% | 63.10% | 14 |
| 11 | 16.33% | −36.25% | 58.29% | 9 |
| 12 | 16.54% | −35.98% | 54.57% | 9 |
| 13 | 16.30% | −36.25% | 52.15% | 9 |
| 14 | 16.29% | −36.25% | 52.16% | 9 |
| 15 | 15.99% | −38.99% | 54.89% | 9 |
| 16 | 15.95% | −38.99% | 54.67% | 9 |
| 17 | 15.34% | −44.17% | 56.14% | 11 |
| 18 | 15.87% | −38.99% | 52.35% | 9 |
| 19 | 15.39% | −44.17% | 52.10% | 9 |
| 20 | 15.29% | −44.17% | 55.53% | 11 |
| 21 | 15.16% | −44.17% | 59.60% | 11 |
| 22 | 15.14% | −44.17% | 60.85% | 11 |
| 23 | 15.67% | −38.99% | 55.36% | 9 |
| 24 | 15.30% | −44.17% | 49.88% | 7 |

Six months underperformed both parent models. The roughly 36% loss persisted for 9 through 14 months. At 15 through 24 months losses ranged from 38.99% to 44.17%. No setting establishes a safe maximum loss.

### Two competing selectors for research only

Keep the production rules in sections 5–7 unchanged. For either challenger, maintain both parents’ adopted targets and an independent record of the challenger’s own last target. Start on December 31, 2004 in V4 with no setup fee. At a permitted event, trade the full vector only if the chosen target differs from the challenger’s last adopted vector. Otherwise permit drift. Count model changes separately from actual rebalances.

1. **Ratio switch.** At each month-end compute the split-only VTI/GLD ratio at full precision. At or above 1.05 choose V4 for the whole next calendar month. Below 1.05 choose Split V2. At the next first-session open use the chosen parent’s latest adopted target, including that opening’s V2 update. During the month apply only the selected parent’s scheduled changes.
2. **More gold.** At each first-session open after the V2 update and every eligible V4 close after applying the prior-week signal, compare both parents’ adopted GLD weights. Choose the larger gold target. A tie selects V4. Apply a changed target at that same point. This rule requires neither trailing return histories nor a separate performance hurdle. It still needs the parents’ inputs, schedules and state.

Using the guide inputs matched all 15 supplied ratio-switch months and all 23 more-gold change dates. V4 was selected for 112 of 263 months by the ratio rule. The independent comparison reported 16.52% and 16.27% annualized, with 57.5% and 40.2% turnover. It used Fed funds for the cash sleeve, a lagged alternative CPI series, a log-mean trend and a different ex-date intraday convention. The table in this manual uses the guide assumptions for all three strategies so the comparison isolates selection. Do not mix the independent return series into a live decision.

| Selector | 2005–2016 annualized | Fresh 2017 start through Nov 2026 | Five-year wins over both | Five-year losses to both |
| --- | ---: | ---: | ---: | ---: |
| HHF2026 | 13.40% | 20.45% | 94 | 15 |
| Ratio switch | 12.75% | 21.23% | 50 | 25 |
| More gold | 12.84% | 20.35% | 39 | 11 |

The fresh 2017 calculation resets to the then-adopted target at the December 30, 2016 close. The rolling comparison covers 204 overlapping five-year periods. The external count of more-gold losses was 10 versus 11 here. Small differences can change a ranking. The three full-sample annualized returns are within 0.28 pp, and all held V2 through 2008. That makes a common crisis exposure plausible and leaves the case for a unique momentum advantage weak. More gold reduces turnover, while the baseline won more five-year windows. The data influenced rule selection and provide no untouched forward record.

## 13. Decide whether to retain switching

**Proposed review policy for the 2027 launch.** This is a recommendation checkpoint, separate from the monthly trading rules. Never place trades or change a mandate automatically because the test is due.

1. On the confirmed funding date, create a separate **funding-date Split V2 benchmark** with the same capital, deposits and withdrawals on identical dates. Start from cash at that date’s effective V2 adopted target. Track costs and feasible prices consistently. The two rolling paper accounts used by the strategy keep their own histories. Do not repurpose the pre-existing V2 index as this fresh-start benchmark.
2. Count completed switches between parent models after launch. Exclude the initial purchase, signals without an effective transition and same-model rebalances. Log the decision close, effective date and confirmation. If a model switch and a real portfolio action differ, report both and reconcile the ledger.
3. Review at the **earlier of the end of month 36 or the end of the month of the fifth completed model switch**. Count the funding month as month one. With a January 2027 launch, the calendar deadline is the final trading close of December 2029. Extend the 2027 calendar and observation history using verified exchange data before evaluating later dates.
4. Calculate the cumulative time-weighted return for both from identical start and end dates. Break the series at external flows and compound subperiod factors. Deduct the same classes of costs. For taxable capital, use consistent tax assumptions, account for taxes already paid, and estimate each portfolio’s remaining tax on hypothetical liquidation at the review date. Never double-count previously recognized gains. Track costs of an actual transition separately.
5. If the hybrid ties or trails Split V2, issue **REVIEW_SIMPLIFY** and recommend dropping the switching layer in favor of Split V2, subject to documented transition costs, owner approval and any material risk constraints. If ahead, issue **REVIEW_RETAIN** and report the margin, concentration, turnover and maximum drawdowns. If a fair comparison cannot be made, issue **REVIEW_PENDING** and identify what is missing. Keep the approved model unchanged pending a decision.

The historical baseline beat Split V2 by 1.154 pp annually while sharing its worst drawdown. It required 69 rather than 41 rebalances and two model histories. It beat V2 alone in 175 of 204 rolling five-year periods. Over 228 overlapping 36-month periods it led 149 times, trailed 57 times and tied 22 times. These periods are dependent and pre-tax. The new checkpoint evaluates the added work of switching. Its value as a timing signal has never been established.

Record the funding date, switched-model count, time of next assessment, review status, both net cumulative returns, difference in pp, cost and tax assumptions, confidence in the data, potential transition costs and owner decision. The embedded replay and tracker calculate strategy decisions. They do not know the investor’s fills, tax lots or benchmark ledger.

## 14. Estimate incremental tax risk

For a taxable investor, obtain lot dates, basis, sale proceeds, losses, replacement shares, account type and tax assumptions. U.S. net short-term gains are generally taxed at ordinary rates. A holding period of one year or less is generally short term. California generally taxes capital gains as ordinary income. Federal net investment income tax may apply at 3.8% to the lesser of net investment income and the excess of modified adjusted gross income above the filing threshold. Verify personal circumstances and year-specific rules.

**Illustration per $100,000.** The approximate lead over Split V2 is $1,154 per year at that starting balance using the unrounded historical difference. A 37% federal rate, full 3.8% surtax and illustrative California marginal rate of 11.3% sum to 52.1%. The state example uses the 2026 schedule. This simple sensitivity ignores interactions and forecasts no personal tax rate or portfolio return.

| Extra net short-term gains recognized this year | Incremental tax at 52.1% | Illustrative advantage left |
| ---: | ---: | ---: |
| $1,000 | $521 | +$633 |
| $2,000 | $1,042 | +$112 |
| $2,214 | About $1,154 | About zero |
| $3,000 | $1,563 | −$409 |

The table holds other taxable items constant. A gain brought forward can reduce tax at a later sale. If the exact same gain is realized either way and only federal character changes from a 20% long-term rate to a 37% short-term rate, the incremental rate is 17 pp. The corresponding break-even gain is about $6,787. Never apply the tax rate to turnover, gross proceeds or total portfolio return. Compare after-tax liquidation values over a common horizon.

**Lot-order check.** As a diagnostic, initialize market values and basis at the December 30, 2016 close. Replay actual simulated weights through November 30, 2026. For VTI and QQQ only, credit reinvested cash at ex-date closes and track the acquisition date and price of each lot. Divide gross positive realized gain dollars from lots held one year or less by all positive realized gain dollars.

| Selling convention | HHF2026 | Split V2 | V4 |
| --- | ---: | ---: | ---: |
| Oldest shares first | 12.2% | 13.6% | 14.5% |
| Newest shares first | 57.4% | 46.8% | 53.8% |

This check excludes losses in the denominator, unsold positions, non-equity holdings, tax on distributions and wash-sale adjustments. It is a sensitivity test. Trading three times a year cannot establish that most gains are short term. Confirm the broker supports the intended lot identifications and retain trade confirmations. Review GLD’s annual trust statements, potential federal collectibles treatment and BOXX’s actual year-end distribution reporting separately.

**Wash-sale screen.** A four-week interval is 28 days. For each loss sale flag substantially identical purchases within 30 calendar days before or after it, including relevant reinvestments, spouse and IRA activity. Record the security, loss lots, replacement dates and quantities, and the end of the review window. Label a possible issue for reconciliation. A cadence alone cannot establish a wash sale. Avoid inventing a 31-day waiting rule or a replacement security. Escalate unclear treatment to a qualified tax professional before estimating a definitive after-tax result.

Backtest initialization used 25% VTI, 25% QQQ and 50% GLD on December 31, 2004, with V4 as the initial selection during warm-up. Early history used proxy data for ratio initialization and a Treasury-bill substitute before BOXX existed. These historical conventions differ from the first real allocation. The embedded state reproduces the forward decision process from December 18, 2026. A full historical rebuild requires the original price and distribution histories.

## 15. Verification sources

- [NYSE trading calendar and session hours](https://www.nyse.com/trade/hours-calendars) for scheduled sessions and early closes.
- [BLS Consumer Price Index](https://www.bls.gov/cpi/), [unadjusted CPI-U data](https://fred.stlouisfed.org/series/CPIAUCNS) and [BLS October comparison notice](https://www.bls.gov/cpi/notices/2026/12m-changes-202610.htm) for releases and exceptional missing comparisons.
- [Alpaca historical bars](https://docs.alpaca.markets/us/reference/stockbars) for price and adjustment conventions. Obtain corporate actions separately from an issuer or reliable events feed.
- Fund references for [VTI](https://fund-docs.vanguard.com/F0970.pdf), [QQQ](https://www.invesco.com/us/en/financial-products/etfs/invesco-qqq-trust-series-1.html), [GLD](https://www.ssga.com/us/en/individual/etfs/spdr-gold-shares-gld), [TLT](https://www.ishares.com/us/products/239454/TLT) and [BOXX](https://funds.alphaarchitect.com/boxetf/).
- U.S. distribution cross-checks for [QQQ](https://www.schwab.wallst.com/Prospect/Research/etfs/summary.asp?symbol=qqq.o) and [VTI](https://www.tipranks.com/etf/vti/dividends). These pages change. Preserve the relevant dated record.
- [Investor.gov order types](https://www.investor.gov/introduction-investing/investing-basics/how-stock-markets-work/types-orders) and [IRS Publication 550](https://www.irs.gov/publications/p550) for execution and general U.S. investment-tax context. Verify current rules for the investor’s circumstances.
- [Federal marginal rates for 2027](https://www.irs.gov/newsroom/irs-releases-tax-inflation-adjustments-for-tax-year-2027-taxpayers-continue-to-benefit-from-the-working-families-tax-cuts), [federal holding periods and capital gains](https://www.irs.gov/taxtopics/tc409) and [net investment income tax](https://www.irs.gov/taxtopics/tc559).
- [California capital gains](https://www.ftb.ca.gov/file/personal/income-types/capital-gains-and-losses.html) and [2026 marginal rate schedule](https://www.ftb.ca.gov/forms/2026/2026-540-tax-rate-schedules.pdf) for the illustration. Recheck the schedule for the year of sale.

The strategy-specific inputs are the companion investor guide, the tracker’s model history and the V2–V4 monthly audit. The thresholds, timing and cost convention are design choices. Market data providers supply observations.

## 16. Snapshot field definitions

| Field | Interpretation |
| --- | --- |
| `date`, `order`, `closes` | Last completed starting session, immutable vector order and prior close vector |
| `v2`, `v4` | Five marked model position values each, in indexed units |
| `adopted2`, `adopted4` | Last accepted target vectors |
| `active`, `open2` | Prior monthly model selection and any scheduled V2 open trade at the starting date |
| `flags`, `w4` | Five weekly booleans and the latest weekly signal in fund order |
| `weeks`, `tlt` | Forty pairs of VTI price and TLT total-return index, oldest first, and latest daily TLT index |
| `ratios` | Eighteen month-end VTI/GLD ratios, oldest first |
| `vals` | Month, V2 value, V4 value. Normalized independently to 100 at November 2025 month-end |
| `cpi` | Historical unadjusted index levels for checks. Verify publication dates separately. |
| `closed_weekdays`, `early_closes`, `calendar_next` | Scheduled exceptions and the session immediately after the covered period |
| `known_ex_dates` | Two preloaded mandatory dates. Add every subsequently verified distribution date to the CSV. |

## Appendix A. Starting state

Read the JSON as one immutable snapshot. Keep the original for replay. The weekly rows are consecutive Friday labels from March 20 through December 18, 2026. Each uses that week’s last actual U.S. session. Monthly ratios run from June 2025 through November 2026. The last date in the calendar is a look-ahead for scheduling only.

<!-- HHF2026_SEED -->
```json
{
  "date": "2026-12-18",
  "closes": [359.8, 677.9, 333.99, 80.34, 119.48],
  "v2": [40.896540892910224, 41.39265783058073, 24.888024468947638, 0.0, 0.0],
  "v4": [48.121808268676844, 50.05531154377749, 5.334374938190884, 0.0, 5.352571029698357],
  "adopted2": [0.3795191723867466, 0.3795191723867466, 0.2409616552265068, 0.0, 0.0],
  "adopted4": [0.45, 0.45, 0.05, 0.0, 0.05],
  "active": "V4",
  "flags": [false, false, false, false, false],
  "w4": [0.44999999999999996, 0.44999999999999996, 0.05, 0.0, 0.05],
  "tlt": 100.0,
  "weeks": [
    [320.34, 102.70112754823954],
    [313.09, 102.47378030095813],
    [323.76, 104.26491452477475],
    [335.05, 103.90451039575721],
    [350.53, 104.60129171185777],
    [352.05, 104.16880675703675],
    [355.29, 103.22616495220298],
    [362.87, 103.79287792414004],
    [362.74, 100.87490900480434],
    [366.79, 102.10479673113595],
    [372.54, 103.40703079431057],
    [363.38, 102.96591863070483],
    [366.36, 103.82538021344408],
    [369.99, 105.01167929947852],
    [362.22, 105.75008995507137],
    [368.76, 103.8955810502997],
    [372.69, 102.63196972656783],
    [367.01, 102.69272027097801],
    [364.8, 101.14965644295928],
    [368.21, 99.93464555475559],
    [381.78, 100.95859081473859],
    [383.85, 100.08026571340206],
    [378.24, 100.09246467314286],
    [379.36, 101.10497833162802],
    [379.73, 100.67312645586304],
    [376.31, 99.03218266008572],
    [375.43, 99.49752493053003],
    [379.77, 97.13407603064172],
    [377.99, 95.26126786457246],
    [381.94, 95.87601533401342],
    [374.07, 98.421069857499],
    [373.01, 100.00711832865672],
    [371.57, 100.62186579809772],
    [361.93, 101.14314066042667],
    [371.11, 98.00711066436362],
    [340.02, 100.56285164540712],
    [359.4, 100.3406132992294],
    [359.9, 99.8070541582878],
    [348.38, 101.38145434188021],
    [359.8, 100.0]
  ],
  "ratios": [
    0.9970475346914675,
    1.026175072616847,
    1.000408715062722,
    0.9232002700649844,
    0.9111702705639466,
    0.8670465092296586,
    0.8459791577300597,
    0.7654118440274188,
    0.7002997416020671,
    0.745566943224337,
    0.8360005664919983,
    0.8931242807825087,
    1.0045062164069711,
    0.9910373041933572,
    0.925885118260614,
    0.982669887616847,
    1.0443813592669628,
    1.0870992021676953
  ],
  "vals": [
    ["2025-11", 100.0, 100.0],
    ["2025-12", 100.99364557699369, 99.64697736963191],
    ["2026-01", 106.10521281188868, 101.04639346886157],
    ["2026-02", 106.6544357942756, 99.58929364827922],
    ["2026-03", 101.36329982324695, 94.68961807106314],
    ["2026-04", 113.62890790205272, 107.03690930716168],
    ["2026-05", 118.31111010844369, 115.52795826602511],
    ["2026-06", 112.56655378805686, 115.2259956222601],
    ["2026-07", 110.15361507074037, 110.98847045924789],
    ["2026-08", 114.85890914247075, 114.82008848770049],
    ["2026-09", 115.6708698430732, 116.32772450152677],
    ["2026-10", 111.1833076908167, 111.8892106938747],
    ["2026-11", 105.9796647166284, 107.53949301586078]
  ],
  "cpi": {
    "2025-11": 324.122,
    "2025-12": 324.054,
    "2026-01": 325.252,
    "2026-02": 326.785,
    "2026-03": 330.213,
    "2026-04": 333.02,
    "2026-05": 335.123,
    "2026-06": 333.952,
    "2026-07": 333.918,
    "2026-08": 334.98,
    "2026-09": 336.94,
    "2026-10": 337.511,
    "2026-11": 336.04
  },
  "order": ["VTI", "QQQ", "GLD", "TLT", "BOXX"],
  "first_week_label": "2026-03-20",
  "first_ratio_month": "2025-06",
  "open2": false,
  "calendar_next": "2028-01-03",
  "early_closes": ["2026-12-24", "2027-11-26"],
  "known_ex_dates": ["2026-12-21", "2026-12-22"],
  "closed_weekdays": ["2026-12-25", "2027-01-01", "2027-01-18", "2027-02-15", "2027-03-26", "2027-05-31", "2027-06-18", "2027-07-05", "2027-09-06", "2027-11-25", "2027-12-24"]
}
```

## Appendix B. Offline reference implementation

Python 3.10 or later with the standard library. The code reads the snapshot and observations from local files and emits model calculations. Its calendar assumes the closures in Appendix A. Review the data and the decision checks in the manual before using any output. The program has no market feed or broker connection.

```python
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
```
