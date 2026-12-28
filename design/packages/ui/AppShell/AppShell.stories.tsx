import { expect, userEvent, waitFor, type within } from 'storybook/test'
import React, { useLayoutEffect, useRef, useState } from 'react'
import * as S from './AppShellParts'

type Canvas = { canvas: ReturnType<typeof within> }

// The links act as a router's do: they change the page without loading one.
const link = (name: string, show?: (page: string) => void) => <a href={'/' + name.toLowerCase()} onClick={(e) => { e.preventDefault(); show?.(name) }}>{name}</a>

function Page({ left = true, right = true, open, takes }: { left?: boolean; right?: boolean; open?: boolean; takes?: 'now' | 'later' }) {
  const [page, setPage] = useState('Server')
  const heading = useRef<HTMLHeadingElement>(null)
  // Another page can take the focus to its heading, in the render that shows it or later.
  useLayoutEffect(() => {
    const focus = () => page !== 'Server' && heading.current!.focus()
    if (takes === 'now') focus()
    if (takes === 'later') setTimeout(focus, 100)
  }, [page, takes])
  return (
    <S.AppShell>
      <S.AppShellHeader>
        <S.AppShellPanelButton panel="left" label="Navigation" />
        <strong>afakt</strong>
        <S.AppShellPanelButton panel="right" label="Details" />
      </S.AppShellHeader>
      {left && <S.AppShellLeftPanel label="Navigation" defaultOpen={open}>
        <nav aria-label="Main">{link('Server', setPage)} {link('Clients', setPage)}</nav>
      </S.AppShellLeftPanel>}
      <S.AppShellContent><h1 key={page} ref={heading} tabIndex={-1}>{page}</h1><p>One server is running.</p></S.AppShellContent>
      {right && <S.AppShellRightPanel label="Details" defaultOpen={open}>{link('Log')}</S.AppShellRightPanel>}
    </S.AppShell>
  )
}

function ControlledPage() {
  const [open, setOpen] = useState(true)
  return (
    <S.AppShell>
      <S.AppShellHeader><S.AppShellPanelButton panel="right" label="Details" /></S.AppShellHeader>
      <S.AppShellContent>
        <h1>Server</h1>
        <p>The page says the details are {open ? 'open' : 'closed'}.</p>
        <button type="button" onClick={() => setOpen(true)}>Show details</button>
      </S.AppShellContent>
      <S.AppShellRightPanel label="Details" open={open} onOpenChange={setOpen}>{link('Log')}</S.AppShellRightPanel>
    </S.AppShell>
  )
}

export default {
  tags: ['experimental'],
  title: 'Components/App shell',
  component: S.AppShell,
  parameters: {
    layout: 'fullscreen',
    viewport: { options: {
      phone: { name: 'Phone', styles: { width: '390px', height: '900px' } },
      desktop: { name: 'Desktop', styles: { width: '77rem', height: '48rem' } },
    } },
  },
  globals: { viewport: { value: 'desktop' } },
  render: Page,
}

const phone = { globals: { viewport: { value: 'phone' } } }
const light = { globals: { mode: 'light' } }

export const AllParts = {}
export const AllPartsLight = { ...light }
export const WithoutLeftPanel = { args: { left: false } }
export const WithoutRightPanel = { args: { right: false } }
export const WithoutPanels = { args: { left: false, right: false } }
export const PanelsClosed = {
  args: { open: false },
  play: async ({ canvas }: Canvas) => {
    const button = canvas.getByRole('button', { name: 'Navigation' })
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(canvas.queryByRole('complementary')).toBeNull()
    await userEvent.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    expect(canvas.getByRole('complementary', { name: 'Navigation' })).toHaveAttribute('id', button.getAttribute('aria-controls'))
  },
}
export const Phone = { ...phone }
export const PhoneLight = { globals: { ...phone.globals, ...light.globals } }
export const PhoneWithoutLeftPanel = { ...WithoutLeftPanel, ...phone }
export const PhoneWithoutRightPanel = { ...WithoutRightPanel, ...phone }
export const PhoneWithoutPanels = { ...WithoutPanels, ...phone }

