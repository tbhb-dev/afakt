import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import Refresh from './Refresh.example'
import { Spinner } from './Spinner'

export default { tags: ['experimental'], title: 'Components/Spinner', component: Spinner }

const light = { globals: { mode: 'light' } }

export const Turning = { render: () => <Spinner label="Refreshing" /> }
export const TurningLight = { ...Turning, ...light }
export const BesideRefresh = { render: () => <Refresh /> }
export const BesideRefreshLight = { ...BesideRefresh, ...light }

export const DelayAndEnd = {
  ...Turning,
  tags: ['test-case'],
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const root = canvasElement.querySelector<HTMLElement>('.spinner')!
    const ring = root.querySelector('.spinner-ring')!
    const label = within(root).getByText('Refreshing')
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches
    const animations = root.getAnimations({ subtree: true })
    // The reveal. With motion also the turn, the ring going and the word coming.
    expect(animations).toHaveLength(still ? 1 : 4)
    for (const animation of animations) {
      expect(Number(animation.effect!.getComputedTiming().endTime)).toBeLessThanOrEqual(5000)
    }
    const at = (time: number) => {
      for (const animation of animations) {
        animation.pause()
        animation.currentTime = time
      }
      const { width, height } = root.getBoundingClientRect()
      return {
        root: getComputedStyle(root).opacity,
        ring: getComputedStyle(ring).display === 'none' ? 'none' : getComputedStyle(ring).opacity,
        label: getComputedStyle(label).opacity,
        size: `${width}×${height}`,
      }
    }
    const moving = still ? { ring: 'none', label: '1' } : { ring: '1', label: '0' }
    const ended = still ? moving : { ring: '0', label: '1' }
    const { size } = at(0)
    expect(at(0).root).toBe('0')
    expect(at(199).root).toBe('0')
    expect(at(200)).toEqual({ root: '1', ...moving, size })
    expect(at(4199)).toEqual({ root: '1', ...moving, size })
    expect(at(4200)).toEqual({ root: '1', ...ended, size })
    for (const animation of animations) animation.finish()
  },
}

export const WordsForSpeech = {
  ...BesideRefresh,
  tags: ['test-case'],
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Refresh' }))
    // In the tree from the start, before anything shows.
    const label = canvas.getByText('Refreshing')
    expect(label.closest('[aria-hidden="true"], [aria-live], [role="status"], [role="alert"]')).toBeNull()
    expect(label).toHaveStyle({ visibility: 'visible' })
    expect(label.previousElementSibling).toHaveAttribute('aria-hidden', 'true')
    await userEvent.click(canvas.getByRole('button', { name: 'Receive the answer' }))
    expect(canvas.queryByText('Refreshing')).toBeNull()
    expect(canvas.getByRole('status')).toHaveTextContent('Checks refreshed')
  },
}
