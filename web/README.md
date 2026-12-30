# `@afakt/web`

The web UI of afakt is a React app, built with Vite, that has no screen yet beyond its frame and an error element for an unknown address.

Run `bazel run //web:dev` for Vite's development server, `bazel build //web:dist` for the built page, and `bazel test //web:all` for every check.

Each folder under `src/` imports only what its line in [`.dependency-cruiser.cjs`](.dependency-cruiser.cjs) allows. Add a line there before you add a new folder. Call a server from `src/api/` only, and keep `src/main.tsx` to wiring. Components, colors, and spacing come from [`design/`](../design).

`apiClient()` in [`src/api/client.ts`](src/api/client.ts) is the one client for the server's API, and every request of it that fails throws an `ApiError`. The build writes its types, `src/api/schema.d.ts`, from `//api/server/v1:gen/openapi.json`, so the repository doesn't have that file.
