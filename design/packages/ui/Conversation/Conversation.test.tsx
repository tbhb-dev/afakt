import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Message } from './Conversation'

test('attributes a message to the speaker', () => {
  const { container } = render(<Message speaker="Alex">Ready</Message>)
  expect(container.textContent).toContain('Alex · Ready')
})
