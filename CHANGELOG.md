# Changelog

## [2.7.4](https://github.com/roadrunner-server/endure/compare/v2.7.3...v2.7.4) (2026-12-31)


### Bug Fixes

* address code review findings across container, dep, and tests ([f8b358d](https://github.com/roadrunner-server/endure/commit/f8b358d9d9281414c09feeebcd2468d2946bd4c0))
* address Revision 2 review findings ([41def41](https://github.com/roadrunner-server/endure/commit/41def4110c082ec79857e2adc33b8c012ca46882))

## 2.7.3 (2026-12-29)

### 🎯 Core

- 📦 **Dependencies and tooling**: Update `golang.org/x/sys` to `v0.51.0`, the Go toolchain to `go1.27.5`, and add `release-please` automation.

## [2.7.2](https://github.com/roadrunner-server/endure/compare/v2.7.1...v2.7.2) (2026-11-27)

### 🐛 Bug Fixes

- **Shutdown root launch race**: Collect all initial vertices with zero active dependents in `Endure.stop()` before starting any stop goroutines. This prevents duplicate stop launches and `sync: negative WaitGroup counter` panics when fast dependents finish before the launch loop reaches their provider. See [PR #238](https://github.com/roadrunner-server/endure/pull/238).

## 2.7.1 (2026-11-27)

### 🎯 Core

- 🐛 **Shutdown order**: Stop plugins in reverse dependency order so providers stay active until dependent plugins finish shutting down, while independent plugins still stop concurrently. See [PR #236](https://github.com/roadrunner-server/endure/pull/236) and [RoadRunner BUG #2471](https://github.com/roadrunner-server/roadrunner/issues/2471).
