import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { ContextMenu as R } from 'radix-ui'
import './ContextMenu.css'
import '../Controls/Controls.css'

export function ContextMenu({
  label,
  children,
  disabled,
}: {
  /** What the menu is for. The button shows it after Right-click, and it heads the menu. */
  label: string
  /** The items, built from `ContextMenu` in `radix-ui`. */
  children: React.ReactNode
  /** Turns off the button and its menu. */
  disabled?: boolean
}) {
  return (
    <R.Root>
      <span className="reticle">
        <R.Trigger disabled={disabled} asChild>
          <button
            disabled={disabled}
            className="rx-control"
            onKeyDown={(e) => {
              if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
                e.preventDefault()
                const { left, bottom } = e.currentTarget.getBoundingClientRect()
                e.currentTarget.dispatchEvent(
                  new MouseEvent('contextmenu', {
                    bubbles: true,
                    clientX: left,
                    clientY: bottom,
                  }),
                )
              }
            }}
          >
            <RecordText>Right-click {label}</RecordText>
          </button>
        </R.Trigger>
      </span>
      <R.Portal>
        <R.Content className="rx-panel rx-context-menu">
          <R.Label className="muted"><RecordText>{label}</RecordText></R.Label>
          {children}
        </R.Content>
      </R.Portal>
    </R.Root>
  )
}
