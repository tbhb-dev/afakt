import { interaction } from '@afakt/fixtures'
import { activate } from '@afakt/fixtures'
import React from 'react'
import { Sidebar } from './Sidebar'

export default { tags: ['experimental'], title: 'Components/Sidebar', component: Sidebar }
export const Default = () => (
  <div className="designed">
    <Sidebar />
  </div>
)

export const Expanded = () => <div className="designed"><Sidebar initialCompact={false} /></div>
export const Compact = () => <div className="designed"><Sidebar initialCompact /></div>
export const ClosedArea = { render: () => <Expanded />, play: activate('button[aria-controls="Factory"]') }
export const Disabled = { render: () => <Expanded />, play: interaction('nav [aria-disabled]', 'focus') }

export const Hover = {
  render: () => <Compact />,
  play: interaction('nav button[aria-label="Intent"]', 'hover'),
}

export const Focus = {
  render: () => <Compact />,
  play: interaction('nav button[aria-label="Intent"]', 'focus'),
}
