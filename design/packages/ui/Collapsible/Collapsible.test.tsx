import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Collapsible } from './Collapsible'

test('trigger reveals the collapsed content', () => {
  const { getByRole, queryByText } = render(<Collapsible label="History">Revision</Collapsible>)
  expect(queryByText('Revision')).toBeNull()
  fireEvent.click(getByRole('button'))
  expect(queryByText('Revision')).toBeTruthy()
})
