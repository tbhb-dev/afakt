import { RecordText } from '../RecordText/RecordText'
import React, { useEffect, useRef, useState } from 'react'
import { Collapsible, Popover, ToggleGroup } from 'radix-ui'
import {
  BarChartIcon,
  ChatBubbleIcon,
  ReaderIcon,
  CubeIcon,
  StackIcon,
  CalendarIcon,
  RowsIcon,
  DashboardIcon,
  BellIcon,
  GearIcon,
  DesktopIcon,
  ChevronDownIcon,
  Component1Icon,
  HamburgerMenuIcon,
} from '@radix-ui/react-icons'
import { Tooltip } from '../Tooltip/Tooltip'
import { Button } from '../Button/Button'
import { TimeZoneProvider, useTimeZone } from '../Time/Time'
import { floatingGap } from '@afakt/tokens'
import { AccountControl, type Account } from '../AccountControl/AccountControl'
import './AppShell.css'

const areas = [
  ['Products', CubeIcon, [
    ['Products overview', DashboardIcon],
    ['Catalog', StackIcon],
    ['Product home', CubeIcon],
    ['Environments and deployments', DesktopIcon],
    ['Releases and versions', StackIcon],
    ['Health and service levels', DashboardIcon],
    ['Users and feedback', RowsIcon],
    ['Components', Component1Icon],
    ['Repositories', StackIcon],
    ['Feedback', RowsIcon],
    ['Live versions', DesktopIcon],
  ]],
  ['Intent', ChatBubbleIcon, [
    ['Conversation', RowsIcon],
    ['Agent activity', RowsIcon],
    ['Agent questions', RowsIcon],
    ['Session workspace', RowsIcon],
    ['Background runs and sessions', RowsIcon],
  ]],
  ['Planning', CalendarIcon, [
    ['Issues', RowsIcon],
    ['Plan board', DashboardIcon],
    ['Epics', StackIcon],
    ['Initiatives', StackIcon],
    ['Roadmap', CalendarIcon],
    ['Milestones', CalendarIcon],
    ['Cycles', CalendarIcon],
    ['Inbox', BellIcon],
    ['Triage', RowsIcon],
  ]],
  ['Factory', DashboardIcon, [['Pull requests', Component1Icon], ['Active alarms', BellIcon]]],
  ['Knowledge', ReaderIcon, [
    ['Knowledge overview', RowsIcon],
    ['Search and browse', RowsIcon],
    ['Reading a document', RowsIcon],
    ['Citations', RowsIcon],
    ['Decision records', RowsIcon],
    ['Graph exploration', RowsIcon],
  ]],
  ['Insights', BarChartIcon, [
    ['Overview', DashboardIcon],
    ['Explore and query', RowsIcon],
    ['Metric detail', RowsIcon],
    ['Inspect contributors', RowsIcon],
    ['Flow measures', RowsIcon],
    ['Model usage and costs', RowsIcon],
    ['Objectives and key results', RowsIcon],
    ['Reports and saved views', RowsIcon],
  ]],
  ['Platform', GearIcon, [
    ['Hosts', DesktopIcon],
    ['Environment overview', RowsIcon],
    ['Resource console', RowsIcon],
    ['Health and capacity', RowsIcon],
    ['Configuration and flags', RowsIcon],
    ['Credentials and access', RowsIcon],
    ['Deployments', CubeIcon],
    ['Settings and access', GearIcon],
  ]],
] as const

function Section({ area: [title, Icon, links], compact, current, active, select }: {
  area: typeof areas[number]
  compact: boolean
  current: string
  active: boolean
  select: (name: string) => void
}) {
  const [expanded, setExpanded] = useState(true)
  const destinations = (
    <ul>
      {links.map(([name, Mark]) => {
        const link = (
          <a href="#workspace" aria-current={current === name ? 'page' : undefined} onClick={() => select(name)}>
            <Mark />
            <span>{name}</span>
          </a>
        )
        return (
          <li key={name}>
            <span className="reticle">
              {compact ? <Popover.Close asChild>{link}</Popover.Close> : link}
            </span>
          </li>
        )
      })}
    </ul>
  )

  if (compact) return (
    <Popover.Root>
      <span className="reticle">
        <Tooltip text={title}>
          <Popover.Trigger aria-label={title} data-current={active}>
            <Icon />
          </Popover.Trigger>
        </Tooltip>
      </span>
      <Popover.Content
        className="section-flyout"
        aria-label={title}
        side="right"
        align="start"
        sideOffset={floatingGap()}
        collisionPadding={floatingGap()}
      >
        <strong>{title}</strong>
        {destinations}
      </Popover.Content>
    </Popover.Root>
  )

  return (
    <Collapsible.Root open={expanded} onOpenChange={setExpanded} data-current={active}>
      <span className="reticle">
        <Collapsible.Trigger aria-label={title}>
          <Icon />
          <span>{title}</span>
          <ChevronDownIcon />
        </Collapsible.Trigger>
      </span>
      <Collapsible.Content>{destinations}</Collapsible.Content>
    </Collapsible.Root>
  )
}

