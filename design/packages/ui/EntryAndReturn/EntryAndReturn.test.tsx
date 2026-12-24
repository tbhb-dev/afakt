import React from 'react'
import { fireEvent, render, within } from '@testing-library/react'
import { expect, test } from 'vitest'
import { EntryAndReturn } from './EntryAndReturn.stories'

// jsdom has no dialogs.
HTMLDialogElement.prototype.showModal ??= function () { this.open = true }
HTMLDialogElement.prototype.close ??= function () { this.open = false }

test('the strip and the alarm panel follow the coverage', () => {
  const { getByRole, getByLabelText } = render(<EntryAndReturn />)
  const strip = getByRole('region', { name: 'Alarm counts' }).querySelector('[role=status]')!
  for (const [mode, expected] of [
    ['Active', 'Now 1'], ['Unknown', 'Alarms unknown'], ['Quiet', 'Nobody has to act'], ['Loading', 'Alarms unknown'], ['Active', 'Now 1'],
  ]) {
    fireEvent.change(getByLabelText('Coverage'), { target: { value: mode } })
    expect(strip.textContent).toContain(expected)
    if (expected === 'Alarms unknown') expect(strip.textContent).not.toMatch(/\d|Nobody/)
    fireEvent.click(getByRole('button', { name: 'Alarms' }))
    const dialog = getByRole('dialog', { name: 'Alarms' })
    expect(dialog.textContent).toContain(mode === 'Active' ? 'Route updates stopped' : expected)
    fireEvent.click(within(dialog).getAllByText('Back')[0])
  }
})
