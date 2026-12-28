## Summary

<!-- Concise summary of the Raft consensus engine enhancement, Go-to-Wasm bridge update, 60 FPS Canvas visualization change, or CI/CD improvement. -->

## Scope

- [ ] Domain core (`internal/domain/raft/`) — Raft state machine, RPC handlers, simulated network fabric, formal safety invariants
- [ ] Application use cases (`internal/application/simulator/`) — cluster orchestrator, scenario presets, snapshot emitter
- [ ] Infrastructure / entrypoints (`cmd/wasm/`, `cmd/cli/`) — `syscall/js` Wasm bridge and native Go headless runner
- [ ] Frontend Canvas & Tailwind UI (`src/`) — Clean Architecture TypeScript layers, 60 FPS Canvas renderer, control panel
- [ ] Automated tests & coverage (`internal/**/*_test.go`, `tests/`)
- [ ] CI/CD, Docker, or documentation (`README.md`)

## Verification Checklist

- [ ] `gofmt -l .` is empty and `go vet ./...` passes (both native and `GOOS=js GOARCH=wasm`)
- [ ] `go test -race -coverprofile=coverage.out ./...` passes all consensus & safety invariant tests
- [ ] `npm run lint` and `npm run typecheck` (`tsc --noEmit`) pass with 0 errors
- [ ] `npm run test:coverage` (Vitest) passes and meets coverage thresholds
- [ ] `npm run build` (Go Wasm + Vite production build) succeeds
- [ ] `docker build` succeeds cleanly (when `Dockerfile` is present)
