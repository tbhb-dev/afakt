import { expect, fn, spyOn, userEvent, waitFor } from 'storybook/test'
import React from 'react'
import { SelectBeforeOperate } from './SelectBeforeOperate'

export default { tags: ['experimental'], title: 'Components/Select before operate', component: SelectBeforeOperate }

export function StopRun() {
  const [stopped, stop] = React.useState(false)
  return (
    <section className="spec">
      <h2>Route replay · <code>RUN-48</code></h2>
      <p>Stopping discards the unfinished replay.</p>
      {stopped ? <button autoFocus type="button" onClick={() => stop(false)}>Reset example</button>
        : <SelectBeforeOperate action="stop replay" onConfirm={() => stop(true)} />}
      <p role="status">{stopped ? 'Replay stopped.' : 'Replay running.'}</p>
    </section>
  )
}

export const EscapeDisarms = {
  tags: ['test-case'],
  args: { action: 'Delete', onConfirm: fn() },
  play: async ({ args, canvas }) => {
    const confirm = canvas.getByRole('button', { name: /Confirm/ })
    await userEvent.click(canvas.getByRole('switch'))
    await expect(confirm).toBeEnabled()
    await userEvent.keyboard('{Escape}')
    await expect(confirm).toBeDisabled()
    await expect(args.onConfirm).not.toHaveBeenCalled()
  },
}

export const DefaultWindow = {
  tags: ['test-case'],
  args: { action: 'Stop', onConfirm: fn() },
  play: async ({ canvas }) => {
    await userEvent.click(canvas.getByRole('switch'))
    await expect(canvas.getByRole('timer').textContent).toBe('30 s remaining')
  },
}

export const ReturnsToSafe = {
  tags: ['test-case'],
  args: { action: 'Stop', timeoutSeconds: 2, onConfirm: fn() },
  play: async ({ args, canvas }) => {
    const arm = canvas.getByRole('switch')
    await userEvent.click(arm)
    await expect(canvas.getByRole('timer').textContent).toBe('2 s remaining')
    await waitFor(() => expect(canvas.getByRole('timer').textContent).toBe('1 s remaining'), { timeout: 4000 })
    await waitFor(() => expect(canvas.queryByRole('timer')).toBeNull(), { timeout: 4000 })
    await expect(arm).toHaveAttribute('aria-checked', 'false')
    await expect(canvas.getByRole('button', { name: /Confirm/ })).toBeDisabled()
    await expect(args.onConfirm).not.toHaveBeenCalled()
  },
}

export const DelayedTimer = {
  tags: ['test-case'],
  args: { action: 'Stop', timeoutSeconds: 5, onConfirm: fn() },
  play: async ({ args, canvas }) => {
    const arm = canvas.getByRole('switch')
    const confirm = canvas.getByRole('button', { name: /Confirm/ })
    await userEvent.click(arm)
    await expect(confirm).toBeEnabled()
    // The deadline passes before the timer ticks. A synchronous click leaves it no turn to disarm first.
    const later = Date.now() + 5000
    // Storybook logs each call of a spy named `now`, and logging reads the clock again, without end.
    // It leaves a spy with the default name of an fn() alone.
    const clock = spyOn(Date, 'now').mockName('vi.fn()').mockReturnValue(later)
    try {
      confirm.click()
    } finally {
      clock.mockRestore()
    }
    await expect(args.onConfirm).not.toHaveBeenCalled()
    await expect(arm).toHaveAttribute('aria-checked', 'false')
  },
}
