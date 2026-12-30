import { renderToStaticMarkup } from 'react-dom/server'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { expect, test } from 'vitest'
import { routes } from './router'

const show = (address: string) =>
  renderToStaticMarkup(<RouterProvider router={createMemoryRouter(routes, { initialEntries: [address] })} />)

test('the start address shows the frame', () => {
  const page = show('/')
  expect(page).toContain('<strong>afakt</strong></header>')
  expect(page).toContain('aria-label="Navigation"><nav aria-label="Main"></nav></aside>')
  expect(page).toMatch(/<main [^>]*><\/main>/)
})

test('an unknown address says what to do', () => {
  expect(show('/nowhere')).toContain('go to the start page')
})