const zeroCounts = {
  'Active alarms': 0,
  Shelved: 0,
  'Suppressed by design': 0,
  'Out of service': 0,
  Disabled: 0,
}

function ZoneToggle() {
  const { zone, setZone } = useTimeZone()
  return (
    <ToggleGroup.Root
      type="single"
      className="zone-toggle"
      aria-label="Time zone"
      value={zone}
      onValueChange={(v) => v && setZone(v as 'local' | 'UTC')}
    >
      <span className="reticle"><ToggleGroup.Item className="afakt-label" value="local">Local</ToggleGroup.Item></span>
      <span className="reticle"><ToggleGroup.Item className="afakt-label" value="UTC">UTC</ToggleGroup.Item></span>
    </ToggleGroup.Root>
  )
}

type ShellProps = {
  /** The account to start with. Logging in and out changes it from there. */
  defaultAccount?: Account
  /** The content of the current page. Another destination shows a note that it has nothing to display. */
  children?: React.ReactNode
  /** Starts with the sidebar collapsed to icons. */
  defaultCollapsed?: boolean
  /** The destination to start on, by its full name in the sidebar, such as `Issues` or `Hosts`. Any other name stops the shell with an error. */
  defaultCurrent?: string
  /** Shows the current destination as the page's `h1`. */
  showHeading?: boolean
  /** The counts in the strip below the header, by label. */
  counts?: Record<string, number>
}

export function AppShell({
  defaultAccount = { state: 'signed-out' },
  defaultCollapsed = false,
  defaultCurrent = 'Issues',
  showHeading = true,
  counts = zeroCounts,
  children,
}: ShellProps) {
  return (
    <TimeZoneProvider>
      <Shell {...{ defaultAccount, defaultCollapsed, defaultCurrent, showHeading, counts }}>{children}</Shell>
    </TimeZoneProvider>
  )
}

function Shell({ children, defaultAccount, defaultCollapsed, defaultCurrent, showHeading, counts }: ShellProps) {
  const [account, setAccount] = useState(defaultAccount)
  const [compact, setCompact] = useState(defaultCollapsed)
  const [current, setCurrent] = useState(defaultCurrent)
  const area = areas.find(([, , links]) =>
    links.some(link => link[0] === current),
  )![0]
  const drawer = useRef<HTMLDialogElement>(null)
  const [query] = useState(() => window.matchMedia('(max-width: 46rem)'))
  const [phone, setPhone] = useState(query.matches)
  useEffect(() => {
    const update = () => setPhone(query.matches)
    query.addEventListener('change', update)
    return () => query.removeEventListener('change', update)
  }, [query])

  const navigation = (
    <nav aria-label="Workspaces" id="workspaces">
      {phone ? (
        <Button aria-label="Close navigation" onClick={() => drawer.current?.close()}>
          Close
        </Button>
      ) : (
        <Button
          className="width"
          aria-controls="workspaces"
          aria-label={compact ? 'Expand sidebar' : 'Collapse sidebar'}
          onClick={() => setCompact(!compact)}
        >
          <HamburgerMenuIcon />
        </Button>
      )}
      {areas.map((section) => {
        const [title] = section
        return (
          <React.Fragment key={title}>
            {['Products', 'Platform'].includes(title) && (
              <div className="eyebrow">
                {title === 'Products' ? 'Task' : 'System'}
              </div>
            )}
            <Section
              area={section}
              compact={!phone && compact}
              current={current}
              active={area === title}
              select={(name) => {
                setCurrent(name)
                drawer.current?.close()
              }}
            />
          </React.Fragment>
        )
      })}
    </nav>
  )
  return (
    <div className="shell" data-compact={!phone && compact}>
      <header>
        {phone ? (
          <Button aria-label="Open navigation" aria-haspopup="dialog" onClick={() => drawer.current?.showModal()}>
            <HamburgerMenuIcon />
          </Button>
        ) : <CubeIcon />}
        <div className="shell-context">
          <strong>Sky Route</strong>
          {!phone && <span className="muted">/</span>}
          <span>{area}</span>
        </div>
        <ZoneToggle />
        <div className="shell-account">
          <AccountControl
            account={account}
            onLogin={() => setAccount({ state: 'signing-in' })}
            onLogout={() => setAccount({ state: 'signed-out' })}
          />
        </div>
      </header>
      <div className="strip" role="region" aria-label="Alarm counts">
        <b>Factory</b>
        {Object.entries(counts).map(([label, n]) => (
          <span className="count-item" key={label}>
            <RecordText>{label}</RecordText>
            <b className="count" data-zero={n === 0}>{n}</b>
          </span>
        ))}
      </div>
      {phone ? (
        <dialog ref={drawer} className="workspace-drawer" aria-label="Workspaces">
          {navigation}
        </dialog>
      ) : navigation}
      <main id="workspace" tabIndex={-1}>
        {showHeading && (
          <>
            <div className="eyebrow">{area} / Sky Route</div>
            <h1>{current}</h1>
          </>
        )}
        {current === defaultCurrent ? (
          children
        ) : (
          <p className="muted">No {current.toLowerCase()} to display.</p>
        )}
      </main>
    </div>
  )
}
