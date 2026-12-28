import { renderToStaticMarkup } from 'react-dom/server'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { expect, test } from 'vitest'
import { routes } from './routes'

const show = (address: string) =>
  renderToStaticMarkup(<RouterProvider router={createMemoryRouter(routes, { initialEntries: [address] })} />)

test('the start address shows the frame', () => {
  expect(show('/')).toBe('<header>afakt</header><nav aria-label="Main"></nav><main></main>')
})

test('an unknown address says what to do', () => {
  expect(show('/nowhere')).toContain('go to the start page')
})
