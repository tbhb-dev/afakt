import { RecordText } from '../RecordText/RecordText'
import React, { useState } from 'react'
import { Screen, Count, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { SbC10PatternsRecords as records } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  tags: ['draft'],
  title: 'Patterns/Search',
  parameters: { layout: 'fullscreen' },
}
function RecordSearch({
  initialReading = false,
  initialFocus = false,
  initialQ = 'NAV-81',
  initialAll = false,
  initialIssues = false,
  initialDown = false,
  initialSelected = -1,
}) {
  const [q, type] = useState(initialQ),
    [query, submit] = useState(q),
    [all, scope] = useState(initialAll),
    [issues, filter] = useState(initialIssues),
    [down, fail] = useState(initialDown),
    [selected, open] = useState(initialSelected)
  const [reading, setReading] = useState(initialReading)
  const position = React.useRef(0)
  if (selected > 8)
    return (
      <Screen title={records[selected].title} scope="Issues">
        <Work record={records[selected]} />
        <Button
          autoFocus
          onClick={() => {
            open(-1)
            requestAnimationFrame(() => {
              const main = document.getElementById('workspace')
              if (main) main.scrollTop = position.current
              document
                .getElementById(records[selected].id)
                ?.focus({ preventScroll: true })
            })
          }}
        >
          Back to results
        </Button>
      </Screen>
    )
  const term = query.trim().toLowerCase()
  const hits = records
    .filter(
      (r) =>
        (all || r.values.Layer === 'Planning') &&
        (!issues || r.kind === 'Issue') &&
        (r.id + ' ' + r.title).toLowerCase().includes(term),
    )
    .sort(
      (a, b) =>
        Number(b.id.toLowerCase() === term) -
        Number(a.id.toLowerCase() === term),
    )
  return (
    <Screen title="Search" scope="Issues">
      <form
        className="cell"
        onSubmit={(e) => {
          e.preventDefault()
          setReading(false)
          submit(q)
        }}
      >
        <label>
          {all ? 'Across the factory' : 'Planning'} · Title, identifier or words
          <span className="reticle" style={{ display: 'grid' }}>
            <input
              type="search" autoFocus={initialFocus}
              value={q}
              onChange={(e) => type(e.target.value)}
            />
          </span>
        </label>
        <div className="row">
          <Button primary>Search</Button>
          <Button
            type="button"
            aria-label="Clear search"
            onClick={() => {
              type('')
              setReading(false)
              submit('')
            }}
          >
            Clear
          </Button>
          <label>
            <span className="reticle">
              <input
                type="checkbox"
                checked={all}
                onChange={() => scope(!all)}
              />
            </span>{' '}
            Across the factory
          </label>
          <label>
            <span className="reticle">
              <input
                type="checkbox"
                checked={issues}
                onChange={() => filter(!issues)}
              />
            </span>{' '}
            Issues only
          </label>
          <label>
            <span className="reticle">
              <input
                type="checkbox"
                checked={down}
                onChange={() => fail(!down)}
              />
            </span>{' '}
            Index unavailable
          </label>
        </div>
      </form>
      <div role="status" key={query}>
        {reading ? 'Searching…' : down ? (
          'Search unavailable · Retry when the index reconnects'
        ) : hits.length ? (
          <Count label="Matches" n={hits.length} />
        ) : (
          'No matches · Try fewer words'
        )}
      </div>
      {reading ? (
        <section className="cell" aria-busy="true">
          <Button onClick={() => setReading(false)}>Complete read</Button>
        </section>
      ) : down ? (
        <Button onClick={() => fail(false)}>Retry</Button>
      ) : (
        hits.map((r) => (
          <section key={r.id} className="cell">
            <span className="signal">
              <RecordText>{r.values.Layer} · {r.kind} · {r.id}</RecordText>
            </span>
            <div className="row">
              <Button
                id={r.id}
                onClick={() => {
                  position.current =
                    document.getElementById('workspace')?.scrollTop ?? 0
                  open(records.indexOf(r))
                }}
              >
                {r.title}
                {records.indexOf(r) > 8 ? ' · Open full page' : ''}
              </Button>
            </div>
          </section>
        ))
      )}
      {selected >= 0 && (
        <Sheet title="Linked record" close={() => open(-1)}>
          <Work record={records[selected]} />
        </Sheet>
      )}
    </Screen>
  )
}

export const FindRecords = () => <RecordSearch />
export const AcrossFactory = () => <RecordSearch initialQ="replay" initialAll />
export const ManyResults = () => <RecordSearch initialQ="" initialAll />
export const FilteredIssues = () => (
  <RecordSearch initialQ="" initialIssues initialAll />
)
export const NoMatches = () => <RecordSearch initialQ="southern beacon" />
export const Unavailable = () => <RecordSearch initialDown />
export const ReadingIndex = () => <RecordSearch initialReading />
export const LinkedHit = () => <RecordSearch initialSelected={0} />
export const FullPageHit = () => (
  <RecordSearch initialSelected={9} initialQ="" initialAll />
)
export const KeyboardFocus = () => <RecordSearch initialFocus />
