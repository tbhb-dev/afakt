import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Progress } from './Progress'

test('announces value against the supplied limit', () => {
  const { getByRole } = render(<Progress value={3} max={5} />)
  const bar = getByRole('progressbar')
  expect(bar.getAttribute('aria-valuenow')).toBe('3')
  expect(bar.getAttribute('aria-valuemax')).toBe('5')
})
