import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { FileTree } from './FileTree'

test('empty file list explains why there is no selection', () => {
  const { getByRole } = render(<FileTree files={[]} />)
  expect(getByRole('status').textContent).toBe('No files to show.')
})
