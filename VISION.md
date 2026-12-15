# Vision

`YouTube Reader` exists so that one person can read the channels they
follow and the articles they save, on every device they own, without
surrendering their data or attention to a platform.

It serves a single reader, and it turns subscriptions, saved links, and
notes into a calm, local-first reading surface.

It owns exactly one thing: the local library of what the reader follows,
saved, and read, kept in sync across devices.

## Local first

The local library is the only authority. Network results land in the
library before they reach the screen, so the app stays readable offline.
A single writer at a time guards the library with a file lock, on every
platform.

## Two platforms, one model

Every feature is expected on macOS and Android, sharing one data model.
A feature may ship on one platform first, but its model and interactions
must not block the other platform or the future sync model.

## Standard long videos only

The app reads standard long-form uploads and filters Shorts. It does not
chase feeds of short clips.

## Read, not engage

The app helps the reader read. It does not optimize for engagement,
recommendations, or time spent. No algorithmic feed, no autoplay, no
notifications beyond what the reader asked for.

## Non-goals

It is not a video player, not a comment client, not a social network,
and not a recommendation engine. It is not a CI system. It does not
scrape or bypass platform limits.

## Scope

What this project is not: a multi-user service, a hosted backend, or a
general-purpose RSS reader competing on features. Personal data stays on
the reader's own devices and sync folder.

A change aligns when it strengthens local-first reading, cross-device
sync, or focus on the reader's own subscriptions.

A change should be resisted when it adds engagement mechanics, platform
bypass, or scope that serves a second user before the first is served.
