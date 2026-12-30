export default {
  // app/main.tsx only wires, and eslint_test refuses a decision there.
  test: { coverage: { include: ['src/**/*.{ts,tsx}'], exclude: ['src/app/main.tsx', '**/testing.{ts,tsx}'] } },
}
