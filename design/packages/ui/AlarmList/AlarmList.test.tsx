import React from 'react'
import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { TimeZoneProvider } from '../Time/Time'
import { AlarmList, type Alarm } from './AlarmList'
import AlarmsAndSummary from './AlarmsAndSummary.example'

afterEach(cleanup)

const readAt = '2026-12-14T14:10:00Z'
const open: Alarm = {
  number: 'A-1', title: 'Disk full', level: 'today', state: 'open', consequence: 'Builds wait.',
  responders: [], tried: [], raised_at: '2026-12-14T12:00:00Z',
}
const show = (alarms: Alarm[], answered = readAt) => render(
  <TimeZoneProvider initial="UTC"><AlarmList alarms={alarms} readAt={answered} /></TimeZoneProvider>,
).container
const rows = (container: Element) => [...container.querySelectorAll('.alarm-list > ol > li')]
const order = (...alarms: Alarm[]) => rows(show(alarms)).map(row => row.querySelector('.record-id')!.textContent)
const field = (alarm: Alarm, name: string) =>
  within(show([alarm])).getByText(name).nextElementSibling!
const agent = (agent_until?: string) => {
  const text = field({ ...open, responders: ['agent'], agent_until }, 'Who has it').textContent
  cleanup()
  return text
}

test('a shelved now alarm stays above an open today alarm, with the end of the shelving', () => {
  const shelved: Alarm = { ...open, number: 'A-2', level: 'now', state: 'shelved', shelved_until: '2026-12-17T14:10:00Z' }
  const [first, second] = rows(show([open, shelved]))
  expect(first.textContent).toContain('Now · Shelved')
  // Three days later at the same time of day, so the date has to be there.
  expect(within(first as HTMLElement).getByText('Shelved until').nextElementSibling!.textContent).toBe('Dec 17, 2026, 14:10 UTC')
  expect(second.textContent).toContain('Today · Open')
  expect(second.textContent).not.toContain('Shelved until')
})

test('the level comes first, then the operator, then the oldest', () => {
  const alarms: Alarm[] = [
    { ...open, number: 'newer', raised_at: '2026-12-14T13:00:00Z' },
    // 12:30 in UTC, although the text sorts after the others.
    { ...open, number: 'older', raised_at: '2026-12-14T14:30:00+02:00' },
    { ...open, number: 'operator', responders: ['agent', 'operator'], raised_at: '2026-12-14T14:00:00Z' },
    { ...open, number: 'now', level: 'now', raised_at: '2026-12-14T14:05:00Z' },
    { ...open, number: 'now, operator', level: 'now', responders: ['operator'], raised_at: '2026-12-14T14:06:00Z' },
  ]
  const before = structuredClone(alarms)
  expect(order(...alarms)).toEqual(['now, operator', 'now', 'operator', 'older', 'newer'])
  expect(alarms).toEqual(before)
})

test('the same instant with another offset keeps the given order', () => {
  const same: Alarm = { ...open, number: 'A-2', raised_at: '2026-12-14T13:00:00+01:00' }
  expect(order(same, open)).toEqual(['A-2', 'A-1'])
  cleanup()
  expect(order(open, same)).toEqual(['A-1', 'A-2'])
})

test('a time that nobody can read hides no alarm', () => {
  expect(order(open, { ...open, number: 'A-2', raised_at: 'yesterday' })).toEqual(['A-2', 'A-1'])
  cleanup()
  // A blank deadline isn't a missing one.
  for (const until of ['soon', '']) expect(agent(until)).toBe('An agent · until Unknown time')
  expect(agent()).toBe('An agent')
})

test('an unreadable end of the shelving or time of the answer hides no alarm', () => {
  const shelved: Alarm = { ...open, number: 'A-2', level: 'now', state: 'shelved', shelved_until: 'later' }
  const agents: Alarm = { ...open, number: 'A-3', responders: ['agent'], agent_until: '2026-12-14T16:00:00Z', raised_at: '2026-12-14T13:00:00Z' }
  const texts = (answered: string) => {
    const list = show([shelved, open, agents], answered)
    const found = [list.querySelector('p')!, ...rows(list)].map(element => element.textContent)
    cleanup()
    return found
  }
  const [, first, ...others] = texts(readAt)
  expect(first).toContain('Shelved untilUnknown time')
  const [asOf, ...unanswered] = texts('just now')
  expect(asOf).toBe('As of Unknown time')
  expect(unanswered).toEqual([first, others[0], others[1].replace('1 h 50 min left, until 16:00', 'until Dec 14, 2026, 16:00')])
  expect(others.map(text => text!.match(/A-\d/)![0])).toEqual(['A-1', 'A-3'])
})

