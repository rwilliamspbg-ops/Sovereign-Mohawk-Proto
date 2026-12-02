// Module root for the Goal D Nova/IVC folding research package.
//
// A nested go.mod makes this a separate (external) module so that the normal
// `go build ./...` and CI gates never compile it unless the consumer opts in:
//
//	go test ./go/nova_ivc/...
//
// The package is research-only. Nothing here is part of the production path and
// nothing here is measured yet.
module github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/go/nova_ivc

go 1.27.4

// TODO: replace the placeholder delegation below with the chosen folding
// library once the Nova/IVC design converges. Until then, the package is a
// skeleton and its benchmark is NOT-YET-MEASURED.
