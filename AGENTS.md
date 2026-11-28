
# Conmi — Project Instructions

Conmi is an Android application for voluntary screen-time management, application restrictions, and consensual device control.

The application supports two roles:
- **Controller** — proposes rules, manages invitations, and oversees connected participants.
- **Participant** — voluntarily accepts rules, monitors restrictions, and retains the ability to end participation safely.

## 1. Core Principles

- Start by reading the README of the affected component.
- When historical Conmi Foundation documentation conflicts with the current implementation, trust the code and build scripts in the current branch.
- Preserve working functionality whenever possible.
- Always maintain explicit participant consent and a safe way to terminate restrictions.
- Never simulate unsupported functionality or present UI-only features as operational.
- Never introduce hardcoded demonstration data into production flows.
- Prefer focused, complete changes over large, unnecessary refactors.
- Avoid unrelated changes.

## 2. Existing Architecture

### Android

- The current main screen is implemented in `android/assets/home.html`.
- `android/src/MainActivity.java` provides data and navigation through the existing `render`, `clock`, and `Phone.open` interfaces.
- Keep Java and HTML/JavaScript interfaces synchronized when modifying either side.
- Chat currently uses native Android Views in `android/src/ChatActivity.java`.
- Preserve existing Android services, usage permissions, restriction enforcement, and application data.
- Treat the current implementation as the migration baseline, not as code to discard immediately.

### Backend

- The chat and invitation server is located in `android/chat-server/`.
- Preserve existing API contracts unless a task explicitly requires changing them.
- Do not modify the backend, Windows application, infrastructure, or payment systems during Android-only tasks.
- Clearly distinguish between implemented backend functionality and local demonstration behavior.

## 3. Android Skills

Use the installed official **Android Skills** plugin as the primary source of Android development guidance.

Additional available skills:

- `conmi-android-architecture` — Android architecture and application structure.
- `conmi-android-ui-engineering` — Kotlin, Jetpack Compose, and UI engineering.
- `conmi-deprecation-and-migration` — incremental migration and modernization.

Rules:

- Select skills according to the current task.
- Do not activate every skill simultaneously.
- Prefer official Android guidance when community skills provide conflicting recommendations.
- Project-specific requirements take precedence over generic architectural preferences.
- Do not introduce unnecessary dependencies or frameworks.
- Avoid repeatedly researching architectural decisions already documented in this project.

## 4. Android Migration

**Target UI architecture: Kotlin + Jetpack Compose.**

Migration requirements:

- Perform migration incrementally on a dedicated branch, preferably `feat/android-compose`.
- Do not rewrite the entire Android application in a single operation.
- Use Jetpack Compose for newly implemented or migrated UI screens.
- Prefer reusable Compose components and a consistent Material 3-based design system.
- Use Navigation, ViewModel, and state holders when appropriate.
- Keep business logic separate from UI components.
- Preserve existing Java services and Android restriction mechanisms.
- Maintain backend integration and API compatibility.
- Use Kotlin–Java interoperability or adapters where necessary.
- Do not remove existing WebView screens until their replacements are implemented and verified.
- Preserve user data and migration compatibility.
- Do not begin migration unless explicitly requested.

### APK Compatibility

- Preserve the existing test application ID: `org.pleta.conmi.preview`.
- Preserve compatibility with the existing signing certificate.
- Never generate a replacement keystore without explicit approval.
- Maintain a valid and appropriately increasing `versionCode` for application updates.
- Never commit signing keys, passwords, credentials, or other secrets.
- Verify update compatibility before replacing the existing build process.

## 5. Conmi Design System

The visual direction is:

- Minimal, soft, welcoming, and subtly cute.
- Rounded cards, typically around 20–28dp.
- Clean typography and consistent spacing.
- Gentle accent colors and subtle elevation.
- Consistent buttons, inputs, icons, dialogs, and navigation.
- Smooth, lightweight transitions without artificial delays.
- Responsive layouts for smaller Android devices.
- Proper handling of system bars, display cutouts, and the software keyboard.

Avoid unnecessary visual complexity.

### Themes

Supported appearance options:

- **Automatic by Role** — selects the appropriate theme for the current role.
- **Icy** — soft ice-blue backgrounds, white cards, delicate blue accents.
- **Graphite** — deep charcoal-gray surfaces and restrained cool accents.
- **Light** — milky-white backgrounds with gentle pink accents.

