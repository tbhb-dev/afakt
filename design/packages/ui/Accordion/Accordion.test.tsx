import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Accordion } from './Accordion'

test('passes the layout orientation to the root', () => {
  const { getByText } = render(<Accordion type="single" orientation="horizontal">Details</Accordion>)
  expect(getByText('Details').dataset.orientation).toBe('horizontal')
})
