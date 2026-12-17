import { RecordText } from '../_lib/record-text'
import React from 'react'
import { AlertDialog as R } from 'radix-ui'
import './alert-dialog.css'
import '../_lib/controls.css'
import './dialog.css'
export function AlertDialog({
  label,
  children,
  disabled,
  defaultOpen,
}: {
  label: string
  children: React.ReactNode
  disabled?: boolean
  defaultOpen?: boolean
}) {
  return (
    <R.Root defaultOpen={defaultOpen}>
      <span className="reticle">
        <R.Trigger className="rx-control" disabled={disabled}>
          <RecordText>Cancel run · {label}</RecordText>
        </R.Trigger>
      </span>
      <R.Portal>
        <R.Overlay className="shade" />
        <R.Content className="dialog rx-alert-dialog">
          <R.Title><RecordText>Cancel {label}?</RecordText></R.Title>
          <R.Description><RecordText>{children}</RecordText></R.Description>
          <div className="rx-row">
            <span className="reticle"><R.Cancel className="rx-control">Keep running</R.Cancel></span>
            <span className="reticle"><R.Action className="rx-control">Cancel run</R.Action></span>
          </div>
        </R.Content>
      </R.Portal>
    </R.Root>
  )
}
