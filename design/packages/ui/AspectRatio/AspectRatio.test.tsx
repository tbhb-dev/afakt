import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AspectRatio } from './AspectRatio'

test('preserves the preview inside the ratio box', () => {
  const { getByText } = render(<AspectRatio ratio={2}>Preview</AspectRatio>)
  expect(getByText('Preview').parentElement?.style.paddingBottom).toBe('50%')
})
