# folio Android contracts

Everything an implementer of the Android client needs, in one directory. All four workspaces — Videos, RSS, Read Later and WeRead — are functional; none is a placeholder.

- [Shared UI principles](../design/ui-principles.md) — the two-platform source of truth for restraint, content-first layout, the four workspaces, type, colour, spacing, states, bilingual copy, motion, accessibility and privacy.
- [Design contract](design/design-spec.md) — tokens, typography, spacing, components, states, motion and copy; binding for anyone writing Compose UI.
- [Platform mapping](design/platform-mapping.md) — how each macOS surface becomes an Android component, with trade-offs.
- [Parity specification](parity.md) — behavior spec: what the Android client must do, feature by feature, against macOS, including the full sync contract.
- [Module README](../../android/README.md) — build commands, version pins and source layout.

Start with the shared principles for intent, `design-spec.md` for the visual rules, `parity.md` for behavior, and `platform-mapping.md` when porting a specific screen. An earlier static HTML prototype was removed: current code plus a fresh interaction preview is the only visual reference. A prototype kept outside the repository is a draft and is never an implementation source.
