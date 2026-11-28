# Conmi UI Kit 1.5 — UX contract

**Purpose:** design reference for a future Kotlin/Jetpack Compose Android UI. Not production Android logic.

- Roles: Controller / Participant. Participation requires explicit informed consent; safe termination remains available.
- Themes: Icy, Light, Graphite; use shared layout across themes.
- Navigation: one consistent Home / Chat / Settings bar on primary screens. Hide it only inside an open conversation; show a back arrow.
- Controller home: capacity (max 10), requests, invitation creation, people list and person detail.
- Participant home: remaining daily time ring; source of rules; used/remaining per app/category; sleep schedule. The values are demonstration placeholders.
- Chat: compact floating header, max-width message bubbles, scrolling history, pinned composer, emoji picker, controller-only demo Lockdown.
- Lockdown: **visual timer only** in UI Kit. Any real implementation must obtain prior explicit participant consent, expose emergency exit, end automatically and handle offline states. Do not misrepresent standard Android screen lock as a five-minute device lockdown.
- Invitation UI: independent checkbox for category limit, device daily limit, sleep internet pause; nested checkbox and time limit for each category. Block Adult is disabled. No submission to backend; existing API supports only one plan at a time.
- Localization: current prototype is Russian-only; production Android aims for ten languages and Arabic RTL.
- Next migration: use incremental Compose components, preserve Android services, package ID/data and signing compatibility; avoid redesigning approved screens during implementation.
