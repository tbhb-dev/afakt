import React from 'react'
import { render } from '@testing-library/react'
import { renderToString } from 'react-dom/server'
import { expect, test } from 'vitest'
import { Time, TimeZoneProvider } from './Time'

test('UTC display preserves the original instant', () => {
  const iso = '2026-01-01T05:30:00Z'
  const { getByText } = render(<TimeZoneProvider initial="UTC"><Time iso={iso} /></TimeZoneProvider>)
  expect(getByText('05:30 UTC').getAttribute('datetime')).toBe(iso)
})

test('hydration replaces the server’s instant with the reader’s time', () => {
  const iso = '2026-01-01T05:30:00Z'
  const time = <TimeZoneProvider initial="UTC"><Time iso={iso} /></TimeZoneProvider>
  const container = document.createElement('div')
  container.innerHTML = renderToString(time)
  expect(container.textContent).toBe(iso)
  const errors: unknown[] = []
  render(time, { container, hydrate: true, onRecoverableError: error => errors.push(error) })
  expect(errors).toEqual([])
  expect(container.textContent).toBe('05:30 UTC')
})
