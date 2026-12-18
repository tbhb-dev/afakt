import React from 'react'
import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { Pagination } from './Pagination'

afterEach(cleanup)

test('page controls stop at the first and last pages', () => {
  const onChange = vi.fn()
  const { getByText, rerender } = render(<Pagination page={1} pages={2} onChange={onChange} />)
  fireEvent.click(getByText('Previous'))
  fireEvent.click(getByText('Next'))
  rerender(<Pagination page={2} pages={2} onChange={onChange} />)
  fireEvent.click(getByText('Next'))
  fireEvent.click(getByText('Previous'))
  expect(onChange.mock.calls).toEqual([[2], [1]])
})
