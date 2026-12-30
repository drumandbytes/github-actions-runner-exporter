# Changelog

## [1.9.3](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.9.2...v1.9.3) (2026-12-30)


### Bug Fixes

* disambiguate same-named workflows by filename in Feed.Poll ([55cbc36](https://github.com/drumandbytes/github-actions-runner-exporter/commit/55cbc36b26d771b6fc43a853aaa347a1ca62b20a))

## [1.9.2](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.9.1...v1.9.2) (2026-12-29)


### Bug Fixes

* **dashboards:** sum daily views and clones over the selected repos ([3192578](https://github.com/drumandbytes/github-actions-runner-exporter/commit/31925789940653474c672bab837935282e47e830))
* refuse to start on an invalid duration ([52d06bc](https://github.com/drumandbytes/github-actions-runner-exporter/commit/52d06bc04df7f2e9d14c26f5ed02c6d8093ae276))
* report failed GitHub reads as missing, and log them ([ce0ea4e](https://github.com/drumandbytes/github-actions-runner-exporter/commit/ce0ea4ef0c319a8fa6e25fc4c77d6dbc5fd4a337))

## [1.9.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.9.0...v1.9.1) (2026-12-29)


### Bug Fixes

* drop cached GitHub responses nobody asks for again ([a977603](https://github.com/drumandbytes/github-actions-runner-exporter/commit/a9776038944a9c9475f0b93374fd569333c2d878))

## [1.9.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.8.1...v1.9.0) (2026-11-19)


### Features

* **github:** conditional requests so unchanged reads cost no rate limit ([#59](https://github.com/drumandbytes/github-actions-runner-exporter/issues/59)) ([3d137e4](https://github.com/drumandbytes/github-actions-runner-exporter/commit/3d137e4a84be7e8a308a62918b57a7983c9649c6))

## [1.8.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.8.0...v1.8.1) (2026-11-19)


### Bug Fixes

* **github:** follow pagination for repos, runners and workflows ([#57](https://github.com/drumandbytes/github-actions-runner-exporter/issues/57)) ([1008c45](https://github.com/drumandbytes/github-actions-runner-exporter/commit/1008c45e3149651d3d66a2f4882963ef4f6c9552))

## [1.8.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.7.2...v1.8.0) (2026-11-19)


### Features

* **adoption:** ADOPTION_REPOS=public covers every public, non-archived, non-fork repo ([#55](https://github.com/drumandbytes/github-actions-runner-exporter/issues/55)) ([7639c32](https://github.com/drumandbytes/github-actions-runner-exporter/commit/7639c3217575998f22a3d4f7160cd051378e17a1))

## [1.7.2](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.7.1...v1.7.2) (2026-11-16)


### Bug Fixes

* **dashboard:** show the downloads range tile as a whole number ([#52](https://github.com/drumandbytes/github-actions-runner-exporter/issues/52)) ([0255b56](https://github.com/drumandbytes/github-actions-runner-exporter/commit/0255b56d9763d6bdbd9d0b0d5f44e2f23da4c7fb))

## [1.7.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.7.0...v1.7.1) (2026-11-14)


### Bug Fixes

* **dashboard:** stack three compact tiles beside the traffic charts ([#49](https://github.com/drumandbytes/github-actions-runner-exporter/issues/49)) ([212faae](https://github.com/drumandbytes/github-actions-runner-exporter/commit/212faae3f8d0b2654f4ac4db063b835a7e0e37fd))

## [1.7.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.6.1...v1.7.0) (2026-11-14)


### Features

* **metrics:** github_release_asset_downloads_total as a counter, github_org_repos as a gauge name ([#47](https://github.com/drumandbytes/github-actions-runner-exporter/issues/47)) ([806191a](https://github.com/drumandbytes/github-actions-runner-exporter/commit/806191a26cca3df9b09347d1f0220a00f984a667))

## [1.6.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.6.0...v1.6.1) (2026-11-14)


### Bug Fixes

* **dashboard:** add the sharing metadata grafana.com requires to the traffic dashboard ([#45](https://github.com/drumandbytes/github-actions-runner-exporter/issues/45)) ([01eb036](https://github.com/drumandbytes/github-actions-runner-exporter/commit/01eb03626a222f1e5b7146201c305965dd82d8fc))

## [1.6.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.5.0...v1.6.0) (2026-11-14)


### Features

* **dashboard:** generic GitHub repo adoption dashboard ([#42](https://github.com/drumandbytes/github-actions-runner-exporter/issues/42)) ([42b1ee8](https://github.com/drumandbytes/github-actions-runner-exporter/commit/42b1ee80f97d6ca01e7aea8ed6643f3ff16cd51d))

## [1.5.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.4.1...v1.5.0) (2026-11-14)


### Features

* **adoption:** optional stars, release downloads and repo traffic metrics for chosen repos ([#39](https://github.com/drumandbytes/github-actions-runner-exporter/issues/39)) ([7a47aa1](https://github.com/drumandbytes/github-actions-runner-exporter/commit/7a47aa172a4d9706f96c5c98858c3c1319197e79))

## [1.4.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.4.0...v1.4.1) (2026-10-20)


### Bug Fixes

* **deps:** bump github.com/prometheus/client_golang ([#37](https://github.com/drumandbytes/github-actions-runner-exporter/issues/37)) ([6791d31](https://github.com/drumandbytes/github-actions-runner-exporter/commit/6791d31ae8c59c31ee3150f5003b2c6e289ee5c1))

## [1.4.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.3.3...v1.4.0) (2026-10-05)


### Features

* link the dashboard's PR and Dependabot panels through to GitHub ([#32](https://github.com/drumandbytes/github-actions-runner-exporter/issues/32)) ([f4bfc17](https://github.com/drumandbytes/github-actions-runner-exporter/commit/f4bfc17a79516e0c78345ac2ab59ade7bad6b55a))

## [1.3.3](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.3.2...v1.3.3) (2026-10-05)


### Bug Fixes

* label job histograms with job_name and the workflow's own name ([#30](https://github.com/drumandbytes/github-actions-runner-exporter/issues/30)) ([fd8330f](https://github.com/drumandbytes/github-actions-runner-exporter/commit/fd8330f171e921c7865f305f168cc5c858713068))

## [1.3.2](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.3.1...v1.3.2) (2026-10-04)


### Bug Fixes

* report the real API rate-limit budget from response headers ([#26](https://github.com/drumandbytes/github-actions-runner-exporter/issues/26)) ([3ac76f2](https://github.com/drumandbytes/github-actions-runner-exporter/commit/3ac76f268e9b81890e4ff5e90d549d5b3bfb2206))

## [1.3.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.3.0...v1.3.1) (2026-10-04)


### Performance Improvements

* cross-compile arm64 instead of building under QEMU ([#23](https://github.com/drumandbytes/github-actions-runner-exporter/issues/23)) ([1ba2391](https://github.com/drumandbytes/github-actions-runner-exporter/commit/1ba2391931c199113802b8e204b73daea49124a1))

## [1.3.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.2.0...v1.3.0) (2026-10-04)


### Features

* poll GitHub on a timer instead of on scrape ([#21](https://github.com/drumandbytes/github-actions-runner-exporter/issues/21)) ([ae644a6](https://github.com/drumandbytes/github-actions-runner-exporter/commit/ae644a670ebc72d6ad20e3b99209156036209b05))

## [1.2.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.1.0...v1.2.0) (2026-10-04)


### Features

* record job queue/run time history from an incremental run feed ([#19](https://github.com/drumandbytes/github-actions-runner-exporter/issues/19)) ([2efef67](https://github.com/drumandbytes/github-actions-runner-exporter/commit/2efef672488e508ea745cdd1e36424c19f63fe30))

## [1.1.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.0.1...v1.1.0) (2026-09-28)


### Features

* ship Prometheus alerting rules with unit tests ([#16](https://github.com/drumandbytes/github-actions-runner-exporter/issues/16)) ([4f97fef](https://github.com/drumandbytes/github-actions-runner-exporter/commit/4f97fef0176bbaa063a73f866de076d5a7c7d749))

## [1.0.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v1.0.0...v1.0.1) (2026-09-23)


### Bug Fixes

* never block a Prometheus scrape on the upstream GitHub API ([dea5eca](https://github.com/drumandbytes/github-actions-runner-exporter/commit/dea5eca0feda14aec82af057245d2e75985093a2))

## [1.0.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v0.4.1...v1.0.0) (2026-09-23)


### ⚠ BREAKING CHANGES

* github_repo_ci_success is gone; consumers need github_repo_ci_last_run_conclusion and their own conclusion mapping.

### Features

* expose the raw GitHub conclusion instead of a collapsed pass/fail bool ([9531198](https://github.com/drumandbytes/github-actions-runner-exporter/commit/953119862f93dcb936b746d1c75d16b802f01e26))

## [0.4.1](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v0.4.0...v0.4.1) (2026-09-23)


### Bug Fixes

* don't count cancelled/skipped runs as CI failures ([09be5ab](https://github.com/drumandbytes/github-actions-runner-exporter/commit/09be5ab894ffce7b54f6415028504e1a5eb35404))

## [0.4.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v0.3.0...v0.4.0) (2026-09-23)


### Features

* add run URL to github_repo_ci_success ([9b9f0f4](https://github.com/drumandbytes/github-actions-runner-exporter/commit/9b9f0f453a4078e03f2675ee0514bf80564c715c))

## [0.3.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v0.2.0...v0.3.0) (2026-09-23)


### Features

* add repo/CI health, PR counts, Dependabot alerts and org stats ([2af6c6c](https://github.com/drumandbytes/github-actions-runner-exporter/commit/2af6c6c6671f7db516c45f2cd11c4116b0dca175))

## [0.2.0](https://github.com/drumandbytes/github-actions-runner-exporter/compare/v0.1.0...v0.2.0) (2026-09-22)


### Features

* initial release ([fd5dd14](https://github.com/drumandbytes/github-actions-runner-exporter/commit/fd5dd14c19c60e68db2be0f5aeca680521574b1c))
