import { interaction } from '../_lib/interaction'
import { definition } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example } from './story-examples'
import { userEvent } from 'storybook/test'
import React from 'react'
import { TermHelp } from './term-help'

export default { title: 'Components/Term help', component: TermHelp }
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
