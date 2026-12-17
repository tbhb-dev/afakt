import { interaction } from '../_lib/interaction'
import { backlog } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example, activate } from './story-examples'
import { userEvent } from 'storybook/test'
import React from 'react'
import { WorkTableList } from './work-table-list'

export default { title: 'Components/Work table list', component: WorkTableList }
export const Default = () => (
  <div className="designed">
    <WorkTableList />
  </div>
)
export const Stale = () => (
  <div className="designed">
    <WorkTableList stale />
  </div>
)

const Queue = () => <Example><WorkTableList /></Example>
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
export const Empty = () => <Example><WorkTableList records={[]} /></Example>
export const LongText = () => <Example><WorkTableList records={backlog} /></Example>

export const Hover = {
  render: Queue,
  play: interaction('.work-list input', 'hover'),
}

export const Focus = {
  render: Queue,
  play: interaction('.work-list input', 'focus'),
}
