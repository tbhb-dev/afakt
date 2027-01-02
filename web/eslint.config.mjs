import tseslint from 'typescript-eslint'

const STORE = 'Keep data out of the browser’s storage.'
const refuse = (message, names) => names.map((name) => ({ name, message }))
const NETWORK = refuse('Call the server through the SDK in src/shared/api/.', [
  'fetch',
  'XMLHttpRequest',
  'WebSocket',
  'EventSource',
])
const TRANSPORT = { regex: '^openapi-fetch(?:/|$)', message: 'Use @afakt/sdk for API types and requests.' }
const SDK = { regex: '^@afakt/sdk(?:/|$)', message: 'Import the SDK from shared/api or a module’s api folder.' }
const imports = (...patterns) => ['error', { patterns }]
const STORAGE = refuse(STORE, ['localStorage', 'sessionStorage', 'indexedDB'])
// Also refuses window.fetch, globalThis.localStorage, and the like.
const globals = (names) => ['error', { globals: names, checkGlobalObject: true }]

const only = (what, ...selectors) => selectors.map((selector) => ({ selector, message: `main.tsx has no ${what}.` }))
const WIRING = [
  ...only(
    'condition',
    ':matches(IfStatement, ConditionalExpression, SwitchStatement, LogicalExpression, ChainExpression)',
    'AssignmentExpression[operator=/^(&&|\\|\\||\\?\\?)=$/]',
  ),
  ...only('loop', ':matches(ForStatement, ForInStatement, ForOfStatement, WhileStatement, DoWhileStatement)'),
  ...only(
    'component',
    ':function :matches(JSXElement, JSXFragment)',
    ':matches(FunctionDeclaration, VariableDeclarator[init.type=/Function/])[id.name=/^[A-Z]/]',
    ':matches(ClassDeclaration, ClassExpression)',
  ),
  ...only(
    'hook',
    'CallExpression:matches([callee.name=/^use([A-Z0-9]|$)/], [callee.property.name=/^use([A-Z0-9]|$)/])',
  ),
]

export default tseslint.config(
  ...tseslint.configs.strictTypeChecked,
  {
    languageOptions: { parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname } },
    // A comment can't turn off a rule. ESLint warns about one, and a warning fails the check.
    linterOptions: { noInlineConfig: true },
  },
  { files: ['**/*.{js,cjs,mjs}'], ...tseslint.configs.disableTypeChecked },
  // The files outside src/ run in Node, not in the browser.
  {
    files: ['*.{cjs,mjs}'],
    languageOptions: { globals: { process: 'readonly', console: 'readonly', module: 'writable' } },
  },
  {
    files: ['src/**'],
    // The rule follows window.fetch only if it knows window.
    languageOptions: { globals: { window: 'readonly', self: 'readonly' } },
    rules: {
      'no-restricted-globals': globals([...NETWORK, ...STORAGE]),
      'no-restricted-imports': imports(TRANSPORT),
      'no-restricted-properties': ['error', { object: 'document', property: 'cookie', message: STORE }],
    },
  },
  {
    files: ['src/**'],
    ignores: ['src/shared/api/**', 'src/modules/*/api/**'],
    rules: { 'no-restricted-imports': imports(TRANSPORT, SDK) },
  },
  { files: ['src/app/main.tsx'], rules: { 'no-restricted-syntax': ['error', ...WIRING] } },
)
