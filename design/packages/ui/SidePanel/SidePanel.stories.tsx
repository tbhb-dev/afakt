import { FixturesIssues as queueIssues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsBacklog as backlog } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import { expect } from 'storybook/test'
import React from 'react'
import { SidePanel } from './SidePanel'

export default { tags: ['experimental'], title: 'Components/Side panel', component: SidePanel }
export const Default = () => (
  <div className="designed">
    <SidePanel records={queueIssues} />
  </div>
)
export const Unavailable = {
  render: () => <Example page="Conversation"><SidePanel unavailable records={queueIssues} /></Example>,
  play: activate('.designed button[aria-pressed]'),
}

export const Unselected = () => <Example page="Conversation"><SidePanel records={queueIssues} /></Example>
const preview = activate('.designed button[aria-pressed]')
export const Loading = {
  render: () => <Example page="Conversation"><SidePanel pending records={queueIssues} /></Example>,
  play: preview,
}
export const Current = { render: () => <Unselected />, play: preview }
export const LongText = {
  render: () => <Example page="Conversation"><SidePanel records={backlog} /></Example>,
  play: preview,
}

export const Hover = {
  render: () => <Unselected />,
  play: interaction('.designed button[aria-pressed]', 'hover'),
}

export const Focus = {
  render: () => <Unselected />,
  play: interaction('.designed button[aria-pressed]', 'focus'),
}

export const ReadOnly = () => (
  <Example page="Conversation">
    <p className="muted">Thread archived · Draft is read-only</p>
    <SidePanel readOnly records={queueIssues} />
  </Example>
)

export const SuppliedContent = {
  tags: ['test-case'],
  render: () => <SidePanel>Evidence</SidePanel>,
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('complementary').textContent).toBe('Evidence')
  },
}
