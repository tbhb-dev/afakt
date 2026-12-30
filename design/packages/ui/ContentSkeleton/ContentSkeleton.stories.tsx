import React from 'react'
import { expect } from 'storybook/test'
import { ContentSkeleton } from './ContentSkeleton'
import FirstLoad from './FirstLoad.example'

export default { tags: ['experimental'], title: 'Components/Content skeleton', component: ContentSkeleton }

const light = { globals: { mode: 'light' } }

export const Bars = { render: () => <ContentSkeleton /> }
export const BarsLight = { ...Bars, ...light }
export const InARegion = { render: () => <FirstLoad /> }
export const InARegionLight = { ...InARegion, ...light }

export const DelayAndEnd = {
  ...Bars,
  tags: ['test-case'],
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const root = canvasElement.querySelector<HTMLElement>('.content-skeleton')!
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches
    const animations = root.getAnimations({ subtree: true })
    // The reveal, and one shimmer for each bar.
    expect(animations).toHaveLength(still ? 1 : 4)
    for (const animation of animations) {
      expect(Number(animation.effect!.getComputedTiming().endTime)).toBeLessThanOrEqual(5000)
    }
    const at = (time: number) => {
      for (const animation of animations) {
        animation.pause()
        animation.currentTime = time
      }
      return getComputedStyle(root).opacity
    }
    expect(at(0)).toBe('0')
    expect(at(199)).toBe('0')
    expect(at(200)).toBe('1')
    for (const animation of animations) animation.finish()
  },
}

export const HiddenFromSpeech = {
  ...Bars,
  tags: ['test-case'],
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const root = canvasElement.querySelector('.content-skeleton')!
    expect(root).toHaveAttribute('aria-hidden', 'true')
    expect(root.children).toHaveLength(3)
    expect(root.textContent).toBe('')
  },
}
