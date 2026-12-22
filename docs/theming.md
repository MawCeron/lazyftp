# Theming

A theme is a TOML file that sets lazyftp's colors. You can write your own, with no code involved.

## Choose a theme

Two themes are built in: `catppuccin-mocha` and `catppuccin-latte`. Pick one in `config.toml`, without the extension, and restart lazyftp:

```toml
theme = "catppuccin-mocha"
```

A file in your themes directory with the same name replaces the built-in one. With no `theme` set, lazyftp uses its default colors.

## Write a theme

1. Create the `themes` folder inside your config directory if it does not exist: `~/.config/lazyftp/themes/` on Linux. See [Configuration](configuration.md) for the other systems.
2. Copy [`themes/default.toml`](themes/default.toml) there under a new name, such as `mytheme.toml`.
3. Edit the colors you want to change.
4. Set `theme = "mytheme"` in `config.toml` and restart lazyftp.

[`themes/borland.toml`](themes/borland.toml) is a complete example.

## The file format

A theme has a `[dark]` table and a `[light]` table. lazyftp uses one or the other according to your terminal's background, and a theme may define only one of them. Each table names any of the 13 tokens as `#RGB` or `#RRGGBB`. A token you leave out keeps its built-in color.

| Token | What it colors |
|-------|----------------|
| `primary` | Default text |
| `emphasis` | Footer key hints, the "connected" detail |
| `muted` | Secondary text: dates, paths, placeholders |
| `border` | Inactive borders and separators |
| `accent` | Focus, cursor, active border |
| `success` | Success messages |
| `error` | Errors |
| `directory` | Folder names |
| `marked` | Marked files |
| `bar_bg` | Status line and footer background |
| `diff_only` | `--highlight-diff`: present on one side only |
| `size_differs` | `--highlight-diff`: same name, different size |
| `background` | See below |

`background` is not a color lazyftp draws with. It asks the terminal for that background while lazyftp runs, for themes that need one, such as Borland's blue. When a palette sets it, lazyftp stops asking the terminal whether it is light or dark, because the theme has already chosen. If both palettes set it, the terminal is asked once to pick between them. Terminals that ignore the request keep their own background.

## When a theme does not load

A theme that is missing, or has a bad color or a misspelled key, is explained on the console before anything else. lazyftp then waits three seconds and starts with the default colors. The Log keeps the line too.

`NO_COLOR` wins over any theme, background included.
