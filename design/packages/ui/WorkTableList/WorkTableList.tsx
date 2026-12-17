import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Time } from '../Time/Time'
import '../Designed/Designed.css'
import './WorkTableList.css'
type Issue = { id: string; title: string; assignee: string; readiness: string }
const work = (records: Issue[], deadlines: string[]) => records
  .slice(0, 4)
  .map((i, index) => ({
    Item: i.id,
    Wait: [8, 52, 144, 195][index],
    Owner: i.assignee,
    Deadline: deadlines[index],
    title: i.title,
  }))
const columns = ['Item', 'Wait', 'Owner', 'Deadline'] as const
export function WorkTableList({ stale = false, records, deadlines, snapshot }: {
  stale?: boolean
  records: Issue[]
  deadlines: string[]
  snapshot: string
}) {
  const [sort, order] = React.useState<(typeof columns)[number]>('Wait')
  const [asc, reverse] = React.useState(false)
  const [filter, search] = React.useState('')
  const [selected, set] = React.useState('')
  const rows = work(records, deadlines)
    .filter((r) =>
      (r.Item + ' ' + r.title).toLowerCase().includes(filter.toLowerCase()),
    )
    .sort(
      (a, b) =>
        String(a[sort]).localeCompare(String(b[sort]), 'en', {
          numeric: true,
        }) * (asc ? 1 : -1),
    )
  const current = rows.find((r) => r.Item === selected)
  return (
    <section className="work-list">
      <label>
        Filter issues{' '}
        <span className="reticle"><input value={filter} onChange={(e) => search(e.target.value)} /></span>
      </label>
      <div className="mobile-sort">
        <label>
          Sort by{' '}
          <span className="reticle">
            <select
              value={sort}
              onChange={(e) => order(e.target.value as typeof sort)}
            >
              {columns.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          </span>
        </label>
        <span className="reticle">
          <button onClick={() => reverse(!asc)}>
            {asc ? 'Ascending' : 'Descending'}
          </button>
        </span>
      </div>
      <p role="status">
        {rows.length ? <><span className="muted">Issues</span> <span className="figure">{rows.length}</span></> : 'No matching issues'}{' '}
        {current && <RecordText>{' · Selected ' + current.Item}</RecordText>}
      </p>
      <table role="table">
        <caption>
          Factory queue · {stale ? 'Stale · Last good ' : ''}<Time iso={snapshot} />
        </caption>
        <thead role="rowgroup">
          <tr role="row">
            {columns.map((c) => (
              <th
                role="columnheader"
                key={c}
                aria-sort={
                  sort === c ? (asc ? 'ascending' : 'descending') : undefined
                }
              >
                <span className="reticle">
                  <button
                    onClick={() => {
                      order(c)
                      reverse(c === sort ? !asc : true)
                    }}
                  >
                    {c} {sort === c && (asc ? '↑' : '↓')}
                  </button>
                </span>
              </th>
            ))}
            <th role="columnheader">Action</th>
          </tr>
        </thead>
        <tbody role="rowgroup">
          {rows.map((r) => (
            <tr role="row" key={r.Item} aria-selected={r === current}>
              {columns.map((c) => (
                <td key={c} role="cell">
                  <span>{c} </span>
                  {c === 'Item' ? (
                    <a href="#work-detail" onClick={() => set(r.Item)}>
                      <RecordText>{r.Item + ' · ' + r.title}</RecordText>
                    </a>
                  ) : (
                    c === 'Deadline' ? <Time iso={r.Deadline} /> : <RecordText>{r[c] + (c === 'Wait' ? ' min' : '')}</RecordText>
                  )}
                </td>
              ))}
              <td role="cell">
                <span>Action </span>
                <span className="reticle">
                  <button
                    aria-pressed={r === current}
                    onClick={() => set(r === current ? '' : r.Item)}
                  >
                    <RecordText>{'Preview ' + r.Item}</RecordText>
                  </button>
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <div id="work-detail">
        {current && (
          <article>
            <h3><RecordText>{current.title}</RecordText></h3>
            {current.Owner} · {records.find((i) => i.id === selected)?.readiness}
          </article>
        )}
      </div>
    </section>
  )
}
