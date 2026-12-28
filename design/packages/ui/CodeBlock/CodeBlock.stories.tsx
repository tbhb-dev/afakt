import React from 'react'
import { editorDark, editorLight } from '@afakt/tokens'
import { expect, spyOn, userEvent, within } from 'storybook/test'
import { CodeBlock } from './CodeBlock'

export default { tags: ['experimental'], title: 'Components/Code block', component: CodeBlock }

export const Default = () => <CodeBlock language="typescript" code={'const attempt = 3\nconsole.log(attempt)'} />

const themedCode = 'const message = "<tag>"\n'
export const ThemedAndCopy = {
  tags: ['test-case'],
  render: () => <CodeBlock code={themedCode} language="typescript" />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const keyword = await canvas.findByText('const')
    for (const theme of [editorLight, editorDark]) {
      const color = theme.tokenColors.find(token => token.name === 'keyword')!.settings.foreground
      const sample = document.createElement('span')
      sample.style.color = color
      expect(keyword.style.color).toContain(sample.style.color)
    }
    expect(canvasElement.querySelector('code')?.textContent).toBe(themedCode)
    const writeText = spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined)
    try {
      await userEvent.click(canvas.getByRole('button', { name: 'Copy' }))
      await canvas.findByText('Copied')
      expect(writeText).toHaveBeenCalledWith(themedCode)
    } finally {
      writeText.mockRestore()
    }
  },
}

export const PlainText = {
  tags: ['test-case'],
  render: () => <CodeBlock code="plain text" />,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    expect(canvasElement.querySelector('code')?.textContent).toBe('plain text')
  },
}

const measure = (canvasElement: HTMLElement) => ({
  block: canvasElement.querySelector('.afakt-code-block')!.getBoundingClientRect(),
  button: within(canvasElement).getByRole('button', { name: 'Copy' }).getBoundingClientRect(),
  pre: canvasElement.querySelector('pre')!.getBoundingClientRect(),
  code: canvasElement.querySelector('code')!.getBoundingClientRect(),
  padding: parseFloat(getComputedStyle(canvasElement.querySelector('.afakt-code-block')!).paddingTop),
})

export const OneLine = {
  tags: ['test-case'],
  render: () => <CodeBlock code="bazelisk test //design:all" language="shellscript" />,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const { block, button, pre, code, padding } = measure(canvasElement)
    const middle = (box: DOMRect) => box.top + box.height / 2
    expect(Math.abs(middle(code) - middle(button))).toBeLessThanOrEqual(1)
    expect(button.left).toBeGreaterThanOrEqual(pre.right)
    expect(block.height).toBeCloseTo(button.height + 2 * padding, 0)
  },
}

export const LongLines = {
  tags: ['test-case'],
  render: () => (
    <div style={{ width: 'var(--afakt-layout-width-lane)' }}>
      <CodeBlock code={'set -eu\nbazelisk test //design/packages/ui/... //design/packages/fixtures/... --jobs=4\necho done'} language="shellscript" />
    </div>
  ),
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const { block, button, pre, padding } = measure(canvasElement)
    const scroller = canvasElement.querySelector('pre')!
    expect(button.top).toBeCloseTo(block.top + padding, 0)
    expect(button.right).toBeCloseTo(block.right - padding, 0)
    expect(pre.right).toBeLessThanOrEqual(button.left)
    expect(scroller.scrollWidth).toBeGreaterThan(scroller.clientWidth)
  },
}
