import React from 'react'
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
  <Workspace home="Factory / Overview" areasClosed initialAlarm="Active" />
)
export const Business = () => (
  <Workspace home="Insights / Dashboards" initialRole="Business" />
)
export const Visitor = () => (
  <Workspace home="Knowledge / Runbooks" initialRole="Visitor" />
)
export const OperatorAlarm = () => (
  <Workspace home="Factory / Active alarms" initialAlarm="Active" />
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
