import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Disclosure } from './Disclosure'

test('summary reveals details on activation', () => {
  const { container, getByText } = render(<Disclosure reason="History" summary="Changes">Updated</Disclosure>)
  fireEvent.click(getByText('Changes'))
  expect(container.querySelector('details')?.open).toBe(true)
})
