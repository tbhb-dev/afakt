import React from 'react'
import { composeStories } from '@storybook/react-vite'
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import axe from 'axe-core'
import { options } from './accessibility.mjs'
import { createCanvas } from '@napi-rs/canvas'

// jsdom has no layout engine. Browser checks cover geometry and overlap.
class Observer {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver = Observer
globalThis.IntersectionObserver = Observer
document.fonts ??= { ready: Promise.resolve() }
HTMLElement.prototype.scrollIntoView ??= () => {}
HTMLDialogElement.prototype.showModal ??= function () { this.open = true }
HTMLDialogElement.prototype.close ??= function () {
  this.open = false
  this.dispatchEvent(new Event('close'))
}
HTMLCanvasElement.prototype.getContext = function (kind) {
  if (kind !== '2d') return null
  this.canvas ??= createCanvas(this.width, this.height)
  return this.canvas.getContext('2d')
}

afterEach(cleanup)
for (const file of JSON.parse(process.env.STORIES)) {
  const module = await import('./' + file)
  for (const [name, Story] of Object.entries(composeStories(module))) {
    test(file + ' ' + name, async () => {
      const { container } = render(React.createElement(Story))
      const { violations } = await axe.run(container, { ...options, iframes: false })
      expect(violations.map(v => [v.id, v.nodes.map(n => n.target)])).toEqual([])
    })
  }
}
