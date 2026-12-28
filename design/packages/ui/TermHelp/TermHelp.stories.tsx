import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsDefinition as definition } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import { expect, userEvent, within } from 'storybook/test'
import React from 'react'
import { TermHelp } from './TermHelp'

export default { tags: ['experimental'], title: 'Components/Tooltip and term help', component: TermHelp }
export const Default = () => (
  <div className="designed">
    <p>
      Launch eligibility{' '}
      <TermHelp
        term="launch eligibility"
        definition="A fresh check of blockers, permissions and available capacity before a run starts."
      />
    </p>
  </div>
)
Default.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  expect(within(canvasElement).getByRole('button', { name: 'Define launch eligibility' })).toBeInTheDocument()
}

export const Closed = () => (
  <Example page="Reading a document">
    <p>Release manifest <TermHelp term="release manifest" definition={definition} /></p>
  </Example>
)
const show = interaction('.designed button', 'focus')
export const Visible = { render: () => <Closed />, play: show }
export const Dismissed = {
  render: () => <Closed />,
  play: async (context: Parameters<typeof show>[0]) => {
    await show(context)
    await userEvent.keyboard('{Escape}')
  },
}

export const Hover = {
  render: () => <Closed />,
  play: interaction('.designed button', 'hover'),
}

export const Focus = {
  render: () => <Closed />,
  play: interaction('.designed button', 'focus'),
}
