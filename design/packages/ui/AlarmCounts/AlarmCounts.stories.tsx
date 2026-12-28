import React from 'react'
import { expect } from 'storybook/test'
import { AlarmCounts } from './AlarmCounts'

export default { tags: ['experimental'], title: 'Components/Alarm counts', component: AlarmCounts }

const statusText = (el: HTMLElement) => el.querySelector('[role=status]')!.textContent

export const ByLevel = () => <AlarmCounts counts={{ now: 1, today: 2 }} />
ByLevel.play = ({ canvasElement }: { canvasElement: HTMLElement }) => expect(statusText(canvasElement)).toBe('Now 1Today 2')
export const NobodyHasToAct = () => <AlarmCounts counts={{ now: 0, today: 0 }} />
NobodyHasToAct.play = ({ canvasElement }: { canvasElement: HTMLElement }) => expect(statusText(canvasElement)).toBe('Nobody has to act')
export const Unknown = () => <AlarmCounts />
Unknown.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  expect(statusText(canvasElement)).toContain('Alarms unknown')
  expect(statusText(canvasElement)).not.toMatch(/\d|Nobody/)
}
const invalid = [undefined, null, NaN, -1, 1.5]
export const InvalidAndSingleLevel = {
  tags: ['test-case'],
  render: () => <>{invalid.map((today, i) => <div key={i} data-case={i}><AlarmCounts counts={{ now: 0, today: today as number }} /></div>)}<div data-case="today"><AlarmCounts counts={{ now: 0, today: 3 }} /></div></>,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    for (const i of invalid.keys()) expect(statusText(canvasElement.querySelector(`[data-case="${i}"]`)!)).toContain('Alarms unknown')
    expect(statusText(canvasElement.querySelector('[data-case="today"]')!)).toBe('Today 3')
  },
}

// The compiler checks these. Nothing renders them.
function typeChecks() {
  return [
    // @ts-expect-error The old levels are gone.
    <AlarmCounts counts={{ high: 1, medium: 0, low: 0 }} />,
    // @ts-expect-error A summary entry isn't an alarm.
    <AlarmCounts counts={{ now: 1, today: 0, summary: 2 }} />,
    // @ts-expect-error Each level needs its count.
    <AlarmCounts counts={{ now: 1 }} />,
  ]
}
void typeChecks
