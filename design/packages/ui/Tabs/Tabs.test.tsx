import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Tabs } from './Tabs'

test('spaces in labels do not split ARIA references', () => {
  const { getByRole } = render(<Tabs label="Results" items={{ "Attempt 2": "Passed" }} />)
  const tab = getByRole('tab')
  expect(tab.getAttribute('aria-controls')).toBe(getByRole('tabpanel').id)
  expect(tab.id).not.toMatch(/\s/)
})
