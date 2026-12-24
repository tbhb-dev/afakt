import React from 'react'
import './Charts.css'
import * as P from '@observablehq/plot'
export const ink = 'var(--afakt-color-fg-default)',
  neutral = 'var(--afakt-color-fg-muted)',
  referenceInk = 'var(--afakt-color-chart-reference-setpoint)'
type Content = React.ReactNode
export function Chart({
  title,
  finding,
  children,
}: {
  /** The heading, which also names the chart. */
  title: string
  /** What the chart shows, in a sentence. */
  finding: Content
  /** The plot and its values. */
  children: Content
}) {
  const id = React.useId()
  return (
    <section className="viz" aria-labelledby={id}>
      <h2 id={id}>{title}</h2>
      <p>{finding}</p>
      {children}
    </section>
  )
}
export function Plot({ options }: {
  /** Returns the Observable Plot options for a width in pixels. It runs again when the width changes. Keep the same function between renders, because a new one draws the plot again. */
  options: (width: number) => P.PlotOptions
}) {
  const ref = React.useRef<HTMLDivElement>(null)
  React.useLayoutEffect(() => {
    const host = ref.current!
    const observer = new ResizeObserver(([entry]) => {
      const width = Math.floor(entry.contentRect.width)
      if (width) host.replaceChildren(P.plot({
        width, style: { background: 'transparent', color: ink },
        ...options(width),
      }))
    })
    observer.observe(host)
    return () => observer.disconnect()
  }, [options])
  return <div ref={ref} className="plot" aria-hidden="true" />
}
export function Values({
  caption,
  headers,
  rows,
}: {
  /** The table's caption. */
  caption: Content
  /** The column headers, in order. */
  headers: string[]
  /** The cells of each row, in the order of the headers. */
  rows: Content[][]
}) {
  return (
    <div className="values">
      <table>
        <caption>{caption}</caption>
        <thead>
          <tr>
            {headers.map((h) => (
              <th scope="col" key={h}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, ...cells], i) => (
            <tr key={i}>
              <th scope="row">{name}</th>
              {cells.map((c, j) => (
                <td key={j} data-label={headers[j + 1]}>{c}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
