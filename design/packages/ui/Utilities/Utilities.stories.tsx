import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { expect } from 'storybook/test'
import { CheckIcon } from '@radix-ui/react-icons'
import * as U from './Utilities'
import { ToggleGroup } from '../ToggleGroup/ToggleGroup'
import { FixturesIssues as issues, FixturesHistoryRun as historyRun, FixturesHosts as hosts } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Utilities',
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 240 },
      description: {
        component:
          'Accessible Icon and Visually Hidden add spoken text without a tab stop. Direction Provider reverses horizontal arrow navigation in RTL. Portal preserves normal DOM tab order at its destination. Slot keeps the child’s keyboard behavior, including Enter for links.',
      },
    },
  },
}
export const AccessibleIcon = () => (
  <span className="rx-row">
    <U.AccessibleIcon label="Passed">
      <CheckIcon />
    </U.AccessibleIcon>
    <RecordText>{historyRun.checks.passed} checks</RecordText>
  </span>
)
export const DirectionProvider = () => (
  <U.DirectionProvider dir="rtl">
    <ToggleGroup
      type="single"
      aria-label="Run host"
      options={hosts}
      defaultValue={hosts[0]}
    />
  </U.DirectionProvider>
)
export const Portal = () => (
  <div>
    {historyRun.issue.title}
    <U.Portal><RecordText>{historyRun.checks.running} checks running</RecordText></U.Portal>
  </div>
)
export const Slot = () => (
  <U.Slot>
    <a href={'#' + issues[0].id}><RecordText>{issues[0].id}</RecordText></a>
  </U.Slot>
)
export const VisuallyHidden = () => (
  <span className="reticle">
    <button className="rx-control">
      ×<U.VisuallyHidden><RecordText>Dismiss {issues[0].id}</RecordText></U.VisuallyHidden>
    </button>
  </span>
)
export const Default = () => (
  <div className="rx-stack">
    <AccessibleIcon />
    <DirectionProvider />
    <Portal />
    <Slot />
    <VisuallyHidden />
  </div>
)
export const HiddenText = {
  tags: ['test-case'],
  render: () => <U.VisuallyHidden>More actions</U.VisuallyHidden>,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await expect(canvasElement.textContent).toBe('More actions')
  },
}
