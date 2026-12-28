import { RecordText } from '../RecordText/RecordText'
import { expect } from 'storybook/test'
import React from 'react'
import { ScrollArea } from './ScrollArea'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Scroll area',
  component: ScrollArea,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Tab to the viewport and use arrow keys or Page Down to scroll.',
      },
    },
  },
}
const Example = ({ horizontal = false, ...props }) => (
  <ScrollArea horizontal={horizontal} {...props}>
    <div className={horizontal ? 'rx-row' : 'rx-stack'}>
      {issues.map((i) => (
        <div
          key={i.id}
          style={{ whiteSpace: horizontal ? 'nowrap' : 'normal' }}
        >
          <RecordText>{i.id} · {i.title}</RecordText>
        </div>
      ))}
    </div>
  </ScrollArea>
)
export const Default = {
  render: () => <Example />,
  play: async ({ canvas }) => {
    const viewport = canvas.getByText(issues[0].id).closest('[tabindex]')
    await expect(viewport).toHaveAttribute('tabindex', '0')
  },
}
export const Horizontal = () => <Example horizontal />
export const AlwaysVisible = () => <Example type="always" />
export const Hover = {
  render: () => <Example />,
  play: interaction('.rx-viewport', 'hover'),
}
export const Focus = {
  render: () => <Example />,
  play: interaction('.rx-viewport', 'focus'),
}
