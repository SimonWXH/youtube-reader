# Android contracts

Everything an implementer of the Android client needs, in one directory:

- [`parity.md`](parity.md) - **behavior spec**: what the Android client must do, feature by feature, against macOS.
- [`design/design-spec.md`](design/design-spec.md) - **design contract**: tokens, typography, spacing, components, states, motion and copy; binding for anyone writing Compose UI.
- [`design/prototype.html`](design/prototype.html) - **visual reference**: open it in a browser and compare screen by screen; illustrative, not binding.
- [`design/platform-mapping.md`](design/platform-mapping.md) - **platform mapping**: how each macOS surface becomes an Android component, with trade-offs and v1 scope.

Start with `parity.md` for behavior, `design-spec.md` for the visual rules, `platform-mapping.md` when porting a specific screen, and `prototype.html` to check the result.
