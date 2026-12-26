import React from 'react'
import { expect, fn, within } from 'storybook/test'
import { SbC10PatternsRecords as records } from '@afakt/fixtures'
import { LinkedRecords } from './LinkedRecords'

export default { tags: ['experimental'], title: 'Components/Linked records', component: LinkedRecords }

function Example({ stale = false }) {
  const [selected, select] = React.useState<number>()
  return <>
    <LinkedRecords items={records} stale={stale} inspect={select} />
    <div role="status">{selected !== undefined && records[selected].title}</div>
  </>
}

export const Default = () => <Example />
export const Stale = {
  render: () => <Example stale />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await expect(within(canvasElement).getByRole('button', { name: /^Run, RUN-48,/ })).toHaveTextContent('Unknown')
  },
}

const release = {
  title: 'Release', state: 'Open', values: {},
  relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
}

export const WatchAndDecision = {
  tags: ['test-case'],
  render: () => <LinkedRecords items={[
    { ...release, id: 'R1', kind: 'Run', mark: 'Watch' },
    { ...release, id: 'P1', kind: 'Plan', mark: 'Decision' },
  ]} stale={false} inspect={fn()} />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('button', { name: 'Run, R1, Release, Open, Watch' })).toHaveTextContent('Watch')
    await expect(canvas.getByRole('button', { name: 'Plan, P1, Release, Open, Decision' })).toHaveTextContent('Decision')
  },
}
