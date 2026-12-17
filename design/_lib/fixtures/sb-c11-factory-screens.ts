import { commits, checks } from './detail'
import { sample } from './times'

export const revisions = [
  ...commits,
  ['a361e97', 'Reset scroll when access expires', sample.reassign],
  ['6706de4', 'Check the selected board after reconnect', sample.reported],
  ['4af93c1', 'Cover fallback when board access expires', sample.started],
]
export const ids = [
  '9b46ad2dd216ead2fb62517390f982c72bde1aaa',
  'f419c804b98987ca41589b5e0b1883d5c43409bf',
  'a361e97bd811d61c37d968ba4851cb19f215c083',
  '6706de4acbbf7fa8de583ce0b31af111f58dfeb4',
  '4af93c1c377ba3b7ac33f37fb346d26ad04c1dff',
]
export const runs = [checks[3], ...checks.filter((_, i) => i !== 3)]
export const files = [
  {
    area: 'Boards',
    path: 'src/boards/session.ts',
    anchor: 'diff-bbbe184c99d2af1afd2e00e8d8e0bd0219fa3e27eabd2dd3e13e4f68feac27da',
    risk: 'Access after reconnect · Permissions rule',
    hunks: [
      [
        42,
        'function reconnect() {',
        'openBoard(defaultBoard)',
        'const board = lastBoard()',
        'openBoard(canRead(board) ? board : defaultBoard)',
      ],
      [68, 'function remember() {', 'save(board)', 'save(board, filters)'],
    ],
  },
  {
    area: 'Boards',
    path: 'src/boards/selection.ts',
    anchor: 'diff-038b371895fb25b6c6fa67156dfc81c4cd4f4a7f6dd01785b0833a8103faac3d',
    risk: 'Risk unknown',
    hunks: [[18, 'function select() {', 'return first()', 'return active()']],
  },
  {
    area: 'Workspace',
    path: 'src/workspace/scroll.ts',
    anchor: 'diff-a88ff43d232fcdc917d5cd8f12495f70023cb687deabcb8cf4117c2407631c1e',
    risk: 'Risk unknown',
    hunks: [[27, 'function reset() {', 'restoreScroll()', 'scrollTo(0, 0)']],
  },
  {
    area: 'Tests',
    path: 'tests/reconnect.ts',
    anchor: 'diff-69697f6e6b2e6d82a6f6d182d5603f55686c37fe590d8166b17bde11965fe957',
    risk: 'Risk unknown',
    hunks: [[11, 'function verifyBoard() {', 'expectBoard(1)', 'expectBoard(17)']],
  },
  {
    area: 'Tests',
    path: 'tests/access.ts',
    anchor: 'diff-d16b45e7a67b274e026873c8d26e83bdaa76418a56303f46f4ff4c1d7a32b579',
    risk: 'Risk unknown',
    hunks: [[31, 'function verifyFallback() {', 'expectBoard(17)', 'expectBoard(1)']],
  },
] as const
export const previousRun = ['Reconnect tests', sample.comment, '31s', 'Board 17 restored']
export const reports = [
  [
    'Tests',
    'Reconnect restores board 17 · Expected 17, received 1. No retries.',
    'Board selection and fallback passed.',
  ],
  [
    'Coverage',
    'src/boards/session.ts · Lines 44–45 and 16 lines outside the change lack coverage.',
    'src/boards/session.ts · 12 unchanged lines lack coverage.',
  ],
  [
    'Mutation tests',
    'Four edits survived in selection.ts, including returning the first board. Generated clients excluded.',
    'Two edits survived in session.ts, including skipping save. Generated clients excluded.',
  ],
  ['Lint', 'src/boards/selection.ts · Line 19 · no-undef · Import active before use.'],
  ['Security scans', 'Dependency scan · ws 8.17.0 · High severity · No exception.'],
  ['Reviewer findings', 'Sam Park · session.ts · Line 44 · Open · Check access before restoring filters.'],
]
