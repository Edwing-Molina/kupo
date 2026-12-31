# Changelog

## [1.3.0](https://github.com/Edwing-Molina/kupo/compare/v1.2.1...v1.3.0) (2026-12-31)


### Features

* **app:** add ResolveMapsURL use case, maps_url profile sync and portal location fields ([e8a0e6e](https://github.com/Edwing-Molina/kupo/commit/e8a0e6e405e557d53e6ca19495e4fab3cbd3e197))
* **app:** add wallet and business profile use cases and harden password reset ([c4e86dd](https://github.com/Edwing-Molina/kupo/commit/c4e86ddd605bf8f6087c40ff6f320f3684a4e5f6))
* **db:** add business maps_url migration and postgres location queries ([49f8a53](https://github.com/Edwing-Molina/kupo/commit/49f8a5306f72acd0dfe1942dea00afaf885a2b8e))
* **db:** add business wallet assets migration and postgres asset queries ([c179850](https://github.com/Edwing-Molina/kupo/commit/c179850a3d6ca19dc93e8e3999c5daf3fe5ae970))
* **db:** add wallet and business location migration and postgres wallet repo ([2daa4b4](https://github.com/Edwing-Molina/kupo/commit/2daa4b46e131dd172305aebeecb7fd0455eee21c))
* **domain:** add business brand asset kind and Wallet/Portal image fields ([0cbf46c](https://github.com/Edwing-Molina/kupo/commit/0cbf46cd137e7a4c7db233f70bf0107b198c351f))
* **domain:** add MapsURL value objects and Location.EffectiveMapsURL ([8f1626c](https://github.com/Edwing-Molina/kupo/commit/8f1626c1e8df32a4e367c10b98c1abb7692b4978))
* **domain:** add WGS 84 coordinates, brand color, location and wallet entities ([3b63752](https://github.com/Edwing-Molina/kupo/commit/3b6375208877e457f40c9ef7775079a8e4c8fc88))
* **http:** add Apple and Google Wallet adapters, PassKit and expiry job ([4dd51b9](https://github.com/Edwing-Molina/kupo/commit/4dd51b9da722fc806afeb5d744f6da0a344b282d))
* **maps,http:** add anti-SSRF Google Maps resolver, endpoint and Wallet link ([6aa76de](https://github.com/Edwing-Molina/kupo/commit/6aa76def3c76c617aebaaf05c3f3122d7e02fb11))
* **maps,web:** add decoupled Leaflet location picker, anti-SSRF Maps resolver and Mis Sellos directions (v2.3) ([178d84a](https://github.com/Edwing-Molina/kupo/commit/178d84a6552f9434db0d20d580dd684839c207e0))
* **storage:** add stdlib image optimizer, S3 SigV4 client, Wallet visual sync and HTTP asset endpoints ([f9ceded](https://github.com/Edwing-Molina/kupo/commit/f9ceded4257fda4a07178ce53c15ec6944b97472))
* **wallet,storage:** add Apple/Google Wallet passes, geofencing, expiry alerts and R2 brand assets (v2.0–v2.1) ([5174bd6](https://github.com/Edwing-Molina/kupo/commit/5174bd677d49a4aa39ae014d60b0f0ef56b1b548))
* **web:** add active-session redirects, /auth/me refresh and PWA install shortcut ([689228e](https://github.com/Edwing-Molina/kupo/commit/689228eb349888635e0af9d7a3535bcf5569c6e4))
* **web:** add active-session redirects, /auth/me refresh and PWA install shortcut (v2.2) ([419146d](https://github.com/Edwing-Molina/kupo/commit/419146d10fa0404ba7554e07251b2bd898130b4d))
* **web:** add business location tab, Wallet pass actions and reset headers ([afe3dcb](https://github.com/Edwing-Molina/kupo/commit/afe3dcb8039b2dbd0dfffa23e1b8ccd23bffda74))
* **web:** add decoupled Leaflet location picker, Maps URL resolver and Mis Sellos directions ([b92e009](https://github.com/Edwing-Molina/kupo/commit/b92e00979a6ab86c54fc99a0634ccffc19b10311))
* **web:** add logo and hero banner uploader in Admin and branded StampCards in Portal ([27c3722](https://github.com/Edwing-Molina/kupo/commit/27c372225517dbb6367e50407b50958928486770))
* **web:** add quick Open Google Maps shortcut in link capture tab ([f9d7cf5](https://github.com/Edwing-Molina/kupo/commit/f9d7cf58a142376ad96efd1efe0532390656fdce))
* **web:** redesign business location picker without manual lat/lng and add live preview ([a004231](https://github.com/Edwing-Molina/kupo/commit/a0042315e75957bea325a678f90efb6fc68a6985))


### Bug Fixes

* **maps,web:** allow %2F in Google Maps Knowledge Graph place IDs ([f6fbad3](https://github.com/Edwing-Molina/kupo/commit/f6fbad3e012f992dc7ab4035a0408cefb4fff2fc))


### Security

* **maps,web:** enforce closed Google TLD allowlist, block path traversal and harden SSRF/ARIA ([fd8fef5](https://github.com/Edwing-Molina/kupo/commit/fd8fef523ff016f23b8f754568cd20dff17d2466))
* **web:** harden reset-password cleanup, auto-refresh allowlist and touch targets ([3ea7351](https://github.com/Edwing-Molina/kupo/commit/3ea7351a45a38c5c5e10deb88dcb173160a6554b))


### Code Refactoring

* **api:** resolve golangci-lint findings in main, config and middleware ([19e12a8](https://github.com/Edwing-Molina/kupo/commit/19e12a8bb19da423e1c6df223937c455e52c621a))

## [1.2.1](https://github.com/Edwing-Molina/kupo/compare/v1.2.0...v1.2.1) (2026-12-18)


### Bug Fixes

* **ci:** chain deploy workflow from release-please via workflow_call ([14e8047](https://github.com/Edwing-Molina/kupo/commit/14e80471e3f12d238aafe3f383b2f6be03ce3606))
* **db:** match email case-insensitively with TRIM on staff and customer lookup ([e51f088](https://github.com/Edwing-Molina/kupo/commit/e51f0887e923d353a59d698a9d8d29c1fcefbfca))

## [1.2.0](https://github.com/Edwing-Molina/kupo/compare/v1.1.0...v1.2.0) (2026-12-18)


### Features

* **auth:** add email password recovery with SMTP and reset pages ([7d00da2](https://github.com/Edwing-Molina/kupo/commit/7d00da27faf60d333593d7e2ef82fdb881de267b))

## [1.1.0](https://github.com/Edwing-Molina/kupo/compare/v1.0.0...v1.1.0) (2026-12-18)


### Features

* add currency dropdown, admin coupon list/revoke picker and stamp button UX lock ([b85f12e](https://github.com/Edwing-Molina/kupo/commit/b85f12e63e05405fe08296b6c01756d5c41aeacd))
* add currency dropdown, admin coupon list/revoke picker and stamp button UX lock ([94fddb5](https://github.com/Edwing-Molina/kupo/commit/94fddb5f87db7732a58cfa912176d9193e4bec06))
* **app:** implement auth, customer, loyalty and coupon use cases with TDD ([8538b2a](https://github.com/Edwing-Molina/kupo/commit/8538b2a90b1bec4bab61999d4891a91feefc8df0))
* **app:** implement auth, customer, loyalty and coupon use cases with TDD ([08ed957](https://github.com/Edwing-Molina/kupo/commit/08ed957caaab46b22d99ae309116d4052b1a8cdb))
* **ci:** add semver release-please workflow, deploy flags, and /version endpoint ([9e88268](https://github.com/Edwing-Molina/kupo/commit/9e88268913a85ccc02aa7d968775b15e7f33e3a9))
* **domain:** implement core entities, value objects, loyalty FEFO and coupon rules ([16389cb](https://github.com/Edwing-Molina/kupo/commit/16389cb7ad0fbdcb951f274beca99dd506526237))
* **domain:** implement core entities, value objects, loyalty FEFO and coupon rules ([133e934](https://github.com/Edwing-Molina/kupo/commit/133e934ff99dc28e2b50fa0e3f3cde7da6b61956))
* **http:** add OpenAPI 3.1.0 spec and Swagger UI v5 for standalone API testing ([c3f9a6b](https://github.com/Edwing-Molina/kupo/commit/c3f9a6bd4c803b19e3c477639cc71a281687f636))
* **http:** add OpenAPI 3.1.0 spec and Swagger UI v5 for standalone API testing ([ad04c7f](https://github.com/Edwing-Molina/kupo/commit/ad04c7f4107e66457a2874879f2dcdb0eb565514))
* **http:** add REST handlers, JWT cookie auth, CSRF, RBAC and api wiring ([578b7b1](https://github.com/Edwing-Molina/kupo/commit/578b7b18050b5fca0c07b62cc91baf332146fcfa))
* **http:** add REST handlers, JWT cookie auth, CSRF, RBAC and api wiring ([3d582d2](https://github.com/Edwing-Molina/kupo/commit/3d582d2119f70b4d746a0813be81bd58d5ed2099))
* **infra:** add PostgreSQL schema, pgx repositories, Argon2id and JWT HS256 ([9933e96](https://github.com/Edwing-Molina/kupo/commit/9933e9688715c10d390a8caf5e918e4527a9c6d2))
* **infra:** add PostgreSQL schema, pgx repositories, Argon2id and JWT HS256 ([c054e96](https://github.com/Edwing-Molina/kupo/commit/c054e96d1716ef7d4e16bfc719d5d83564e3cad8))
* **web:** add Kupo SVG logo and root SEO metadata for kupo.pages.dev ([aaa8fc6](https://github.com/Edwing-Molina/kupo/commit/aaa8fc6683d4fd0a7be9c5943609d3d4c9746913))
* **web:** add promotional home page, tabbed customer portal, phone picker and Spanish UX errors ([44d8f1e](https://github.com/Edwing-Molina/kupo/commit/44d8f1e623474e82866e95d15136484adc8eb654))
* **web:** add promotional home page, tabbed customer portal, phone picker and Spanish UX errors ([c9338b7](https://github.com/Edwing-Molina/kupo/commit/c9338b7fc4c95f481930f2e246c5c11e73d9407e))
* **web:** add React + TypeScript + Tailwind frontend with QR flows and CI ([1bb6989](https://github.com/Edwing-Molina/kupo/commit/1bb69899b5384f4a3a8509e02b911c47eee37ec5))
* **web:** add React + TypeScript + Tailwind frontend with QR flows and CI ([bd3a9ae](https://github.com/Edwing-Molina/kupo/commit/bd3a9ae4d1921329b64de19abf858ceeb59ab258))


### Bug Fixes

* **ci:** handle absent go.sum and update golangci-lint v2 config ([3eea418](https://github.com/Edwing-Molina/kupo/commit/3eea4182554a30f4f462ba1f338de3c0b37cc57c))
* **ci:** handle absent go.sum and update golangci-lint v2 config ([7158e06](https://github.com/Edwing-Molina/kupo/commit/7158e0685e10969ac903df01198a55ab24363696))
* **ci:** resolve golangci-lint findings in api entrypoint and router ([7337d74](https://github.com/Edwing-Molina/kupo/commit/7337d74c3bd5fe2a8b6bca37e7dc44c1cd0bff53))
* **ci:** upgrade Go toolchain to 1.27.4 to resolve stdlib CVEs ([dcaa76b](https://github.com/Edwing-Molina/kupo/commit/dcaa76b8389bbd66b6129182bb5bd6d30bf68f95))
* **deps:** bump Go version to 1.27.5 to resolve GO-2026-7052 and GO-2026-7038 ([dc0807f](https://github.com/Edwing-Molina/kupo/commit/dc0807f104bc2cc4410af61d91ebb8fc3d79ca2c))
* **domain:** move tzdata blank import to business_test ([d5a27fd](https://github.com/Edwing-Molina/kupo/commit/d5a27fd37694d631eef324ed3679594e35723371))
* **security:** simplify WithTimeFunc callback per gocritic unlambda ([48e6386](https://github.com/Edwing-Molina/kupo/commit/48e6386cd4002a16ec70e580e97d997d7782ef2a))
* **web:** keep navbar logo static in session, compact phone dial picker and add password visibility toggle ([84a074c](https://github.com/Edwing-Molina/kupo/commit/84a074c6f55301bd756250e6add32bc228385d5a))
* **web:** keep navbar logo static in session, compact phone dial picker and add password visibility toggle ([46a80da](https://github.com/Edwing-Molina/kupo/commit/46a80dab88ea70451d0ff5b33124ae77295f1707))


### Security

* remediate audit findings across HTTP, auth, postgres and coupon ([da99240](https://github.com/Edwing-Molina/kupo/commit/da992408922aac34dc1acf615c9abcd7c36665ba))
