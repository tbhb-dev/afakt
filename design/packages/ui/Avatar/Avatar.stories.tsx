import React from 'react'
import { expect, within } from 'storybook/test'
import { Avatar } from './Avatar'
import { FixturesIssues as issues } from '@afakt/fixtures'

export default {
  tags: ['experimental'],
  title: 'Components/Avatar',
  component: Avatar,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'The image has an accessible name and takes no keyboard focus.',
      },
    },
  },
}
const portrait =
  'data:image/svg+xml,' +
  encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><circle cx="20" cy="14" r="8" fill="white"/><circle cx="20" cy="40" r="15" fill="white"/></svg>`,
  )
const Example = Avatar
export const Default = () => (
  <Example name={issues[0].assignee} src={portrait} />
)
export const Fallback = {
  render: () => <Example name={issues[1].assignee} />,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    expect(canvas.getByRole('img', { name: issues[1].assignee }).textContent).toBe('SP')
  },
}
export const Loading = () => (
  <Example name={issues[0].assignee} delayMs={3000} />
)
