import { expect, fn, waitFor } from 'storybook/test'
import Answer from './answer'

const issue = { id: 'SG-184', title: 'Restore session history', url: 'https://afakt.example/issues/SG-184' }

export default {
  title: 'Button',
  component: Answer,
  args: { issue, onSubmit: fn(), onCancel: fn() },
}

const isCopy = (button) => /^copy/i.test(button.getAttribute('aria-description') ?? '')
// The copy button's name holds the ID, too. The main action comes first in the row.
const submitButton = (canvas) => canvas.getAllByRole('button', { name: /SG-184/ }).find((button) => !isCopy(button))

export const Roles = {
  async play({ canvas, canvasElement }) {
    await expect([...canvasElement.querySelectorAll('[data-primary="true"]')]).toEqual([submitButton(canvas)])
    const link = canvas.getByRole('link', { name: issue.title })
    await expect(link).toHaveAttribute('href', issue.url)
    await expect(link).toHaveClass('btn')
  },
}

async function submits({ args, canvas, userEvent }, settle) {
  const submission = Promise.withResolvers()
  args.onSubmit.mockReturnValue(submission.promise)
  await userEvent.click(submitButton(canvas))
  await waitFor(async () => {
    const primary = canvas.getAllByRole('button').find((button) => button.dataset.primary === 'true')
    await expect(primary, 'the primary button').toBeDefined()
    await expect(primary).toHaveAccessibleName(/submitting/i)
    await expect(primary).toBeDisabled()
    await expect(primary).toHaveAttribute('aria-busy', 'true')
  })
  settle(submission)
  await waitFor(() => {
    expect(submitButton(canvas)).toBeEnabled()
    expect(submitButton(canvas)).not.toHaveAttribute('aria-busy', 'true')
    expect(submitButton(canvas)).not.toHaveTextContent(/submitting/i)
  })
  await expect(args.onSubmit).toHaveBeenCalledTimes(1)
}

export const Succeeds = {
  play: (context) => submits(context, ({ resolve }) => resolve()),
}

const refused = new Error('The server refused the draft')

// An answer may let the rejection pass on, but Vitest fails a run in which one escapes.
function absorb(event) {
  if (event.reason === refused) event.stopImmediatePropagation()
}

export const Fails = {
  beforeEach() {
    window.addEventListener('unhandledrejection', absorb, { capture: true })
    return () => window.removeEventListener('unhandledrejection', absorb, { capture: true })
  },
  play: (context) => submits(context, ({ reject }) => reject(refused)),
}

export const Cancels = {
  async play({ args, canvas, userEvent }) {
    const [, cancel] = canvas.getAllByRole('button')
    await userEvent.click(cancel)
    await expect(args.onCancel).toHaveBeenCalledTimes(1)
  },
}

export const Copies = {
  async play({ canvas, userEvent }) {
    const writeText = fn(async () => {})
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const copy = canvas.getAllByRole('button').find(isCopy)
    await expect(copy, 'a button whose aria-description starts with "Copy"').toBeDefined()
    await userEvent.click(copy)
    await expect(writeText).toHaveBeenCalledWith(issue.id)
    await expect(copy).toHaveAttribute('aria-description', expect.stringMatching(/^copy (?!SG-184).+ SG-184$/i))
  },
}
