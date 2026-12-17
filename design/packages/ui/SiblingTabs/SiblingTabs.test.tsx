import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { SiblingTabs } from './SiblingTabs'

test('unavailable tabs are disabled', () => {
  const { getByRole } = render(<SiblingTabs label="Items" items={{ Open: "A", Closed: "B" }} disabled="Closed" />)
  expect(getByRole('tab', { name: 'Closed' }).hasAttribute('disabled')).toBe(true)
})
