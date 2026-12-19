import { Kbd } from '../Kbd'
import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { useState, useEffect, useRef } from 'react'
import { Screen, Sheet, Work } from '@afakt/fixtures'
import { SbC08PatternsCommands as commands } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { Review } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Command palette',
  parameters: { layout: 'fullscreen' },
}
function Palette({
  visible = false,
  query = '',
  active = 0,
  destination = '',
}) {
  const [open, set] = useState(visible),
    [q, search] = useState(query),
    [index, move] = useState(active),
    [view, show] = useState(destination)
  const trigger = useRef<HTMLButtonElement>(null)
  const results = commands.filter((c) =>
    c.slice(1, 3).join(' ').toLowerCase().includes(q.toLowerCase()),
  )
  function launch() {
    trigger.current?.focus()
    search('')
    move(0)
    set(true)
  }
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        if (!document.querySelector('dialog[open]')) launch()
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  useEffect(() => {
    if (open) {
      document.querySelector<HTMLInputElement>('#command')?.focus()
      document
        .getElementById('opt' + index)
        ?.scrollIntoView({ block: 'nearest' })
    }
  }, [open, index, q])
  function dismiss() {
    set(false)
    requestAnimationFrame(() => trigger.current?.focus())
  }
  function select(i: number) {
    if (!results[i] || results[i][3]) return
    dismiss()
    show(results[i][1])
  }
  return (
    <Screen
      title={view === 'Open full page' ? 'Flight controls' : 'Replay audit'}
    >
      <div className="row">
        <Button ref={trigger} primary onClick={launch}>
          Commands
        </Button>
        <span><Kbd>⌘</Kbd> <Kbd>K</Kbd> / <Kbd>Ctrl</Kbd> <Kbd>K</Kbd></span>
      </div>
      <Work />
      {view === 'Open full page' && (
        <>
          <h2>Flight controls · Issue index</h2>
          <Button onClick={() => show('')}>Back to session</Button>
        </>
      )}
      {view === 'Inspect' && (
        <Sheet title="Session panel" close={() => show('')}>
          <Work panel />
        </Sheet>
      )}
      {view === 'Stop' && (
        <Review
          action="Stop Trace reconnect"
          close={() => show('')}
          finish={() => show('Stopped')}
        />
      )}
      {view === 'Stopped' && (
        <p role="status"><RecordText>Trace reconnect stopped · FL-82</RecordText></p>
      )}
      {open && (
        <Sheet
          title="Commands · Flight controls"
          close={dismiss}
          cancel="Close"
        >
          <label>
            Find a destination or action
            <span className="reticle">
              <input
                id="command"
                role="combobox"
                aria-expanded
                aria-controls="matches"
                aria-activedescendant={
                  results.length ? 'opt' + index : undefined
                }
                value={q}
                onChange={(e) => {
                  search(e.target.value)
                  move(0)
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    select(index)
                  }
                  if (
                    results.length &&
                    ['ArrowDown', 'ArrowUp'].includes(e.key)
                  ) {
                    e.preventDefault()
                    move(
                      (index +
                        (e.key === 'ArrowDown' ? 1 : -1) +
                        results.length) %
                        results.length,
                    )
                  }
                }}
              />
            </span>
          </label>
          <p role="status">
            <RecordText>{!results.length
              ? 'No matches'
              : q
                ? 'Matching results'
                : 'Suggestions'}</RecordText>
          </p>
          <div id="matches" role="listbox" aria-label="Commands">
            {results.map(([group, verb, target, reason], i) => (
              <React.Fragment key={verb}>
                {results[i - 1]?.[0] !== group && (
                  <p className="signal">{group}</p>
                )}
                <div className="reticle">
                  <div
                    role="option"
                    id={'opt' + i}
                    aria-label={[
                      group,
                      verb,
                      target,
                      reason || 'Available',
                    ].join(', ')}
                    aria-selected={i === index}
                    aria-disabled={!!reason}
                    onClick={() => select(i)}
                  >
                    {verb} · {target} {reason && '— ' + reason}
                  </div>
                </div>
              </React.Fragment>
            ))}
          </div>
        </Sheet>
      )}
    </Screen>
  )
}

export const Commands = () => <Palette />
export const Suggestions = () => <Palette visible />
export const MatchingResults = () => <Palette visible query="flight" />
export const NoMatches = () => <Palette visible query="glacier" />
export const UnavailableAction = () => <Palette visible query="deploy" />
export const KeyboardSelection = () => <Palette visible active={2} />
export const ReviewStop = () => <Palette destination="Stop" />
export const SessionPanel = () => <Palette destination="Inspect" />
export const FullPage = () => <Palette destination="Open full page" />
export const StopReceipt = () => <Palette destination="Stopped" />
