
# Building your own itch.io app launcher

butler provides a daemon mode called `butlerd` that exposes everything butler
can do as a JSON-RPC 2.0 service. If you're building your own itch.io game
launcher or any client app that needs to log users in, browse their library,
install games, and run them, talking to butlerd is the supported way to do it.

This page walks through the lifecycle of a launcher end-to-end. It is
language-agnostic: butlerd is just a TCP server speaking JSON, so you can
integrate from any language that can open a socket. Where examples are useful
they're shown as raw JSON-RPC messages.

> The full reference for every method, parameter, result, and notification
> butlerd exposes lives at <https://itchio.github.io/butler/butlerd/>. Keep that
> open while you read this page. This guide explains the *flow*; the spec
> documents the *shape* of every call.

If you're writing a launcher in JavaScript or TypeScript, there is an
official client library on npm called [`@itchio/butlerd`][butlerd-npm] that
handles process supervision, the handshake, and request/notification routing
for you. Everything below applies whether or not you use it.

[butlerd-npm]: https://www.npmjs.com/package/@itchio/butlerd

## What you're working with

There are two pieces:

  * **butler** is the binary. The same binary that uploads builds, runs
    `butler push`, generates patches, and so on.
  * **butlerd** is what you get when you run that binary as `butler daemon …`.
    It's a long-lived process that listens on a local TCP port and accepts
    JSON-RPC 2.0 requests. Every install, fetch, login, and launch goes through
    this daemon. Your launcher never invokes `butler` subcommands directly.

butlerd also keeps its own SQLite database. That database is where saved
logins, the list of installed games (called *caves*), install locations, and
cached metadata live. **The same `--dbpath` reused across runs is what gives
your users persistent profiles and a working library.**

## 1. Provide a butler binary with your launcher

