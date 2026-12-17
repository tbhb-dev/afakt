import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { AccountControl } from './AccountControl'

test('expired sessions offer another login', () => {
  const login = vi.fn()
  const { getByRole } = render(<AccountControl account={{ state: "expired" }} onLogin={login} onLogout={vi.fn()} />)
  fireEvent.click(getByRole('button', { name: 'Log in again' }))
  expect(login).toHaveBeenCalledOnce()
})
