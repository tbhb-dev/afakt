import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Separator } from './Separator'
import { FixturesIssues as issues } from '@afakt/fixtures'

export default {
  tags: ['experimental'],
  title: 'Components/Separator',
  component: Separator,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'No keyboard interaction. Decorative separators are omitted from the accessibility tree.',
      },
    },
  },
}
const Example = ({ vertical = false, decorative = false }) => (
  <div className={vertical ? 'rx-row' : 'rx-stack'}>
    <RecordText>{issues[0].id}</RecordText>
    <Separator
      decorative={decorative}
      orientation={vertical ? 'vertical' : 'horizontal'}
    />
    {issues[0].title}
  </div>
)
export const Default = () => <Example />
export const Vertical = () => <Example vertical />
export const Decorative = () => <Example decorative />
