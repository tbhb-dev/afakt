import { FixturesIssues as queueIssues, TimesSample as exampleTimes } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsBacklog as backlog } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import { userEvent } from 'storybook/test'
import React from 'react'
import { DataTable } from './DataTable'

export default { title: 'Components/Data table', component: DataTable }
export const Default = () => (
  <div className="designed">
    <DataTable records={queueIssues} snapshot={exampleTimes.snapshot} deadlines={[exampleTimes.firstDue, exampleTimes.secondDue, exampleTimes.due, exampleTimes.fourthDue]} />
  </div>
)
export const Stale = () => (
  <div className="designed">
    <DataTable stale records={queueIssues} snapshot={exampleTimes.snapshot} deadlines={[exampleTimes.firstDue, exampleTimes.secondDue, exampleTimes.due, exampleTimes.fourthDue]} />
  </div>
)

const Queue = () => <Example><DataTable records={queueIssues} snapshot={exampleTimes.snapshot} deadlines={[exampleTimes.firstDue, exampleTimes.secondDue, exampleTimes.due, exampleTimes.fourthDue]} /></Example>
export const Sortable = {
  render: Queue,
  play: activate('.mobile-sort button, [aria-sort] button'),
}
export const Filtered = {
  render: Queue,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await userEvent.type(canvasElement.querySelector('.work-list input')!, 'SG-179')
  },
}
export const Selected = { render: Queue, play: activate('tbody button') }
export const Empty = () => <Example><DataTable records={[]} snapshot={exampleTimes.snapshot} deadlines={[exampleTimes.firstDue, exampleTimes.secondDue, exampleTimes.due, exampleTimes.fourthDue]} /></Example>
export const LongText = () => <Example><DataTable records={backlog} snapshot={exampleTimes.snapshot} deadlines={[exampleTimes.firstDue, exampleTimes.secondDue, exampleTimes.due, exampleTimes.fourthDue]} /></Example>

export const Hover = {
  render: Queue,
  play: interaction('.work-list input', 'hover'),
}

export const Focus = {
  render: Queue,
  play: interaction('.work-list input', 'focus'),
}
