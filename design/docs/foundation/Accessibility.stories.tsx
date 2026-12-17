import { SbC42AccountAndSignInStatesSignedInAccount as signedInAccount } from '@afakt/fixtures'
import React, { useState } from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { AppShell } from '@afakt/ui'
import { IssueList } from '../experiences/planning/screens/issue-list'
import { PRDetail } from '../experiences/factory/screens/pr-detail'
import { Button } from '@afakt/ui'
import { SbC23AccessibilityAlarm as alarm, SbC23AccessibilityRunUpdate as runUpdate } from '@afakt/fixtures'
import './Accessibility.css'

export default {
  title: 'Foundation/Accessibility',
  parameters: { layout: 'fullscreen' },
}

type Screen = 'Issues' | 'Pull requests' | 'Active alarms'
type Mode = 'focus' | 'motion' | 'colors' | 'zoom'

function Walkthrough({ screen, mode }: { screen: Screen; mode: Mode }) {
  const [updated, setUpdated] = useState(false)
  if (mode === 'zoom' && !location.search.includes('reflow=true')) {
    const url = new URL(location.href)
    url.searchParams.set('globals', 'theme:' + document.documentElement.dataset.theme)
    url.searchParams.set('reflow', 'true')
    return <iframe className="access-reflow" title={screen + ' at 320 CSS pixels'} src={url.href} />
  }
  return (
    <div className={'access-' + mode}>
      <AppShell defaultAccount={signedInAccount} defaultCurrent={screen} showHeading={screen !== 'Pull requests'}
        counts={{ 'Active alarms': Number(updated), Shelved: 0, 'Suppressed by design': 0, 'Out of service': 0, Disabled: 0 }}>
        <div className="access-feed">
          <Button onClick={() => setUpdated(!updated)}>{updated ? 'Reset updates' : 'Receive updates'}</Button>
          <div role="status" aria-label="Run updates" aria-live="polite">{updated ? runUpdate : 'Run 812 in progress'}</div>
          <div role="alert" aria-label="Urgent alarms" aria-live="assertive">{updated && alarm}</div>
        </div>
        {screen === 'Issues' && <IssueList />}
        {screen === 'Pull requests' && <PRDetail scenario="typical" />}
      </AppShell>
    </div>
  )
}

function story(screen: Screen, mode: Mode) {
  return {
    render: () => <Walkthrough screen={screen} mode={mode} />,
    async play({ canvasElement }: { canvasElement: HTMLElement }) {
      if (canvasElement.querySelector('.access-reflow')) return
      const ui = within(canvasElement)
      const update = ui.getByRole('button', { name: 'Receive updates' })
      async function tabTo(target: HTMLElement, reverse = false) {
        await userEvent.tab({ shift: reverse })
        await expect(target).toHaveFocus()
        await expect(target).toBeVisible()
        const mark = getComputedStyle(target.parentElement!, '::after')
        await expect(mark.content).toBe('""')
        if (matchMedia('(forced-colors: active)').matches || document.documentElement.dataset.theme === 'cockpit') {
          await expect(mark.outlineStyle).toBe('solid')
        } else {
          await expect(mark.backgroundImage.match(/linear-gradient/g)).toHaveLength(8)
        }
      }
      if (mode === 'focus' && screen === 'Active alarms') {
        const menu = ui.queryByRole('button', { name: 'Open navigation' })
        if (menu) await tabTo(menu)
        await tabTo(ui.getByRole('radio', { checked: true }))
        if (!menu) {
          await tabTo(ui.getByRole('button', { name: /Alex/ }))
          await tabTo(ui.getByRole('button', { name: 'Collapse sidebar' }))
          await tabTo(ui.getByRole('button', { name: 'Products' }))
          await tabTo(ui.getByRole('link', { name: 'Products overview' }))
        }
      }
      ui.getByRole('main').focus()
      await tabTo(update)
      await userEvent.keyboard('{Enter}')
      await expect(ui.getByRole('status', { name: 'Run updates' })).toHaveTextContent(runUpdate)
      await expect(ui.getByRole('alert', { name: 'Urgent alarms' })).toHaveTextContent(alarm)
      await expect(update).toHaveFocus()
      if (mode === 'motion') {
        await expect(canvasElement.getAnimations({ subtree: true })).toHaveLength(0)
      }
      if (mode === 'focus' && screen === 'Issues') {
        for (const name of ['Status', 'Readiness', 'Blocked']) {
          await tabTo(ui.getByRole('combobox', { name }))
        }
        await tabTo(ui.getByRole('button', { name: /Preview board layouts/ }))
      }
      if (mode === 'focus' && screen === 'Pull requests') {
        const issue = ui.getByRole('link', { name: 'Issue SG-192' })
        await tabTo(issue)
        await tabTo(update, true)
        await tabTo(issue)
        await tabTo(ui.getByRole('tab', { name: /^Changes/ }))
      }
      ui.getByRole('main').dataset.walkthrough = 'passed'
    },
  }
}

export const FocusOrderIssueList = story('Issues', 'focus')
export const FocusOrderPRDetail = story('Pull requests', 'focus')
export const FocusOrderAppShell = story('Active alarms', 'focus')
export const ReducedMotionIssueList = story('Issues', 'motion')
export const ReducedMotionPRDetail = story('Pull requests', 'motion')
export const ReducedMotionAppShell = story('Active alarms', 'motion')
export const ForcedColorsIssueList = story('Issues', 'colors')
export const ForcedColorsPRDetail = story('Pull requests', 'colors')
export const ForcedColorsAppShell = story('Active alarms', 'colors')
export const ZoomIssueList = story('Issues', 'zoom')
export const ZoomPRDetail = story('Pull requests', 'zoom')
export const ZoomAppShell = story('Active alarms', 'zoom')
