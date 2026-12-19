import { options } from '../accessibility.mjs'
import '@afakt/tokens'
import '@afakt/ui'
import './doc-page.css'
import { addons } from 'storybook/preview-api'
import { GLOBALS_UPDATED, SET_GLOBALS } from 'storybook/internal/core-events'
import { create } from 'storybook/theming'
import { DocsContainer, type DocsContainerProps } from '@storybook/addon-docs/blocks'

import React from 'react'
import type { Decorator } from '@storybook/react-vite'

// An example a docs page embeds in its own iframe loads with the initial mode and broadcasts it.
// The page therefore reads the mode from its store, and an embedded example copies its page.
const page = window.parent !== window && window.parent !== window.top ? window.parent.document.documentElement : undefined
type Preview = { storyStoreValue?: { userGlobals?: { get?: () => Record<string, string> } } }
const store = () => (window as unknown as { __STORYBOOK_PREVIEW__?: Preview }).__STORYBOOK_PREVIEW__?.storyStoreValue
const selected = (fallback?: string) =>
  page?.dataset.mode ?? store()?.userGlobals?.get?.()?.mode ?? fallback ?? 'dark'

function syncMode({ globals }: { globals: Record<string, string> }) {
  document.documentElement.dataset.mode = selected(globals.mode)
}
for (const event of [SET_GLOBALS, GLOBALS_UPDATED]) addons.getChannel().on(event, syncMode)
if (page) new MutationObserver(() => syncMode({ globals: {} })).observe(page, { attributeFilter: ['data-mode'] })

const fonts = { fontBase: 'var(--afakt-font-family-sans)', fontCode: 'var(--afakt-font-family-mono)' }
const themes = { light: create({ base: 'light', ...fonts }), dark: create({ base: 'dark', ...fonts }) }

// The docs chrome follows the Mode toolbar, as the token colors on the page do.
function ModeDocsContainer(props: React.PropsWithChildren<DocsContainerProps>) {
  const [current, setCurrent] = React.useState(selected())
  React.useEffect(() => {
    const channel = addons.getChannel()
    const update = ({ globals }: { globals: Record<string, string> }) => setCurrent(selected(globals.mode))
    for (const event of [SET_GLOBALS, GLOBALS_UPDATED]) channel.on(event, update)
    return () => { for (const event of [SET_GLOBALS, GLOBALS_UPDATED]) channel.off(event, update) }
  }, [])
  return React.createElement(DocsContainer, { ...props, theme: themes[current === 'light' ? 'light' : 'dark'] })
}

const mode: Decorator = (Story, { globals }) => {
  syncMode({ globals })
  return React.createElement(Story)
}

export default {
  // Agents read the component manifest, so a component joins it only at review or available (see docs.test.mjs).
  tags: ['!manifest'],
  globalTypes: {
    mode: { toolbar: { title: 'Mode', icon: 'paintbrush', items: ['light', 'dark'], dynamicTitle: true } },
  },
  initialGlobals: { mode: 'dark' },
  decorators: [mode],
  parameters: {
    a11y: { options },
    options: {
      storySort: (a, b) => {
        // List overview pages and examples whose reading order differs from source order.
        const order = {
          '': ['Introduction', 'Foundation', 'Components', 'Patterns', 'Data visualization', 'Content', 'Design system'],
          'Foundation': ['Overview'],
          'Components': ['Overview'],
          'Patterns': ['Overview'],
          'Patterns/Alarms': ['Return Before Recognition', 'Latched', 'Alarm Flood'],
          'Patterns/Dialogs': ['Rejection', 'Revised Evidence', 'Confirmation'],
          'Data visualization': ['Overview'],
          'Components/Line overview': ['Default', 'Busy', 'Stale', 'Selected', 'Terminal', 'Disabled', 'Current', 'Possible', 'Traversed', 'Unconfirmed', 'Moving', 'Phone', 'Hover', 'Focus', 'Issue Workflow', 'PR Workflow', 'Build Workflow', 'Plan', 'Incident', 'Change', 'Compact'],
          'Content': ['Writing for interfaces'],
          'Content/Messages': ['Choosing a message'],
          'Foundation/Color/1 Scales': ['Theme', 'Neutrals', 'Compare Neutrals', 'Accents', 'Status-ready hues'],
          'Foundation/Spacing': ['Density', 'Scale'],
          'Foundation/Typography/1 Specimen': ['Character Set', 'Type Scale', 'Matching Heights', 'Legibility', 'Figures'],
          'Components/Alarm badge': ['Default', 'Shelved', 'Suppressed By Design', 'Out Of Service', 'Disabled', 'High', 'Medium', 'Low', 'Details', 'Long Text', 'Empty', 'Hover', 'Focus'],
          'Components/Side panel': ['Default', 'Unavailable', 'Unselected', 'Loading', 'Current', 'Long Text', 'Read Only', 'Hover', 'Focus'],
          'Components/Sidebar': ['Default', 'Expanded', 'Closed Area', 'Disabled', 'Hover', 'Focus', 'Compact'],
          'Components/State chip': ['Default', 'Blocked', 'Alarm', 'Shelved', 'Disabled', 'Routine', 'Watch', 'Decision', 'Acknowledged', 'Unknown', 'Ended', 'Parent'],
        }
        const left = a.title.split('/')
        const right = b.title.split('/')
        let depth = 0
        while (depth < left.length && left[depth] === right[depth]) depth++
        if (a.title === b.title && a.type !== b.type) return a.type === 'docs' ? -1 : 1
        const names = order[left.slice(0, depth).join('/')] || []
        const rank = (name) => names.includes(name) ? names.indexOf(name) : names.length
        return rank(left[depth] ?? a.name) - rank(right[depth] ?? b.name)
      },
    },
    docs: { container: ModeDocsContainer },
    backgrounds: { disable: true },
  },
}
