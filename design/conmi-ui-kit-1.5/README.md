# Conmi UI Kit 1.5

Interactive **browser-only** prototype for the future native Android Compose interface.

## Open

1. Unzip into `C:\chatgpt\Conmi\design\conmi-ui-kit` (back up the old folder first).
2. Open this folder in VS Code and use **Open with Live Server** on `index.html`.
3. Alternatively double-click `index.html`; this bundle does not require a server.

## What works

- Controller and participant home pages; three themes (Icy, Light, Graphite).
- Bottom navigation, settings, profile and chat screens.
- Local-only conversations with emoji picker and message composer.
- Controller-only **demo** five-minute Lockdown confirmation and countdown.
- Expandable multi-restriction invitation UI with category limits, overall limit and internet sleep schedule; preview of selected rules.
- Explicit unavailable status for Block Adult.

## Important

No real invitations, messages, Android enforcement or device locks occur here. Chat messages and countdown state are ephemeral and lost on refresh. The actual Android Conmi API currently supports only one invitation plan; the multi-rule form previews a *future* experience.

## Files

- `index.html` – fixed page structure
- `styles.css` – one clean stylesheet covering all three themes
- `app.js` – navigation, role/theme controls and general screens
- `chat.js` – chat UI, emoji and lockdown demo
- `invitations.js` – invitation form UI and preview
- `tokens.json` – color and layout reference tokens
- `SPEC.md` – agreed UX behavior for future Compose migration
