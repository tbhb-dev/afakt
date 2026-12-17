import { RecordText } from '../RecordText/RecordText'
import '../Controls/Controls.css'
import React from 'react'
import { Slot } from 'radix-ui'
import './Button.css'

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
    <Button className="hash-button" title={value} aria-description={'Copy ' + label + ' ' + value}
      onClick={copy} onBlur={() => setCopied(false)}>
      <span aria-live="polite">{copied ? 'Copied' : value.replace(/^sha256:/, '').slice(0, 10)}</span> ⧉
    </Button>
  )
}
