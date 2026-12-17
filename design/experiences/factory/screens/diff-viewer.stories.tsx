import { stateStory } from '../../../_lib/screen-state'
import React, { useEffect, useState } from 'react'
import { base, head } from '../../../_lib/fixtures/detail'
import { revisions } from '../../../_lib/fixtures/sb-c11-factory-screens'
import { Button } from '../../../components/button'
import { changes, Count, Frame, focus, type Props } from './evidence'

function Diff({ scenario }: Props) {
  const busy = scenario === 'busy'
  const [, kind, num] = location.hash.match(/^#(commit|file)-(\d+)$/) ?? []
  const commit = kind === 'commit'
  const all = changes(busy || commit)
  const initial = all[Number(num)]?.index ?? 0
  const files = commit ? [!busy && !initial ? changes(false)[0] : all[initial]] : all
  const [index, setIndex] = useState(commit ? 0 : initial)
  const [hunk, setHunk] = useState(0)
  const [split, setSplit] = useState(false)
  const [wide, setWide] = useState(false)
  const [selected, mark] = useState(-1)
  useEffect(() => {
    const media = matchMedia('(min-width: 64rem)')
    const update = () => setWide(media.matches)
    update()
    media.addEventListener('change', update)
    return () => media.removeEventListener('change', update)
  }, [])
  const file = files[index]
  const before = commit
    ? (revisions.slice(0, busy ? 5 : 2)[initial + 1]?.[0] ?? base)
    : scenario === 'empty'
      ? head
      : base
  const after = commit ? revisions[initial][0] : head
  const [start, context, removed, ...added] = file.hunks[hunk]
  const groups = [...new Set(files.map((f) => f.path.slice(0, f.path.lastIndexOf('/'))))]
  function go(i: number, h = 0) {
    setIndex(i)
    setHunk(h)
    mark(-1)
    focus('file-heading')
  }
  function line(i: number, old: number | null, next: number | null, content: React.ReactNode) {
    const sign = old === null ? '+' : next === null ? '−' : ' '
    return (
      <code key={i} tabIndex={0} onFocus={() => mark(i)} data-selected={selected === i}>
        {selected === i && 'Selected · '}
        <span className="line-label">
          {old === null
            ? 'Added, new line '
            : next === null
              ? 'Removed, old line '
              : 'Context, old and new lines '}
        </span>
        <span className="context">
          {old ?? '  '} {next ?? '  '}
        </span>{' '}
        {sign} {content}
      </code>
    )
  }
  const deletion = line(
    1,
    start + 1,
    null,
    added.length === 1 && removed.startsWith('return ') ? (
      <>
        <b>return</b> <del>{removed.slice(7)}</del>
      </>
    ) : (
      <del>{removed}</del>
    ),
  )
  const additions = added.map((s, i) =>
    line(
      i + 2,
      null,
      start + 1 + i,
      s.startsWith('return ') ? (
        <>
          <b>return</b> <ins>{s.slice(7)}</ins>
        </>
      ) : (
        <ins>
          {s.startsWith('const ') ? (
            <>
              <b>const</b>
              {s.slice(5)}
            </>
          ) : (
            s
          )}
        </ins>
      ),
    ),
  )
  const first = line(
    0,
    start,
    start,
    <>
      <b>function</b>
      {context.slice(8)}
    </>,
  )
  const last = line(5, start + 2, start + 1 + added.length, '}')
  return (
    <Frame
      scenario={scenario}
      name="Diff viewer"
      pair={before + ' → ' + after}
      empty="No changes"
      url={
        'https://example.org/demo/sky-route/compare/' +
        before +
        '...' +
        after +
        '#' +
        file.anchor +
        (selected === 1
          ? 'L' + (start + 1)
          : selected >= 2 && selected < 5
            ? 'R' + (start + selected - 1)
            : '')
      }
    >
      <div className="columns comparison">
        <aside>
          <section
            onKeyDown={(e) => {
              const tree = Array.from(e.currentTarget.querySelectorAll<HTMLElement>('summary,button')).filter(
                (el) => el.getClientRects().length,
              )
              const el = document.activeElement as HTMLElement
              const folder = el.closest('details')
              if (!folder || !e.key.startsWith('Arrow')) return
              e.preventDefault()
              if (e.key === 'ArrowLeft') {
                if (el.tagName === 'SUMMARY') folder.open = false
                else folder.querySelector('summary')?.focus()
              } else if (e.key === 'ArrowRight' && !folder.open) folder.open = true
              else if (e.key !== 'ArrowRight' || el.tagName === 'SUMMARY')
                tree[tree.indexOf(el) + (e.key === 'ArrowUp' ? -1 : 1)]?.focus()
            }}
          >
            <h2>Files</h2>
            {groups.map((folder) => {
              const children = files.filter((f) => f.path.startsWith(folder + '/'))
              return (
                <details key={folder} open>
                  <summary>
                    {folder} <Count label="Files" n={children.length} />
                  </summary>
                  {children.map((f) => (
                    <button
                      className="pick"
                      key={f.path}
                      aria-current={file === f}
                      onClick={() => go(files.indexOf(f))}
                    >
                      <strong>{f.path.split('/').pop()}</strong> · Modified
                      <span className="entry">
                        <Count label="Added" n={f.added} />
                        <Count label="Deleted" n={f.deleted} />
                      </span>
                    </button>
                  ))}
                </details>
              )
            })}
          </section>
        </aside>
        <section>
          <h2 id="file-heading" tabIndex={-1}>
            {file.path}
          </h2>
          <div className="row" role="status">
            <Count label="File" n={index + 1} />
            <Count label="of" n={files.length} />
            <Count label="Hunk" n={hunk + 1} />
            <Count label="of" n={file.hunks.length} />
          </div>
          <p className="row">
            <Button disabled={!index} onClick={() => go(index - 1)}>
              Previous file
            </Button>
            <Button disabled={index === files.length - 1} onClick={() => go(index + 1)}>
              Next file
            </Button>
            <Button disabled={!hunk} onClick={() => go(index, hunk - 1)}>
              Previous hunk
            </Button>
            <Button disabled={hunk === file.hunks.length - 1} onClick={() => go(index, hunk + 1)}>
              Next hunk
            </Button>
          </p>
          <div className="row">
            <Button aria-pressed={!wide || !split} onClick={() => setSplit(false)}>
              Unified
            </Button>
            <Button disabled={!wide} aria-pressed={wide && split} onClick={() => setSplit(true)}>
              Split
            </Button>
          </div>
          <div className="source" tabIndex={0}>
            {wide && split ? (
              <div className="split">
                <div>
                  Old · {before}
                  {first}
                  {deletion}
                </div>
                <div>
                  New · {after}
                  <code aria-hidden>
                    <span className="context">{start}</span> <b>function</b>
                    {context.slice(8)}
                  </code>
                  {additions}
                </div>
                {last}
                <code aria-hidden>
                  {start + 1 + added.length} {'}'}
                </code>
              </div>
            ) : (
              <>
                {first}
                {deletion}
                {additions}
                {last}
              </>
            )}
          </div>
        </section>
      </div>
    </Frame>
  )
}
export default {
  title: 'Experiences/Factory/Screens/Diff viewer',
  component: Diff,
  parameters: { layout: 'fullscreen' },
}

export const Typical = { args: { scenario: 'typical' } }
export const Busy = { args: { scenario: 'busy' } }
export const Empty = { args: { scenario: 'empty' } }

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')
