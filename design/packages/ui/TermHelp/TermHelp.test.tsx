import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { TermHelp } from './TermHelp'

test('the definition trigger names its term', () => {
  const { getByRole } = render(<TermHelp term="Alarm" definition="Requires action" />)
  expect(getByRole('button', { name: 'Define Alarm' })).toBeTruthy()
})
