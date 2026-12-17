import { interaction } from '../_lib/interaction'
import { backlog } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example, activate } from './story-examples'
import React from 'react'
import { SidePanel } from './side-panel'

export default { title: 'Components/Side panel', component: SidePanel }
export const Default = () => (
  <div className="designed">
    <SidePanel />
  </div>
)
export const Unavailable = {
  render: () => <Example page="Conversation"><SidePanel unavailable /></Example>,
  play: activate('.designed button[aria-pressed]'),
}

export const Unselected = () => <Example page="Conversation"><SidePanel /></Example>
const preview = activate('.designed button[aria-pressed]')
export const Loading = {
  render: () => <Example page="Conversation"><SidePanel pending /></Example>,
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
    <SidePanel readOnly />
  </Example>
)
