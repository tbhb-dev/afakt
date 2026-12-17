import { release } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example } from './story-examples'
import React from 'react'
import { RangeIndicator } from './range-indicator'

export default {
  title: 'Components/Range indicator',
  component: RangeIndicator,
}
export const Default = () => (
  <div className="designed">
    <RangeIndicator name="Author" value={17} target={[10, 30]} />
    <RangeIndicator name="Review" value={74} target={45} />
    <RangeIndicator name="Fix" value={22} />
    <RangeIndicator name="Merge" value={null} target={15} />
  </div>
)

export const Target = () => <Example><RangeIndicator name="Review" value={28} target={45} /></Example>
export const Interval = () => <Example><RangeIndicator name="Build" value={18} target={[10, 25]} /></Example>
export const AboveScale = () => <Example><RangeIndicator name="Release review" value={91} target={45} /></Example>
export const BelowScale = () => <Example><RangeIndicator name="Time remaining" value={-6} target={10} /></Example>
export const TargetUnset = () => <Example><RangeIndicator name={release} value={21} /></Example>
export const Unknown = () => <Example><RangeIndicator name="Merge" value={null} target={15} /></Example>

export const FreeSlots = () => (
  <Example page="Hosts">
    <RangeIndicator name="Free capacity" value={12} target={18} unit="slots" />
  </Example>
)
