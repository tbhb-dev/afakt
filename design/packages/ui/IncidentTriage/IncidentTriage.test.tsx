import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { RankedScope } from './IncidentTriage.stories'

test('the strip counts the alarms in the list, with the shelved one and without the closed one', () => {
  const { container, getByRole, getByText } = render(<RankedScope />)
  const levels = [...container.querySelectorAll('.alarm-list .alarm-badge')].map(badge => badge.textContent)
  expect(levels).toEqual(['Now · Shelved', 'Today · Open', 'Today · Open'])
  expect(getByRole('region', { name: 'Alarm counts' }).textContent).toBe('FactoryNow 1Today 2')
  getByText('Decision queue')
})
