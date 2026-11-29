module github.com/nguyenvanduocit/go-xstate/v6

go 1.27

// The v5 engine is needed by the differential check (verify_test.go) and by
// cmd/xstate6-verify, which compare the two engines on one definition. It is
// never compiled into a program that only imports this package.
require github.com/nguyenvanduocit/go-xstate v0.0.0

replace github.com/nguyenvanduocit/go-xstate => ../
