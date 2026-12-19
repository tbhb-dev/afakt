import React from 'react'
import { Workspace } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/App shell and navigation',
  parameters: { layout: 'fullscreen' },
}
export function FactoryHeader() {
  return <Workspace home="Factory / Overview" />
}

export const CollapsedLabels = () => (
  <Workspace home="Factory / Overview" collapsed />
)
export const SkipLinkFocus = () => (
  <Workspace home="Factory / Overview" focusSkip />
)
export const CoverageUnknown = () => (
  <Workspace home="Factory / Overview" unavailable />
)
export const ActivePriority = () => (
  <Workspace home="Factory / Overview" initialAlarm="Active" />
)
export const AcknowledgedPriority = () => (
  <Workspace home="Factory / Overview" initialAlarm="Acknowledged" />
)
export const AlarmSheet = () => (
  <Workspace
    home="Factory / Overview"
    initialAlarm="Active"
    initialPanel="Active alarms"
  />
)
export const AccountAndBuild = () => (
  <Workspace home="Factory / Overview" initialPanel="Account" />
)
export const ProductCatalog = () => <Workspace home="Products / Catalog" />
export const SessionDraft = () => <Workspace home="Intent / Sessions" />
export const BoardSelection = () => <Workspace home="Planning / Boards" />
export const PlatformAdministration = () => (
  <Workspace home="Platform / Administration" />
)
export const DashboardPeriod = () => <Workspace home="Insights / Dashboards" />
export const ArticleHeading = () => <Workspace home="Knowledge / Runbooks" />

export const DetailRoute = () => <Workspace home="Factory / Proof" detail />

export const AlarmDuringSession = () => (
  <Workspace home="Intent / Sessions" initialAlarm="Active" collapsed />
)

export const ClosedArea = () => (
  <Workspace home="Planning / Boards" areaClosed />
)
