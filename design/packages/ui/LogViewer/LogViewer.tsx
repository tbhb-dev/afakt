import { RecordText } from '../RecordText/RecordText'
import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import { Time } from '../Time/Time'
import { Button } from '../Button/Button'
import '../Disabled/Disabled.css'
import './LogViewer.css'

export type LogLine = { iso: string; message: string; error?: boolean }
type Props = {
  /** The lines, oldest first. `iso` is the time in ISO 8601 format, and `message` can contain ANSI colors. `error` marks a line for the First error button. */
  lines: LogLine[]
  /** Shows that the log is loading in place of the lines. */
  loading?: boolean
  /** The message to show in place of the lines. */
  error?: string
  /** The search text to start with. */
  initialSearch?: string
  /** Starts by following the newest line. */
  initialFollow?: boolean
}

const colors = ['comment', 'deleted', 'inserted', 'number', 'function', 'keyword', 'type', 'variable']
const sgr = /\x1b\[([\d;]*)m/g

function messageParts(message: string, query: string) {
  let color = 'variable'
  let offset = 0
  const start = query ? message.replace(sgr, '').toLowerCase().indexOf(query) : -1
  return message.split(sgr).map((part, i) => {
    if (i % 2) {
      for (const code of part.split(';').map(Number)) {
        if (code === 0 || code === 39) color = 'variable'
        if ((code >= 30 && code <= 37) || (code >= 90 && code <= 97)) color = colors[code % 10]
      }
      return null
    }
    const from = Math.max(0, start - offset)
    const to = start < 0 ? 0 : Math.max(0, start + query.length - offset)
    offset += part.length
    return <span key={i} style={{ color: `var(--afakt-color-syntax-${color})` }}>
      {part.slice(0, from)}{to > from && from < part.length && <mark>{part.slice(from, to)}</mark>}{part.slice(Math.max(from, to))}
    </span>
  })
}

export function LogViewer({ lines, error, loading, initialSearch = '', initialFollow = false }: Props) {
  if (error) return <div className="lv" role="alert">{error}</div>
  if (loading || !lines.length) return <div className="lv" role="status">{loading ? 'Loading log…' : 'No output yet.'}</div>
  return <LogRows lines={lines} initialSearch={initialSearch} initialFollow={initialFollow} />
}

function LogRows({ lines, initialSearch, initialFollow }: Required<Pick<Props, 'lines' | 'initialSearch' | 'initialFollow'>>) {
  const viewport = useRef<HTMLDivElement>(null)
  const [wrap, setWrap] = useState(true)
  const [follow, setFollow] = useState(initialFollow)
  const [search, setSearch] = useState(initialSearch)
  const [selected, setSelected] = useState(-1)
  const [notice, setNotice] = useState('')
  const query = search.toLowerCase()
  const matches = useMemo(() => query ? lines.flatMap(({ message }, index) =>
    message.replace(sgr, '').toLowerCase().includes(query) ? [index] : []) : [], [lines, query])
  const firstError = useMemo(() => lines.findIndex(line => line.error), [lines])
  const [estimate] = useState(() => {
    const root = getComputedStyle(document.documentElement)
    return parseFloat(root.getPropertyValue('--afakt-space-32')) * parseFloat(root.fontSize)
  })
  const list = useVirtualizer({
    count: lines.length, getScrollElement: () => viewport.current,
    estimateSize: () => estimate, overscan: 6,
  })

  useLayoutEffect(() => {
    list.measure()
    viewport.current?.querySelectorAll('.lv-row').forEach(row => list.measureElement(row))
  }, [wrap, list])
  useLayoutEffect(() => {
    if (follow) list.scrollToIndex(lines.length - 1, { align: 'end' })
  }, [follow, lines.length, wrap, list])

  function jump(index: number) {
    setFollow(false)
    setSelected(index)
    list.scrollToIndex(index, { align: 'center' })
  }

  const lineCount = useRef(lines.length)
  lineCount.current = lines.length
  useEffect(() => {
    function readLink() {
      const line = Number(location.hash.match(/^#L(\d+)$/)?.[1])
      if (line > 0 && line <= lineCount.current) jump(line - 1)
    }
    readLink()
    window.addEventListener('hashchange', readLink)
    return () => window.removeEventListener('hashchange', readLink)
  }, [list])

  function move(direction: number) {
    if (!matches.length) return
    const current = matches.indexOf(selected)
    jump(matches[((current < 0 && direction < 0 ? 0 : current) + direction + matches.length) % matches.length])
  }

  async function copy(number: number) {
    const url = new URL(location.href)
    url.hash = 'L' + number
    try {
      if (navigator.clipboard) {
        await navigator.clipboard.writeText(url.href)
      } else {
        // The Clipboard API is unavailable on HTTP previews.
        const field = document.createElement('textarea')
        const previous = document.activeElement
        field.value = url.href
        field.style.position = 'fixed'
        document.body.append(field)
        field.select()
        const copied = document.execCommand('copy')
        field.remove()
        if (previous instanceof HTMLElement) previous.focus()
        if (!copied) throw new Error('Clipboard unavailable')
      }
      setNotice(`Copied link to line ${number}.`)
    } catch {
      window.prompt('Copy this line link', url.href)
    }
  }

  return <section className="lv" aria-label="Run log">
    <div className="lv-tools">
      <input type="search" aria-label="Search log" placeholder="Search log" value={search}
        onChange={event => { setSearch(event.target.value); setSelected(-1) }}
        onKeyDown={event => { if (event.key === 'Enter') move(event.shiftKey ? -1 : 1) }} />
      <span className="lv-count" role="status">{query ? 'Matching lines' : 'Lines'}
        <b data-zero={query && !matches.length}>{(query ? matches.length : lines.length).toLocaleString()}</b>
      </span>
      <Button disabled={!matches.length} onClick={() => move(-1)}>Previous</Button>
      <Button disabled={!matches.length} onClick={() => move(1)}>Next</Button>
      <Button disabled={firstError < 0} onClick={() => jump(firstError)}>First error</Button>
      <Button aria-pressed={wrap} primary={wrap} onClick={() => setWrap(!wrap)}>Wrap</Button>
      <Button aria-pressed={follow} primary={follow} onClick={() => setFollow(!follow)}>Follow tail</Button>
    </div>
    <div role="status">{notice}</div>
    <div className="lv-view" ref={viewport} tabIndex={0} role="region" aria-label="Log lines"
      onScroll={() => { if (list.scrollDirection === 'backward') setFollow(false) }}>
      <div style={{ height: list.getTotalSize(), position: 'relative' }}>
        {list.getVirtualItems().map(({ index, start }) => {
          const line = lines[index]
          return <div className="lv-row" key={index} ref={list.measureElement} data-index={index}
            data-selected={selected === index} data-wrap={wrap} style={{ transform: `translateY(${start}px)` }}>
            <button title="Copy line link" aria-label={`Copy link to line ${index + 1}`} onClick={() => copy(index + 1)}><RecordText>{index + 1}</RecordText></button>
            <Time iso={line.iso} />
            <div>{line.error && <strong>Error · </strong>}{messageParts(line.message, query)}</div>
          </div>
        })}
      </div>
    </div>
  </section>
}
