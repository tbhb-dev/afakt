import React from 'react'
import '../Designed/Designed.css'
import { Tabs } from '../Tabs/Tabs'
export function SiblingTabs({
  items,
  disabled,
  label,
}: {
  items: Record<string, React.ReactNode>
  disabled?: string
  label: string
}) {
  return <Tabs manual disabled={disabled} items={items} label={label} />
}
