# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.43](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.42...v0.1.43) (2026-12-31)


### Features

* add coolify_directory_mount for application host binds ([#1206](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1206)) ([51186ea](https://github.com/coolify-terraform/terraform-provider-coolify/commit/51186ea48aa2e2e47d757b5652c166decd867fec))
* restore a server previous IP on coolify_server ([#1198](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1198)) ([f0d779c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f0d779c66c7f771bf5817ed6098f8f3515564fbe))


### Bug Fixes

* keep coolify_deployment state when the deployment row is gone ([#1205](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1205)) ([8d176f9](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8d176f9bb61977ba0da3daa68de47bc3ef2e2f3e))
* retry GitHub App application create on Coolify 500 ([#1202](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1202)) ([a72c524](https://github.com/coolify-terraform/terraform-provider-coolify/commit/a72c5246ac4a0056c288aea488dfe2e8f50a76e4)), refs [#1201](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1201)

## [0.1.42](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.41...v0.1.42) (2026-12-24)


### Features

* **application:** accept custom docker build options ([#1187](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1187)) ([8d7cdd2](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8d7cdd2d5a72d7f2ffc25dd4a8824dc037956b6c))
* let build servers run Sentinel ([#1185](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1185)) ([b24cedc](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b24cedc1cdeeaad4c35f29d93adaaa8120ae2259))


### Bug Fixes

* defer coolify_storage read while arguments are unknown ([#1174](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1174)) ([4c47018](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4c4701815c41807870a6306232eea3f18d3d46ea)), refs [#1173](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1173)
* make header command tests stable on Windows ([#1191](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1191)) ([b7264b2](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b7264b2eb3e7fadd28908e425cdd853112d42973))

## [0.1.41](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.40...v0.1.41) (2026-12-18)


### Bug Fixes

* defer data source reads while arguments are unknown ([#1171](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1171)) ([52e355a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/52e355a35a5cbfd498402bd3ffe4c03924d1119e))
* defer unknown storage backup execution reads ([#1169](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1169)) ([b2e3767](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b2e376724466d0691aab80abca46f82e20fb9f5d))
* read storage backup executions on Coolify preview ([#1167](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1167)) ([175f4d9](https://github.com/coolify-terraform/terraform-provider-coolify/commit/175f4d930da9e1e2e0c5c2ea7396c512beb0a6f8))

## [0.1.40](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.39...v0.1.40) (2026-12-16)


### Features

* add Gotify notifications and storage backup execution reads ([#1160](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1160)) ([75e9893](https://github.com/coolify-terraform/terraform-provider-coolify/commit/75e9893af5764c5ea71576a8aceddda270d170d8))

## [0.1.39](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.38...v0.1.39) (2026-12-12)


### Bug Fixes

* adopt environment variables Coolify already seeded ([#1152](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1152)) ([29e56c2](https://github.com/coolify-terraform/terraform-provider-coolify/commit/29e56c2b7345f5cf18f67245f9080a60df594b9a))
* expand short release SHAs and match the public social image ([#1150](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1150)) ([8fe9b4c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8fe9b4c19464596075025f8a06546d5dc347e25a))

## [0.1.38](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.37...v0.1.38) (2026-12-10)


### Bug Fixes

* allow unknown plan values for required strings ([#1149](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1149)) ([5c81305](https://github.com/coolify-terraform/terraform-provider-coolify/commit/5c81305d50feae75505b3967aaece85fec9df0c9))
* **client:** retry static archive create when destination_uuid is omitted ([#1142](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1142)) ([9a0613d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9a0613df5c4581cb50286bb2779efd9a7d0ca270)), closes [#1141](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1141)
* count social preview constructors and honor PYTHON= ([#1148](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1148)) ([d22f05d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d22f05d8e09bfea4c8ae2f7bbee71f25f49d962f))
* **integrationtoken:** defer unknown Infisical client ID validation for planning ([48064a3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/48064a3b5419d62828bb079dcbbebbdf71fac301))

## [0.1.37](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.36...v0.1.37) (2026-11-30)


### Features

* add Coolify 4.8 preview routes and write fields ([#1116](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1116)) ([b3d5d2e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b3d5d2ebfd8f27c6696271010b014710123f74b8))
* add coolify_notification_ntfy ([#1115](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1115)) ([0304862](https://github.com/coolify-terraform/terraform-provider-coolify/commit/030486210cab4ce78d526df9c1c5c05c6eb5a712))


### Bug Fixes

* do not replace an app or server when the post-create update fails ([#1123](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1123)) ([b650c8e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b650c8e6b2811bc8c6178b3301f879096fd0e6e4))
* keep a database when the post-create settings update fails ([#1132](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1132)) ([8078e8a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8078e8af629d5e77408aec1005c09b16303a647d))
* keep a project config link in state when read-back fails ([#1121](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1121)) ([4189002](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4189002486a683662ef9abd81a5cc30c63802281))
* keep a service when create does not finish the name or setting ([#1131](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1131)) ([28b04f3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/28b04f3cf26510026e565afb9a9c5252d18d9e47))
* keep a storage volume when the preview-suffix update fails ([#1122](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1122)) ([51e74d9](https://github.com/coolify-terraform/terraform-provider-coolify/commit/51e74d926b6d5b382f631ad4ca0a1aaeccf447d2))
* keep an environment when the description update fails ([#1124](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1124)) ([e58b032](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e58b032842f8897a61ae8bf259fccdeb4be4df76))
* keep GitHub App state upgrade free of unknown values ([#1130](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1130)) ([40a113e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/40a113e3d7c1b6c747d13bec84edfebebb86687f))
* read Coolify 4.8 bare vulnerability and backup lists ([#1111](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1111)) ([a11d618](https://github.com/coolify-terraform/terraform-provider-coolify/commit/a11d61864e83430513649c713647fc78c3ff1d8e))
* refresh storage backup schedules on Coolify 4.8 ([#1114](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1114)) ([831e3bb](https://github.com/coolify-terraform/terraform-provider-coolify/commit/831e3bbc86c3a28c3e8e7016905d96b216fcb035))
* retry fields the failed post-create update did not save ([#1128](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1128)) ([bd2f42e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/bd2f42ec3738902e39a389d6998174239e607889))

## [0.1.36](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.35...v0.1.36) (2026-11-28)


### Features

* **application:** allow empty ports_exposes on docker image apps ([#1092](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1092)) ([8860875](https://github.com/coolify-terraform/terraform-provider-coolify/commit/88608758e1dc26031eeb1c7a675eea4f0adfb2a9))


### Bug Fixes

* align env, deploy, and version-gated writes with Coolify ([#1095](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1095)) ([9c716fc](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9c716fcac0631ec56e65e5b53a3a1ddbd3b45d9d))
* **deployment:** accept Coolify 4.1.2 cancel 500 on destroy ([#1102](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1102)) ([f8fab9b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f8fab9bb708c95f4db9cd173a7fc15b7c77e6b54)), closes [#1101](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1101)
* **env:** settle preview switches and shown-once locks ([#1100](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1100)) ([21ad429](https://github.com/coolify-terraform/terraform-provider-coolify/commit/21ad42926cd1dbec101044251ec427690ad609f9))
* **server:** accept public IPs and delete flags on Coolify 4.7.7 ([#1094](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1094)) ([e7dc67e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e7dc67e89b28ed5486309aa7280c500ba2732ebe)), closes [#1059](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1059)

## [0.1.35](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.34...v0.1.35) (2026-11-24)


### Bug Fixes

* **application:** keep configured domain ports when GET omits the override map ([cafe222](https://github.com/coolify-terraform/terraform-provider-coolify/commit/cafe222f82c42cf6f43c36eca557d719e9627f12))
* **ci:** show when the Coolify channel issue was last checked ([88b537f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/88b537f3c4f71d10391be8dfd20d0984265b623c))
* **client:** reject HTML and empty version responses ([#1090](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1090)) ([3bbdc02](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3bbdc020b911220a752a4b13302c022287543510))

## [0.1.34](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.33...v0.1.34) (2026-11-23)


### Features

* add Coolify 4.8 destroy flags ([#1084](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1084)) ([d86412c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d86412c13616e4d334063e9b9129f0ecd5af1538))
* manage Coolify secret manager sources ([#1080](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1080)) ([133890d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/133890dfd2be08c97d462f374644971c0d2eea53))
* read Coolify 4.7 vulnerabilities and Gitea apps ([#1083](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1083)) ([704dd6c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/704dd6c7d8d5b87e39fd68625130f99bf9b1bd29))


### Bug Fixes

* expose environment UUID on environment data sources ([#1082](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1082)) ([24b9b4c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/24b9b4c252753a49e9e6e47368b3175ddd3984f0))

## [0.1.33](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.32...v0.1.33) (2026-11-18)


### Features

* add Coolify 4.7.3 image scan limits ([#1067](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1067)) ([34ce72e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/34ce72e281b6050fc0ec787d686f17de30b2f45c))
* set server public IPv4 and IPv6 ([#1069](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1069)) ([5c9cb39](https://github.com/coolify-terraform/terraform-provider-coolify/commit/5c9cb390ea31a2e73d4e2347ec5810303d9455de))


### Bug Fixes

* accept image scan memory on Coolify 4.7.2 ([#1068](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1068)) ([05f7752](https://github.com/coolify-terraform/terraform-provider-coolify/commit/05f77527c1a6d301c2aed019048bb3726a90a6b2))
* bump Go 1.26.10 to 1.26.11 for GO-2026-6859 ([#1065](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1065)) ([43f17fb](https://github.com/coolify-terraform/terraform-provider-coolify/commit/43f17fbbe47f1dfcfa78a6b93c5a37ae7cd97936))
* clear server public IPs and reject localhost ([#1070](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1070)) ([385877b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/385877b51861645147032a1e7fd0340147c40ec8))
* match Coolify public IPv6 and localhost checks ([#1071](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1071)) ([a52e0c2](https://github.com/coolify-terraform/terraform-provider-coolify/commit/a52e0c20ef607bdbda911318df66834526bfcdff))

## [0.1.32](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.31...v0.1.32) (2026-11-10)


### Features

* support Coolify 4.7 public API writes ([#1055](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1055)) ([2796975](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2796975657d34658095575d46c78cefa84f57fff))


### Bug Fixes

* omit S3-only fields for non-S3 backup storage ([#1057](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1057)) ([7b7a445](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7b7a445743c89e45f8f87174992a1541183c62e5))
* stop Coolify 4.7 plans from sending rejected or empty writes ([#1060](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1060)) ([4c02397](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4c02397b326c6e3e8a869ca3e16d1f4411b6a992))
* treat Coolify 4.7.0 pre-release tags as unsupported ([#1058](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1058)) ([5f5d53e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/5f5d53ecf96f9658812e4d6c013ea9a9e64bd0cf))

## [0.1.31](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.30...v0.1.31) (2026-11-08)


### Features

* pin the Coolify API contract to v4.6.0 ([#1048](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1048)) ([c41aa32](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c41aa326c84119ed531e9952fbf441f809175c42))


### Bug Fixes

* keep every channel title on the alpha line ([#1050](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1050)) ([70f5158](https://github.com/coolify-terraform/terraform-provider-coolify/commit/70f5158fe7e7c0f633c43a14d1b5e2d9099b341d))
* keep the channel watch alive when versions.json changes shape ([#1046](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1046)) ([0c267e1](https://github.com/coolify-terraform/terraform-provider-coolify/commit/0c267e13aaf19bb81b297d585d7c844ab2864854))
* read current Coolify CDN channel versions ([#1044](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1044)) ([58d9ce3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/58d9ce320252ce7dfa7297d19c5c8395d4b246e1))

## [0.1.30](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.29...v0.1.30) (2026-11-03)


### Features

* **provider:** add proxy, mTLS, timeout, and header commands ([#1031](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1031)) ([381f6ec](https://github.com/coolify-terraform/terraform-provider-coolify/commit/381f6ec3513c8facde54fffd899bd87b817309f7))
* **provider:** support Coolify 4.5.1 and 4.6.0 writes ([#1033](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1033)) ([78ac5e6](https://github.com/coolify-terraform/terraform-provider-coolify/commit/78ac5e679c61dbfc15bf1e1295e3355c212649e7))


### Bug Fixes

* **application:** accept a null git HTTPS username ([#1037](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1037)) ([7875fac](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7875fac2f764a9c2589ebca2b4fa9f25d2ee6abe))
* **integrationtoken:** match Coolify 4.6 read behavior ([#1035](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1035)) ([cae0c1c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/cae0c1cc1c42447271428feeeb90d313e889deac))
* **serverproxy:** accept a null proxy error page ([#1036](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1036)) ([7ba5a58](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7ba5a5890aa257077b1aade0b28bd2f488edba84))

## [0.1.29](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.28...v0.1.29) (2026-10-29)


### Features

* **provider:** send custom HTTP headers on every API request ([#1016](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1016)) ([55521b1](https://github.com/coolify-terraform/terraform-provider-coolify/commit/55521b184334d5a5de034c67c414dcfb9ff00ec2))
* **provider:** support Coolify 4.5.1 fields on older servers ([#1019](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1019)) ([3c54040](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3c540402221951279272006bd6ef18eb1dfa5ad1))


### Bug Fixes

* correct 4.5.1 attribute docs and the FOSSA license badge ([#1020](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1020)) ([9df23ef](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9df23efdc27183b676c5f728eccb0d8261bbd66e))
* **provider:** drop proxy headers on a cross-host redirect ([#1018](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1018)) ([40f6875](https://github.com/coolify-terraform/terraform-provider-coolify/commit/40f687520b741d5905835a84524191ec292e84b4))

## [0.1.28](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.27...v0.1.28) (2026-10-26)


### Features

* add Hostinger servers and compose application settings ([#1006](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1006)) ([c3b3070](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c3b30708d2f29e49fc434d1c6a60432ae27a6048))
* send Coolify 4.5.0 writes without breaking older servers ([#1003](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1003)) ([cc714f6](https://github.com/coolify-terraform/terraform-provider-coolify/commit/cc714f6dba35d9e0fb0da9d2a35dfc0f8c10cf38))


### Bug Fixes

* accept integer basic-auth costs and skip service apps on 4.1.2 ([#1009](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1009)) ([4451b45](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4451b45fc0d67435e375a753f675b6128c59f857)), closes [#1008](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1008)
* reject Hostinger lists on Coolify older than 4.5.0 ([#1011](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1011)) ([60c29f8](https://github.com/coolify-terraform/terraform-provider-coolify/commit/60c29f8169916f060fe5896980bccffd35e13fac))
* reject service applications on Coolify older than 4.2.0 ([#1010](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1010)) ([0e242a3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/0e242a3447b03616f7c7e5de4fbc86d1f7eee73f))
* send cloud server instant_validate changes on update ([#1002](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1002)) ([0092df9](https://github.com/coolify-terraform/terraform-provider-coolify/commit/0092df9a5cb112fbce2f9b81700516cab79d38cc))
* skip cloud catalog calls on Coolify older than 4.2.0 ([#1012](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1012)) ([bf9b3e5](https://github.com/coolify-terraform/terraform-provider-coolify/commit/bf9b3e58376735a0200be9a75e8a593f8017120d))
* skip POST /api/v1/enable on Coolify 4.5.0 ([#1000](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1000)) ([f9e2a30](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f9e2a30e40620752b42b5a67f133726d77f9ea20))
* warn when a Hostinger name is not a VPS hostname ([#1007](https://github.com/coolify-terraform/terraform-provider-coolify/issues/1007)) ([b556ce2](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b556ce22dd0a7c54f93500fd6a26da70638430e1))

## [0.1.27](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.26...v0.1.27) (2026-10-21)


### Features

* send Traefik certificate resolver only when set ([#987](https://github.com/coolify-terraform/terraform-provider-coolify/issues/987)) ([6e232cd](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6e232cd146a0d129f3785ceda808620a98b56cf4))


### Bug Fixes

* bump Go 1.26.9 to 1.26.10 for GO-2026-6809 ([#994](https://github.com/coolify-terraform/terraform-provider-coolify/issues/994)) ([9020c14](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9020c14b19f3517513c581f03d551928103823c8))
* keep configured server IP when Coolify shortens IPv6 ([#991](https://github.com/coolify-terraform/terraform-provider-coolify/issues/991)) ([1f1c7c7](https://github.com/coolify-terraform/terraform-provider-coolify/commit/1f1c7c7789ce7edd030a7a3a76f1cc0d64974947))
* stop sending storage host_path to Coolify ([#992](https://github.com/coolify-terraform/terraform-provider-coolify/issues/992)) ([972c5cc](https://github.com/coolify-terraform/terraform-provider-coolify/commit/972c5cc5520d77c1cf53fa6b7cb86a1af48e64cd))

## [0.1.26](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.25...v0.1.26) (2026-10-09)


### Features

* pin the Coolify contract to v4.4.1 ([#946](https://github.com/coolify-terraform/terraform-provider-coolify/issues/946)) ([b844c05](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b844c0539878553744f4584ae5817c38e0548aae)), closes [#942](https://github.com/coolify-terraform/terraform-provider-coolify/issues/942)
* send Sentinel traffic_ip_mode on Coolify 4.4.2 ([#948](https://github.com/coolify-terraform/terraform-provider-coolify/issues/948)) ([c15ac92](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c15ac9252c7dd4d63ad2f3cd932a927cb1a216ad))


### Bug Fixes

* accept in-progress database starts ([#944](https://github.com/coolify-terraform/terraform-provider-coolify/issues/944)) ([7260c5d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7260c5d21bd042605b612ba8e0218116b32496d3)), closes [#943](https://github.com/coolify-terraform/terraform-provider-coolify/issues/943)
* bound Coolify ready polls and Playwright install ([#958](https://github.com/coolify-terraform/terraform-provider-coolify/issues/958)) ([6dbc208](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6dbc208e779bad62609734b0d29fadc2cc412250)), closes [#953](https://github.com/coolify-terraform/terraform-provider-coolify/issues/953)
* do not guess Hetzner enable_backups after import ([#983](https://github.com/coolify-terraform/terraform-provider-coolify/issues/983)) ([3c26828](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3c268282b2e088a97f9bc2e47449e90be7aad553))
* do not overwrite a volume backup schedule on import ([#961](https://github.com/coolify-terraform/terraform-provider-coolify/issues/961)) ([8aacbc8](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8aacbc8c4f9465a579225e84e4d533a815033d7b)), closes [#955](https://github.com/coolify-terraform/terraform-provider-coolify/issues/955)
* keep a configured empty description ([#960](https://github.com/coolify-terraform/terraform-provider-coolify/issues/960)) ([10e3fe9](https://github.com/coolify-terraform/terraform-provider-coolify/commit/10e3fe990c7e2fe76396161217358329306eb26d))
* keep a configured empty description ([#972](https://github.com/coolify-terraform/terraform-provider-coolify/issues/972)) ([dadb930](https://github.com/coolify-terraform/terraform-provider-coolify/commit/dadb93093817bc3de6703b00de493c61636597f2)), closes [#971](https://github.com/coolify-terraform/terraform-provider-coolify/issues/971)
* keep import and omitted values from forcing replacement ([#982](https://github.com/coolify-terraform/terraform-provider-coolify/issues/982)) ([16ac0ec](https://github.com/coolify-terraform/terraform-provider-coolify/commit/16ac0ecebf325dc9bf379c00d17dc292d379f2e0))
* keep omitted server settings stable across plans ([#959](https://github.com/coolify-terraform/terraform-provider-coolify/issues/959)) ([1f4fb00](https://github.com/coolify-terraform/terraform-provider-coolify/commit/1f4fb00003951eb39bba1e67f96ca76b70f91747)), closes [#951](https://github.com/coolify-terraform/terraform-provider-coolify/issues/951)
* let Coolify choose an omitted volume backup timeout ([#962](https://github.com/coolify-terraform/terraform-provider-coolify/issues/962)) ([63727ba](https://github.com/coolify-terraform/terraform-provider-coolify/commit/63727ba9c31a26f328d7d933cc0fd97e8f3d93bb))
* name the volume backup schedule in errors ([#964](https://github.com/coolify-terraform/terraform-provider-coolify/issues/964)) ([6387b8a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6387b8a945e24eec5dd2d7fae2ace7229b58fbb5))
* parse HTTP endpoint hosts before the cleartext warning ([#957](https://github.com/coolify-terraform/terraform-provider-coolify/issues/957)) ([7d090c6](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7d090c67bb70a0c174aba46e0247cc04be9a5ea8)), closes [#954](https://github.com/coolify-terraform/terraform-provider-coolify/issues/954)
* reject cloud token updates and widen contract checks ([#970](https://github.com/coolify-terraform/terraform-provider-coolify/issues/970)) ([db38b54](https://github.com/coolify-terraform/terraform-provider-coolify/commit/db38b54aa84550924fc99106cc10a76fe3629f50))
* replace cloud servers when create-only network flags change ([#956](https://github.com/coolify-terraform/terraform-provider-coolify/issues/956)) ([9cb7f51](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9cb7f51a9f5a2b0be3cee9f9cdc1a749f82b037e)), closes [#950](https://github.com/coolify-terraform/terraform-provider-coolify/issues/950)

## [0.1.25](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.24...v0.1.25) (2026-10-01)


### Features

* add Coolify 4.4 tip SQLite, registry logins, and disk interval ([#927](https://github.com/coolify-terraform/terraform-provider-coolify/issues/927)) ([9d11592](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9d11592c4137b03c22d110d6f2ef7299e98f73eb))
* address environments by uuid and extract validate allow-lists ([#926](https://github.com/coolify-terraform/terraform-provider-coolify/issues/926)) ([53a30a2](https://github.com/coolify-terraform/terraform-provider-coolify/commit/53a30a26e543e38d0a57a1b2a7b2274b04deace8))


### Bug Fixes

* keep equivalent application domain strings ([#935](https://github.com/coolify-terraform/terraform-provider-coolify/issues/935)) ([64a3679](https://github.com/coolify-terraform/terraform-provider-coolify/commit/64a367996ce851aec1db69172d8d59518adcc731))
* keep equivalent compose domain URLs ([#936](https://github.com/coolify-terraform/terraform-provider-coolify/issues/936)) ([f33209f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f33209ff69f0572ffe62fc229bc6565ee65c1a7d))
* keep imported environment uuid and failed database creates ([#932](https://github.com/coolify-terraform/terraform-provider-coolify/issues/932)) ([af9ebd4](https://github.com/coolify-terraform/terraform-provider-coolify/commit/af9ebd4f8e50f072b865bb2e6f3aba0073740718))
* keep service URL ports Coolify returns ([#938](https://github.com/coolify-terraform/terraform-provider-coolify/issues/938)) ([20e3e8e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/20e3e8e874f92ade1cb05a8595a25317c6853f75)), closes [#937](https://github.com/coolify-terraform/terraform-provider-coolify/issues/937)
* null computed service fields before a failed create read-back ([#933](https://github.com/coolify-terraform/terraform-provider-coolify/issues/933)) ([8e02d77](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8e02d771642e2f6bf5df36355e25fc9e9d0c795d))
* send service URL path case changes ([#931](https://github.com/coolify-terraform/terraform-provider-coolify/issues/931)) ([dc65efe](https://github.com/coolify-terraform/terraform-provider-coolify/commit/dc65efeec54b5c0f60e783c75da2dc44bdf455fb))
* stop import replacement and correct service writes ([#924](https://github.com/coolify-terraform/terraform-provider-coolify/issues/924)) ([5a5288b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/5a5288bb782acb3d2eb10f3ad44995f493edaa4c))
* tell users a failed create read-back replaces the resource ([#934](https://github.com/coolify-terraform/terraform-provider-coolify/issues/934)) ([8f59a18](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8f59a18a8c2721b775334fca6a99fdfc911efb83))

## [0.1.24](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.23...v0.1.24) (2026-09-26)


### Bug Fixes

* **application:** send force_domain_override on every domains write ([#908](https://github.com/coolify-terraform/terraform-provider-coolify/issues/908)) ([1364ad8](https://github.com/coolify-terraform/terraform-provider-coolify/commit/1364ad872fb03fce7ac166cdf616c7c56f1fe601))
* **ci:** pull MinIO from Chainguard for acceptance boot ([#905](https://github.com/coolify-terraform/terraform-provider-coolify/issues/905)) ([8df6dc3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8df6dc3acd2d39a62104315e8ba93ea82d7fd916))

## [0.1.23](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.22...v0.1.23) (2026-09-21)


### Features

* list team cloud-init scripts ([#901](https://github.com/coolify-terraform/terraform-provider-coolify/issues/901)) ([874e33a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/874e33a93f6a84e29b17cd21b9d2f2dcc449daec))
* pin Coolify 4.3.23 and version-gate 4.4 writes ([#897](https://github.com/coolify-terraform/terraform-provider-coolify/issues/897)) ([8de8e85](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8de8e852b4dafe192e45519240a36aa82abb0e33))


### Bug Fixes

* **makefile:** correct tfplugindocs version detection ([#891](https://github.com/coolify-terraform/terraform-provider-coolify/issues/891)) ([1097786](https://github.com/coolify-terraform/terraform-provider-coolify/commit/10977863c8dffcc28a26acd5c53830c949d28859))
* send server_role=both when is_build_server turns off on Coolify 4.4 ([#900](https://github.com/coolify-terraform/terraform-provider-coolify/issues/900)) ([34a877f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/34a877f8e56b303874804aed29fd8f5aa8f07d83))
* **sentinel:** seed custom URL on import and harden CI notify ([#888](https://github.com/coolify-terraform/terraform-provider-coolify/issues/888)) ([f150667](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f1506679576fdf7fcb74ba49dd3e171cd62c88fb))

## [0.1.22](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.21...v0.1.22) (2026-09-16)


### Features

* **application:** expose compose commands and Phase C schema coverage ([#867](https://github.com/coolify-terraform/terraform-provider-coolify/issues/867)) ([2f8b15f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2f8b15f04c2925701b7f7b4ed79bcc0d083d5004))
* **application:** expose docker_compose_location for git-backed applications ([#865](https://github.com/coolify-terraform/terraform-provider-coolify/issues/865)) ([5dade56](https://github.com/coolify-terraform/terraform-provider-coolify/commit/5dade5609520040b836d1232374998855952be4a))
* pin Coolify 4.3.21 and fix restart-limit writes ([#882](https://github.com/coolify-terraform/terraform-provider-coolify/issues/882)) ([322ea67](https://github.com/coolify-terraform/terraform-provider-coolify/commit/322ea671d982aa753c258d980cbc245029e6c8de))
* pin Coolify v4.3.19 and fix GitHub/GitLab App updates ([#863](https://github.com/coolify-terraform/terraform-provider-coolify/issues/863)) ([a31547c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/a31547ca9d51a2091491211826e49593a840bcf9))


### Bug Fixes

* **application:** omit-after-set for commands and directories ([#884](https://github.com/coolify-terraform/terraform-provider-coolify/issues/884)) ([0c0ed8b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/0c0ed8b70d0b53b56d89c5c7a3c08447cfe88738))
* **ci:** one social-preview reminder and skip test-only nags ([#855](https://github.com/coolify-terraform/terraform-provider-coolify/issues/855)) ([9d6d8cb](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9d6d8cbcfbf29576a020e15eb4916bd85d6f6c98))
* omit-after-set flatten, ssl_mode preserve, and review follow-ups ([#883](https://github.com/coolify-terraform/terraform-provider-coolify/issues/883)) ([34667f5](https://github.com/coolify-terraform/terraform-provider-coolify/commit/34667f5349c8e0866d9045376873ff1811cc7422))
* omit-after-set for compose domains, log drain, and S3 description ([#885](https://github.com/coolify-terraform/terraform-provider-coolify/issues/885)) ([2020996](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2020996eff149982de58e17250e3db93ba46a1fe))
* **sentinel:** omit enable flag when Coolify extra-key 422s ([#886](https://github.com/coolify-terraform/terraform-provider-coolify/issues/886)) ([7eb06fd](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7eb06fd1708fa90e5837b0f878b0c1ad4c8543df))

## [0.1.21](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.20...v0.1.21) (2026-09-10)


### Features

* pin Coolify v4.3.18 and write missing-backup notifications ([#846](https://github.com/coolify-terraform/terraform-provider-coolify/issues/846)) ([82e5853](https://github.com/coolify-terraform/terraform-provider-coolify/commit/82e5853a2b6b4a0675dd86032db57cf55a24f970))


### Bug Fixes

* **backup:** keep create-error state valid and fail 5xx acc probes ([#851](https://github.com/coolify-terraform/terraform-provider-coolify/issues/851)) ([b698061](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b6980615310150b185fc8afa4106d817ffff32a8))
* extract $backupConfigFields for database backup writes ([#849](https://github.com/coolify-terraform/terraform-provider-coolify/issues/849)) ([c5fe92c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c5fe92c99617aee48846e214cc71fec635742655))
* **server_proxy:** keep planned configuration on apply ([#844](https://github.com/coolify-terraform/terraform-provider-coolify/issues/844)) ([9869727](https://github.com/coolify-terraform/terraform-provider-coolify/commit/98697276b717ac063c61333b5ea489934e57e5de)), closes [#842](https://github.com/coolify-terraform/terraform-provider-coolify/issues/842)

## [0.1.20](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.19...v0.1.20) (2026-09-06)


### Features

* **application:** expose computed domain_port_overrides ([#832](https://github.com/coolify-terraform/terraform-provider-coolify/issues/832)) ([7a8ea06](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7a8ea060347b689bb1f91c33cc13d062a2f3f612))
* expose Coolify tip restart-limit API ([#826](https://github.com/coolify-terraform/terraform-provider-coolify/issues/826)) ([069a758](https://github.com/coolify-terraform/terraform-provider-coolify/commit/069a758257415a7457518b07d326a0e647761075))
* pin Coolify v4.3.17 and write preview domains ([#834](https://github.com/coolify-terraform/terraform-provider-coolify/issues/834)) ([e976255](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e976255fb18f247173494484384260eea9536efa))


### Bug Fixes

* **application_preview:** reject Coolify-invalid preview writes ([#836](https://github.com/coolify-terraform/terraform-provider-coolify/issues/836)) ([9975e66](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9975e66af1b0cf1da5e43a020eb922df242b90c3))
* **application:** converge max_restart_count on first apply ([#828](https://github.com/coolify-terraform/terraform-provider-coolify/issues/828)) ([4a9084c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4a9084cb0e3c80abe62b5aaf6847f19945816cc4))
* preview domain writes, create-only dockerfile, and safer diagnostics ([#835](https://github.com/coolify-terraform/terraform-provider-coolify/issues/835)) ([94eadf3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/94eadf36038e61b7e9d5c340ae44337846ba44d9))

## [0.1.19](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.18...v0.1.19) (2026-08-29)


### Features

* pin Coolify v4.3.14 and prove list-order flatten ([#821](https://github.com/coolify-terraform/terraform-provider-coolify/issues/821)) ([2ec35d3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2ec35d3eab3f7a40728de9eee494425b6f830588))


### Bug Fixes

* **application:** keep noindex_domains configured order ([#820](https://github.com/coolify-terraform/terraform-provider-coolify/issues/820)) ([114f480](https://github.com/coolify-terraform/terraform-provider-coolify/commit/114f480d5340df15ed798134770631b391472569)), closes [#818](https://github.com/coolify-terraform/terraform-provider-coolify/issues/818)
* **ci:** upsert one social preview reminder issue ([#816](https://github.com/coolify-terraform/terraform-provider-coolify/issues/816)) ([a8dedc5](https://github.com/coolify-terraform/terraform-provider-coolify/commit/a8dedc595c4966a160e15301475ce6a71cc694f8)), closes [#774](https://github.com/coolify-terraform/terraform-provider-coolify/issues/774)
* extra-key probe smtp_ehlo_domain on CI edge ([#814](https://github.com/coolify-terraform/terraform-provider-coolify/issues/814)) ([3bcdf6b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3bcdf6b164ac1076865c52b31f7648834790eb7e))
* **service:** preserve configured urls order on read-back ([#819](https://github.com/coolify-terraform/terraform-provider-coolify/issues/819)) ([d2c3b30](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d2c3b300746c8ec637702be1acfdbcfeba5bcd49)), closes [#818](https://github.com/coolify-terraform/terraform-provider-coolify/issues/818)
* wait for social preview confirm before leaving Settings ([#817](https://github.com/coolify-terraform/terraform-provider-coolify/issues/817)) ([864c709](https://github.com/coolify-terraform/terraform-provider-coolify/commit/864c709ec554c83802ed7617548fdce748e8c000))

## [0.1.18](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.17...v0.1.18) (2026-08-22)


### Features

* add instance email settings data source ([#804](https://github.com/coolify-terraform/terraform-provider-coolify/issues/804)) ([4632a5a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4632a5a407a36372acad904b082ad2152b0d3bd1))
* **notification:** add smtp_ehlo_domain to email notifications ([#800](https://github.com/coolify-terraform/terraform-provider-coolify/issues/800)) ([f49d954](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f49d954f238e46fdd98855f86b602f89a9a3e74e))
* pin Coolify v4.3.10 and add instance email settings ([#802](https://github.com/coolify-terraform/terraform-provider-coolify/issues/802)) ([6346ad7](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6346ad7f02520dacc94f972fb3ed8864101fc946))


### Bug Fixes

* validate SMTP from-address and extract instance email FIELDS ([#805](https://github.com/coolify-terraform/terraform-provider-coolify/issues/805)) ([23768ac](https://github.com/coolify-terraform/terraform-provider-coolify/commit/23768ac5182dc8ae168b0eeb78ad594b357b31dd))

## [0.1.17](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.16...v0.1.17) (2026-08-19)


### Features

* pin Coolify API contract to v4.3.9 ([#792](https://github.com/coolify-terraform/terraform-provider-coolify/issues/792)) ([9e906d6](https://github.com/coolify-terraform/terraform-provider-coolify/commit/9e906d665b79d8ecf1067549fcf645033ff5498c)), closes [#776](https://github.com/coolify-terraform/terraform-provider-coolify/issues/776)


### Bug Fixes

* **application:** keep explicit docker image tag on update ([#788](https://github.com/coolify-terraform/terraform-provider-coolify/issues/788)) ([4043caf](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4043cafba6219805f72fd5fbf201a743263f8cac))
* **application:** split docker image into name and tag on update ([#784](https://github.com/coolify-terraform/terraform-provider-coolify/issues/784)) ([7dd47f7](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7dd47f704fb80b6da3c8d308c14d3ad66de4ff0a))
* **database:** omit Coolify-rejected fields from create PATCH ([#790](https://github.com/coolify-terraform/terraform-provider-coolify/issues/790)) ([2a0b5a6](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2a0b5a6a32a5178a3c3f1b88bc0de5c4ccd96d83)), closes [#789](https://github.com/coolify-terraform/terraform-provider-coolify/issues/789)
* **deployment:** deploy on first apply instead of restart ([#785](https://github.com/coolify-terraform/terraform-provider-coolify/issues/785)) ([fd0208f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/fd0208fdf3af968afaececcbabe807ee225a8a4a))
* union Coolify allowlists and cover service PATCH ([#795](https://github.com/coolify-terraform/terraform-provider-coolify/issues/795)) ([2d01c95](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2d01c95952fedc95dbda592c76e165d782efc4cb))

## [0.1.16](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.15...v0.1.16) (2026-08-16)


### Features

* pin Coolify API contract to v4.3.3 ([#777](https://github.com/coolify-terraform/terraform-provider-coolify/issues/777)) ([ee3bc76](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ee3bc76b3a8b1b81f94f37f86116167b951cc022))
* pin Coolify API contract to v4.3.5 ([#779](https://github.com/coolify-terraform/terraform-provider-coolify/issues/779)) ([6160fac](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6160face0e3582383c2d32a6bb260cce59958645))


### Bug Fixes

* persist server proxy redirect_url when type is unchanged ([#780](https://github.com/coolify-terraform/terraform-provider-coolify/issues/780)) ([ace788e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ace788e0590dcfbba68ada4b04d9d727d23cb669))

## [0.1.15](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.14...v0.1.15) (2026-08-14)


### Features

* **application:** consistent container name docs and API parity acc depth ([#756](https://github.com/coolify-terraform/terraform-provider-coolify/issues/756)) ([005cb91](https://github.com/coolify-terraform/terraform-provider-coolify/commit/005cb9129df2e1839d594d8d576229883fed75dd))
* Coolify API parity for GitLab Apps, tags, shared envs, and server control ([#752](https://github.com/coolify-terraform/terraform-provider-coolify/issues/752)) ([f7bf746](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f7bf7467997d49c273db45d221b1d06a75b89e51))
* enable Hetzner backups and cover DO/Vultr list clients ([#767](https://github.com/coolify-terraform/terraform-provider-coolify/issues/767)) ([ee666bd](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ee666bdd451da02632b3a690f1fdac5608b8c2c0)), closes [#764](https://github.com/coolify-terraform/terraform-provider-coolify/issues/764) [#765](https://github.com/coolify-terraform/terraform-provider-coolify/issues/765)
* expose Coolify 4.3.3 tip GET fields ([#758](https://github.com/coolify-terraform/terraform-provider-coolify/issues/758)) ([1427672](https://github.com/coolify-terraform/terraform-provider-coolify/commit/142767269efbdacc511b89a9fee670afcb0e632b)), closes [#719](https://github.com/coolify-terraform/terraform-provider-coolify/issues/719)
* **hetzner:** attach networks and firewalls on coolify_server_hetzner ([#761](https://github.com/coolify-terraform/terraform-provider-coolify/issues/761)) ([bc1dd32](https://github.com/coolify-terraform/terraform-provider-coolify/commit/bc1dd324f9360c41923babb9d6704c1ee0472f20)), closes [#760](https://github.com/coolify-terraform/terraform-provider-coolify/issues/760)


### Bug Fixes

* floor acc skips, shared env key validation, and docs counts ([#757](https://github.com/coolify-terraform/terraform-provider-coolify/issues/757)) ([4455b56](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4455b56b4bfb9c05ff96d983b5ec2cca20d19db8))
* redact API keys in logs and cover server control-plane ([#769](https://github.com/coolify-terraform/terraform-provider-coolify/issues/769)) ([06fdb83](https://github.com/coolify-terraform/terraform-provider-coolify/commit/06fdb839a0d0cca8edd764556fed97281fde1b6a))
* send Hetzner SSH key IDs as JSON arrays ([#766](https://github.com/coolify-terraform/terraform-provider-coolify/issues/766)) ([eb7198f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/eb7198f2451fcc2941e7487218df8653bf1ca6ba))
* stop server proxy acc from setting redirect_enabled false ([#768](https://github.com/coolify-terraform/terraform-provider-coolify/issues/768)) ([c9e743d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c9e743d1202538c736ba35f22af703033aef501a))

## [0.1.14](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.13...v0.1.14) (2026-08-13)


### Features

* coolify_notification_discord and coolify_notification_slack ([#703](https://github.com/coolify-terraform/terraform-provider-coolify/issues/703)) ([46f8388](https://github.com/coolify-terraform/terraform-provider-coolify/commit/46f838871559195d862de7c045a7a1d0c1b846f6))
* coolify_notification_email and coolify_notification_telegram ([#706](https://github.com/coolify-terraform/terraform-provider-coolify/issues/706)) ([cf398bb](https://github.com/coolify-terraform/terraform-provider-coolify/commit/cf398bbac71d781882e5cd23cb85e16636425cc9))
* coolify_notification_webhook and coolify_notification_pushover ([#705](https://github.com/coolify-terraform/terraform-provider-coolify/issues/705)) ([fb0d7ad](https://github.com/coolify-terraform/terraform-provider-coolify/commit/fb0d7add2d8c4ca64a80e85402c8a9bab6845239))
* coolify_s3_storage and CI OpenTofu flake hardening ([#689](https://github.com/coolify-terraform/terraform-provider-coolify/issues/689)) ([23c5952](https://github.com/coolify-terraform/terraform-provider-coolify/commit/23c5952644c16fe7ec5e68869fd571fde0d5c5c8))
* coolify_s3_storage_validate and shared create read-back helpers ([#698](https://github.com/coolify-terraform/terraform-provider-coolify/issues/698)) ([f333989](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f33398957cd2e3e189689abc7e1cba1a2fffd920))
* drive API_COVERAGE from Coolify contract routes ([#702](https://github.com/coolify-terraform/terraform-provider-coolify/issues/702)) ([b250364](https://github.com/coolify-terraform/terraform-provider-coolify/commit/b2503646171bad4629c38e169b54ae43db1f0349))
* expose Coolify tip docker/compose version probes on servers ([#708](https://github.com/coolify-terraform/terraform-provider-coolify/issues/708)) ([c8a1699](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c8a16995963627429cd468e4ce0069da2fd92e3f))
* notification data sources, 404 tests, and event mapping errors ([#725](https://github.com/coolify-terraform/terraform-provider-coolify/issues/725)) ([2d4e4e1](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2d4e4e1e3fe676f1623bf69f3c902a17d7d5e3f3))
* pin Coolify API contract to v4.3.2 ([#709](https://github.com/coolify-terraform/terraform-provider-coolify/issues/709)) ([d791afa](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d791afa79c78096d81ef7a0606490c3840604472)), closes [#699](https://github.com/coolify-terraform/terraform-provider-coolify/issues/699)
* pin Coolify contract to v4.3.1 and watch tip API early ([#686](https://github.com/coolify-terraform/terraform-provider-coolify/issues/686)) ([8da70af](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8da70af0c04f49fc08dc6c02cf990eed3343d561))
* shared notification helpers and acme-notifications scenario ([#715](https://github.com/coolify-terraform/terraform-provider-coolify/issues/715)) ([fac7535](https://github.com/coolify-terraform/terraform-provider-coolify/commit/fac7535ccf32062b411fa2b464b2829b605e2292))


### Bug Fixes

* align notification mapping errors and thread tests ([#729](https://github.com/coolify-terraform/terraform-provider-coolify/issues/729)) ([fe28850](https://github.com/coolify-terraform/terraform-provider-coolify/commit/fe28850a3f56eb95b7ab312694c61cb8a712e78d))
* bump Go 1.26.5 to 1.26.6 for stdlib CVEs ([#734](https://github.com/coolify-terraform/terraform-provider-coolify/issues/734)) ([2ec06ce](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2ec06cec2156b5a72a2d88ebff0709631f3f0a78))
* include Coolify deploy logs and retry acme-github-cicd ([#730](https://github.com/coolify-terraform/terraform-provider-coolify/issues/730)) ([8a2df24](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8a2df2485c2f1f023308081cd88b434645993bdf)), closes [#728](https://github.com/coolify-terraform/terraform-provider-coolify/issues/728)
* S3 docs accuracy, CI scenario path filter, DS error IDs ([#694](https://github.com/coolify-terraform/terraform-provider-coolify/issues/694)) ([336b046](https://github.com/coolify-terraform/terraform-provider-coolify/commit/336b046cd2906204716ad021b26ed3f89b2bbf72))

## [0.1.13](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.12...v0.1.13) (2026-08-10)


### Features

* expose destination_uuid on applications and databases ([#678](https://github.com/coolify-terraform/terraform-provider-coolify/issues/678)) ([ee533a0](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ee533a07e6e6e343aac9d723ab40f56d745ea72e))
* **service:** expose destination_uuid on coolify_service ([#680](https://github.com/coolify-terraform/terraform-provider-coolify/issues/680)) ([3da5208](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3da5208682f02e54dda5dc17b5954d955afbad5a))

## [0.1.12](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.11...v0.1.12) (2026-08-05)


### Features

* **application:** warn when 4.2-only settings set on Coolify &lt; 4.2.0 ([#664](https://github.com/coolify-terraform/terraform-provider-coolify/issues/664)) ([50f657e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/50f657eae618bcd63a5bd9f2fb10da907f467d5c)), closes [#663](https://github.com/coolify-terraform/terraform-provider-coolify/issues/663)


### Bug Fixes

* **application:** normalize docker_compose_domains array vs object ([#658](https://github.com/coolify-terraform/terraform-provider-coolify/issues/658)) ([90bfe97](https://github.com/coolify-terraform/terraform-provider-coolify/commit/90bfe976a623523274251e927892b3fa74a7414f))
* **contract:** expand PHP ...self::CONST spreads in allow-list extract ([#665](https://github.com/coolify-terraform/terraform-provider-coolify/issues/665)) ([d280f37](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d280f378f9298a2b146f81737e9ba3c4219c8ba5)), closes [#661](https://github.com/coolify-terraform/terraform-provider-coolify/issues/661)
* **security:** scorecard improvements (vulns, provenance, branch) ([#669](https://github.com/coolify-terraform/terraform-provider-coolify/issues/669)) ([3677e33](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3677e33e43c203f96d3a9b1f96deff7a55cbd895))
* version-gate Coolify 4.2-only application write fields ([#662](https://github.com/coolify-terraform/terraform-provider-coolify/issues/662)) ([91814a5](https://github.com/coolify-terraform/terraform-provider-coolify/commit/91814a59095a458d4871f471c5ab923386cd44e6))

## [0.1.11](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.10...v0.1.11) (2026-08-01)


### Features

* clear deferred contract field umbrella ([#626](https://github.com/coolify-terraform/terraform-provider-coolify/issues/626)) ([#641](https://github.com/coolify-terraform/terraform-provider-coolify/issues/641)) ([ac8ebdc](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ac8ebdcc2e60534997d0713446c5ca85cac070e3))
* expose autogenerate_domain and related domain controls ([#646](https://github.com/coolify-terraform/terraform-provider-coolify/issues/646)) ([802a9fc](https://github.com/coolify-terraform/terraform-provider-coolify/commit/802a9fcd740fe561c978224b9896d6ae8b22a410))


### Bug Fixes

* **ci:** drop em dash from social-preview repo description ([#639](https://github.com/coolify-terraform/terraform-provider-coolify/issues/639)) ([36fd7ae](https://github.com/coolify-terraform/terraform-provider-coolify/commit/36fd7ae78b35fc038a84105c5a4435972e73b1d3))

## [0.1.10](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.9...v0.1.10) (2026-07-30)


### Features

* application preview/build secrets/stop grace and scheduled task container/timeout ([#630](https://github.com/coolify-terraform/terraform-provider-coolify/issues/630)) ([7581335](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7581335057c2e3ac962ce86678f5a3969810f40a))
* expose env is_runtime, is_literal, is_multiline, and comment ([#625](https://github.com/coolify-terraform/terraform-provider-coolify/issues/625)) ([a5dad15](https://github.com/coolify-terraform/terraform-provider-coolify/commit/a5dad15772401d01f61ea302a8b4bcb122a76046))
* github_app SSH fields plus MPI test and docs polish ([#633](https://github.com/coolify-terraform/terraform-provider-coolify/issues/633)) ([fb4746a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/fb4746a16fe2aa2447bfff94754d3bc92319a30d))


### Bug Fixes

* accept legacy short Coolify identifiers in UUID validation ([8009c61](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8009c61cf184176b38a4e3a78778d739297db72c))
* accept unknown docker_compose_raw/type in service ValidateConfig ([#618](https://github.com/coolify-terraform/terraform-provider-coolify/issues/618)) ([4ad9ae0](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4ad9ae014c96e049958d9b88b360556582b79cbc))
* **ci:** skip Auto Approve on fork PRs ([#613](https://github.com/coolify-terraform/terraform-provider-coolify/issues/613)) ([fff6810](https://github.com/coolify-terraform/terraform-provider-coolify/commit/fff68104e475ec5c43d64a3f96d17afbaa7efea5))
* richer API error context and Coolify id troubleshooting ([#617](https://github.com/coolify-terraform/terraform-provider-coolify/issues/617)) ([e54443c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e54443ce4d4f0ff4dcd1a24f5dbd46f9e3f00d94))
* ValidateConfig unknown guards for backups and richer client errors ([#620](https://github.com/coolify-terraform/terraform-provider-coolify/issues/620)) ([c37c0af](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c37c0af8221e248eebf6fa3d385fe8e46a7d14fc))

## [0.1.9](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.8...v0.1.9) (2026-07-27)


### Features

* Coolify v4.2 contract, DigitalOcean/Vultr servers, destinations ([#589](https://github.com/coolify-terraform/terraform-provider-coolify/issues/589)) ([6ae4681](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6ae4681243514bc8525cba944e08bc6fe379404c))
* coolify_storage_backup for volume backup schedules ([#601](https://github.com/coolify-terraform/terraform-provider-coolify/issues/601)) ([e5a9ed5](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e5a9ed56c48f00a5dba2665af344fd72b2be757e))


### Bug Fixes

* accept Coolify bare human cron schedules ([#603](https://github.com/coolify-terraform/terraform-provider-coolify/issues/603)) ([e0f641f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e0f641f71afe2dbc08b399bd4cda46c03c71a063))
* destination coverage, empty UUID guards, and v4.2 docs ([#598](https://github.com/coolify-terraform/terraform-provider-coolify/issues/598)) ([d184aba](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d184aba0ab7639489083a0ba5b6eb971732f0ed8))
* preserve raw custom_nginx_configuration on read ([#604](https://github.com/coolify-terraform/terraform-provider-coolify/issues/604)) ([7e3a33b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7e3a33b807c7911ac7ad7692309197b5a282aff7))
* use POST for Coolify action/validate endpoints ([#587](https://github.com/coolify-terraform/terraform-provider-coolify/issues/587)) ([e03c47f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e03c47f47be0a6c3df3d786d107217d38d98c003))

## [0.1.8](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.7...v0.1.8) (2026-07-18)


### Bug Fixes

* application webhook secrets, import safety, seed fields, docs ([#579](https://github.com/coolify-terraform/terraform-provider-coolify/issues/579)) ([6d03dc3](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6d03dc32eddc708b8d0c8677eca71ae884aea3d0))
* bump Go 1.26.4 to 1.26.5 (GO-2026-5856) ([#570](https://github.com/coolify-terraform/terraform-provider-coolify/issues/570)) ([3334377](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3334377f65bf98a43b87f6395441d9b944455ba1))
* compound import server validation for databases and services ([#580](https://github.com/coolify-terraform/terraform-provider-coolify/issues/580)) ([6b20719](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6b20719a653a54e144ad727578cd059ad4cd0446))

## [0.1.7](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.6...v0.1.7) (2026-06-26)


### Bug Fixes

* **github_app:** import by app_id instead of internal id ([#559](https://github.com/coolify-terraform/terraform-provider-coolify/issues/559)) ([7250183](https://github.com/coolify-terraform/terraform-provider-coolify/commit/72501832b18ee87f8105108d9bf22702668f705a))
* multi-perspective improvement rotation (client tests, doc fixes) ([#561](https://github.com/coolify-terraform/terraform-provider-coolify/issues/561)) ([3e531b1](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3e531b1bc6a069911d32bfcd3e1e3dcb96673421))

## [0.1.6](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.5...v0.1.6) (2026-06-24)


### Features

* auto-update social preview image and repo description with live stats ([#531](https://github.com/coolify-terraform/terraform-provider-coolify/issues/531)) ([4fc0484](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4fc0484e1172294ccfb30fb7114d5158f58a893a)), closes [#530](https://github.com/coolify-terraform/terraform-provider-coolify/issues/530)


### Bug Fixes

* address AI code quality findings ([#537](https://github.com/coolify-terraform/terraform-provider-coolify/issues/537)) ([7d8d5c1](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7d8d5c1a83c8466153168e26a36fd98c3a2c9ba5))
* database health_check 422 on Coolify &lt; v4.1.2, bump min version to 4.1.0 ([#550](https://github.com/coolify-terraform/terraform-provider-coolify/issues/550)) ([01c1e57](https://github.com/coolify-terraform/terraform-provider-coolify/commit/01c1e5726dad39fba1b5d7e96628bd5317c24046))
* document RELEASE_NOTES.md must be on main, not release branch ([#527](https://github.com/coolify-terraform/terraform-provider-coolify/issues/527)) ([3e39513](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3e395131bdacaa650009f0fa356fe524d1dca759)), closes [#526](https://github.com/coolify-terraform/terraform-provider-coolify/issues/526)
* release notes cleanup respects branch protection ([#529](https://github.com/coolify-terraform/terraform-provider-coolify/issues/529)) ([55b897d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/55b897d97bbb564597065e67efa05334dbc33495)), closes [#526](https://github.com/coolify-terraform/terraform-provider-coolify/issues/526)
* trigger social preview update on release, add upload script ([#533](https://github.com/coolify-terraform/terraform-provider-coolify/issues/533)) ([8c2ea20](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8c2ea2015df35504ebd8d601725041059c104d84)), closes [#530](https://github.com/coolify-terraform/terraform-provider-coolify/issues/530)

## [0.1.5](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.4...v0.1.5) (2026-06-13)


### Features

* support RELEASE_NOTES.md override for curated release descriptions ([#525](https://github.com/coolify-terraform/terraform-provider-coolify/issues/525)) ([2597aa8](https://github.com/coolify-terraform/terraform-provider-coolify/commit/2597aa8eacaa46896a19b915670702aaf12acb8e)), closes [#524](https://github.com/coolify-terraform/terraform-provider-coolify/issues/524)
* update contract to Coolify v4.1.2 ([#518](https://github.com/coolify-terraform/terraform-provider-coolify/issues/518)) ([092ab4e](https://github.com/coolify-terraform/terraform-provider-coolify/commit/092ab4e9f5a62d04f3f7d026cb15e694b331c304)), closes [#517](https://github.com/coolify-terraform/terraform-provider-coolify/issues/517)


### Bug Fixes

* multi-perspective improvement cycle 1 ([#515](https://github.com/coolify-terraform/terraform-provider-coolify/issues/515)) ([3aa4252](https://github.com/coolify-terraform/terraform-provider-coolify/commit/3aa42527c95e0b20ead1006eb4645f33dfba8af3))
* multi-perspective improvement cycle 2 ([#520](https://github.com/coolify-terraform/terraform-provider-coolify/issues/520)) ([4bfec53](https://github.com/coolify-terraform/terraform-provider-coolify/commit/4bfec53ad983101e74bf429c65103306bfc4ca22))

## [0.1.4](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.3...v0.1.4) (2026-06-03)


### Bug Fixes

* handle PATCH decode error in mock, deduplicate test mux, simplify merge target ([#508](https://github.com/coolify-terraform/terraform-provider-coolify/issues/508)) ([93fef84](https://github.com/coolify-terraform/terraform-provider-coolify/commit/93fef84f04397d3bab628e5a72f3eae79a6cdc93))
* increase polling timeout test context + bump Go 1.26.4 ([#503](https://github.com/coolify-terraform/terraform-provider-coolify/issues/503)) ([6223542](https://github.com/coolify-terraform/terraform-provider-coolify/commit/6223542987da2d73453cfb582a2c45eced18cf91))

## [0.1.3](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.2...v0.1.3) (2026-06-02)


### Bug Fixes

* add coolify-v4-latest.json to .gitignore ([09bc849](https://github.com/coolify-terraform/terraform-provider-coolify/commit/09bc849d56c1c573453be4a1f223ae2b39813416))
* improve test honesty, CI safety, and error handling ([#485](https://github.com/coolify-terraform/terraform-provider-coolify/issues/485)) ([ab40882](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ab408820e39d6612e7df1073b4b8c51cd1f08745))

## [0.1.2](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.1...v0.1.2) (2026-06-01)


### Bug Fixes

* **ci:** exclude release-please compare URLs from lychee link check ([715124c](https://github.com/coolify-terraform/terraform-provider-coolify/commit/715124cdfac4fd1048ef93cd7232906e26449dca))

## [0.1.1](https://github.com/coolify-terraform/terraform-provider-coolify/compare/v0.1.0...v0.1.1) (2026-06-01)


### Features

* add auto-approve workflow for solo maintainer PRs ([de9e28f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/de9e28ff1f3c3f734bba6b2415c9cd2dfe63a6cd)), closes [#457](https://github.com/coolify-terraform/terraform-provider-coolify/issues/457)
* adopt release-please for automated releases ([#447](https://github.com/coolify-terraform/terraform-provider-coolify/issues/447)) ([56e1add](https://github.com/coolify-terraform/terraform-provider-coolify/commit/56e1add93def5d03e9653ba222ac2f5ec310b827))


### Bug Fixes

* add deleted_at to internal fields exclusion test ([#442](https://github.com/coolify-terraform/terraform-provider-coolify/issues/442)) ([8b89d2a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/8b89d2ab4bf60a77f99e41ba239bc6a6b3d3f22e))
* add make merge target and FOSSA false-positive filter ([#435](https://github.com/coolify-terraform/terraform-provider-coolify/issues/435)) ([5323f97](https://github.com/coolify-terraform/terraform-provider-coolify/commit/5323f97e6f6bba50d0ed75649856ff19ee1d925e))
* **ci:** use original filename for FOSSA CLI sha256 verification ([#440](https://github.com/coolify-terraform/terraform-provider-coolify/issues/440)) ([f2fe25f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/f2fe25f096c145477a88490bcb9a8bb780304065))
* remove unused Python imports and variables ([#441](https://github.com/coolify-terraform/terraform-provider-coolify/issues/441)) ([24c928d](https://github.com/coolify-terraform/terraform-provider-coolify/commit/24c928df2db127fcbedc9b8a6b2c546852f0db6e))
* update CI job count to 9, add DCO, validate in counts-check ([#461](https://github.com/coolify-terraform/terraform-provider-coolify/issues/461)) ([d5d78c0](https://github.com/coolify-terraform/terraform-provider-coolify/commit/d5d78c015e7571d07f65aceaec240c5206bd57b2)), closes [#460](https://github.com/coolify-terraform/terraform-provider-coolify/issues/460)
* update contract with new POST /sentinel/push route ([#472](https://github.com/coolify-terraform/terraform-provider-coolify/issues/472)) ([c446a7f](https://github.com/coolify-terraform/terraform-provider-coolify/commit/c446a7fba19f593fb082b44208ff74e2ce1f4445)), closes [#471](https://github.com/coolify-terraform/terraform-provider-coolify/issues/471)
* update dependencies and pin FOSSA CLI for Scorecard ([#438](https://github.com/coolify-terraform/terraform-provider-coolify/issues/438)) ([626f0bf](https://github.com/coolify-terraform/terraform-provider-coolify/commit/626f0bf2bb343af2d725e73a703af2d84374321a))
* update stale CHANGELOG URL to current org ([e5e698a](https://github.com/coolify-terraform/terraform-provider-coolify/commit/e5e698a36e8f8f16f90234d565ec0f169adc9170))
* upgrade golang.org/x/crypto in tools module to v0.52.0 ([#466](https://github.com/coolify-terraform/terraform-provider-coolify/issues/466)) ([87c90cf](https://github.com/coolify-terraform/terraform-provider-coolify/commit/87c90cf8cf413aace9a202484dab4806388430ab))
* use stable PR author check in auto-approve workflow ([7f7599b](https://github.com/coolify-terraform/terraform-provider-coolify/commit/7f7599b5949238051ba1979fe4b2fc365166bef0))
* use workflow badge for FOSSA instead of API badge ([#437](https://github.com/coolify-terraform/terraform-provider-coolify/issues/437)) ([ca8c4c1](https://github.com/coolify-terraform/terraform-provider-coolify/commit/ca8c4c12da2863925db2fe6e3713f1394910ef76))

## [0.1.0](https://github.com/coolify-terraform/terraform-provider-coolify/releases/tag/v0.1.0) (2026-05-30)

### Breaking Changes

- `coolify_github_app`: The `private_key` attribute has been renamed to `private_key_uuid` to match the Coolify API spec. This field now accepts a UUID referencing an existing `coolify_private_key` resource instead of raw key content.
- `coolify_database_backup`: The `retain_days` attribute has been renamed to `retain_amount_locally`. The old name was misleading (it stored a count of backup copies, not days). Users must update their `.tf` files to use the new name.
- `coolify_s3_storage` resource, `coolify_s3_storage` data source, and `coolify_s3_storages` data source have been removed. Current Coolify v4 has no public top-level S3 storage API. Manage S3 storages in the Coolify web UI and reference their UUIDs from `coolify_database_backup.s3_storage_uuid`. Before upgrading, remove these from state: `terraform state rm coolify_s3_storage.<name>`.

### Added

- UUID format validation on 13 attributes across server, Hetzner, backup, scheduled task, and GitHub App resources/data sources (catches malformed input at plan time instead of API time)
- `coolify_deployment`: `wait_for_completion` attribute polls deployment status until `finished` or `error`; `timeouts` block for configurable Create timeout
- `coolify_database_backup`: 12 new fields for S3 toggle, selective backup, retention policies, and job timeout
- All application resources: 16 new fields for resource limits, health checks, and auto-deploy control
- All database and service resources: `timeouts` block with configurable Create timeout (default 10 minutes)
- 4 new singular data sources: `coolify_deployment`, `coolify_environment_variable`, `coolify_scheduled_task`, `coolify_storage`
- `tflog.Debug` structured logging in all resource CRUD methods
- **Provider configuration** with `endpoint` and `token` attributes (env var fallback: `COOLIFY_ENDPOINT`, `COOLIFY_TOKEN`)
- Health check during `Configure` validates API connection by calling `/api/v1/version`
- **Resources:**
  - `coolify_project` - Manage projects
  - `coolify_server` - Register and configure servers
  - `coolify_private_key` - Manage SSH keys
  - `coolify_application` - Deploy applications from public Git repositories
  - `coolify_application_dockerfile` - Deploy applications from Dockerfiles
  - `coolify_application_docker_image` - Deploy applications from Docker images (Docker Hub, GHCR, etc.)
  - `coolify_application_private_git` - Deploy applications from private Git repositories (SSH deploy key)
  - `coolify_application_github_app` - Deploy applications via GitHub App integration
  - `coolify_environment` - Manage project environments
  - `coolify_environment_variable` - Manage env vars for applications, services, and databases
  - `coolify_deployment` - Trigger application deployments (with `triggers` map for force-redeploy)
  - `coolify_service` - Deploy one-click services from the Coolify catalog
  - `coolify_database_postgresql` - Provision PostgreSQL databases
  - `coolify_database_mysql` - Provision MySQL databases
  - `coolify_database_mariadb` - Provision MariaDB databases
  - `coolify_database_redis` - Provision Redis databases
  - `coolify_database_mongodb` - Provision MongoDB databases
  - `coolify_database_clickhouse` - Provision ClickHouse databases
  - `coolify_database_keydb` - Provision KeyDB databases (Redis-compatible)
  - `coolify_database_dragonfly` - Provision DragonFly databases (Redis-compatible in-memory store)
  - `coolify_database_backup` - Schedule automated database backups with S3 storage and retention
  - `coolify_scheduled_task` - Manage scheduled tasks on applications/services
  - `coolify_storage` - Manage persistent storage volumes
  - `coolify_cloud_token` - Manage cloud provider tokens (Hetzner)
  - `coolify_github_app` - Manage GitHub App integrations
  - `coolify_server_hetzner` - Provision Hetzner Cloud servers via Coolify
- **Data Sources:**
  - `coolify_project` / `coolify_projects` - Read project(s)
  - `coolify_server` / `coolify_servers` - Read server(s)
  - `coolify_server_resources` - List all resources deployed on a server
  - `coolify_server_domains` - List all domains configured on a server
  - `coolify_server_validation` - Validate a server's connectivity
  - `coolify_private_key` / `coolify_private_keys` - Read SSH key(s)
  - `coolify_application` / `coolify_applications` - Read application(s)
  - `coolify_application_logs` - Read application logs
  - `coolify_database` / `coolify_databases` - Read database(s)
  - `coolify_service` / `coolify_services` - Read service(s)
  - `coolify_environment` / `coolify_environments` - Read environment(s)
  - `coolify_environment_variable` / `coolify_environment_variables` - Read / list environment variables for an application, service, or database
  - `coolify_deployment` / `coolify_deployments` - Read / list deployments for an application
  - `coolify_scheduled_task` / `coolify_scheduled_tasks` / `coolify_task_executions` - Read scheduled task(s) and executions
  - `coolify_storage` / `coolify_storages` - Read / list persistent storage volumes
  - `coolify_cloud_token` / `coolify_cloud_tokens` - Read cloud token(s)
  - `coolify_github_app` / `coolify_github_apps` / `coolify_github_app_repositories` / `coolify_github_app_branches` - Read GitHub App(s) and repos
  - `coolify_backup_executions` - List backup execution history
  - `coolify_resources` - List all resources on a server
  - `coolify_team` / `coolify_teams` / `coolify_team_members` - Read team(s) and members
  - `coolify_health` - Read Coolify instance health status
  - `coolify_version` - Read the Coolify instance version
  - `coolify_hetzner_images` / `coolify_hetzner_locations` / `coolify_hetzner_server_types` / `coolify_hetzner_ssh_keys` - Read Hetzner cloud resources
- All stateful resources support `terraform import` (action/validation resources are lifecycle-only)
- 99%+ Coolify v4 API coverage (134/135 endpoints)
- OpenAPI spec-driven test validation with libopenapi-validator
- API coverage tracking with auto-generated `API_COVERAGE.md`
- UUID format validators on all UUID input fields
- Retryable HTTP client with automatic retry on 429/5xx (3 retries, 30s timeout)
- Input validators: `build_pack` OneOf, FQDN format, cron syntax, port range (1-65535), UUID format, environment variable name format
- Configurable `timeouts` block on all application resources
- Graceful handling of out-of-band resource deletion (404 in Read removes from state)
- 750+ unit tests with race detection across 40 packages
- CI pipeline: 8 jobs (detect changes, test, lint, validate, scenario tests, acceptance tests, spec freshness, CI gate)
- GoReleaser config for GPG-signed releases
- Computed `status` field on all application resources
- Full-stack deployment example

### Changed

- `redeploy_on_update` now triggers a restart for all configuration fields including `name`, `description`, webhook secrets, auto-deploy settings, and container label options. Previously only runtime-affecting fields (ports, limits, health checks, build settings) were covered. Only immutable, computed-only, and the `redeploy_on_update` flag itself are excluded.
- `dockerfile` and `docker_compose_raw` attributes are now marked `Sensitive` (they can contain embedded secrets such as build arguments or service credentials)
- Redundant `UseStateForUnknown` plan modifier removed from `deployment_queue_limit` on server resources (the `Default` value already handles this; no user-visible behavior change)
- Consolidated `is_include_timestamps`, `enable_ssl`, and `ssl_mode` handling into shared database helpers, reducing duplication across all 8 database resources
- Minimum Terraform version requirement updated to >= 1.6 (consistent across all documentation)
- Added TRACE-level logging to version and health check endpoints for easier connection debugging
- `coolify_github_app`: `app_id`, `installation_id`, `client_id`, `client_secret`, `private_key_uuid`, and `organization_name` can now be updated in-place (previously forced destroy/recreate). This matches the Coolify API's PATCH support for these fields.
- `coolify_application_github_app`: `github_app_uuid` can now be updated in-place (previously forced destroy/recreate).

### Fixed

- API response bodies are now redacted in TRACE logs, preventing sensitive fields (passwords, keys) from appearing in debug output
- Custom TLS configuration (`ca_cert`, `insecure`) no longer silently disables HTTP retry logic
- `redactJSON` now handles JSON arrays and nested objects (previously only top-level objects were redacted)

- `coolify_service` resource: changing `name`, `description`, or `environment_name` now triggers destroy/recreate (previously produced an "Update not supported" error during apply)
- `coolify_database_clickhouse`: `clickhouse_admin_user` and `clickhouse_admin_password` are now sent during resource creation (previously silently ignored, only applied on update)
- All 8 database resources: removing `description` from config no longer leaves stale values in state (now correctly sets null when API returns empty)
- All 8 database resources: `environment_name` now has `RequiresReplace` (changing it forces a new resource, matching the API's actual behavior)
- `coolify_storage` resource: `UpdateStorageInput` now includes `UUID` field so PATCH correctly identifies the target storage
- `coolify_deployment` resource: `GetDeployment` errors during Create now produce a warning diagnostic instead of silently defaulting to "queued" status
- `coolify_private_key` resource: empty description from API now correctly becomes `null` in state (consistent with all other resources)
- `PollUntilDeleted` (used by application and service Delete) now respects the parent context's deadline instead of always using a hardcoded 2-minute timeout. Resources with a `timeouts` block now have their configured timeout honored during delete polling.
