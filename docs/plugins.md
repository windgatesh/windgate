# Plugins

A plugin adds themes, commands or behaviour to Windgate. Install them from the **Marketplace** in the sidebar (`Alt+7`), or from a file.

- [What works today](#what-works-today)
- [A theme](#a-theme)
- [A plugin with code](#a-plugin-with-code)
- [plugin.json](#pluginjson)
- [Permissions](#permissions)
- [Functions](#functions)
- [Limits](#limits)
- [Publish](#publish)

## What works today

| You have | How to use it |
|---|---|
| A Windgate plugin (`.zip`) | Settings › Plugins › From a file |
| A VS Code color theme (`.vsix`, or its `.json`) | Settings › Plugins › From a file. Colors only: the extension's code is never run |
| A Windows Terminal or Warp color scheme | Settings › Terminal |

VS Code extensions that aren't themes don't work, and neither do plugins for Warp, Tabby or other terminals.

## A theme

A theme needs two files:

```
my-theme/
├── plugin.json
└── themes/
    └── dusk.json
```

```json
{
  "id": "my-theme",
  "name": "Dusk",
  "version": "1.0.0",
  "api": 1,
  "description": "A warm dark theme.",
  "author": "Your name",
  "license": "MIT",
  "themes": ["themes/dusk.json"]
}
```

```json
{
  "name": "Dusk",
  "type": "dark",
  "colors": {
    "window": "#1a1416",
    "content": "#140f11",
    "text": "#eadfe0",
    "accent": "#e59a6f"
  },
  "terminal": {
    "red": "#e0696b",
    "green": "#8fbf7f"
  }
}
```

`window`, `content` and `text` are required. You can also set `muted`, `faint`, `accent`, `success`, `warning` and `danger`. `terminal` takes the 16 usual names: `black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white` and the same with `bright`, such as `brightRed`. What you leave out is chosen for you.

A theme file can also be a VS Code one. `schemes` works like `themes`, for Windows Terminal and Warp color schemes that only change the terminal.

## A plugin with code

Code is written in Lua 5.1. This one adds a command to Search Everywhere and to the terminal's menu:

```json
{
  "id": "uptime",
  "name": "Uptime",
  "version": "1.0.0",
  "api": 1,
  "description": "Says how long a server has been running.",
  "author": "Your name",
  "license": "MIT",
  "main": "main.lua",
  "permissions": ["run", "sessions"]
}
```

```lua
windgate.command{
  title = "Server uptime",
  menu = true,
  run = function(session)
    if not session or session.kind ~= "ssh" then
      windgate.notify("Open a server first")
      return
    end

    local result, problem = session:run("uptime -p")
    if not result then
      windgate.notify("Couldn't ask", problem, "error")
      return
    end

    windgate.notify(session.title, result.output)
  end,
}
```

To try it, copy the folder into the plugins folder (**Settings › Plugins › Plugins folder**), press **Reload** and turn it on. The folder must be called like the `id`. `print` writes to `plugin-data/<id>/log.txt`, next to the plugins folder, and errors go there too.

If a plugin gets in the way, start Windgate with the variable `WINDGATE_NO_PLUGINS=1`. Themes load, code doesn't.

## plugin.json

| Field | |
|---|---|
| `id` | Lowercase letters, numbers and hyphens, 3 to 60. It never changes |
| `name` | Up to 40 characters |
| `version` | Like `1.2.0`. Raise it to publish an update |
| `api` | `1` |
| `description` | Up to 200 characters |
| `author` | Up to 60 characters |
| `homepage`, `license` | Optional |
| `themes`, `schemes` | Paths of the files |
| `main` | The Lua file to run |
| `permissions` | What the code can use |
| `network` | The sites it talks to, such as `["api.example.com"]`. Needed with `network` |

## Permissions

Whoever installs the plugin sees these and accepts them. An update that asks for more waits until they are accepted again.

| Permission | Allows |
|---|---|
| `run` | Run commands on connected servers |
| `terminal.write` | Type in the terminals |
| `terminal.read` | Read what terminals print, and the selected text |
| `hosts` | See saved hosts and connect to them |
| `sessions` | See the title, address and user of open sessions |
| `network` | Exchange data with the sites in `network`, over HTTPS |
| `clipboard` | Put text in the clipboard |

Passwords, keys and passphrases are never available, with any permission. While Windgate is locked, plugins receive nothing and can't act. A plugin can't open files or programs on your computer.

`run` and `terminal.write` are powerful: a plugin with them can do on a server whatever you can. Install those only from people you trust.

## Functions

Functions that can fail return `nil` and the reason.

### Always available

| | |
|---|---|
| `windgate.command{title, detail, shortcut, menu, run}` | Adds a command. `shortcut` is like `"Ctrl+Alt+U"`. `menu = true` adds it to the terminal's menu. `run` receives the active session, or `nil`, and the selected text if the plugin has `terminal.read` |
| `windgate.on(event, function)` | `"connect"` and `"disconnect"` receive the session. `"output"` receives the session and a line, and needs `terminal.read` |
| `windgate.every(seconds, function)` | Repeats. Returns a function that stops it |
| `windgate.after(seconds, function)` | Runs once. Returns a function that cancels it |
| `windgate.notify(title, message, kind)` | Shows a notice. `kind` is `"info"`, `"success"` or `"error"` |
| `windgate.status(text)` | Text in the status bar of SSH sessions. `nil` removes it |
| `windgate.highlight(pattern, color)` | Colors matching text in the terminal, ignoring case. The pattern is a [Go regular expression](https://pkg.go.dev/regexp/syntax) and the color `red`, `yellow`, `green`, `blue`, `magenta` or `cyan` |
| `windgate.theme()` | The current theme |
| `windgate.set_theme(name)` | Changes it. A plugin's theme is called `plugin-id/theme-name` |
| `windgate.storage.get(key)`, `.set(key, value)` | Keeps data between starts |
| `windgate.json.encode(value)`, `.decode(text)` | |
| `windgate.version`, `.api`, `.plugin` | The version of Windgate, the API and the plugin's id |

### With a permission

| | |
|---|---|
| `windgate.sessions()` | `sessions`. The open sessions |
| `windgate.hosts()` | `hosts`. Each one with `id`, `label`, `address`, `user`, `port`, `folder` and `tags` |
| `windgate.connect(host_id)` | `hosts`. Opens a tab |
| `windgate.copy(text)` | `clipboard` |
| `windgate.fetch(url, {method, headers, body})` | `network`. Returns `{status, body}` |
| `session:run(command)` | `run`. Runs it apart from the terminal, on SSH only. Returns `{code, output, errors}` |
| `session:send(text)` | `terminal.write`. Types it. End with `"\n"` to run it |

A session has `id`, `kind` (`"ssh"` or `"local"`), `state` and `active`. With the `sessions` permission it also has `title`, `address`, `user`, `port` and `host_id`.

`string`, `table`, `math`, `os.time`, `os.date`, `os.clock` and `require` of the plugin's own files also work. `io`, `debug`, `load` and coroutines don't.

## Limits

- Lua can work for 2 seconds at a time, and then it is stopped. Time spent in `session:run` and `windgate.fetch` doesn't count.
- `session:run` stops after 60 seconds and returns up to 64 KB.
- 50 commands, 50 highlights and 16 timers per plugin, and 1 MB of storage.
- Memory has no fixed limit.
- `output` arrives line by line, without colors, and not while a full-screen program such as vim is open.
- Plugins can't draw panels or forms, or add their own settings yet.

## Publish

The [marketplace guide](https://github.com/windgatesh/marketplace/blob/main/CONTRIBUTING.md) explains it, with a theme and a plugin ready to copy.

Put a `README.md` next to `plugin.json`: the marketplace asks for it, and Windgate shows it on the plugin's page. Headings, lists, tables, code, bold, italics and web links work. Images and HTML are left out.

To give that page your own background, add `banner.png` or `banner.jpg`, of up to 2 MB. It is cropped to fill the width and fades into the page, so keep what matters near the top: 1600 x 400 works well. Without one, Windgate draws its own.

To check or pack a plugin on your computer, from the source of Windgate:

```sh
go run ./cmd/pluginkit check path/to/my-plugin
go run ./cmd/pluginkit pack path/to/my-plugin my-plugin.zip
```

If a published plugin turns out to be harmful, it is withdrawn: Windgate turns it off where it was installed from the marketplace, says why, and doesn't let it be turned on again. It looks for withdrawn plugins when it starts and every 6 hours, only if you have something from the marketplace.
