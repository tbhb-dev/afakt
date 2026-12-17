import React from 'react'
import { AppShell } from '../platforms/web/app-shell'
import { userEvent } from 'storybook/test'
import './designed.css'
import '../_lib/controls.css'

type Canvas = { canvasElement: HTMLElement }

export function activate(selector: string) {
  return async ({ canvasElement }: Canvas) => {
    const control = Array.from(canvasElement.querySelectorAll<HTMLElement>(selector))
      .find(element => element.getClientRects().length)
    if (!control) throw new Error('No visible control matching ' + selector)
    await userEvent.click(control)
  }
}

export function Example({ children, page = 'Issues' }: {
  children: React.ReactNode
  page?: string
}) {
  return (
    <AppShell defaultCurrent={page} showHeading={false}>
      <div className="designed">{children}</div>
    </AppShell>
  )
}
