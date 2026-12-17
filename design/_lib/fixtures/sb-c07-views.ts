import type { Snapshot } from '../../platforms/web/views/record-surfaces'

const Run: Snapshot = {
  "id": "RUN-841",
  "title": "Release verification",
  "state": "running",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Stage": "Verify package signatures",
    "Agent": "Agent · Kestrel",
    "Output": "All signatures match the release manifest.",
    "Run key": "run-841"
  },
  "relationship": "Brief BR-42 · Agent Kestrel · Host build-east",
  "history": "Attempt 1 · Manifest downloaded",
  "evidence": "Attempt 1 · Signature verification in progress"
}
const RunExamples: Record<string, Snapshot> = {
  Typical: Run,
  LongText: { ...Run, title: "Release verification for the signed macOS distribution across both regional package mirrors", id: "RUN-841-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Run, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Run, revision: undefined },
  Selected: Run,
  Ended: { ...Run, state: "ended", evidence: "Attempt 1 · Verified all package signatures", result: "Passed signature verification", next: undefined, denied: true },
  Initial: { ...Run, state: "start", fields: { ...Run.fields, Stage: "Awaiting placement", Output: undefined }, relationship: "Brief BR-42 · Agent Kestrel", history: "Brief accepted", evidence: "Awaiting the first attempt", next: "Check runner placement" },
  Fault: { ...Run, state: 'ended', result: 'Failed · Package mirror timed out', fields: { ...Run.fields, Output: 'No response from primary' }, evidence: 'Attempt 1 · Package mirror timed out', alarm: 'Replica offline · Person Imani Chen must restore routing before the remaining mirror saturates.' },
}

const Runbook: Snapshot = {
  "id": "RB-18",
  "title": "Restore the package mirror",
  "state": "current",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Entry condition": "Replication lag exceeds five minutes",
    "Maintainer": "Person · Imani Chen",
    "Verification": "Compare the replica digest with the primary.",
    "Last rehearsal": "2026-12-10T12:15Z"
  },
  "relationship": "Standard STD-42",
  "history": "Replica recovery rehearsed",
  "evidence": "Stop if the primary is unhealthy. Restore the previous route before retrying."
}
const RunbookExamples: Record<string, Snapshot> = {
  Typical: Runbook,
  LongText: { ...Runbook, title: "Restore the package mirror after a partial replication failure during a regional cutover", id: "RB-18-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Runbook, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Runbook, revision: undefined },
  Selected: Runbook,
  Ended: { ...Runbook, state: "withdrawn", result: "Replaced by automatic failover", next: undefined, denied: true },
  Initial: { ...Runbook, state: "draft", next: "Review the recovery procedure" },
}

const ServiceLevelObjective: Snapshot = {
  "id": "SLO-24",
  "title": "Package download availability",
  "state": "measured",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Target": "99.95% successful requests",
    "Service owner": "Person · Priya Rao",
    "Window": "Rolling 30 days",
    "Evaluation time": "2026-12-14T11:40Z"
  },
  "relationship": "Metric · Successful downloads · Component · Registry",
  "history": "Target reviewed by the service owner",
  "evidence": "All valid download requests · 28% of error budget remains"
}
const ServiceLevelObjectiveExamples: Record<string, Snapshot> = {
  Typical: ServiceLevelObjective,
  LongText: { ...ServiceLevelObjective, title: "Package download availability across production regions during scheduled maintenance and failover", id: "SLO-24-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...ServiceLevelObjective, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...ServiceLevelObjective, revision: undefined },
  Selected: ServiceLevelObjective,
  Ended: { ...ServiceLevelObjective, state: "retired", result: "Traffic moved to the regional registry", next: undefined, denied: true },
  Initial: { ...ServiceLevelObjective, state: "proposed", next: "Validate the request sample" },
  Breach: { ...ServiceLevelObjective, evidence: 'All valid download requests · Error budget exhausted', next: 'Person · Priya Rao reviews the breach after the next sample', watch: true },
}

const Session: Snapshot = {
  "id": "SES-74",
  "title": "Investigate slow package downloads",
  "state": "open",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Current goal": "Trace the slowest mirror",
    "Delegating person": "Person · Ada Park",
    "Active agent": "Agent · Kestrel",
    "Last activity": "2026-12-14T11:42Z"
  },
  "relationship": "Person · Ada Park",
  "history": "Mirror traces requested",
  "evidence": "Delegation covers read-only diagnostics",
  "next": "Review the agent’s trace"
}
const SessionExamples: Record<string, Snapshot> = {
  Typical: Session,
  LongText: { ...Session, title: "Investigate slow package downloads after switching the release pipeline to regional package mirrors", id: "SES-74-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Session, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Session, revision: undefined },
  Selected: Session,
  Ended: { ...Session, state: "ended", result: "Identified a saturated replica", next: undefined, denied: true },
}

const Spike: Snapshot = {
  "id": "SPI-37",
  "title": "Local caching reduces build latency",
  "state": "testing",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Experiment": "Replay clean builds with a warm cache",
    "Investigator": "Person · Omar Reed",
    "Result": "Median duration fell by 18%.",
    "Trial revision": "7aa93dc"
  },
  "relationship": "Issue SPI-37 · Run RUN-662",
  "history": "Baseline captured",
  "evidence": "Retain the report only"
}
const SpikeExamples: Record<string, Snapshot> = {
  Typical: Spike,
  LongText: { ...Spike, title: "Local caching reduces build latency even when multiple release jobs request the same package simultaneously", id: "SPI-37-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Spike, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Spike, revision: undefined },
  Selected: Spike,
  Ended: { ...Spike, state: "reported", result: "Report saved and trial code discarded", next: undefined, denied: true },
  Initial: { ...Spike, state: "proposed", fields: { ...Spike.fields, Result: undefined }, next: "Review the baseline" },
}

const Standard: Snapshot = {
  "id": "STD-42",
  "title": "Release integrity",
  "state": "draft",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Rule": "Sign every published package",
    "Owner": "Person · Hana Kim",
    "Scope": "Production registries",
    "Effective revision": "v3.4"
  },
  "relationship": "Runbook RB-18",
  "history": "Signature check reviewed",
  "evidence": "Test · Reject unsigned uploads. Exceptions · None.",
  "next": "Verify the unsigned package test"
}
const StandardExamples: Record<string, Snapshot> = {
  Typical: Standard,
  LongText: { ...Standard, title: "Release integrity for packages promoted from staging to the production registry", id: "STD-42-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Standard, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Standard, revision: undefined },
  Selected: Standard,
  Ended: { ...Standard, state: "retired", result: "Replaced by registry policy", next: undefined, denied: true },
}

const StandingGrant: Snapshot = {
  "id": "GRT-12",
  "title": "Mirror maintenance access",
  "state": "effective",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Permitted act": "Restart a replica",
    "Issuer": "Person · Imani Chen",
    "Bounds": "Staging replicas only",
    "Expiry": "2026-12-18T17:00Z"
  },
  "relationship": "Policy POL-9 · Role · Mirror operator",
  "history": "Scope verified at issue",
  "evidence": "Production excluded · staging-east is within bounds",
  "next": "Recheck scope before restart"
}
const StandingGrantExamples: Record<string, Snapshot> = {
  Typical: StandingGrant,
  LongText: { ...StandingGrant, title: "Mirror maintenance access during the regional registry migration and recovery exercise", id: "GRT-12-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...StandingGrant, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...StandingGrant, revision: undefined },
  Selected: StandingGrant,
  Ended: { ...StandingGrant, state: "expired", updated: "2026-12-18T17:01Z", evidence: "Staging access closed. Production remains excluded.", result: "Access ended at expiry", next: undefined, denied: true },
}

const Statement: Snapshot = {
  "id": "STM-83",
  "title": "“Keep the primary online during recovery.”",
  "state": "recorded",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Intent": "Constrain the recovery plan",
    "Author": "Person · Ada Park",
    "Source turn": "Turn 14",
    "Utterance time": "2026-12-14T11:32Z"
  },
  "relationship": "Session SES-74",
  "history": "Original wording preserved",
  "evidence": "Original statement · Session SES-74",
  "next": "Confirm the recovery constraint"
}
const StatementExamples: Record<string, Snapshot> = {
  Typical: Statement,
  LongText: { ...Statement, title: "“Keep the primary online during recovery and verify the manifest against both replicas before restoring traffic.”", id: "STM-83-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Statement, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Statement, revision: undefined },
  Selected: Statement,
  Ended: { ...Statement, state: "superseded", links: [{ label: "Original turn 14", text: Statement.title }, { label: "Correction in turn 16", text: "Keep the primary online until both replicas pass verification." }], result: "Corrected in turn 16", next: undefined, denied: true },
}

const Task: Snapshot = {
  "id": "TSK-84",
  "title": "Verify replica consistency",
  "state": "queued",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Work slice": "Compare manifest digests",
    "Assignee": "Agent · Kestrel",
    "Completion test": "Both regions return the same digest.",
    "Parent revision": "rev-19"
  },
  "relationship": "Leaf parent · Defect REG-82",
  "links": [
    { "label": "Defect REG-82", "text": "Leaf parent · Replicas return inconsistent manifests" },
    { "label": "Task issue TSK-84", "text": "Issue identity · Verify replica consistency" }
  ],
  "history": "Assigned to the registry agent",
  "evidence": "Read from both regional endpoints",
  "next": "Check replica readiness"
}
const TaskExamples: Record<string, Snapshot> = {
  Typical: Task,
  LongText: { ...Task, title: "Verify replica consistency before promoting the signed registry snapshot to production", id: "TSK-84-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Task, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Task, revision: undefined },
  Selected: Task,
  Ended: { ...Task, state: "finished", result: "Both digests matched", next: undefined, denied: true },
}

const Workflow: Snapshot = {
  "id": "WF-53",
  "title": "Publish registry client",
  "state": "executing",
  "revision": "r7",
  "updated": "2026-12-14T11:45Z",
  "fields": {
    "Current stage": "Verify artifacts",
    "Operator": "Person · Hana Kim",
    "Task queue": "release-verification",
    "Definition version": "v4.8"
  },
  "relationship": "Started agent run RUN-841",
  "history": "Release manifest received",
  "evidence": "Artifact verification started"
}
const WorkflowExamples: Record<string, Snapshot> = {
  Typical: Workflow,
  LongText: { ...Workflow, title: "Publish registry client to regional distribution channels after verifying the signing certificate", id: "WF-53-registry-recovery-us-east-production-20261214" },
  MissingFields: { ...Workflow, fields: {}, stale: true, denied: true, next: undefined },
  MissingRevision: { ...Workflow, revision: undefined },
  Selected: Workflow,
  Ended: { ...Workflow, state: "completed", result: "Client published", next: undefined, denied: true },
  Initial: { ...Workflow, state: "waiting", fields: { ...Workflow.fields, "Current stage": "Awaiting capacity" }, relationship: "Policy · Release integrity", next: "Check queue capacity" },
  Fault: { ...Workflow, state: 'failed', result: 'Signing certificate expired', denied: true },
}

export const examples = {
  'run': RunExamples,
  'runbook': RunbookExamples,
  'service-level-objective': ServiceLevelObjectiveExamples,
  'session': SessionExamples,
  'spike': SpikeExamples,
  'standard': StandardExamples,
  'standing-grant': StandingGrantExamples,
  'statement': StatementExamples,
  'task': TaskExamples,
  'workflow': WorkflowExamples,
}
