import { RecordText } from '../RecordText/RecordText'
import '../Controls/Controls.css'
import React from 'react'
import { Slot } from 'radix-ui'
import './Button.css'

export const Button = React.forwardRef<
  HTMLButtonElement,
  React.ComponentProps<'button'> & {
    /** Gives the main action of a group its filled style. */
    primary?: boolean
    /** Gives the style and props to the one child element, such as a link, in place of a `button`. */
    asChild?: boolean
    /** More classes, after the button's own. */
    className?: string
  }
>(({ primary, asChild, children, className = '', ...props }, ref) => {
  const Control = asChild ? Slot.Root : 'button'
  return (
    <span className="reticle">
      <Control
        ref={ref}
        className={'btn afakt-label ' + className}
        data-primary={primary}
        {...props}
      >
        {asChild ? children : <RecordText>{children}</RecordText>}
      </Control>
    </span>
  )
})

export function CopyIdButton({ value, label }: {
  /** The full ID to copy. The button shows its first 10 characters, without a `sha256:` prefix. */
  value: string
  /** What the ID belongs to, for the button's spoken description. */
  label: string
}) {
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
