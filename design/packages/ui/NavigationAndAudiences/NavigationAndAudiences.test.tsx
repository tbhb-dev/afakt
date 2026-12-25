import React from 'react'
import { fireEvent, render, within } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Workspace } from '@afakt/fixtures'

// jsdom has no dialogs.
HTMLDialogElement.prototype.showModal ??= function () { this.open = true }
HTMLDialogElement.prototype.close ??= function () { this.open = false }

test('the strip, the navigation, and the panel lose and regain the alarms together', () => {
  const { container, getByRole, getByText } = render(<Workspace home="Factory / Overview" collapsed={false} />)
  const strip = getByRole('region', { name: 'Alarm counts' }).querySelector('[role=status]')!
  const area = () => within(container.querySelector('.layer-menu')!).getByText('Factory').closest('button')!.textContent
  const panel = () => {
    fireEvent.click(getByText('Alarms ↗'))
    const dialog = getByRole('dialog', { name: 'Alarms' })
    const { textContent } = dialog
    fireEvent.click(within(dialog).getByText('Back'))
    return textContent
  }
  expect(strip.textContent).toBe('Nobody has to act')
  expect(panel()).toContain('Nobody has to act')

  fireEvent.click(getByText('Receive alarm'))
  expect(strip.textContent).toBe('Now 1')
  expect(area()).toContain('Now')
  expect(panel()).toContain('Now · Open')

  fireEvent.click(getByText('Lose coverage'))
  for (const text of [strip.textContent, panel()]) {
    expect(text).toContain('Alarms unknown')
    expect(text).not.toMatch(/\d|Nobody|Now/)
  }
  expect(area()).toContain('?')
  getByRole('button', { name: /Factory.*Alarms unknown/ })

  fireEvent.click(getByText('Retry coverage'))
  expect(strip.textContent).toBe('Now 1')
  expect(panel()).toContain('Now · Open')
})
