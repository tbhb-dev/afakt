import React from 'react'
import { fireEvent, render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Faceplate } from './Faceplate'

test('priority changes preserve the open panel and record changes reset it', () => {
  const props = {
    state: 'Open', overview: 'Summary', evidence: 'Logs', trends: 'Wait',
    configuration: 'Limits', alarms: 'Runner offline',
  }
  const { getByRole, rerender } = render(<Faceplate {...props} kind="Issue" id="1" />)
  fireEvent.mouseDown(getByRole('tab', { name: 'Alarms' }), { button: 0 })
  rerender(<Faceplate {...props} kind="Issue" id="1" priority="P2" />)
  expect(getByRole('tab', { name: 'Alarms · P2' }).getAttribute('aria-selected')).toBe('true')
  rerender(<Faceplate {...props} kind="Session" id="1" />)
  expect(getByRole('tabpanel').textContent).toBe('Summary')
})
