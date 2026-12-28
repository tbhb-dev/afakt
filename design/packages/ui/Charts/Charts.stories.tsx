import React from 'react'
import { barX } from '@observablehq/plot'
import { expect, within } from 'storybook/test'
import { Chart, Plot, Values } from './Charts'

export default { tags: ['experimental'], title: 'Components/Charts', component: Chart }

const queues = [{ host: 'East', jobs: 3 }, { host: 'West', jobs: 6 }]

export const Default = {
  render: () => (
    <Chart title="Queued jobs" finding="West has twice as many waiting jobs as East.">
      <Plot options={() => ({
        height: 140,
        marks: [barX(queues, { x: 'jobs', y: 'host' })],
      })} />
      <Values caption="Jobs by host" headers={['Host', 'Jobs']} rows={queues.map(q => [q.host, q.jobs])} />
    </Chart>
  ),
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    expect(canvas.getByRole('region', { name: 'Queued jobs' }).textContent).toContain('West has twice as many waiting jobs as East.')
  },
}
