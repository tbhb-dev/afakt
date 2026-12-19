import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { useState, useEffect } from 'react'
import { Screen, Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { Review } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Common actions',
  parameters: { layout: 'fullscreen' },
}
function Actions({ lost = false }) {
  const [state, set] = useState('Ready'),
    [linked, link] = useState(false),
    [draft, edit] = useState(''),
    [exists, create] = useState(false),
    [review, ask] = useState(''),
    [detail, show] = useState(false)
  const pending = state === 'Submitting',
    running = state === 'Verified · Running'
  useEffect(() => {
    if (!pending) return
    const timer = setTimeout(
      () => set(lost ? 'Delivery uncertain' : 'Accepted'),
      1200,
    )
    return () => clearTimeout(timer)
  }, [pending, lost])
  useEffect(() => {
    if (!['Accepted', 'Executing', 'Cancelling'].includes(state)) return
    const timer = setTimeout(
      () =>
        set(
          state === 'Accepted'
            ? 'Executing'
            : state === 'Executing'
              ? 'Verified · Running'
              : 'Cancellation confirmed',
        ),
      1100,
    )
    return () => clearTimeout(timer)
  }, [state])
  return (
    <Screen title="Replay controls">
      <Work />
      <a href="#factory" onClick={() => show(true)}>
        Open factory detail
      </a>
      <section id="factory" className="cell">
        <h2>{detail ? 'Factory' : 'Session'} / Trace reconnect</h2>
        <p>
          <RecordText>Maintainer verified · flightlab/flight · bf02c1a · Last observed
          checkpoint 41</RecordText>
        </p>
        <div role="status"><RecordText>Request FL-82 · {state}</RecordText></div>
        <div className="row">
          <Button
            primary={!running}
            aria-label="Start Trace reconnect"
            disabled={
              !['Ready', 'Cancellation confirmed', 'Stopped'].includes(state)
            }
            onClick={() => set('Submitting')}
          >
            Start
          </Button>
          <Button
            primary={running}
            aria-label="Stop Trace reconnect"
            disabled={!running}
            onClick={() => ask('Stop Trace reconnect')}
          >
            Stop
          </Button>
          {pending && (
            <Button onClick={() => set('Cancelling')}>
              Cancel request FL-82
            </Button>
          )}
          {state === 'Delivery uncertain' && (
            <Button onClick={() => set('No receipt')}>Look up FL-82</Button>
          )}
          {state === 'No receipt' && (
            <Button onClick={() => set('Accepted')}>Retry FL-82</Button>
          )}
          {detail && <Button onClick={() => show(false)}>Close detail</Button>}
        </div>
      </section>
      <section className="cell">
        <h2>Session links</h2>
        <Button onClick={() => link(!linked)}>
          {linked ? 'Remove' : 'Add'} replay baseline
        </Button>
        {exists ? (
          <>
            <label>
              Replay draft
              <span className="reticle"><textarea value={draft} onChange={(e) => edit(e.target.value)} /></span>
            </label>
            <Button onClick={() => ask('Delete replay draft')}>
              Delete replay draft
            </Button>
          </>
        ) : (
          <Button onClick={() => create(true)}>Create replay draft</Button>
        )}
      </section>
      {review && (
        <Review
          action={review}
          close={() => ask('')}
          finish={() => {
            if (review.startsWith('Stop')) set('Stopped')
            else {
              create(false)
              edit('')
            }
            ask('')
          }}
        />
      )}
    </Screen>
  )
}
export const SessionCommands = () => <Actions />
export const LostDelivery = () => <Actions lost />
