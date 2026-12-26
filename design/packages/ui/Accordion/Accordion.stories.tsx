import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { expect, within } from 'storybook/test'
import { Accordion } from './Accordion'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Accordion',
  component: Accordion,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Arrow keys move between headings. Enter or Space expands a section.',
      },
    },
  },
}

import { Accordion as R } from 'radix-ui'
const Example = (props: React.ComponentProps<typeof Accordion>) => (
  <Accordion {...props}>
    {issues.slice(0, 3).map((i) => (
      <R.Item key={i.id} value={i.id}>
        <R.Header>
          <span className="reticle">
            <R.Trigger className="rx-item">
              <RecordText>{i.id} · {i.title}</RecordText>
            </R.Trigger>
          </span>
        </R.Header>
        <R.Content>
          {i.phase} · {i.assignee}
        </R.Content>
      </R.Item>
    ))}
  </Accordion>
)
export const Default = () => <Example type="single" collapsible />
export const Open = () => <Example type="single" defaultValue={issues[0].id} />
export const Multiple = () => (
  <Example type="multiple" defaultValue={issues.slice(0, 2).map((i) => i.id)} />
)
export const Disabled = () => <Example type="single" disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
export const HorizontalOrientation = {
  tags: ['test-case'],
  render: () => <Accordion type="single" orientation="horizontal">Details</Accordion>,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    expect(canvas.getByText('Details').dataset.orientation).toBe('horizontal')
  },
}
