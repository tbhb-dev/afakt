import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { SbC24ComponentGapsHistory as history } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import React from 'react'
import { expect } from 'storybook/test'
import { Sparkline } from './Sparkline'

export default { tags: ['experimental'], title: 'Components/Sparkline', component: Sparkline }
export const Default = () => (
  <div className="designed">
    <Sparkline
      label="Review queue"
      values={[3, 4, 2, null, 5, 7, 6]}
      unit="PRs"
      target={4} reported={exampleTimes.reported}
    />
    <Sparkline
      label="Throughput"
      values={[4, 6, 8, 7, 9, 10, 12]}
      unit="builds/h"
      target={10} reported={exampleTimes.reported}
    />
    <Sparkline
      label="Failure rate"
      values={[null, null, 2]}
      unit="%"
      target={1} reported={exampleTimes.reported}
    />
  </div>
)
Default.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  expect(canvasElement.textContent).toContain('1 missing hourly samples')
}

function trend(series: keyof typeof history) {
  return (
    <Example page="Health and service levels">
      <Sparkline label="Release manifest verification failures across standby registries" values={history[series]} target={4} unit="%" reported={exampleTimes.reported} />
    </Example>
  )
}
export const Rising = () => trend('Rising')
export const Falling = () => trend('Falling')
export const Steady = () => trend('Steady')
export const Gaps = () => trend('Gaps')
export const InsufficientHistory = () => trend('InsufficientHistory')
export const Empty = () => trend('Empty')
