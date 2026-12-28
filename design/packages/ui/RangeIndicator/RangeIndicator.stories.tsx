import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import { expect } from 'storybook/test'
import React from 'react'
import { RangeIndicator } from './RangeIndicator'

export default {
  tags: ['experimental'],
  title: 'Components/Range indicator',
  component: RangeIndicator,
}
export const Default = () => (
  <div className="designed">
    <RangeIndicator name="Author" value={17} target={[10, 30]} lastGood={exampleTimes.lastGood} />
    <RangeIndicator name="Review" value={74} target={45} lastGood={exampleTimes.lastGood} />
    <RangeIndicator name="Fix" value={22} lastGood={exampleTimes.lastGood} />
    <RangeIndicator name="Merge" value={null} target={15} lastGood={exampleTimes.lastGood} />
  </div>
)

export const Target = () => <Example><RangeIndicator name="Review" value={28} target={45} lastGood={exampleTimes.lastGood} /></Example>
export const Interval = () => <Example><RangeIndicator name="Build" value={18} target={[10, 25]} lastGood={exampleTimes.lastGood} /></Example>
export const AboveScale = () => <Example><RangeIndicator name="Release review" value={91} target={45} lastGood={exampleTimes.lastGood} /></Example>
export const BelowScale = () => <Example><RangeIndicator name="Time remaining" value={-6} target={10} lastGood={exampleTimes.lastGood} /></Example>
export const TargetUnset = () => <Example><RangeIndicator name={release} value={21} lastGood={exampleTimes.lastGood} /></Example>
export const Unknown = {
  render: () => <Example><RangeIndicator name="Merge" value={null} target={15} lastGood={exampleTimes.lastGood} /></Example>,
  play: async ({ canvasElement }) => {
    // Only the indicator, without the page around it.
    await expect(canvasElement.querySelector('.designed')).toHaveTextContent('Unknown')
  },
}

export const FreeSlots = () => (
  <Example page="Hosts">
    <RangeIndicator name="Free capacity" value={12} target={18} unit="slots" lastGood={exampleTimes.lastGood} />
  </Example>
)
