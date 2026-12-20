---
name: youtube-reader-android-design
description: The Android client's three-layer design contract, the authoritative design docs, and the screenshot acceptance procedure. Load when designing, implementing, or reviewing any Android screen, component, or visual decision.
---

# Android client design contract

The contract has three layers. Bind what must match, treat the rest as guidance.
The complete definition, including the per-category detail behind each layer, is authoritative in section 1 of `docs/android/design/design-spec.md`; this page is the summary you can act on without opening that file.

- **Bind**: information architecture (four functional workspaces and the floating capsule bottom bar), component families and density, the four states (empty, loading, error, content) plus offline, bilingual strings, colour roles, insets and minimum touch targets, motion classes.
- **Reference**: spacing, type scale, iconography, corner-radius hierarchy. M3E tokens are authoritative.
- **Not required**: fake data, placeholder art, and pixel values that only fill out a layout. Do not reproduce a mockup pixel for pixel.

## Authoritative docs

- `docs/design/ui-principles.md`: shared two-platform UI principles; read this first.
- `docs/android/design/design-spec.md`: the settled design specification, aligned to the current `Theme.kt` (`expressiveLightColorScheme()` / `darkColorScheme()` and `ExtendedColors`) and `390×844` acceptance.
- `docs/android/design/platform-mapping.md`: how each macOS surface maps onto an Android component.
- `docs/android/parity.md`: behavior and sync-contract parity against macOS.

The in-repo docs are authoritative. A removed or external prototype is never an implementation source; use the current code and, for a redesign, a fresh interaction preview.

## Standard

Build a native app and be meticulous about it. Follow the installed skill guidance (m3e, edge-to-edge, and the Compose set), and treat `impeccable` as the review standard for prototypes and visual review.

## Acceptance

After implementing a screen, capture it at 390×844 in light and dark, in Chinese and English, compare screen by screen against the specification, and explain every difference. Style drift is a defect, not a note.