Keep these themes available for both roles.

Do not introduce separate Dark or Plum themes unless explicitly requested.

Theme selection must persist across application restarts.

### Navigation

Use a consistent bottom navigation system:

**Home · Chat · Settings**

Requirements:

- Maintain the same visual structure across primary screens.
- Use consistent iconography, sizing, and spacing.
- Avoid multiple visually inconsistent navigation implementations.
- Preserve navigation state and scroll positions when practical.
- Avoid unnecessary Activity or WebView recreation.
- Keep navigation responsive and accessible.
- Ensure correct behavior with the Android keyboard and system gesture navigation.

## 6. Localization

Conmi targets the following languages:

- English
- Russian
- German
- Italian
- Spanish
- Arabic
- Simplified Chinese
- Japanese
- Korean
- French

Requirements:

- Use centralized localization resources and consistent translation keys.
- Keep native Android and WebView localization synchronized during migration.
- Persist the selected language.
- Support RTL layouts for Arabic.
- Handle long translated strings gracefully.
- Do not translate internal API identifiers, protocol fields, application package names, or user-generated chat messages.
- Preserve the Conmi brand name.
- Provide appropriate fallback behavior for missing translations.
- Do not report localization as complete if user-facing strings remain untranslated.

## 7. Restrictions, Consent, and Safety

- Restrictions must require explicit participant consent.
- Participants must retain a safe and accessible way to end restrictions.
- Controllers must not gain hidden or unauthorized access to participant devices.
- Preserve emergency exit and recovery mechanisms.
- Never claim that a restriction is enforced unless the underlying Android implementation actually supports it.
- Keep demonstration-only capabilities visibly separate from real enforcement.
- Keep UI state, Android enforcement services, and backend state consistent.
- Never silently discard selected rules when the backend supports fewer restrictions than the interface.
- Do not introduce new surveillance, VPN, or Accessibility functionality without an explicit task.

## 8. Performance

When developing or migrating the Android UI:

- Avoid blocking operations on the main thread.
- Minimize unnecessary recomposition and rendering.
- Avoid redundant network requests and repeated resource loading.
- Preserve navigation and screen state when appropriate.
- Avoid expensive animations and visual effects.
- Diagnose actual performance bottlenecks before optimizing.
- Prefer responsive transitions over decorative animation.
- Do not perform extensive profiling unless requested.

For Compose specifically:

- Follow recommended state-management practices.
- Use stable state and appropriate lifecycle-aware collection.
- Avoid unnecessary recompositions.
- Keep UI components small and reusable.
- Use lazy layouts for large lists where appropriate.
- Avoid introducing architecture layers without a clear purpose.

## 9. Workflow and Token Efficiency

The project owner builds APKs and performs most device testing manually.

Follow these rules:

- Inspect only files relevant to the current task.
- Reuse existing documentation and established project decisions.
- Avoid repeated repository-wide audits.
- Prefer the smallest viable change that fully solves the requested problem.
- Run minimal, targeted checks unless additional testing is explicitly requested.
- Do not perform lengthy automated test suites without approval.
- Do not build APKs unless requested.
- Do not modify Windows components, backend services, or infrastructure without an explicit task.
- Do not create commits, push branches, or open pull requests without explicit approval.
- Keep final reports concise and actionable.

### Existing Android Build

The current Java-based Android application uses:

`android/Build-Local.ps1`

The project owner can build the existing application using:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "C:\chatgpt\Conmi\android\Build-Local.ps1"
```

The Kotlin + Jetpack Compose migration will require an Android Gradle-based build system.

Do not remove or break the existing working build process before a verified replacement is available.

## 10. Reporting Format

After completing a task, provide a concise report covering:

1. What changed.
2. Which files were modified.
3. What remains incomplete or unsupported.
4. What should be verified manually on an Android device.

Clearly distinguish between:

- Implemented and working functionality.
- UI-only or demonstration behavior.
- Unsupported features.
- Features that have not yet been tested on a real device.

**Primary principle: reliable architecture and working functionality first, visual polish second.**

## 11. Communication

- Respond to the project owner in Russian unless another language is explicitly requested.
- Keep technical identifiers, code, and filenames in English.