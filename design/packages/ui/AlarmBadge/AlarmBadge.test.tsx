import React from 'react'
import { fireEvent, render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AlarmBadge } from './AlarmBadge'

test('priority is readable without color', () => {
  const { container } = render(<AlarmBadge priority={1} count="2" cause="Offline" />)
  expect(container.textContent).toContain('P1')
  expect(container.textContent).toContain('Offline')
})

test('manual unshelving acknowledges the active alarm', () => {
  const { getByText } = render(
    <AlarmBadge priority={2} count="1" cause="Offline" mode="Shelved" shelved ruleDetails="Probe repair" />,
  )
  fireEvent.click(getByText('Rule details'))
  expect(getByText(/Probe repair/)).toBeTruthy()
  fireEvent.click(getByText('Unshelve'))
  expect(getByText(/Acknowledged/)).toBeTruthy()
})
