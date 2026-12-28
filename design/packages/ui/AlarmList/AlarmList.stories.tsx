import React from 'react'
import { expect, within } from 'storybook/test'
import { AlarmsLevelsAndStates as levelsAndStates, AlarmsReadAt as readAt } from '@afakt/fixtures'
import { AlarmsDates as dates, AlarmsLongText as longText, AlarmsWhoHasIt as whoHasIt } from '@afakt/fixtures'
import { TimeZoneProvider } from '../Time/Time'
import { AlarmList, type Alarm } from './AlarmList'
import Example from './AlarmsAndSummary.example'

export default { tags: ['experimental'], title: 'Components/Alarm list', component: AlarmList }

export const LevelsAndStates = () => <AlarmList alarms={levelsAndStates} readAt={readAt} />
export const WhoHasIt = () => <AlarmList alarms={whoHasIt} readAt={readAt} />
export const Dates = () => <AlarmList alarms={dates} readAt={readAt} />
export const LongText = () => <AlarmList alarms={longText} readAt={readAt} />
export const NobodyHasToAct = () => <AlarmList alarms={levelsAndStates.filter(alarm => alarm.state === 'closed')} readAt={readAt} />
export const AlarmsAndSummary = () => <Example />
AlarmsAndSummary.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  expect(canvasElement.querySelectorAll('.alarm-list .alarm-level svg')).toHaveLength(2)
  const summary = within(canvasElement).getByRole('heading', { name: 'Summary' }).nextElementSibling!
  const entries = [...summary.children]
  expect(entries).toHaveLength(2)
  expect(entries[0].textContent).toMatch(/Freed disk space.*Deleted 12 old images/)
  expect(entries[1].textContent).toMatch(/Reconnected a workload.*gone for 40 seconds/)
  expect(summary.querySelector('svg, [data-level], [class*="alarm"]')).toBeNull()
  expect(summary.textContent).not.toMatch(/\bNow\b|\bToday\b/)
}

