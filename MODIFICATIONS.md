# Modification record

Modified distribution maintained by Rafail Andreou. Original notices remain in source files. The upstream baseline is Mindful commit `b6eb68d500463c54e1127b6cc7ad540f02ae0c8e`.

## 2026-10-20 through 2026-10-26

Added opt-in remote control, a Cloudflare Worker/D1 relay, OAuth MCP integration, device acknowledgments, future and recurring schedules, presets and pause controls. Added independent local rules, usage allowances, the timeline workspace and four-tab navigation. Redesigned setup, settings, the native blocker and app selection; added app icons. Fixed foreground replay, overlay registration/cleanup, navigation interference and per-rule toggle state.

## 2026-10-26 — FocusRelay 1.6.0 preparation

Renamed user-facing branding to FocusRelay; retained Android identities and protocol identifiers for compatibility. Replaced personal infrastructure configuration with a public example. Added self-hosting, source-build, privacy, security and attribution documentation, publication checks and a complete-source build artifact.

Every application source file in scripts/overlay-files.json is a changed or added file relative to upstream. Prominent dated modification notices identify this distribution. The manifest is also the exact inventory used to reconstruct the application; new relay files live under relay/ and are GPL v2.

## 1.8.4 · Android and self-hosted relay

This update includes device modes, alarm scheduling, optional usage reporting, a separately authorized adult-site filter toggle and improvements to foreground and blocking-screen reliability. The Android overlay targets the pinned upstream commit in the build guide. Apply relay migrations through 0004 before upgrading the Worker.
