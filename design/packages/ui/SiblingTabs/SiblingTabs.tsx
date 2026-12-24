import React from 'react'
import '../Designed/Designed.css'
import { Tabs } from '../Tabs/Tabs'
export function SiblingTabs({
  items,
  disabled,
  label,
}: {
  /** The content of each tab, by the tab's name. */
  items: Record<string, React.ReactNode>
  /** The name of the tab to turn off. */
  disabled?: string
  /** The name of the tab list for a screen reader. */
  label: string
}) {
  return <Tabs manual disabled={disabled} items={items} label={label} />
}
