import React from 'react'
import { fireEvent, render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { LogViewer } from './LogViewer'

test('search counts matching lines independently of terminal colors', () => {
  document.documentElement.style.setProperty('--tbhbdev-space-32', '2rem')
  document.documentElement.style.fontSize = '16px'
  const iso = '2026-01-01T00:00:00Z'
  const lines = [{ iso, message: 'Started' }, { iso, message: 'Build \u001b[31mfailed' }]
  const { getByRole, getByText } = render(<LogViewer lines={lines} />)
  fireEvent.change(getByRole('searchbox'), { target: { value: 'build failed' } })
  expect(getByText('Matching lines').textContent).toBe('Matching lines1')
})
