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
  /** The content of each tab, by the tab's name. */
  items: Record<string, React.ReactNode>
  /** The name of the tab list for a screen reader. */
  label: string
  /** The name of the tab to turn off. */
  disabled?: string
  /** The name of the tab to start on. Without it, the first one is open. */
  defaultValue?: string
  /** Waits for Enter or Space before it opens the tab that has focus. */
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
