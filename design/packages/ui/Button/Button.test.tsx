import React from 'react'
import { fireEvent, render } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { Button } from './Button'

test('disabled buttons ignore activation', () => {
  const activate = vi.fn()
  const { getByRole } = render(<Button disabled onClick={activate}>Run</Button>)
  fireEvent.click(getByRole('button', { name: 'Run' }))
  expect(activate).not.toHaveBeenCalled()
})
