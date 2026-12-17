import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { RecordText } from './RecordText'

test('keeps the record identifier intact', () => {
  const { container } = render(<RecordText>JOB-17</RecordText>)
  expect(container.textContent).toBe('JOB-17')
})
