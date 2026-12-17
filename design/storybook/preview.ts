import { options } from '../accessibility.mjs'
import '@afakt/tokens'
import '@afakt/ui'
import './doc-page.css'
import { addons } from 'storybook/preview-api'
import { GLOBALS_UPDATED, SET_GLOBALS } from 'storybook/internal/core-events'
import { create } from 'storybook/theming'
import { themes } from 'storybook/theming'

import React from 'react'
import type { Decorator } from '@storybook/react-vite'

// Docs pages with only iframe examples have no inline story decorator.
function syncTheme({ globals }: { globals: Record<string, string> }) {
  document.documentElement.dataset.theme = globals.theme
}
for (const event of [SET_GLOBALS, GLOBALS_UPDATED]) addons.getChannel().on(event, syncTheme)

const theme: Decorator = (Story, { globals }) => {
  syncTheme({ globals })
  return React.createElement(Story)
}

export default {
  globalTypes: {
    theme: { toolbar: { title: 'Theme', icon: 'paintbrush', items: ['sci-fi', 'cockpit'], dynamicTitle: true } },
  },
  initialGlobals: { theme: 'sci-fi' },
  decorators: [theme],
  parameters: {
    a11y: { options },
    options: {
      storySort: (a, b) => {
        // List overview pages and examples whose reading order differs from source order.
        const order = {
          '': ['Introduction', 'Foundation', 'Components', 'Patterns', 'Data visualization', 'Platforms', 'Content', 'Design system'],
          'Foundation': ['Foundation'],
          'Components': ['Components'],
          'Patterns': ['Patterns'],
          'Patterns/Alarms': ['Return Before Recognition', 'Latched', 'Alarm Flood'],
          'Patterns/Dialogs': ['Rejection', 'Revised Evidence', 'Confirmation'],
          'Data visualization': ['Data visualization'],
          'Components/Metro': ['Default', 'Busy', 'Stale', 'Selected', 'Terminal', 'Disabled', 'Current', 'Possible', 'Traversed', 'Unconfirmed', 'Moving', 'Phone', 'Hover', 'Focus', 'Issue Workflow', 'PR Workflow', 'Build Workflow', 'Plan', 'Incident', 'Change', 'Compact'],
          'Content': ['Writing for interfaces'],
          'Content/Messages': ['Choosing a message'],
          'Foundation/Color/1 Scales': ['Theme', 'Neutrals', 'Compare Neutrals', 'Accents', 'Status-ready hues'],
          'Foundation/Spacing': ['Density', 'Scale'],
          'Foundation/Typography/1 Specimen': ['Character Set', 'Type Scale', 'Matching Heights', 'Legibility', 'Figures'],
          'Components/Alarm badge': ['Default', 'Shelved', 'Suppressed By Design', 'Out Of Service', 'Disabled', 'High', 'Medium', 'Low', 'Details', 'Long Text', 'Empty', 'Hover', 'Focus'],
          'Components/Side panel': ['Default', 'Unavailable', 'Unselected', 'Loading', 'Current', 'Long Text', 'Read Only', 'Hover', 'Focus'],
          'Components/Sidebar': ['Default', 'Expanded', 'Closed Area', 'Disabled', 'Hover', 'Focus', 'Compact'],
          'Components/Status chip': ['Default', 'Blocked', 'Alarm', 'Shelved', 'Disabled', 'Routine', 'Watch', 'Decision', 'Acknowledged', 'Unknown', 'Ended', 'Parent'],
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
    docs: { theme: create({ base: 'dark', fontBase: 'var(--tbhbdev-text-body-medium-family)', fontCode: 'var(--tbhbdev-text-code-small-family)' }) },
    backgrounds: { disable: true },
  },
}
