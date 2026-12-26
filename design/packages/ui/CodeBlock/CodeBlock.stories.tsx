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
