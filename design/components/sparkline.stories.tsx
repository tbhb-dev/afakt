import { history } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example } from './story-examples'
import React from 'react'
import { Sparkline } from './sparkline'

export default { title: 'Components/Sparkline', component: Sparkline }
export const Default = () => (
  <div className="designed">
    <Sparkline
      label="Review queue"
      values={[3, 4, 2, null, 5, 7, 6]}
      unit="PRs"
      target={4}
    />
    <Sparkline
      label="Throughput"
      values={[4, 6, 8, 7, 9, 10, 12]}
      unit="builds/h"
      target={10}
    />
    <Sparkline
      label="Failure rate"
      values={[null, null, 2]}
      unit="%"
      target={1}
    />
  </div>
)

function trend(series: keyof typeof history) {
  return (
    <Example page="Health and service levels">
      <Sparkline label="Release manifest verification failures across standby registries" values={history[series]} target={4} unit="%" />
    </Example>
  )
}
export const Rising = () => trend('Rising')
export const Falling = () => trend('Falling')
export const Steady = () => trend('Steady')
export const Gaps = () => trend('Gaps')
export const InsufficientHistory = () => trend('InsufficientHistory')
export const Empty = () => trend('Empty')
