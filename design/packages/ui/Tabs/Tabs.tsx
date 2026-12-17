import { RecordText } from '../RecordText/RecordText'
import '../Controls/Controls.css'
import React from 'react'
import { Tabs as T } from 'radix-ui'
import './Tabs.css'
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
      defaultValue={encodeURIComponent(defaultValue || keys[0])}
      activationMode={manual ? 'manual' : 'automatic'}
    >
      <T.List className="tabs" aria-label={label}>
        {keys.map((k) => (
          <span className="reticle" key={k}>
            <T.Trigger disabled={disabled === k} value={encodeURIComponent(k)}>
              <RecordText>{k}</RecordText>
            </T.Trigger>
          </span>
        ))}
      </T.List>
      {keys.map((k) => (
        <T.Content key={k} value={encodeURIComponent(k)}>
          <RecordText>{items[k]}</RecordText>
        </T.Content>
      ))}
    </T.Root>
  )
}