export const SkipLink = {
  play: async ({ canvas }: Canvas) => {
    const address = location.href
    await userEvent.tab()
    expect(canvas.getByRole('link', { name: 'Skip to content' })).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    expect(canvas.getByRole('main')).toHaveFocus()
    expect(location.href).toBe(address)
  },
}

export const PhoneDrawerKeyboard = {
  ...phone,
  play: async ({ canvas, args }: Canvas & { args: { takes?: string } }) => {
    const button = canvas.getByRole('button', { name: 'Navigation' })
    expect(canvas.queryByRole('dialog')).toBeNull()
    // Escape closes the drawer, and so does a link. The focus returns unless the next page takes it.
    for (const keys of ['{Escape}', '{Tab}{Tab}{Enter}']) {
      button.focus()
      await userEvent.keyboard('{Enter}')
      // Radix focuses the drawer itself when it holds only links, and Tab reaches the first one.
      await waitFor(() => expect(canvas.getByRole('dialog', { name: 'Navigation' })).toHaveFocus())
      expect(button).toHaveAttribute('aria-expanded', 'true')
      await userEvent.keyboard(keys)
      await waitFor(() => expect(canvas.queryByRole('dialog')).toBeNull())
      expect(button).toHaveAttribute('aria-expanded', 'false')
      // Radix returns the focus in a timer after the drawer is gone, so let that one run first.
      await new Promise((done) => setTimeout(done, 200))
      expect(args.takes && keys !== '{Escape}' ? canvas.getByRole('heading', { name: 'Clients' }) : button).toHaveFocus()
    }
    // The drawer stays open at the end, so that the accessibility check reads it.
    await userEvent.click(button)
  },
}
export const PhoneLinkToHeading = { ...PhoneDrawerKeyboard, args: { takes: 'now' } }
export const PhoneLinkToHeadingLater = { ...PhoneDrawerKeyboard, args: { takes: 'later' } }

export const PhoneSheet = {
  ...phone,
  play: async ({ canvas }: Canvas) => {
    const button = canvas.getByRole('button', { name: 'Details' })
    await userEvent.click(button)
    const sheet = await canvas.findByRole('dialog', { name: 'Details' })
    // The page beside the sheet stays usable, and Tab leaves the sheet.
    await userEvent.click(canvas.getByRole('heading', { name: 'Server' }))
    expect(sheet).toBeVisible()
    canvas.getByRole('link', { name: 'Log' }).focus()
    await userEvent.tab()
    expect(sheet.contains(document.activeElement)).toBe(false)
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(button).toHaveFocus())
    expect(canvas.queryByRole('dialog')).toBeNull()
  },
}

export const Controlled = {
  render: ControlledPage,
  play: async ({ canvas }: Canvas) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Details' }))
    expect(canvas.getByText('The page says the details are closed.')).toBeVisible()
    expect(canvas.queryByRole('complementary')).toBeNull()
    await userEvent.click(canvas.getByRole('button', { name: 'Show details' }))
    expect(canvas.getByRole('complementary', { name: 'Details' })).toBeVisible()
  },
}

export const PhoneControlled = {
  ...phone,
  render: ControlledPage,
  play: async ({ canvas }: Canvas) => {
    // The page says open, and a narrow screen still starts with the sheet closed.
    expect(canvas.queryByRole('dialog')).toBeNull()
    await userEvent.click(canvas.getByRole('button', { name: 'Details' }))
    expect(await canvas.findByRole('dialog', { name: 'Details' })).toBeVisible()
    await userEvent.keyboard('{Escape}')
    expect(canvas.getByText('The page says the details are closed.')).toBeVisible()
    const show = canvas.getByRole('button', { name: 'Show details' })
    await userEvent.click(show)
    expect(await canvas.findByRole('dialog', { name: 'Details' })).toBeVisible()
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(show).toHaveFocus())
  },
}
