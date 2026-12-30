declare const on: boolean
declare function useThing(): void

if (on) console.log() // refused: no-restricted-syntax
console.log(on ? 1 : 2) // refused: no-restricted-syntax
console.log(on && 'yes') // refused: no-restricted-syntax
for (const one of [1]) console.log(one) // refused: no-restricted-syntax
while (on) console.log() // refused: no-restricted-syntax
export const Panel = () => null // refused: no-restricted-syntax
export const frame = () => <main /> // refused: no-restricted-syntax
useThing() // refused: no-restricted-syntax
