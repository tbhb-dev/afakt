export default {
  // main.tsx only wires, and eslint_test refuses a decision there.
  test: { coverage: { include: ['src/**/*.{ts,tsx}'], exclude: ['src/main.tsx', '**/testing.{ts,tsx}'] } },
}
