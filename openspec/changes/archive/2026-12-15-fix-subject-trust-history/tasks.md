## 1. Reproduce the trust gap

- [x] 1.1 Exercise a verified subject without a device through the engine and the memory and Redis stores. Confirm the current engine incorrectly grants positive trust after a short ban expires.

## 2. Align subject identity

- [x] 2.1 Share the existing subject digest across request identification, trust and recovery. Verify the history veto, tenant and site boundaries, account recovery, manual lift and expiry with the regression tests.
- [x] 2.2 Run `go vet ./...` and `go test -count=1 -race ./...` in the root and Redis modules, then validate the change with `openspec validate fix-subject-trust-history --strict`.
