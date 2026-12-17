import { RecordText } from '../_lib/record-text'
import '../_lib/controls.css'
import React from 'react'
import { Tabs as T } from 'radix-ui'
import './tabs.css'
export function Tabs({
  items,
  label,
  disabled = '',
  defaultValue = '',
  manual = false,
}: {
  items: Record<string, React.ReactNode>
  label: string
  disabled?: string
  defaultValue?: string
  manual?: boolean
}) {
  const keys = Object.keys(items)
  return (
    <T.Root
      defaultValue={defaultValue || keys[0]}
      activationMode={manual ? 'manual' : 'automatic'}
    >
      <T.List className="tabs" aria-label={label}>
        {keys.map((k) => (
          <span className="reticle" key={k}>
            <T.Trigger disabled={disabled === k} value={k}>
              <RecordText>{k}</RecordText>
            </T.Trigger>
          </span>
        ))}
      </T.List>
      {keys.map((k) => (
        <T.Content key={k} value={k}>
          <RecordText>{items[k]}</RecordText>
        </T.Content>
      ))}
    </T.Root>
  )
}
