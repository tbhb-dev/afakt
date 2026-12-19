import { RecordText } from '../RecordText/RecordText'
import { SbC31PatternStatesALongReason as longReason } from '@afakt/fixtures'
import React from 'react'
import { useState, useRef } from 'react'
import { Screen, Count, Stamp, Work } from '@afakt/fixtures'
import { SbC08PatternsIssue as issue } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { Composer } from '../Conversation/Conversation'
export default {
  tags: ['draft'],
  title: 'Patterns/Live updates and return',
  parameters: { layout: 'fullscreen' },
}
function Route({
  inferred = false,
  stageName = 'All',
  refreshed = false,
  inserted = false,
  detail = false,
  delegation = 'Trace reader',
  instruction = '',
  focus = false,
}) {
  const [stage, filter] = useState(stageName),
    [fresh, refresh] = useState(refreshed),
    [added, add] = useState(inserted),
    [selected, select] = useState(detail ? issue.title : ''),
    [grant, change] = useState(delegation),
    [note, record] = useState(instruction)
  const rows = [
    [issue.title, fresh ? 'Verify' : 'Build'],
    ['Winter headings', 'Verify'],
    ...(added ? [['Checkpoint archive', 'Build']] : []),
  ]
  const visible = rows.filter((r) => stage === 'All' || r[1] === stage)
  const scroll = useRef(0)
  const heading = useRef<HTMLHeadingElement>(null)
  const row = useRef<HTMLButtonElement | null>(null)
  React.useEffect(() => {
    if (detail) heading.current?.focus()
  }, [detail])
  const outside = selected && !visible.some((r) => r[0] === selected)
  return (
    <Screen title="Delivery route" counts={{ 'Active alarms': +fresh }}>
      <section className="cell">
        <div className="row">
          {Object.entries({
            'Free slots': 2,
            Ready: 4,
            'Can start': 2,
            Overdue: 1,
            Pending: 1,
            Missing: 1,
          }).map(([label, n]) => (
            <Count key={label} label={label} n={n} />
          ))}
        </div>
        <p>
          <RecordText>Oldest wait 19 min · Last hour ·</RecordText> <Stamp /> <RecordText>· Coverage 8 / 10 items</RecordText>
        </p>
        <p>
          <RecordText>Final merges 4 / 8 · Verified rollouts 3 / 4 · Observed acceptance
          Unknown (0 / 0)</RecordText>
        </p>
      </section>
      <div className="row stages">
        {['All', 'Build', 'Verify'].map((s) => (
          <Button
            key={s}
            autoFocus={focus && stageName === s}
            aria-pressed={stage === s}
            onClick={() => filter(s)}
          >
            ◇ {s}
          </Button>
        ))}
      </div>
      <div className="row">
        <span role="status">
          <Count label="Matching" n={visible.length} />
        </span>
        <Button disabled={fresh} onClick={() => refresh(true)}>
          Refresh route
        </Button>
        {fresh && (
          <Button aria-disabled={added} onClick={() => add(true)}>
            {added ? 'Up to date' : 'Show new items'}
          </Button>
        )}
      </div>
      {fresh && (
        <div className="warn">
          <AlarmBadge priority={2} cause="Lease renewal due" count="Signing" />
        </div>
      )}
      {visible.map(([name, s]) => (
        <div className="cell" key={name}>
          <p>Stage · {s}</p>
          <Button
            onClick={(e) => {
              row.current = e.currentTarget
              scroll.current = e.currentTarget.closest('main')!.scrollTop
              select(name)
              requestAnimationFrame(() => heading.current?.focus())
            }}
          >
            {name}
          </Button>
        </div>
      ))}
      <section
        className="cell"
        hidden={!selected}
        style={!selected ? { display: 'none' } : undefined}
      >
        <h2 ref={heading} tabIndex={-1}>
          {selected} {outside && '· Outside the filter'}
        </h2>
        <Button
          onClick={() => {
            select('')
            ;(row.current?.isConnected
              ? row.current
              : document.querySelector<HTMLButtonElement>(
                  '.stages [aria-pressed=true]',
                )
            )?.focus({ preventScroll: true })
            document.querySelector('main')!.scrollTop = scroll.current
          }}
        >
          Back
        </Button>
        <Work record={{ ...issue, title: selected }} />
        <p>
          <RecordText>{inferred
            ? 'Inferred target · Last four release windows · Forecast v3'
            : 'Stated target · Release plan v7'}{' '}
          · 6 merges per hour · Actual 4 from final merge receipts.</RecordText>
        </p>
        <p>
          <RecordText>Replay audit · {grant} · Budget 8 / 20 min · Expires{' '}</RecordText>
          <Stamp m={grant === 'Renewed' ? 120 : 60} />
        </p>
        <div className="row">
          {['Narrow', 'Renew', 'Revoke'].map((a, i) => (
            <Button
              key={a}
              disabled={grant === 'Revoked'}
              onClick={() => change(['Winter only', 'Renewed', 'Revoked'][i])}
            >
              {a} replay access
            </Button>
          ))}
        </div>
        {note && <p role="status">Operator · {note}</p>}
        <Composer send={record} label="Steer this session" />
      </section>
    </Screen>
  )
}

export const LiveRoute = () => <Route />
export const StageFilter = () => <Route stageName="Build" focus />
export const NewItemsWaiting = () => <Route refreshed />
export const NewItemsShown = () => <Route refreshed inserted />
export const OutsideFilter = () => (
  <Route stageName="Build" refreshed detail />
)
export const TargetAndDelegation = () => <Route detail />
export const InstructionRecorded = () => (
  <Route detail instruction={longReason} />
)
export const NarrowedAccess = () => <Route detail delegation="Winter only" />
export const RenewedAccess = () => <Route detail delegation="Renewed" />
export const RevokedAccess = () => <Route detail delegation="Revoked" />

export const InferredTarget = () => <Route detail inferred />

export const EmptyStage = () => <Route stageName="Build" refreshed />
