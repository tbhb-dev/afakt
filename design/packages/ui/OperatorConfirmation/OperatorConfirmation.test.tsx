import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { OperatorConfirmation } from './OperatorConfirmation'

test('blocked decisions report their unavailable state', () => {
  const { container } = render(<OperatorConfirmation blocked />)
  expect(container.textContent).toContain('Unavailable')
})
