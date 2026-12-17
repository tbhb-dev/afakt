import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { NavigationMenu } from './NavigationMenu'

test('keeps the menu closed until requested', () => {
  const { getByText, queryByText } = render(<NavigationMenu groups={[{ label: "File", items: ["Save"] }]} />)
  expect(getByText('File')).toBeTruthy()
  expect(queryByText('Save')).toBeNull()
})
