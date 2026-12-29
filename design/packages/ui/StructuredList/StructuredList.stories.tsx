import React from 'react'
import { expect } from 'storybook/test'
import { StateChip } from '../StateChip/StateChip'
import { StructuredList, type StructuredListItem } from './StructuredList'

type Context = { canvasElement: HTMLElement; args: { label: string; items: StructuredListItem[] } }

// Check the name, the order, where the parts of each row stand, and that nothing sticks out.
const layout = (stacked: boolean) => ({ canvasElement, args }: Context) => {
  const list = canvasElement.querySelector('dl')!
  expect(list).toHaveAccessibleName(args.label)
  const rows = [...list.children].map((row) => [...row.children].map((part) => part.getBoundingClientRect()))
  expect(rows).toHaveLength(args.items.length)
  const column = rows[0]![1]!.left
  let below = -Infinity
  for (const [label, value, detail] of rows) {
    expect(label!.top).toBeGreaterThanOrEqual(below)
    below = (detail ?? value!).bottom
    if (stacked) {
      expect(value!.top).toBeGreaterThanOrEqual(label!.bottom)
      expect(value!.left).toBe(label!.left)
    } else {
      expect(value!.left).toBeGreaterThanOrEqual(label!.right)
      expect(value!.top).toBeLessThan(label!.bottom)
      expect(value!.left).toBe(column)
    }
    if (detail) {
      expect(detail.top).toBeGreaterThanOrEqual(value!.bottom)
      expect(detail.left).toBe(value!.left)
    }
  }
  for (const element of [document.documentElement, list, ...list.querySelectorAll('dt, dd')]) {
    expect(element.scrollWidth).toBeLessThanOrEqual(element.clientWidth)
  }
}

export default {
  tags: ['experimental'],
  title: 'Components/Structured list',
  component: StructuredList,
  parameters: {
    viewport: { options: {
      phone: { name: 'Phone', styles: { width: '390px', height: '900px' } },
      desktop: { name: 'Desktop', styles: { width: '77rem', height: '48rem' } },
    } },
  },
  globals: { viewport: { value: 'desktop' } },
  play: layout(false),
}

const light = { globals: { mode: 'light' } }
const phone = { globals: { viewport: { value: 'phone' } }, play: layout(true) }
const phoneLight = { ...phone, globals: { ...phone.globals, ...light.globals } }

const lost = <>The server has lost its message bus. <a href="#nats">What to do</a></>
const checks = (nats: React.ReactNode, temporal: React.ReactNode): StructuredListItem[] => [
  { id: 'nats', label: 'NATS', value: nats, detail: lost },
  { id: 'temporal', label: 'Temporal', value: temporal },
]
const profile = (id: string, name: string, harness: string, value: React.ReactNode) => ({
  id, label: <>{name} · <span className="muted">{harness}</span></>, value,
})

export const Names = { args: { label: 'Server', items: [
  { id: 'address', label: 'Address', value: 'https://afakt.example.com' },
  { id: 'version', label: 'Version', value: '0.1.0' },
] } }
export const NamesLight = { ...Names, ...light }
export const NamesPhone = { ...Names, ...phone }
export const NamesPhoneLight = { ...Names, ...phoneLight }

export const FailedFirst = { args: { label: 'Checks', items: checks(
  <StateChip state="Watch">Failed</StateChip>,
  <StateChip state="Ended">Passed</StateChip>,
) } }
export const FailedFirstLight = { ...FailedFirst, ...light }
export const FailedFirstPhone = { ...FailedFirst, ...phone }
export const FailedFirstPhoneLight = { ...FailedFirst, ...phoneLight }

export const OldResults = { args: { label: 'Checks', items: checks('Failed', 'Passed') } }
export const OldResultsLight = { ...OldResults, ...light }
export const OldResultsPhone = { ...OldResults, ...phone }
export const OldResultsPhoneLight = { ...OldResults, ...phoneLight }

export const Profiles = { args: { label: 'LLM profiles', items: [
  profile('work', 'Work', 'Claude Code', <StateChip state="Routine">Ready</StateChip>),
  profile('home', 'Personal', 'Codex', <StateChip state="Watch">Sign-in expired</StateChip>),
] } }
export const ProfilesLight = { ...Profiles, ...light }
export const ProfilesPhone = { ...Profiles, ...phone }
export const ProfilesPhoneLight = { ...Profiles, ...phoneLight }

export const OneRow = { args: { label: 'Server', items: [{ id: 'version', label: 'Version', value: '0.1.0' }] } }
export const OneRowLight = { ...OneRow, ...light }
export const OneRowPhone = { ...OneRow, ...phone }
export const OneRowPhoneLight = { ...OneRow, ...phoneLight }

const long = 'a_workload_name_that_goes_on_and_on_without_a_single_break_'.repeat(3)
export const LongValues = { args: { label: 'Server', items: [
  { id: 'address', label: 'Address', value: `https://afakt.example.com/${long}`, detail: long + long },
  { id: 'name', label: long, value: long },
] } }
export const LongValuesLight = { ...LongValues, ...light }
export const LongValuesPhone = { ...LongValues, ...phone }
export const LongValuesPhoneLight = { ...LongValues, ...phoneLight }
