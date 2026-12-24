import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Toast as R } from 'radix-ui'
import './Toast.css'
import '../Controls/Controls.css'

export function Toast({
  title,
  children,
  defaultOpen = false,
  disabled,
}: {
  /** The notice's title. */
  title: string
  /** The notice's text. */
  children: React.ReactNode
  /** Starts with the notice open. */
  defaultOpen?: boolean
  /** Turns off the Show run update button. */
  disabled?: boolean
}) {
  const [open, setOpen] = React.useState(defaultOpen)
  return (
    <R.Provider>
      <span className="reticle">
        <button
          className="rx-control"
          disabled={disabled}
          onClick={() => setOpen(true)}
        >
          Show run update
        </button>
      </span>
      <R.Root className="rx-panel rx-toast" open={open} onOpenChange={setOpen}>
        <R.Title><RecordText>{title}</RecordText></R.Title>
        <R.Description><RecordText>{children}</RecordText></R.Description>
        <span className="reticle"><R.Close className="rx-control">Dismiss</R.Close></span>
      </R.Root>
      <R.Viewport className="rx-notices" />
    </R.Provider>
  )
}
