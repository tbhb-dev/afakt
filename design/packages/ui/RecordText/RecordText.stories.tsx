import { expect } from 'storybook/test'
import React from 'react'
import { RecordText } from './RecordText'

export default { tags: ['experimental'], title: 'Components/Record text', component: RecordText }

export const Default = () => <RecordText>Run 48 built commit a21c098 in 42 seconds.</RecordText>

export const Identifier = {
  tags: ['test-case'],
  render: () => <RecordText>JOB-17</RecordText>,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toBe('JOB-17')
  },
}
