import React from 'react'
import { useState } from 'react'
import { expect, within } from 'storybook/test'
import { Screen, Stamp, Work } from '@afakt/fixtures'
import { SbC08PatternsIssue as issue } from '@afakt/fixtures'
import { AlarmsReadAt as readAt, AlarmsTriage as triage } from '@afakt/fixtures'
import { AlarmList, type Alarm } from '../AlarmList/AlarmList'
import { Button } from '../Button/Button'
export default {
  tags: ['draft'],
  title: 'Patterns/Inbox and triage',
  parameters: { layout: 'fullscreen' },
}
function Queue({ initial = 'Ready', alarms = [] }: { initial?: string; alarms?: Alarm[] }) {
  const count = (level: Alarm['level']) => alarms.filter(alarm => alarm.level === level && alarm.state !== 'closed').length
  const [status, set] = useState(initial),
    [version, rev] = useState(7)
  const [filter, search] = useState('')
  const unknown = status === 'Unknown'
  return (
    <Screen title="Incident triage" scope="Alarms" counts={{ now: count('now'), today: count('today') }}>
      {alarms.length > 0 && (
        <section>
          <h2>Alarms</h2>
          <AlarmList alarms={alarms} readAt={readAt} />
        </section>
      )}
      <section className="cell">
        <h2>Decision queue</h2>
        <label>
          Filter requests
          <span className="reticle"><input value={filter} onChange={(e) => search(e.target.value)} /></span>
        </label>
        {filter && !issue.title.toLowerCase().includes(filter.toLowerCase()) ? (
          <Button onClick={() => search('')}>No matches · Clear filter</Button>
        ) : status === 'Loading' ? (
          <p aria-busy>Loading evidence…</p>
        ) : status === 'Empty' ? (
          <p>No requests</p>
        ) : (
          <>
            <p>
              Decision · Grant replay workers read access to winter traces until{' '}
              <Stamp m={60} />. Decline keeps replay paused.
            </p>
            <Work record={{ ...issue, revision: version }} />
            <p>
              Trace policy · Independent maintainer required. Dry run reads only
              the winter archive. Verify the access log. Revoke the grant within
              one hour to undo.
            </p>
            <div role="status">
              {unknown ? (
                <>
                  Unknown · Trace ledger missing. Last good <Stamp m={-10} />
                </>
              ) : (
                status
              )}
            </div>
            {unknown && (
              <Button onClick={() => set('Ready')}>Retry ledger read</Button>
            )}
            {status === 'Uncertain' && (
              <Button onClick={() => set('No receipt · Retry permitted')}>
                Look up receipt GR-91
              </Button>
            )}
            {status.includes('changed') && (
              <Button
                onClick={() => {
                  rev(8)
                  set('Fresh evidence · Scope narrowed to December traces')
                }}
              >
                Refresh proof
              </Button>
            )}
            <div className="row">
              {['Approve', 'Decline'].map((choice) => (
                <Button
                  key={choice}
                  disabled={
                    unknown ||
                    /Uncertain|changed|Denied|Accepted|Declined/.test(status)
                  }
                  onClick={() => {
                    if (status === 'Self approval')
                      return set('Denied · Requester cannot approve')
                    if (status === 'Expired role')
                      return set('Denied · Maintainer role expired')
                    if (status === 'Concurrent update')
                      return set('Revision changed · Consent invalid')
                    if (status === 'Delivery loss') return set('Uncertain')
                    if (choice === 'Decline') return set('Declined · No grant')
                    set('Accepted · Execution pending')
                    setTimeout(
                      () => set('Accepted · Executed · Verifying'),
                      750,
                    )
                    setTimeout(
                      () => set('Accepted · Executed · Verified · GR-91'),
                      1600,
                    )
                  }}
                >
                  {choice} r{version}
                </Button>
              ))}
            </div>
          </>
        )}
      </section>
      <p>
        Watch · Scheduler retries late migration at <Stamp m={15} />. No
        intervention needed.
      </p>
      <p>
        Record · Trace export received <Stamp date />
      </p>
    </Screen>
  )
}
export const RankedScope = () => <Queue alarms={triage} />
RankedScope.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  const canvas = within(canvasElement)
  const levels = [...canvasElement.querySelectorAll('.alarm-list .alarm-badge')].map(badge => badge.textContent)
  expect(levels).toEqual(['Now · Shelved', 'Today · Open', 'Today · Open'])
  expect(canvas.getByRole('region', { name: 'Alarm counts' }).textContent).toBe('FactoryNow 1Today 2')
  expect(canvas.getByText('Decision queue')).toBeInTheDocument()
}
export const Empty = () => <Queue initial="Empty" />
export const Loading = () => <Queue initial="Loading" />
export const Unknown = () => <Queue initial="Unknown" />
export const SelfApproval = () => <Queue initial="Self approval" />
export const ExpiredRole = () => <Queue initial="Expired role" />
export const ConcurrentUpdate = () => <Queue initial="Concurrent update" />
export const DeliveryLoss = () => <Queue initial="Delivery loss" />
