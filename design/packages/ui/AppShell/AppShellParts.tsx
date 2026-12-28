import React, { createContext, useContext, useId, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Dialog } from 'radix-ui'
import { HamburgerMenuIcon, ViewVerticalIcon } from '@radix-ui/react-icons'
import { light } from '@afakt/tokens'
import { Button } from '../Button/Button'
import './AppShellParts.css'

type Side = 'left' | 'right'
type Shown = Partial<Record<Side, boolean>>

const Shell = createContext<{
  id: string
  narrow: boolean
  shown: Shown
  show: React.Dispatch<React.SetStateAction<Shown>>
  toggles: React.RefObject<Partial<Record<Side, () => void>>>
} | null>(null)

// Every part belongs inside AppShell, so the context is there.
const useShell = () => useContext(Shell)!

// The style sheet follows `data-narrow`, so this is the one place with the width.
const narrowQuery = `(max-width: ${light['layout.breakpoint.medium']})`
const isNarrow = () => window.matchMedia(narrowQuery).matches
function watchWidth(changed: () => void) {
  const query = window.matchMedia(narrowQuery)
  query.addEventListener('change', changed)
  return () => query.removeEventListener('change', changed)
}

export function AppShell({ children }: {
  /** The parts of the page: a header, a left panel, the content and a right panel. Each is optional. */
  children?: React.ReactNode
}) {
  const id = useId()
  // Without a window, such as in a test that renders on the server, the page is wide.
  const narrow = useSyncExternalStore(watchWidth, isNarrow, () => false)
  const [shown, show] = useState<Shown>({})
  const toggles = useRef<Partial<Record<Side, () => void>>>({})
  return (
    <Shell.Provider value={{ id, narrow, shown, show, toggles }}>
      <div className="shell" data-narrow={narrow}>
        <a
          className="shell-skip"
          href="#workspace"
          onClick={(event) => {
            // Moving the focus without changing the address leaves a router alone.
            event.preventDefault()
            document.getElementById('workspace')?.focus()
          }}
        >
          Skip to content
        </a>
        {children}
      </div>
    </Shell.Provider>
  )
}

export function AppShellHeader({ children }: {
  /** What goes across the top of the page. */
  children?: React.ReactNode
}) {
  return <header className="shell-header">{children}</header>
}

export function AppShellContent({ children }: {
  /** The content of the page. */
  children?: React.ReactNode
}) {
  return <main className="shell-content" id="workspace" tabIndex={-1}>{children}</main>
}

type PanelProps = {
  /** The panel's name, which a screen reader announces. */
  label: string
  /** What goes inside the panel. */
  children?: React.ReactNode
  /** Starts the panel open on a wide screen. On a narrow screen, it starts closed. */
  defaultOpen?: boolean
  /** Whether the panel is open, for a page that controls it. Use it with `onOpenChange`. */
  open?: boolean
  /** Runs when a reader opens or closes the panel. */
  onOpenChange?: (open: boolean) => void
}

function Panel({ side, label, children, defaultOpen, open, onOpenChange }: PanelProps & { side: Side }) {
  const { id, narrow, show, toggles } = useShell()
  // A narrow screen has its own state, so the wide screen keeps the reader's choice.
  const [wide, setWide] = useState(defaultOpen)
  // It starts closed there, even for a controlled panel, until a reader or the page opens it.
  const [sheet, setSheet] = useState(false)
  const [last, setLast] = useState({ narrow, open })
  if (last.narrow !== narrow || last.open !== open) {
    setLast({ narrow, open })
    setSheet(last.narrow === narrow && !!open)
  }
  const shown = !!(narrow ? sheet && (open ?? true) : (open ?? wide))
  const change = (next: boolean) => {
    if (!narrow) setWide(next)
    // A controlled sheet closes when its page says so.
    else if (next || open === undefined) setSheet(next)
    onOpenChange?.(next)
  }
  useLayoutEffect(() => {
    toggles.current[side] = () => change(!shown)
  })
  useLayoutEffect(() => {
    show((all) => ({ ...all, [side]: shown }))
    return () => show((all) => ({ ...all, [side]: undefined }))
  }, [side, shown, show])
  const opener = useRef<HTMLElement | null>(null)

  if (!narrow) return (
    <aside id={`${id}-${side}`} className="shell-panel" data-side={side} aria-label={label} hidden={!shown}>
      {children}
    </aside>
  )
  // Radix would keep a closed drawer, and its focus trap, for one more render. A page
  // that focuses its heading in that render would lose the focus to the trap.
  if (!shown) return null
  return (
    <Dialog.Root open onOpenChange={change} modal={side === 'left'}>
      <Dialog.Overlay className="shell-scrim" />
      <Dialog.Content
        id={`${id}-${side}`}
        className="shell-overlay"
        data-side={side}
        aria-label={label}
        aria-describedby={undefined}
        onOpenAutoFocus={() => {
          opener.current = document.activeElement as HTMLElement | null
        }}
        // The button isn't a `Dialog.Trigger`, so Radix doesn't know where to return the focus.
        onCloseAutoFocus={(event) => {
          event.preventDefault()
          if (document.activeElement === document.body) opener.current?.focus()
        }}
        // The page beside the sheet stays usable, so using it doesn't close the sheet.
        onInteractOutside={side === 'right' ? (event) => event.preventDefault() : undefined}
        // A router's link loads no page, so the drawer closes on the click itself.
        onClick={(event) => {
          if (side === 'left' && (event.target as Element).closest('a[href]')) change(false)
        }}
      >
        <aside
          className="shell-panel"
          aria-label={label}
          // Radix keeps Tab inside a dialog. The sheet isn't modal, so Tab leaves it.
          onKeyDown={(event) => {
            if (side === 'right' && event.key === 'Tab') event.stopPropagation()
          }}
        >
          {children}
        </aside>
      </Dialog.Content>
    </Dialog.Root>
  )
}

export function AppShellLeftPanel({ defaultOpen = true, ...props }: PanelProps) {
  return <Panel side="left" defaultOpen={defaultOpen} {...props} />
}

export function AppShellRightPanel({ defaultOpen = true, ...props }: PanelProps) {
  return <Panel side="right" defaultOpen={defaultOpen} {...props} />
}

export function AppShellPanelButton({ panel, label }: {
  /** The panel that the button opens and closes. Without that panel, there's no button. */
  panel: 'left' | 'right'
  /** The button's name, which a screen reader announces. The button shows an icon. */
  label: string
}) {
  const { id, shown, toggles } = useShell()
  const open = shown[panel]
  if (open === undefined) return null
  const Icon = panel === 'left' ? HamburgerMenuIcon : ViewVerticalIcon
  return (
    <Button
      aria-label={label}
      aria-expanded={open}
      aria-controls={`${id}-${panel}`}
      onClick={(event) => {
        // Safari doesn't focus a clicked button, and a closing drawer returns the focus to it.
        event.currentTarget.focus()
        toggles.current[panel]?.()
      }}
    >
      <Icon aria-hidden />
    </Button>
  )
}
