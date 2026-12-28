import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { Workspace } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/App shell and navigation',
  parameters: { layout: 'fullscreen' },
}
export function AudienceRoutes() {
  return <Workspace home="Intent / Sessions" />
}

export const Expanded = () => (
  <Workspace home="Products / Catalog" collapsed={false} />
)
export const CollapsedRail = () => (
  <Workspace home="Factory / Overview" collapsed />
)
export const ClosedAreas = () => (
  <Workspace home="Factory / Overview" areasClosed initialAlarm="open" />
)
export const Business = () => (
  <Workspace home="Insights / Dashboards" initialRole="Business" />
)
export const Visitor = () => (
  <Workspace home="Knowledge / Runbooks" initialRole="Visitor" />
)
export const OperatorAlarm = () => (
  <Workspace home="Factory / Alarms" initialAlarm="open" />
)
export const CoverageLost = () => (
  <Workspace home="Factory / Overview" unavailable />
)
export const Board = () => <Workspace home="Planning / Boards" />
export const AccessForm = () => <Workspace home="Platform / Access" />
export const SiblingHosts = () => <Workspace home="Platform / Deployments" />
export const KeyboardFocus = () => (
  <Workspace home="Intent / Sessions" focusSkip />
)
export const CommandPalette = () => (
  <Workspace home="Factory / Overview" initialPanel="Command palette" />
)
export const Inbox = () => (
  <Workspace home="Factory / Overview" initialPanel="Inbox" />
)
export const Notifications = () => (
  <Workspace home="Factory / Overview" initialPanel="Notifications" />
)
export const Activity = () => (
  <Workspace home="Factory / Overview" initialPanel="Activity" />
)
export const Search = () => (
  <Workspace home="Factory / Overview" initialPanel="Search" />
)
export const Evidence = () => (
  <Workspace home="Factory / Overview" initialPanel="Evidence" />
)

export const DetailAndHistory = () => (
  <Workspace home="Factory / Overview" initialDetail />
)
export const DestinationSearch = () => (
  <Workspace home="Factory / Overview" initialPanel="Search" initialQuery="replay" />
)
export const CoverageSync = {
  tags: ['test-case'],
  render: () => <Workspace home="Factory / Overview" collapsed={false} />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const strip = canvas.getByRole('region', { name: 'Alarm counts' }).querySelector('[role=status]')!
    const area = () => within(canvasElement.querySelector('.layer-menu')!).getByText('Factory').closest('button')!.textContent
    const panel = async () => {
      await userEvent.click(canvas.getByText('Alarms ↗'))
      const dialog = within(document.body).getByRole('dialog', { name: 'Alarms' })
      const { textContent } = dialog
      await userEvent.click(within(dialog).getByText('Back'))
      return textContent
    }
    await expect(strip.textContent).toBe('Nobody has to act')
    await expect(await panel()).toContain('Nobody has to act')
    await userEvent.click(canvas.getByText('Receive alarm'))
    await expect(strip.textContent).toBe('Now 1')
    await expect(area()).toContain('Now')
    await expect(await panel()).toContain('Now · Open')
    await userEvent.click(canvas.getByText('Lose coverage'))
    for (const text of [strip.textContent, await panel()]) {
      await expect(text).toContain('Alarms unknown')
      await expect(text).not.toMatch(/\d|Nobody|Now/)
    }
    await expect(area()).toContain('?')
    await expect(canvas.getByRole('button', { name: /Factory.*Alarms unknown/ })).toBeInTheDocument()
    await userEvent.click(canvas.getByText('Retry coverage'))
    await expect(strip.textContent).toBe('Now 1')
    await expect(await panel()).toContain('Now · Open')
  },
}
