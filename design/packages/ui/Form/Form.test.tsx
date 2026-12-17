import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Form } from './Form'

test('the field reflects its initial value', () => {
  const { getByLabelText } = render(<Form label="Title" initial="Release" />)
  expect((getByLabelText('Title') as HTMLInputElement).value).toBe('Release')
})
