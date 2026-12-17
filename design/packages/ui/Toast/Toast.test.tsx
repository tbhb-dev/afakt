import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Toast } from './Toast'

test('disabled trigger does not open a notification', () => {
  const { getByRole, queryByText } = render(<Toast title="Update" disabled>Ready</Toast>)
  fireEvent.click(getByRole('button'))
  expect(queryByText('Ready')).toBeNull()
})
