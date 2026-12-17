## [2.3.1](https://github.com/ivancarlosti/webgam/compare/v2.3.0...v2.3.1) (2026-12-17)

# [2.3.0](https://github.com/ivancarlosti/webgam/compare/v2.2.1...v2.3.0) (2026-12-02)


### Features

* **runs:** add bulk batches, output artifacts and per-run budgets ([75330bd](https://github.com/ivancarlosti/webgam/commit/75330bd85073c96d2f4fa1c553bb1607af90e4cd))

## [2.2.1](https://github.com/ivancarlosti/webgam/compare/v2.2.0...v2.2.1) (2026-12-01)


### Bug Fixes

* **auth:** end the Keycloak session on sign out ([b0ef9f9](https://github.com/ivancarlosti/webgam/commit/b0ef9f94f1551be4043d5ecc962dd5d968281a7d))

# [2.2.0](https://github.com/ivancarlosti/webgam/compare/v2.1.0...v2.2.0) (2026-12-01)


### Features

* **actions:** add directory pickers for user and group parameters ([f90aacc](https://github.com/ivancarlosti/webgam/commit/f90aacc0147f260180dcabbced25f1d175d0862c))

# [2.1.0](https://github.com/ivancarlosti/webgam/compare/v2.0.2...v2.1.0) (2026-12-01)


### Features

* **actions:** add dedicated Actions page and make terminal output performant ([5d7ecba](https://github.com/ivancarlosti/webgam/commit/5d7ecba7b2f81a31622f5434eedac31ce653fe72))

## [2.0.2](https://github.com/ivancarlosti/webgam/compare/v2.0.1...v2.0.2) (2026-12-01)

## [2.0.1](https://github.com/ivancarlosti/webgam/compare/v2.0.0...v2.0.1) (2026-12-01)


### Bug Fixes

* **tokens:** persist the allow-list and list revoked tokens ([d2a8b51](https://github.com/ivancarlosti/webgam/commit/d2a8b513fde51b5699a212d04b8acbe88d0c015a))

# [2.0.0](https://github.com/ivancarlosti/webgam/compare/v1.1.2...v2.0.0) (2026-12-01)


* feat(tokens)!: allow several labelled API tokens ([35d8de0](https://github.com/ivancarlosti/webgam/commit/35d8de0b674ef7595e2d9bfc5d0233fda2d5d70b))


### Features

* add project deletion and preprogrammed GAM actions ([c1dd6e8](https://github.com/ivancarlosti/webgam/commit/c1dd6e8f60df170fa3d8cb1bc15c03210a96efb0))


### BREAKING CHANGES

* `/api/token`, `/api/token/rotate` and `/api/token/network` are
replaced by `/api/tokens` and `/api/tokens/:id`, and `API_IP_ALLOWLIST` no
longer exists. Existing token secrets keep working; a deployment that relied on
the global filter must set a per-token CIDR list (an empty list still accepts
any address).

## [1.1.2](https://github.com/ivancarlosti/webgam/compare/v1.1.1...v1.1.2) (2026-12-01)

## [1.1.1](https://github.com/ivancarlosti/webgam/compare/v1.1.0...v1.1.1) (2026-12-01)

# [1.1.0](https://github.com/ivancarlosti/webgam/compare/v1.0.3...v1.1.0) (2026-12-01)


### Features

* build webgam as a GAM gateway with web console and token API ([02afd9f](https://github.com/ivancarlosti/webgam/commit/02afd9fcedd9b288d93bbd800d4e85401821ac42))
