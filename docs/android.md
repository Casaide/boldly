# Android apps as Boldly plugins

Any Android app can offer what it does to Boldly: the launcher, Boldly Terminal and every routine then use it as one more plugin. An app declares one service and one file. Boldly finds it when the app is installed and drops it when the app is removed. Every call goes to the app, so the app keeps what it holds. Ekho, for example, keeps the one Bluetooth link a Meshtastic radio allows, and Boldly asks Ekho for what the radio heard.

Nothing here needs a library on either side: the app needs Android's framework (API 28+), and Boldly reads the file as JSON.

## In the app

```xml
<service android:name=".BoldlyCapabilities" android:exported="true">
  <intent-filter><action android:name="casa.cassidy.boldly.CAPABILITIES" /></intent-filter>
  <meta-data android:name="casa.cassidy.boldly.capabilities" android:resource="@raw/boldly" />
</service>
```

`res/raw/boldly.json` says what it can do ([Ekho's](../examples/android/ekho.json), the whole plan: the file Ekho ships today has its seven public reads). The service extends [`Capabilities.java`](../examples/android/Capabilities.java), one file to copy, and answers `call(caller, verb, params, reply)`.

## The file

```json
{
  "boldly": 1,
  "manifest": { "name": "ekho", "version": "0.1.0", "summary": "...", "entities": {...}, "verbs": {...} },
  "glyphs": { "lora.heard": "radar" },
  "events": { "message.arrived": { "title": "When a message arrives", "read": "message.since" } }
}
```

- **manifest** is a plugin manifest, as every plugin prints for `manifest` (Subroutine's `#Manifest`: verbs named `<entity>.<verb>`, each with a `title`, a `tier` of `read` or `act`, `params`, and optionally `result`, `shape`, `items`, `confirm` and `role`). JSON has no types, so each param is a CUE constraint in a string, `"limit?": "int & >=1 & <=200 | *30"`, and a name ending in `?` is optional. `android.Parse` turns it into CUE and the catalog checks it like any other plugin.
- **role** says what approval a verb needs, beyond read or act:
  - none: the verb reads or does what anyone could see on the app's own screen, such as public channels or radio status.
  - `private`: it reads the person's own messages, contacts or anything else that isn't public. It is asked for separately, and is never granted by "always" on a first tap.
  - `send`: it reaches another person (a message, a call, a payment). It is asked every time, with what goes and to whom, and has no "always".
- **glyphs** are a word per verb for its icon (`radar`, `chat`, `send`). A launcher that doesn't know the word shows the app's own icon.
- **events** are things the app can say happened. The app only says *that* something happened: the event carries no data, and the watcher reads what's new through `read`, one of the app's read verbs taking an optional `after` (the last id seen). So a routine triggered by `message.arrived` sees only what its approvals let it read.

## The wire

Boldly binds the service (`bindService` with the action and the app's package) and talks to it with a `Messenger`. Every message carries a `Bundle` in `setData`, and Boldly's own `Messenger` as `replyTo`.

| `what` | From | Bundle | Means |
| --: | :-- | :-- | :-- |
| 1 `CALL` | Boldly | `id` int, `verb` string, `params` string (a JSON object) | Run one verb. |
| 2 `RESULT` | app | `id`, `result` string (JSON) | The verb's answer. |
| 3 `ERROR` | app | `id`, `code` string, `text` string | It failed. `code`: `away` (try later: the plugin is away, not gone), `denied` (the app refuses this verb to this caller), `unknown` (no such verb), `failed` (including an answer too long to carry). |
| 4 `WATCH` | Boldly | `event` string | Send `NEWS` when it happens, for as long as Boldly is bound. |
| 5 `UNWATCH` | Boldly | `event` | Stop. |
| 6 `NEWS` | app | `event` | It happened. Boldly calls the event's `read` verb. |

`id` is Boldly's own, unique per bind, and it pairs each answer with its call. An answer that doesn't come within 30 seconds is `away`, like a plugin that ran out of time. A caller the app doesn't trust gets no answer at all, not `denied`, so it too ends as `away` after 30 seconds: a Boldly signed with another key (a debug build) waits that long for every call. A message is one-way, and Android drops one past about 500 KB without a word, so answers are capped there: `Capabilities.java` turns one it can't send into `failed`, and a verb that could return more should take a `limit` and cut long fields.

In the engine an app's verbs are an in-process plugin (`plugin.Runner.Funcs`): `away` wraps `plugin.ErrUnavailable` and the rest are plain errors. Where Boldly runs the engine apart from the launcher (Terminal, a computer), the launcher lends these plugins through `remote`, so `boldly run ekho lora.heard` works in Terminal without Terminal binding anything itself.

## Finding apps

[`Apps.kt`](../examples/android/Apps.kt) is Boldly's side of all this, with the framework only: it finds the apps, reads their files and calls their verbs. Boldly lists services with the action (`queryIntentServices` with `GET_META_DATA`, and a `<queries>` entry for the action) and reads each file with `getResourcesForApplication`. It reads them again when the launcher hears that a package was added, changed or removed (LauncherApps callbacks). A file that doesn't parse is left out and said so in Problems, like any plugin with a bad manifest.

## Trust, both ways

**Boldly trusts no app's file.** A file is only a claim by that app: its titles and roles are what the app says. Each app's capabilities are off until the person turns them on in Boldly, which shows the app, its signing certificate and every verb with its tier and role. An update that adds verbs, or changes a verb's tier or role, or comes with another certificate, turns the new parts off again until the person sees them. Approvals then work as for any plugin: reads run on a tap, acts ask unless the person said "always", `private` is asked once per app, and `send` asks every time.

**The app trusts no caller by its name.** Any app can bind the service, so `Capabilities.java` checks who is calling on the binder's own thread, before anything they sent is read or queued for the main thread: it takes the caller's uid as Android gives it (`Binder.getCallingUid`, never anything in the message), the packages for that uid, and lets the call through only if one is signed with a certificate the app trusts (`hasSigningCertificate`, SHA-256). Anyone else's call is dropped there, so a stranger's message, however broken or many, can't end the app or hold up its answers; and nothing read from a message that does get through may throw out of the handler. `Apps.kt` does the same the other way: only the apps Boldly bound may answer it, each only for its own calls, since an app's file is only its claim too. Boldly and Boldly Terminal are signed with one key:

```
8D:D1:C4:93:7A:14:5C:10:27:07:EC:ED:36:A4:BA:9D:DB:44:1C:F8:22:F3:E3:A3:79:63:E8:71:C1:2C:AF:98
```

An app that wants to serve other callers too (another launcher, another agent) overrides `trusted()`, or asks its own person the first time it sees a new certificate. Either way it's the app's decision, on its own screen. A permission can't do this job: Boldly and the app are signed with different keys, so a `signature` permission would shut Boldly out, and a `normal` one lets any app in.

## When the app isn't running

Binding starts the app's process, but an app whose work lives in its own runtime (Ekho runs on Bare) may not have that runtime up in a process the system started for a bind. Such an app answers `away` until it's running, and Boldly shows the source as away with a button to open it. Ekho keeps itself running while its radio is connected, so this only happens when Ekho is closed.

## Why not AppFunctions

Android 16's AppFunctions (`android.app.appfunctions`, with `androidx.appfunctions` and KSP on the app side) does the same job, but the caller needs `EXECUTE_APP_FUNCTIONS`, which only privileged system apps may hold on Android 16. A launcher installed like any app can't call it. On BoldlyOS, where Boldly is a system app, Boldly could read AppFunctions too and offer those apps' functions as plugins, beside this.
