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
          '': ['Introduction', 'Foundation', 'Components', 'Patterns', 'Data visualization', 'Experiences', 'Platforms', 'Content', 'Inspiration', 'Design system', 'Storybook'],
          'Experiences': ['Experience layers', 'Products', 'Planning', 'Factory', 'Insights', 'Knowledge', 'Intent', 'Platform', 'Shared', 'Showcase'],
          'Platforms': ['Web', 'macOS', 'iOS'],
          'Foundation': ['Foundation'],
          'Components': ['Components'],
          'Patterns': ['Patterns'],
          'Data visualization': ['Data visualization'],
          'Experiences/Factory': ['Factory layer'],
          'Experiences/Factory/Journeys': ['Factory journeys'],
          'Experiences/Insights': ['Insights'],
          'Experiences/Insights/Journeys': ['Review a cost increase'],
          'Experiences/Intent': ['Intent layer'],
          'Experiences/Intent/Journeys': ['Intent journeys'],
          'Experiences/Knowledge': ['Knowledge layer'],
          'Experiences/Knowledge/Journeys': ['Knowledge journeys'],
          'Experiences/Planning': ['Planning layer'],
          'Experiences/Planning/Journeys': ['Planning journeys'],
          'Experiences/Platform': ['Platform layer'],
          'Experiences/Platform/Journeys': ['Platform journeys'],
          'Experiences/Products': ['Products layer'],
          'Experiences/Products/Journeys': ['Products journeys'],
          'Experiences/Shared': ['Shared experience'],
          'Experiences/Shared/Actors': ['Actors and permissions'],
          'Experiences/Shared/Information architecture': ['Navigation and deep links'],
          'Experiences/Shared/Journeys': ['Cross-layer journeys'],
          'Experiences/Shared/Model': ['Object model'],
          'Content': ['Writing for interfaces'],
          'Content/Messages': ['Choosing a message'],
          'Platforms/iOS': ['Designing the app for iOS'],
          'Platforms/macOS': ['The macOS operator console'],
          'Platforms/macOS/Views': ['Views on macOS'],
          'Platforms/Web': ['Web platform'],
          'Platforms/Web/Views': ['Web views'],
          'Foundation/Color/1 Scales': ['Theme', 'Neutrals', 'Compare Neutrals', 'Accents', 'Status-ready hues'],
          'Foundation/Spacing': ['Density', 'Scale'],
          'Foundation/Typography/1 Specimen': ['Character Set', 'Type Scale', 'Matching Heights', 'Legibility', 'Figures'],
          'Components/Alarm badge': ['Default', 'Shelved', 'Suppressed By Design', 'Out Of Service', 'Disabled', 'High', 'Medium', 'Low', 'Details', 'Long Text', 'Empty', 'Hover', 'Focus'],
          'Components/Metro': ['Default', 'Busy', 'Stale', 'Selected', 'Terminal', 'Disabled', 'Current', 'Possible', 'Traversed', 'Unconfirmed', 'Moving', 'Phone', 'Hover', 'Focus', 'Issue Workflow', 'PR Workflow', 'Build Workflow', 'Plan', 'Incident', 'Change', 'Compact'],
          'Components/Side panel': ['Default', 'Unavailable', 'Unselected', 'Loading', 'Current', 'Long Text', 'Read Only', 'Hover', 'Focus'],
          'Components/Sidebar': ['Default', 'Expanded', 'Closed Area', 'Disabled', 'Hover', 'Focus', 'Compact'],
          'Components/Status chip': ['Default', 'Blocked', 'Alarm', 'Shelved', 'Disabled', 'Routine', 'Watch', 'Decision', 'Acknowledged', 'Unknown', 'Ended', 'Parent'],
          'Patterns/Alarms': ['Return Before Recognition', 'Latched', 'Alarm Flood'],
          'Patterns/Dialogs': ['Rejection', 'Revised Evidence', 'Confirmation'],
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
