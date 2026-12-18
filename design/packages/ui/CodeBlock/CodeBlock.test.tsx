import React from 'react'
import { fireEvent, render } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { editorDark, editorLight } from '@afakt/tokens'
import { CodeBlock } from './CodeBlock'

test('uses both generated themes and copies the original source', async () => {
  const code = 'const message = "<tag>"\n'
  const { container, findByText, getByRole, rerender } = render(<CodeBlock code={code} language="typescript" />)
  const keyword = await findByText('const')
  for (const theme of [editorLight, editorDark]) {
    const color = theme.tokenColors.find(token => token.name === 'keyword')!.settings.foreground
    const sample = document.createElement('span')
    sample.style.color = color
    expect(keyword.style.color).toContain(sample.style.color)
  }
  expect(container.querySelector('code')?.textContent).toBe(code)
  const writeText = vi.fn().mockResolvedValue(undefined)
  vi.stubGlobal('navigator', { clipboard: { writeText } })
  try {
    fireEvent.click(getByRole('button', { name: 'Copy' }))
    await findByText('Copied')
    expect(writeText).toHaveBeenCalledWith(code)
  } finally {
    vi.unstubAllGlobals()
  }
  rerender(<CodeBlock code="plain text" />)
  expect(container.querySelector('code')?.textContent).toBe('plain text')
})
