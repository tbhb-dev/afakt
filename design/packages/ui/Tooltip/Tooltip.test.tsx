import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Tooltip } from './Tooltip'

test('the tooltip trigger keeps its own accessible name', () => {
  const { getByRole } = render(<Tooltip text="Submit changes"><button>Save</button></Tooltip>)
  expect(getByRole('button', { name: 'Save' })).toBeTruthy()
})
