import { interaction } from '@afakt/fixtures'
import { FixturesIssues as issues } from '@afakt/fixtures'
import React from 'react'
import { Tabs } from './Tabs'

export default {
  tags: ['experimental'],
  title: 'Components/Tabs',
  component: Tabs,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Use Left and Right to move between tabs. In manual mode press Enter or Space to select.',
      },
    },
  },
}
const Example = (props: Partial<React.ComponentProps<typeof Tabs>>) => (
  <div className="row">
    <Tabs
      {...props}
      label="Issue details"
      items={{
        Overview: issues[0].title,
        Activity: 'Ada moved SG-184 to Refinement.',
        Dependencies: 'No open dependencies.',
      }}
    />
  </div>
)

export const Default = () => <Example />
export const Activity = () => <Example defaultValue="Activity" />
export const Disabled = () => <Example disabled="Activity" />
export const Manual = () => <Example manual />

export const Focus = {
  render: () => <Example />,
  play: interaction('button', 'focus'),
}
export const Hover = {
  render: () => <Example />,
  play: interaction('button', 'hover'),
}
