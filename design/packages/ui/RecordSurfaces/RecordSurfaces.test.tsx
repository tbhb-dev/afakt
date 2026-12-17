import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Value } from './RecordSurfaces'

test('absent record values are explicit', () => {
  const { container } = render(<Value />)
  expect(container.textContent).toBe('Not recorded')
})
