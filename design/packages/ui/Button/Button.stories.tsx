import { interaction } from '@afakt/fixtures'
import { FixturesIssues as issues } from '@afakt/fixtures'
import React from 'react'
import { Button } from './Button'

export default {
  title: 'Components/Button',
  component: Button,
  tags: ['autodocs'],
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Keep the primary button quiet with a bold label and a gray 12 outline. Tab to focus and press Enter or Space to activate.',
      },
    },
  },
}
export const Default = () => (
  <div className="row">
    <Button primary>Submit for refinement</Button>
    <Button>Cancel</Button>
    <Button disabled>Submit</Button>
  </div>
)

export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Primary = () => <Button primary>Submit <code>{issues[0].id}</code></Button>
export const Disabled = () => <Button disabled>Submit</Button>
export const Loading = () => (
  <Button aria-busy disabled>
    Submitting <code>{issues[0].id}</code>…
  </Button>
)
export const AsLink = () => (
  <Button asChild className="issue-title">
    <a href={'#' + issues[0].id}>{issues[0].title}</a>
  </Button>
)
