// What Vite makes of a style sheet, and of a file that a module imports by its address.
declare module '*.css'
declare module '*?url' {
  const address: string
  export default address
}
