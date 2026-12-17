import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Chart } from './Charts'

test('the title names the chart region', () => {
  const { getByRole } = render(<Chart title="Age" finding="Queue rising">Plot</Chart>)
  expect(getByRole('region', { name: 'Age' }).textContent).toContain('Queue rising')
})