test('the list says who has the alarm', () => {
  for (const [responders, text] of [
    [['operator'], 'You'], [['agent'], 'An agent'], [['operator', 'agent'], 'You and an agent'], [[], 'Nobody yet'],
  ] as [Alarm['responders'], string][]) {
    expect(field({ ...open, responders }, 'Who has it').textContent).toBe(text)
    cleanup()
  }
})

test('the time left counts from when the server answered', () => {
  expect(agent('2026-12-14T16:00:00Z')).toBe('An agent · 1 h 50 min left, until 16:00 UTC')
  expect(agent('2026-12-14T17:00:00+01:00')).toBe('An agent · 1 h 50 min left, until 16:00 UTC')
  expect(agent('2026-12-14T16:10:00Z')).toBe('An agent · 2 h left, until 16:10 UTC')
  expect(agent('2026-12-14T14:10:59Z')).toBe('An agent · less than 1 min left, until 14:10 UTC')
  for (const past of [readAt, '2026-12-14T14:00:00Z']) expect(agent(past)).toBe('An agent · time is up')
  expect(agent('2026-12-15T14:10:00Z')).toBe('An agent · 24 h left, until Dec 15, 2026, 14:10 UTC')
})

test('an agent deadline doesn’t show when no agent has the alarm', () => {
  expect(field({ ...open, responders: ['operator'], agent_until: '2026-12-14T16:00:00Z' }, 'Who has it').textContent).toBe('You')
})

test('what was tried keeps its order', () => {
  const tried = ['Restarted it', 'Moved it']
  expect([...field({ ...open, tried }, 'Tried').querySelectorAll('li')].map(entry => entry.textContent)).toEqual(tried)
  cleanup()
  expect(field(open, 'Tried').textContent).toBe('Nothing yet')
})

test('closed alarms stay out, and without others nobody has to act', () => {
  const closed: Alarm = { ...open, number: 'A-2', state: 'closed' }
  expect(order(closed, open)).toEqual(['A-1'])
  for (const alarms of [[], [closed]]) {
    cleanup()
    expect(show(alarms).textContent).toBe('As of Dec 14, 2026, 14:10 UTCNobody has to act')
  }
})

test('summary entries don’t look like alarms', () => {
  const { container } = render(<AlarmsAndSummary />)
  expect(container.querySelectorAll('.alarm-list .alarm-level svg')).toHaveLength(2)
  const summary = screen.getByRole('heading', { name: 'Summary' }).nextElementSibling!
  const entries = [...summary.children]
  expect(entries).toHaveLength(2)
  expect(entries[0].textContent).toMatch(/Freed disk space.*Deleted 12 old images/)
  expect(entries[1].textContent).toMatch(/Reconnected a workload.*gone for 40 seconds/)
  expect(summary.querySelector('svg, [data-level], [class*="alarm"]')).toBeNull()
  expect(summary.textContent).not.toMatch(/\bNow\b|\bToday\b/)
})

// The compiler checks these. Nothing renders them.
const fields = { number: 'A-1', title: '', consequence: '', responders: [], tried: [], raised_at: readAt }
export const accepted: Alarm[] = [
  { ...fields, level: 'now', state: 'open' },
  { ...fields, level: 'now', state: 'shelved', shelved_until: readAt },
]
export const rejected: Alarm[] = [
  // @ts-expect-error The old levels are gone.
  { ...fields, level: 'high', state: 'open' },
  // @ts-expect-error A summary entry isn't an alarm.
  { ...fields, level: 'summary', state: 'open' },
  // @ts-expect-error A shelved alarm needs an end.
  { ...fields, level: 'now', state: 'shelved' },
]
