import { RecordText } from '../_lib/record-text'
import '../_lib/controls.css'
import React from 'react'
import { Slot } from 'radix-ui'
import './button.css'

export const Button = React.forwardRef<
  HTMLButtonElement,
  React.ComponentProps<'button'> & { primary?: boolean; asChild?: boolean }
>(({ primary, asChild, children, className = '', ...props }, ref) => {
  const Control = asChild ? Slot.Root : 'button'
  return (
    <span className="reticle">
      <Control
        ref={ref}
        className={'btn tbhbdev-label ' + className}
        data-primary={primary}
        {...props}
      >
        {asChild ? children : <RecordText>{children}</RecordText>}
      </Control>
    </span>
  )
})

export function HashButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = React.useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
    } catch {
      window.prompt('Copy ' + label, value)
    }
  }
  return (
    <Button className="hash-button" title={value} aria-label={'Copy ' + label + ' ' + value}
      onClick={copy} onBlur={() => setCopied(false)}>
      <span aria-live="polite">{copied ? 'Copied' : value.replace(/^sha256:/, '').slice(0, 10)}</span> ⧉
    </Button>
  )
}
