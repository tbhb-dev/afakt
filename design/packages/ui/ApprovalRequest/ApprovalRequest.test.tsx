import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { ApprovalRequest } from './ApprovalRequest'

test('blocked decisions report their unavailable state', () => {
  const { container } = render(<ApprovalRequest blocked />)
  expect(container.textContent).toContain('Unavailable')
})
