import React from 'react'
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { Breadcrumbs } from './Breadcrumbs'

afterEach(cleanup)

test('only the ancestors of the current evidence are links', () => {
  const { getAllByRole, getByText } = render(<Breadcrumbs path={[
    { label: 'Factory', href: '/' },
    { label: 'Review', href: '/review' },
    { label: 'Change 42', href: '/review/42' },
    { label: 'Log', href: '/review/42/log' },
  ]} />)
  expect(getAllByRole('link').map(link => link.getAttribute('href'))).toEqual(['/', '/review', '/review/42'])
  expect(getByText('Log').getAttribute('aria-current')).toBe('page')
})
