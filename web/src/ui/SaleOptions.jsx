import { money, signedMoney } from '../format.js'

export const METHOD_NAMES = { fifo: 'Oldest first (FIFO)', lifo: 'Newest first (LIFO)', hifo: 'Highest cost first (HIFO)', taxopt: 'Lowest tax first' }

// SaleOptions compares what one sale would cost in tax under each way of
// choosing lots. `pick`, if given, makes each row choosable.
export default function SaleOptions({ result, chosen, pick }) {
  if (!result || !result.options || !result.options.length) return null
  const best = Math.min(...result.options.map((o) => o.tax))
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            <th>Lots taken</th><th>Short-term</th><th>Long-term</th><th>Gold (28%)</th><th>Deferred loss</th><th>Est. tax</th><th>After tax</th>{pick && <th />}
          </tr>
        </thead>
        <tbody>
          {result.options.map((o) => (
            <tr key={o.method}>
              <td>
                {METHOD_NAMES[o.method] || o.method}
                {o.method === result.method && <> <span className="badge plain">your default</span></>}
                {o.tax === best && result.options.some((x) => x.tax !== best) && <> <span className="badge">lowest</span></>}
              </td>
              <td>{signedMoney(o.short)}</td>
              <td>{signedMoney(o.long)}</td>
              <td>{signedMoney(o.collectible)}</td>
              <td>{o.disallowed ? money(o.disallowed) : '–'}</td>
              <td><b>{money(o.tax)}</b></td>
              <td>{money(o.afterTax)}</td>
              {pick && (
                <td>
                  <button type="button" className={chosen === o.method ? '' : 'plain'} aria-pressed={chosen === o.method} onClick={() => pick(o.method)}>
                    {chosen === o.method ? 'Chosen' : 'Use'}
                  </button>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
