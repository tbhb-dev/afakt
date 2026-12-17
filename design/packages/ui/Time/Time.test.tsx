import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Time, TimeZoneProvider } from './Time'

test('UTC display preserves the original instant', () => {
  const iso = '2026-01-01T05:30:00Z'
  const { getByText } = render(<TimeZoneProvider initial="UTC"><Time iso={iso} /></TimeZoneProvider>)
  expect(getByText('05:30 UTC').getAttribute('datetime')).toBe(iso)
})
