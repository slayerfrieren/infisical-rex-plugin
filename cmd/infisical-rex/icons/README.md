# Resource marks

The browser maps all 16 [Infisical PAM account types](https://github.com/Infisical/infisical/blob/main/backend/src/ee/services/pam/pam-enums.ts#L1-L18) to offline images and text symbols. Windows and Windows AD share a logo and have distinct labels. GCP SA denotes a Google Cloud service account.

When updating the list, compare the backend `PamAccountType` with the [frontend enum](https://github.com/Infisical/infisical/blob/main/frontend/src/hooks/api/pam/enums.ts). Update [resources.go](../resources.go) and the independent list in [TestPAMAccountIcons](../icons_test.go). Icon coverage is independent of connection modes.

## Artwork

- The SSH terminal symbol is original to this plugin.
- Cockroach Labs, Oracle and Snowflake come from [Simple Icons 13.21.0](https://github.com/simple-icons/simple-icons/tree/13.21.0/icons) ([CC0](https://github.com/simple-icons/simple-icons/blob/13.21.0/LICENSE.md)). The SVGs use the [catalog colors](https://github.com/simple-icons/simple-icons/blob/13.21.0/_data/simple-icons.json) `#6933FF`, `#F80000` and `#29B5E8`, respectively.
- The remaining marks come from [Devicon v2.17.0](https://github.com/devicons/devicon/tree/v2.17.0/icons) ([license](LICENSE)). For each basename `name`, the source is `icons/name/name-original.svg`, except for `amazonwebservices-original-wordmark.svg`.

The PNGs were rendered with `@resvg/resvg-js` 2.6.2 at width 96. The marks identify the corresponding products and belong to their respective owners. Their use does not imply endorsement.
