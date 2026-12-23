# The generator of the API types

This module pins `oapi-codegen`, which writes Go types from the schemas under
`api/`. It has its own `go.mod`, so that the generator's dependencies stay out
of the root `go.mod` and `vendor/`. Bazel reads that file through `go_deps`,
and `go generate` runs the tool from this folder, so both use one version.

To update it, run `go get -tool` with the new version in this folder, then
`go mod tidy`. `//api:generate_test` checks that both builds still write the
same files.
