import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Dialog } from './Dialog'

test('closed dialog exposes only its trigger', () => {
  const { getByRole, queryByRole } = render(<Dialog title="Edit" description="Edit title" trigger={<button>Open</button>} />)
  expect(queryByRole('dialog')).toBeNull()
  expect(getByRole('button').getAttribute('aria-expanded')).toBe('false')
})
