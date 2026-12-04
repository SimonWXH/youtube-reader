---
name: youtube-reader-android-design
description: The Android client's three-layer design contract, the authoritative design docs, and the screenshot acceptance procedure. Load when designing, implementing, or reviewing any Android screen, component, or visual decision.
---

# Android client design contract

The contract has three layers. Bind what must match, treat the rest as guidance.
The complete definition, including the per-category detail behind each layer, is authoritative in section 1 of `docs/android/design/design-spec.md`; this page is the summary you can act on without opening that file.

- **Bind**: information architecture, component families and density, the four states (empty, loading, error, content), bilingual strings, colour roles, insets and minimum touch targets, motion classes.
- **Reference**: spacing, type scale, iconography, corner-radius hierarchy. M3E tokens are authoritative and may be finer than the prototype.
- **Not required**: prototype fake data, placeholder art, and pixel values that only fill out the layout. Do not reproduce the prototype pixel for pixel.

## Authoritative docs

- `docs/android/design/design-spec.md`: the settled design specification.
- `docs/android/design/prototype.html`: the prototype the specification was derived from.
- `docs/android/design/platform-mapping.md`: how each specification element maps onto Android platform components.
- `docs/android/parity.md`: the running record of parity between the two platforms.

The in-repo copies are authoritative. A prototype kept outside the repository, such as one under an agent home's data directory, is a draft and is never an implementation source.

## Standard

Build a native app and be meticulous about it. Follow the installed skill guidance (m3e, edge-to-edge, and the Compose set), and treat `impeccable` as the review standard for prototypes and visual review.

## Acceptance

After implementing a screen, capture it at 390x844 in light and dark, in Chinese and English, compare screen by screen against the specification, and explain every difference. Style drift is a defect, not a note.