const tReadAt = '2026-12-14T14:10:00Z'
const tOpen: Alarm = {
  number: 'A-1', title: 'Disk full', level: 'today', state: 'open', consequence: 'Builds wait.',
  responders: [], tried: [], raised_at: '2026-12-14T12:00:00Z',
}
const rows = (el: Element) => [...el.querySelectorAll('.alarm-list > ol > li')]
const ids = (el: Element) => rows(el).map(row => row.querySelector('.record-id')!.textContent)
const field = (el: Element, name: string) => within(el as HTMLElement).getByText(name).nextElementSibling!
const box = (el: HTMLElement, key: string) => el.querySelector(`[data-case="${key}"]`)!
const inUtc = (alarms: Alarm[], answered = tReadAt) => <TimeZoneProvider initial="UTC"><AlarmList alarms={alarms} readAt={answered} /></TimeZoneProvider>
const tShelved: Alarm = { ...tOpen, number: 'A-2', level: 'now', state: 'shelved', shelved_until: '2026-12-17T14:10:00Z' }
const tRanked: Alarm[] = [
  { ...tOpen, number: 'newer', raised_at: '2026-12-14T13:00:00Z' },
  { ...tOpen, number: 'older', raised_at: '2026-12-14T14:30:00+02:00' },
  { ...tOpen, number: 'operator', responders: ['agent', 'operator'], raised_at: '2026-12-14T14:00:00Z' },
  { ...tOpen, number: 'now', level: 'now', raised_at: '2026-12-14T14:05:00Z' },
  { ...tOpen, number: 'now, operator', level: 'now', responders: ['operator'], raised_at: '2026-12-14T14:06:00Z' },
]
const tRankedBefore = structuredClone(tRanked)
const tSame: Alarm = { ...tOpen, number: 'A-2', raised_at: '2026-12-14T13:00:00+01:00' }
const tBadShelved: Alarm = { ...tOpen, number: 'A-2', level: 'now', state: 'shelved', shelved_until: 'later' }
const tAgents: Alarm = { ...tOpen, number: 'A-3', responders: ['agent'], agent_until: '2026-12-14T16:00:00Z', raised_at: '2026-12-14T13:00:00Z' }
const tClosed: Alarm = { ...tOpen, number: 'A-2', state: 'closed' }
const orderingCases = {
  shelved: [tOpen, tShelved], ranked: tRanked, same1: [tSame, tOpen], same2: [tOpen, tSame],
  closed: [tClosed, tOpen], empty: [] as Alarm[], onlyClosed: [tClosed],
}
export const OrderingAndShelving = {
  tags: ['test-case'],
  render: () => <>{Object.entries(orderingCases).map(([k, list]) => <div key={k} data-case={k}>{inUtc(list)}</div>)}</>,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const [first, second] = rows(box(canvasElement, 'shelved'))
    expect(first.textContent).toContain('Now · Shelved')
    expect(field(first, 'Shelved until').textContent).toBe('Dec 17, 2026, 14:10 UTC')
    expect(second.textContent).toContain('Today · Open')
    expect(second.textContent).not.toContain('Shelved until')
    expect(ids(box(canvasElement, 'ranked'))).toEqual(['now, operator', 'now', 'operator', 'older', 'newer'])
    expect(tRanked).toEqual(tRankedBefore)
    expect(ids(box(canvasElement, 'same1'))).toEqual(['A-2', 'A-1'])
    expect(ids(box(canvasElement, 'same2'))).toEqual(['A-1', 'A-2'])
    expect(ids(box(canvasElement, 'closed'))).toEqual(['A-1'])
    for (const k of ['empty', 'onlyClosed']) expect(box(canvasElement, k).textContent).toBe('As of Dec 14, 2026, 14:10 UTCNobody has to act')
  },
}
const agentCases: [string | undefined, string][] = [
  ['soon', 'An agent · until Unknown time'], ['', 'An agent · until Unknown time'], [undefined, 'An agent'],
  ['2026-12-14T16:00:00Z', 'An agent · 1 h 50 min left, until 16:00 UTC'], ['2026-12-14T17:00:00+01:00', 'An agent · 1 h 50 min left, until 16:00 UTC'],
  ['2026-12-14T16:10:00Z', 'An agent · 2 h left, until 16:10 UTC'], ['2026-12-14T14:10:59Z', 'An agent · less than 1 min left, until 14:10 UTC'],
  [tReadAt, 'An agent · time is up'], ['2026-12-14T14:00:00Z', 'An agent · time is up'], ['2026-12-15T14:10:00Z', 'An agent · 24 h left, until Dec 15, 2026, 14:10 UTC'],
]
const responderCases: [Alarm['responders'], string][] = [
  [['operator'], 'You'], [['agent'], 'An agent'], [['operator', 'agent'], 'You and an agent'], [[], 'Nobody yet'],
]
const fieldCases: Record<string, [Alarm[], string?]> = {
  badRaised: [[tOpen, { ...tOpen, number: 'A-2', raised_at: 'yesterday' }]],
  okAnswer: [[tBadShelved, tOpen, tAgents]], badAnswer: [[tBadShelved, tOpen, tAgents], 'just now'],
  opDeadline: [[{ ...tOpen, responders: ['operator'], agent_until: '2026-12-14T16:00:00Z' }]],
  tried: [[{ ...tOpen, tried: ['Restarted it', 'Moved it'] }]], noTried: [[tOpen]],
}
export const FieldsAndBadTimes = {
  tags: ['test-case'],
  render: () => <>
    {Object.entries(fieldCases).map(([k, [list, at]]) => <div key={k} data-case={k}>{inUtc(list, at)}</div>)}
    {responderCases.map(([responders], i) => <div key={`r${i}`} data-case={`r${i}`}>{inUtc([{ ...tOpen, responders }])}</div>)}
    {agentCases.map(([agent_until], i) => <div key={`a${i}`} data-case={`a${i}`}>{inUtc([{ ...tOpen, responders: ['agent'], agent_until }])}</div>)}
  </>,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    expect(ids(box(canvasElement, 'badRaised'))).toEqual(['A-2', 'A-1'])
    const listTexts = (k: string) => [box(canvasElement, k).querySelector('p')!, ...rows(box(canvasElement, k))].map(e => e.textContent)
    const [, first, ...others] = listTexts('okAnswer')
    expect(first).toContain('Shelved untilUnknown time')
    const [asOf, ...unanswered] = listTexts('badAnswer')
    expect(asOf).toBe('As of Unknown time')
    expect(unanswered).toEqual([first, others[0], others[1]!.replace('1 h 50 min left, until 16:00', 'until Dec 14, 2026, 16:00')])
    expect(others.map(t => t!.match(/A-\d/)![0])).toEqual(['A-1', 'A-3'])
    expect(field(box(canvasElement, 'opDeadline'), 'Who has it').textContent).toBe('You')
    expect([...field(box(canvasElement, 'tried'), 'Tried').querySelectorAll('li')].map(e => e.textContent)).toEqual(['Restarted it', 'Moved it'])
    expect(field(box(canvasElement, 'noTried'), 'Tried').textContent).toBe('Nothing yet')
    for (const [i, [, expected]] of responderCases.entries()) expect(field(box(canvasElement, `r${i}`), 'Who has it').textContent).toBe(expected)
    for (const [i, [, expected]] of agentCases.entries()) expect(field(box(canvasElement, `a${i}`), 'Who has it').textContent).toBe(expected)
  },
}

// The compiler checks these. Nothing renders them.
function typeChecks() {
  const fields = { number: 'A-1', title: '', consequence: '', responders: [], tried: [], raised_at: tReadAt }
  const accepted: Alarm[] = [
    { ...fields, level: 'now', state: 'open' },
    { ...fields, level: 'now', state: 'shelved', shelved_until: tReadAt },
  ]
  const rejected: Alarm[] = [
    // @ts-expect-error The old levels are gone.
    { ...fields, level: 'high', state: 'open' },
    // @ts-expect-error A summary entry isn't an alarm.
    { ...fields, level: 'summary', state: 'open' },
    // @ts-expect-error A shelved alarm needs an end.
    { ...fields, level: 'now', state: 'shelved' },
  ]
  return { accepted, rejected }
}
void typeChecks
