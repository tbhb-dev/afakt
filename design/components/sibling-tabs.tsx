import React from 'react'
import './designed.css'
import { Tabs } from './tabs'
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