You need a butler binary on disk before you can do anything. There are three
reasonable approaches:

  * **Bundle a pinned butler binary** with your launcher's installer. Simple,
    but you are responsible for updating it. **Updating is critical to ensure
    that your butler binary is compatible with the current live version of the
    itch.io API.**
  * **Download butler at runtime** from the [broth](https://broth.itch.zone/) distribution channel, the
    same one [the itch.io app][itch-app] uses to keep its bundled butler up to
    date. The latest version string for a platform lives at
    `https://broth.itch.zone/butler/<goos>-<goarch>/LATEST`, and the matching
    archive at
    `https://broth.itch.zone/butler/<goos>-<goarch>/<version>/archive/default`.
    The platform slug uses Go's OS/arch naming, so `linux-amd64`,
    `windows-amd64`, `darwin-arm64`, and so on.
  * **Ask the user to install butler themselves** and let them point your
    launcher at the path. Suitable for power-users or developers who already
    have butler installed.

[itch-app]: https://itch.io/app

## 2. Spawn butlerd

Start the daemon as a subprocess of your launcher:

```
butler daemon --json --transport tcp --keep-alive \
    --dbpath /path/to/your-launcher/butler.db \
    --address https://itch.io \
    --user-agent "your-launcher/1.2.3" \
    --destiny-pid <your-launcher-pid>
```

The flags worth knowing:

  * `--json` is **required**. Without it the daemon prints a friendly error and
    exits; the daemon doesn't have a human-friendly mode.
  * `--transport tcp` listens on a random local port. (`stdio` is also
    available if you'd rather pipe over the subprocess's stdin/stdout; use it
    when you can't open extra sockets.)
  * `--keep-alive` lets the same daemon accept multiple TCP connections during
    its lifetime instead of exiting after the first one disconnects. You almost
    always want this.
  * `--dbpath` points at the SQLite file butlerd uses to store *everything*
    persistent. Pick a stable per-user location and reuse it forever. Back it
    up if your launcher cares about losing the install library.
  * `--address` is the itch.io site to talk to. Use `https://itch.io` in
    production.
  * `--user-agent` is included on every HTTP request butler makes to itch.io.
    Set it to your launcher's name + version so traffic is attributable.
  * `--destiny-pid` ties the daemon's lifetime to a process ID. When the
    process with that PID exits, butlerd shuts itself down. Pass your
    launcher's own PID and you'll never leak orphan daemons.
  * `--log` (optional) writes every JSON-RPC request to stderr. Very useful
    while developing your client.
  * `--low-power` (optional) favors a small CPU and memory footprint over
    speed. Pass it on battery-powered devices such as handhelds, where butler
    shares a few small cores with your interface and the running game.

As soon as butlerd starts up it will print **one line of JSON to stdout** that
tells you where to connect and what secret to use:

```json
{"type":"butlerd/listen-notification","secret":"…uuid-quad…","tcp":{"address":"127.0.0.1:54321"}}
```

Capture that line, parse it, and you're ready to connect. Your launcher should
read butlerd's stdout until it sees a `butlerd/listen-notification` object.
Other status objects may appear before it.

## 3. Connect, authenticate, and call methods

The wire protocol is **JSON-RPC 2.0 over a raw TCP socket**, with each message
**terminated by a single `\n` (newline)**. There are no Content-Length headers
and no HTTP framing, just a stream of JSON objects, one per line, in both
directions.

That means a connected client looks roughly like:

  1. Open TCP socket to the address from the listen-notification.
  2. Write a JSON-RPC request followed by `\n`.
  3. Read newline-terminated JSON objects from the socket and dispatch them by
     `id` (responses to your requests) or by `method` (notifications and
     server-initiated requests).

### The handshake

The very first request you send on a new connection **must** be
`Meta.Authenticate`, with the secret from the listen-notification:

```json
{"jsonrpc":"2.0","id":1,"method":"Meta.Authenticate","params":{"secret":"…uuid-quad…"}}
```

The daemon replies with `{"result":{"ok":true}}` and from that point on the
connection is good for any other call. No subsequent request needs to repeat
the secret.

The secret is regenerated every time butlerd starts. If your daemon restarts,
re-read the listen-notification and re-authenticate.

### Requests, responses, and notifications

Once authenticated, you make calls the normal JSON-RPC way: send a request
with an `id`, get a response with the same `id` back. Notifications (no `id`)
flow from butlerd to you to report progress on long-running operations.

A few methods butlerd offers also go *the other way*: while you're in the
middle of a call (a "conversation"), butlerd may send **a request to you** and
expect a response. This is how interactive prompts work: an upload picker
when a game has more than one compatible build, a manifest action the user
needs to pick, a license to accept. Your client must be willing to receive a
request from the server in the middle of its own outstanding call and send
back a response.

Your client needs three things:

  1. A way to send a request and `await` its matching response by `id`.
  2. A dispatcher for incoming notifications, keyed by method name.
  3. A dispatcher for incoming server-to-client requests, also keyed by method
     name, that produces a response object.

The official TypeScript client wraps these in a `Conversation` object you can
attach `onNotification` and `onRequest` handlers to before making a call. If
you're writing your own client in another language, model it the same way.

### The message catalog

Every method, every params type, every result type, and every notification is
listed in the [butlerd specification][spec]. Method names are namespaced:
`Meta.*`, `Profile.*`, `Fetch.*`, `Install.*`, `Launch`, `CheckUpdate`,
`Uninstall.*`, `Downloads.*`, `System.*`, and so on. Whenever this guide
mentions a method like `Profile.LoginWithOAuthCode`, look it up there for the
exact field names.

[spec]: https://itchio.github.io/butler/butlerd/

## 4. Log the user in

butlerd handles credential storage on your behalf. Your launcher never has to
persist tokens. You just remember the **profile ID** (an integer; the user's
itch.io user ID) and ask butlerd to use it on subsequent runs.

The supported login flow for a public launcher is **OAuth 2.0 with PKCE**.

### Register an OAuth application

Register an OAuth application for your launcher through your itch.io account
settings:

  * <https://itch.io/user/settings/oauth-apps>

You'll receive a client ID. You'll also need to choose a **redirect URI** that
your launcher controls. The standard pattern for a desktop launcher is to
register a custom URL scheme with the operating system, something like
`my-launcher://oauth-callback`, so that when itch.io redirects the user's
browser to that URL, the OS hands the URL back to your running launcher
process.

Each platform has its own way of registering custom URL schemes; that's a
detail of your launcher framework, not of butlerd.

### The OAuth + PKCE flow

The flow has four steps:

**1. Generate PKCE values.** A random code verifier (32 bytes is fine), and a
code challenge that is the base64url-encoded SHA-256 hash of the verifier.
Generate a random `state` value too, for CSRF protection.

**2. Open the user's browser** to itch.io's authorize endpoint:

```
https://itch.io/user/oauth?
  client_id=<your-client-id>
  &scope=itch
  &redirect_uri=<your-redirect-uri>
  &response_type=code
  &state=<random-state>
  &code_challenge=<code-challenge>
  &code_challenge_method=S256
```

The user signs into itch.io (if they aren't already) and approves your app.
itch.io then redirects them to your redirect URI with `?code=…&state=…`
appended.

**3. Receive the callback** in your launcher (via your custom URL scheme
handler). Verify the returned `state` matches the one you generated. Drop the
flow with an error if it doesn't.

**4. Exchange the code via butlerd.** Send a `Profile.LoginWithOAuthCode`
request with the code, the original code verifier, your redirect URI, and your
client ID. The daemon performs the token exchange and stores the resulting
credentials.

```json
{"jsonrpc":"2.0","id":42,"method":"Profile.LoginWithOAuthCode","params":{
  "code":"…","codeVerifier":"…","redirectUri":"my-launcher://oauth-callback","clientId":"…"
}}
```

The result contains a `profile` object. Save `profile.id` somewhere your
launcher will see on next startup. That's all you need to log them back in
later.

### API key login (alternative)

For headless tools, CI pipelines, or development utilities where opening a
browser doesn't make sense, butlerd also supports `Profile.LoginWithAPIKey`.
The user generates an API key from their itch.io
[API keys settings](https://itch.io/user/settings/api-keys) and pastes it into
your tool, which forwards it to butlerd. The whole exchange is
non-interactive: no browser, no prompts.

Use it for power-user or CLI tools. Consumer-facing launchers should stick
to OAuth.

## 5. Saved profiles and auto-login

After any successful login, butlerd has the credentials stashed in its
SQLite database keyed by profile ID. On every subsequent launcher startup:

  1. Call `Profile.List`. This returns the array of remembered profiles, each
     with `id`, the timestamp of `lastConnected`, and a snapshot of the
     `user` (username, display name, avatar URL).
  2. Pick one (or let the user pick if there are several) and call
     `Profile.UseSavedLogin` with its `profileId`. The daemon validates the
     stored credentials against itch.io and returns the freshened `profile`.

Two notes:

  * **Time-box the call.** `Profile.UseSavedLogin` makes a network round-trip.
    The official itch.io app gives it a five-second budget so the launcher
    still opens promptly when the user is offline; on timeout, it falls
    through to a "you can keep using cached data" mode and lets the user
    retry.
  * **Logging out** is `Profile.Forget` with the profile ID. The credentials
    are wiped from the database and the profile no longer appears in
    `Profile.List`.

If you need somewhere to stash per-profile launcher state (last opened
collection, UI preferences, etc.), butlerd exposes
`Profile.Data.Put` / `Profile.Data.Get` as a string key/value store scoped to
each profile.

## 6. Fetch the user's library

Once a profile is active, the `Fetch.*` family of methods gets you everything
you need to build a library UI.

A pattern shared by every `Fetch.*` call: by default it returns whatever's in
butler's local cache *immediately*, with `stale: true` set on the response if
the data hasn't been refreshed from itch.io recently. To force a network round
trip, pass `fresh: true` in the params. The recommended UI pattern is to call
once with `fresh: false` to paint UI from the cache, then call again with
`fresh: true` to refresh, or use the cached results if `stale` is false.

The methods you'll reach for most:

  * `Fetch.ProfileOwnedKeys`: every download key the user owns. Each key
    carries the associated game.
  * `Fetch.ProfileCollections` and `Fetch.CollectionGames`: the user's
    collections and what's in them.
  * `Fetch.ProfileGames`: games the user has authored (relevant for
    creator-facing launchers).
  * `Fetch.Game`: fetch a single game by ID, e.g. for a detail page.
  * `Fetch.Caves` and `Fetch.Cave`: the user's *installed* games. (See below.)
  * `Fetch.Commons`: flat ID-only summaries of every key, every cave, and
    every install location. Cheap; use it for "do I own this? is it
    installed?" lookups in bulk UI.
  * `Fetch.Search.Games`: search.

### Caves: the installed-game record

butlerd represents every install with a **cave**. A cave has a UUID (`caveId`),
the game and upload it was installed from, optional build metadata if it's a
wharf-channel install, install location and folder, size on disk, last-played
timestamp, total seconds run, and so on. One game can have multiple caves
(rare, but supported). Most launcher UIs end up doing a
`Fetch.Caves` filtered by `gameId` to badge games with their installed state.

## 7. Install a game

Installs go in three steps: **queue**, **plan**, **perform**.

**Queue** (`Install.Queue`) tells butlerd *what* you want to install. You pass
the chosen `game`, the chosen `upload` (and optionally `build` for wharf
channels), an `installLocationId`, and a `reason` (`install`, `update`,
`reinstall`, or `version-switch`). butlerd allocates a task UUID for it and
returns the staging folder it'll work in. Pass `queueDownload: true` to have
butlerd manage the actual download.

**Plan** (`Install.PlanUpload`, optional but recommended) computes how much
disk space is needed and detects the installer type. Use the result to show a
"this will take 1.2 GB" confirmation step before committing.

**Perform** (`Install.Perform`) is the long-running call that downloads and
installs. Pass it the task ID from the queue step. While the call is in
flight, butlerd will stream you notifications:

  * `Progress`: periodic `{progress, eta, bps}` updates.
  * `TaskStarted`: fired at the start of each sub-task (download, install,
    update, heal). Includes total size.
  * `TaskSucceeded`: fired when each sub-task finishes successfully.

You **subscribe to those notifications by registering handlers on the
conversation before issuing the `Install.Perform` request**. They arrive on
the same connection while the call is outstanding.

### Picking an upload

If the user only knows they want to install "this game", you'll need to look
up which uploads (downloadable files) are available for it. `Fetch.GameUploads`
with `compatible: true` returns only uploads that match the user's current OS
and architecture, which is normally what you want. Show the user a picker if
there's more than one.

### Cancelling

If the user changes their mind mid-install, `Install.Cancel` with the task ID
aborts cleanly.

### Install locations and on-disk layout

A launcher needs at least one install location: a directory butlerd is allowed
to install games into. Locations are managed via
`Install.Locations.List`, `Install.Locations.Add`, `Install.Locations.Remove`,
and `Install.Locations.GetByID`. butlerd has no built-in default; on first
run, prompt the user for a path (or pick a sensible per-user one yourself,
like `<userData>/games`), call `Install.Locations.Add` with it, and remember
the returned ID.

Within an install location, the on-disk layout looks like this:

```
/path/to/install-location/
  overland/                  # one folder per cave, named from the game's URL slug
    .itch/
      receipt.json.gz        # what's installed here, written by butler
    Overland.exe
    data/
    ...
  game-12345/                # fallback folder name when no slug can be derived
  overland 2/                # auto-incremented suffix on name collisions
  downloads/
    quick-fox-jumps/         # staging folder for an in-progress install
    happy-cat-runs/
```

butlerd derives the per-cave folder name from the game's itch.io URL slug:
`https://finji.itch.io/overland` becomes `overland`. If there's no parseable
slug it falls back to `game-<id>`. If the chosen name already exists on disk,
butlerd appends ` 2`, ` 3`, and so on until it finds a free name (up to 200
tries). The collision check looks at the **filesystem**, not the database, so
it works even if some other tool put a folder there.

Staging folders live under `downloads/` inside the install location, named
with a random three-word petname like `quick-fox-jumps`. Partial downloads,
patch checkpoints, and other temporary state go there. They're cleaned up
when an install succeeds, but a long-running launcher should periodically
call `CleanDownloads.Search` and `CleanDownloads.Apply` to reclaim space
from cancelled or failed jobs.

The cave-to-folder mapping lives **only in `butler.db`**. Each cave row stores
its install-location ID and folder name, plus all the associated metadata
(game, upload, build, last-played, seconds run, and so on). butler does drop
a `.itch/receipt.json.gz` inside each install folder describing what was
installed there, and `Install.Locations.Scan` will walk an install location
and rebuild caves from those receipts if your database is lost. Recovery is
possible but not free, so back up `--dbpath`.

### Multiple launchers and shared install locations

Each `butler.db` is independent. If two launchers each have their own
`--dbpath` but point at the **same** install-location path on disk, neither
one's database can see the other's caves.

That means:

  * **Folder collisions are avoided automatically.** When launcher A installs
    Overland into `/games/overland`, launcher B installing the same game
    finds that folder taken and goes to `/games/overland 2`, because butler's
    name picker checks the filesystem rather than its own database.
  * **Each launcher downloads its own copy.** Bytes aren't deduplicated; the
    same game installed through two launchers takes twice the disk.
  * **Each launcher's `Uninstall.Perform` only removes its own caves.**
    Folders the other launcher created stay put.
  * **Staging folders use random petnames**, so concurrent downloads from
    different launchers won't collide under `downloads/`.

If you want your launcher to **share** installed games with other
butlerd-based launchers (including the official itch.io app), the only
clean way is to share the same `--dbpath` *and* the same install location
paths. Running two daemons against one `--dbpath` simultaneously is **not**
supported: butlerd assumes single-tenant access and SQLite write contention
will produce errors. So sharing means cooperating on which launcher's
daemon is running at any given moment, which is rarely worth it. Most
third-party launchers should keep their own `--dbpath` and their own
install-location paths and accept that installs are private to the
launcher.

### Installing without a cave

`Install.Queue` accepts `noCave: true` plus an explicit `installFolder`
(absolute path). butler installs directly into that folder and writes
nothing to its database. No cave record is created, so the install is
invisible to `Fetch.Caves`, `Launch` can't run it, and `CheckUpdate` can't
update it. This mode is useful for one-shot extracts, portable bundles, or
launchers that just want to use butler as a download/unpack engine without
adopting its state model.

### Driving multiple downloads

If you'd rather queue up a set of games and let butlerd serialize the
downloads, open a long-lived `Downloads.Drive` conversation. butlerd will emit
`DownloadsDriveStarted` / `DownloadsDriveProgress` / `DownloadsDriveFinished`
notifications as the queue advances.

## 8. Launch a game

### Let Butler run the game

Call `Launch.GetTargets` with a `caveId` to build a picker. Each target includes
an action, a launch strategy and `compatibilityLayers` in preference order.
An empty list means the target runs directly. Save a layer's `name` as
`CaveSettings.compatibilityLayer` or pass `Launch.compatibilityLayer` for
one launch. Targets that run directly ignore the saved preference.
You can refresh the picker while a game is running.

Call `Launch` with the same `caveId`. To launch a specific choice, pass its
action name or relative path as `target`. Butler locks the installation and
resolves the targets again. If you omit `target`, Butler uses the cave's
saved choice when available, selects a sole remaining target, or asks the
client to choose.

For native games, supply a writable `prereqsDir` for prerequisite installers.
Butler reads the manifest and installs required components before starting
the game. Follow `PrereqsStarted` and `PrereqsTaskState` for progress.

Keep handling requests on the connection while `Launch` is pending.

  * `AcceptLicense` asks you to show the license and return the user's decision.
  * `PickManifestAction` asks you to present the actions in order and return
    the selected index. Return a negative index to cancel.
  * `ShellLaunch` asks you to open a file or folder with its default handler.
  * `URLLaunch` asks you to open a URL in the user's browser.
  * `HTMLLaunch` asks you to serve the game locally and open it in a browser.
    Reply when the game closes.

For native games, Butler sends `LaunchRunning` when the process starts.
With umu, Butler waits for hand-over to the game before
sending `LaunchRunning` and starting playtime. The PID still identifies
the process Butler started. During setup, `LaunchCompatibilityLayerSetup` carries
the layer name in `name` and a diagnostic line in `message`. Display the lines
as plain text until `LaunchRunning` arrives or `Launch` returns. Cancelling
the launch also stops setup.

Butler sends `LaunchExited` when the native process finishes, even if setup
failed before `LaunchRunning`. For HTML games, `LaunchRunning` and
`LaunchExited` surround the `HTMLLaunch` request and define the play interval.

### Run the game in your client

If your launcher manages the game process, call `Launch.Inspect` with a
`caveId` to list installed candidates and the files matching each manifest
action. Choose a payload your client can run.

Call `Launch.External` on a dedicated connection with the same `caveId`.
Set `target.relativePath` to the candidate's `path` or an action match's
`relativePath`. Include `target.flavor` when several formats share a path.
For a manifest action, also pass its original `name` and `path` as
`target.actionName` and `target.actionPath` to use its arguments and scope.
If your client supplies its own executable, you can omit `target`.

Butler locks the installation, asks for `AcceptLicense` if needed and
validates the selection. If the selection is missing or ambiguous, Butler
returns error 5001. Refresh the inventory and let the user choose again.

Handle two requests on the same connection.

1. `ExternalLaunch` supplies the install folder, arguments and environment.
   If you selected a target, it also includes the validated target and working
   directory. Keep scoped credentials private. Reply
   `{"started":true}` as soon as the process starts. If startup fails or
   the user cancels, reply `{"started":false}` to end the launch.
2. After a successful start, Butler sends `ExternalLaunch.Wait`. Save the
   exit status even if the game exits before this request arrives. Reply
   `{"crashed":false}` for a normal exit or deliberate quit, or
   `{"crashed":true}` for a confirmed crash.

Butler records playtime from the start acknowledgement through the wait
reply, then releases the lock. Your client owns process cleanup, including
when the connection closes unexpectedly.

### Launching without a daemon

The `butler` cli provides a `launch` subcommand that can be used to launch an
installed game for the life of the command without the need to manage a daemon
process.

This is beneficial for a thin shortcut binary, a CLI entry point, or any context
where the game has to run as a direct child of the process that was invoked,
because something up the process tree is tracking it.

It runs the same launch machinery in-process against an existing `butler.db`,
answers the interactive requests non-interactively, and stays alive until the
game exits:

    butler --json --dbpath /path/to/butler.db launch --game 123456 \
      --prereqs-dir /path/to/prereqs

**Finding what to launch.** Everything `butler launch` can start is a cave
in the database, so use your daemon to decide what to launch:

  * `Fetch.Caves` filtered by `gameId` lists a game's installs. Each cave
    carries its `id`, the `game`, and the `upload` it was installed from.
    Pass the cave's `id` as `--cave` to launch that exact install, or just
    pass `--game` and butler picks the game's most recently played one.
  * `Fetch.Commons` is the cheap bulk version: flat id-only records of
    every cave, enough to map the games in your UI to launchable caves.
  * `Launch.GetTargets` with a `caveId` returns what a launch would run:
    the resolved targets, each with a `strategy` field. Anything other
    than `native` won't run headlessly, so this is how you decide up front
    whether to spawn `butler launch` or route through your daemon flow.

The daemon doesn't need to be running during the launch itself. Gather the
ids while your launcher is open, store them (in a shortcut, a config file,
wherever), and spawn `butler launch` on its own later.

Flags:

  * `--game` picks the game's most recently used install; `--cave` names an
    exact cave instead.
  * `--target` picks a manifest action by name or path. Without it, the
    cave's saved launch target applies, then the first available target.
  * `--profile-id` attributes the play session to a specific profile.
    Without it, butler resolves one with access to the game.
  * `--prereqs-dir` is only needed for titles with prerequisites; a launch
    that turns out to need them fails without it.
  * `--accept-licenses` and `--continue-after-prereq-failure` answer the
    interactive requests a daemon client would show UI for. Without them, a
    launch that hits either case exits with code 3.
  * `--default-sandbox`, `--default-sandbox-type`,
    `--default-sandbox-no-network` and `--default-sandbox-allow-env` carry
    your launcher's global preferences. Per-cave settings stored in the
    database override them.

Only native executables can run this way. Anything that needs a client to
provide UI is out of scope: HTML5 games need a browser window (the daemon
flow hands them to your launcher through `HTMLLaunch`; the official app
embeds a browser for them), shell targets like soundtracks or books need
the OS shell to open a file, and url targets need a browser. Launching one
of these exits with code 3.

Exit codes:

  * 0: the game ran and exited.
  * 3: the launch needs a full client: an html/shell/url target, an
    unaccepted license, a failed prerequisite install, no profile in the
    database, or a schema version mismatch. A `launch/needs-app` JSON line
    on stdout carries the reason plus game and upload IDs. Route these
    launches through your daemon-connected launcher instead.
  * 4: the requested `--profile-id` no longer exists (logged out since it
    was recorded). A `launch/profile-not-found` line carries the ID. Retry
    without the flag to keep the launch headless.

Anything else nonzero is a regular failure. The JSON lines only appear with
`--json`.

**Running it as a subprocess.** Practical details for the spawning side:

  * Read stdout line by line and keep draining until the process exits.
    `log` lines are butler's log stream, worth mirroring into your own
    logs; `launch/needs-app` and `launch/profile-not-found` are the
    payloads behind exit codes 3 and 4.
  * Pass your environment through untouched. butler forwards it to the
    game, which is what makes overlays and other preloads work.
  * To stop the game, send butler SIGTERM or SIGINT. It terminates the
    game's process group, records the play session, and exits 0. A second
    signal means "exit immediately" and skips that cleanup.
  * On Unix, spawn butler in its own process group (`setpgid`). If it
    shares yours, a terminal Ctrl+C reaches it directly and your forwarded
    copy becomes its second signal.
  * On Windows, butler is a console binary: spawn with `CREATE_NO_WINDOW`
    if your launcher is a GUI process. To make a force-killed launcher
    take the game down with it, put butler in a kill-on-close job object;
    butler already does the same for the game.

`butler launch` never migrates the database and refuses to run when the
database's schema version doesn't match its own, so invoke the same butler
binary that maintains the database. It is safe alongside a running daemon:
launches coordinate through the install folder lock, and the command writes
nothing beyond play time records. SIGINT or SIGTERM stop the game's process
group, and the play session is still recorded on the way out. The
environment is passed through to the game, so overlay libraries preloaded
by whatever invoked butler reach it.

This command works against your own `butler.db`. To launch a game from the
official itch.io app's library, use `itch-setup --run-game <gameId>`
instead: it locates the app's butler, database, and preferences, and falls
back to opening the app itself when butler exits with code 3.

## 9. Updates and uninstalls

To check for updates, call `CheckUpdate`. Pass an array of cave IDs to scope
it to specific games, or omit them to check everything installed. The result
is an array of `GameUpdate` records, each carrying the cave ID, the new
upload(s) to choose from, and whether the update is "direct" (i.e. on the same
channel the cave was originally installed from).

To apply an update, queue it through the same `Install.Queue` →
`Install.Perform` flow you'd use for a fresh install: pass the existing
`caveId` and `reason: "update"`, and butlerd will use wharf patching when
both ends have build metadata. (Patches mean a 30 MB game update typically
transfers a few hundred kilobytes. You don't have to do anything special to
get it; butlerd picks the right strategy on its own.)

`SnoozeCave` lets a user dismiss updates for a specific game until something
newer than the currently-installed upload appears.

Uninstalling is a single call: `Uninstall.Perform` with a `caveId`. Files come
off disk; the cave record is deleted. There is no undo, so confirm in your
UI.

## A typical launcher lifecycle

A typical launcher session looks like this:

```
on startup:
  ensure butler binary present
  spawn butler daemon, parse listen-notification
  open TCP, send Meta.Authenticate
  Profile.List
    -> if a remembered profile: Profile.UseSavedLogin (timeout: ~5s)
    -> else: run OAuth+PKCE flow, then Profile.LoginWithOAuthCode

main window:
  Fetch.ProfileOwnedKeys (fresh:false; refetch with fresh:true)
  Fetch.Caves to badge installed games
  CheckUpdate in the background

on user clicks install:
  Fetch.GameUploads (compatible:true)
  Install.Queue -> Install.PlanUpload -> user confirms -> Install.Perform
  (subscribe to Progress / TaskStarted / TaskSucceeded notifications)

on user clicks play:
  Launch(caveId, prereqsDir)
  (subscribe to PrereqsStarted / PrereqsTaskState / LaunchCompatibilityLayerSetup / LaunchRunning / LaunchExited;
   answer PickManifestAction / AcceptLicense / ShellLaunch / URLLaunch / HTMLLaunch as needed)

on user clicks update:
  Install.Queue (reason:"update", caveId:…) -> Install.Perform

on user clicks uninstall:
  Uninstall.Perform(caveId)

on shutdown:
  close the TCP connection; --destiny-pid will reap the daemon
```

## Things to know going in

A handful of practical details that aren't obvious from the spec but will
bite you if you skip them:

  * **Notifications can arrive after the call resolves.** Don't tear down
    your conversation handlers the instant the response comes back; drain a
    bit further. The lifetime of notification handlers is tied to the
    surrounding call, not the response message.
  * **Errors come back with structured data.** A failed call's error object
    includes a `data.apiError` with `statusCode` and a `messages` array of
    human-readable strings. Show those messages directly in your UI;
    they're already user-facing.
  * **Be mindful of butler updates.** The itch.io API can change over time and
    you should ensure you are using a modern version of butler. Don't vendor a
    butler binary in your app with no intent to ever updated it.
  * **Share one daemon per database.** Start it with `--keep-alive` so
    your launcher can open separate connections for concurrent operations.
    Authenticate each connection with `Meta.Authenticate`.
  * **Cancellation is cooperative.** Long-running calls accept an `id` you
    generate; passing the same `id` to the matching `*.Cancel` method aborts
    the operation.

## Where to go from here

  * **The full butlerd specification**, with field-level documentation for
    every method, every type, and every notification:
    <https://itchio.github.io/butler/butlerd/>
  * **The TypeScript client library** for JavaScript/TypeScript launchers:
    <https://www.npmjs.com/package/@itchio/butlerd>
  * **The itch.io app** is the largest open-source consumer of butlerd and a
    useful reference for hard cases (download driver, launch UI, manifest
    handling): <https://github.com/itchio/itch>

## Appendix: a simple example in bash

To make the wire protocol concrete, here's a hands-on shell session that
spawns butlerd, authenticates, and calls `Version.Get`. Every step is
something you run yourself, so you can see exactly what goes over the
wire. You only need `butler` and `nc` (netcat).

**1. Start butlerd in the background**, with its JSON output going to a log
file you can read:

```bash
butler daemon --json --transport tcp --keep-alive \
    --dbpath ./butler-demo.db --address https://itch.io \
    --user-agent "butlerd-demo/0.1" > butlerd.log &
```

bash prints the background job's PID, e.g. `[1] 23847`. Note that number;
you'll use it to kill the daemon at the end.

**2. Read the listen notification** out of the log file:

```bash
cat butlerd.log
```

In the long you will see the listen notification with the secret and the TCP address:

```json
{"type":"butlerd/listen-notification","secret":"abc-def-…","tcp":{"address":"127.0.0.1:54321"}}
```

**3. Open a TCP connection with netcat:**

Use the address from the listen notification to connect to butlerd:

```bash
nc 127.0.0.1 54321
```

netcat now sits there waiting for input. Paste the authenticate request
on a single line, substituting the secret you copied:

```json
{"jsonrpc":"2.0","id":1,"method":"Meta.Authenticate","params":{"secret":"abc-def-…"}}
```

butlerd replies on the next line:

```json
{"jsonrpc":"2.0","id":1,"result":{"ok":true}}
```

Now send a real call:

```json
{"jsonrpc":"2.0","id":2,"method":"Version.Get","params":{}}
```

```json
{"jsonrpc":"2.0","id":2,"result":{"version":"15.21.0","versionString":"…"}}
```

Press Ctrl-C to close the netcat session.

**4. Kill the daemon** using the PID from step 1:

```bash
kill 23847
```

A few things to notice:

  * Every JSON-RPC message is one line of JSON terminated by a newline.
    No headers, no other framing.
  * `Meta.Authenticate` must be the **first** request on the connection.
    If you start with `Version.Get`, the daemon rejects it.
  * Anything more involved than this (long-running calls that emit
    notifications, interactive flows where butlerd sends requests back to
    you mid-call) needs a client that dispatches messages by id and
    method. netcat is fine for poking at the protocol by hand; for a real
    launcher you'll want a socket library in your language of choice.
