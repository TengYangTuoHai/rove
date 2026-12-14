# Omarchy and Hyprland

On Linux, Rove uses the desktop's `SUPER` (Command on this Mac-style
configuration) chords for its own spaces, tabs and panes. Hyprland binds those
chords before a window sees them, so add the pass-through below to
`~/.config/hypr/bindings.lua`. When Rove is focused, the key is delivered to
Rove and the desktop action is skipped. Everywhere else the Omarchy binding
behaves exactly as before.

The pass-through is non-consuming: the focused app still gets the `SUPER`
chord as well. Linux apps normally ignore it, and it lets Rove receive the
same chord its settings show instead of a second Alt/Ctrl scheme.

```lua
-- ── Rove ─────────────────────────────────────────────────────────────────────
-- Rove's spaces, tabs and panes use the desktop's SUPER chords. While Rove is
-- focused, skip the Omarchy action and let the non-consuming bind deliver the
-- key to the app. Other windows keep their normal behavior.
local function rove_focused()
  local window = hl.get_active_window()
  return window ~= nil and ((window.class or ""):lower():find("rove", 1, true) ~= nil)
end

local function rove_browser_focused()
  local window = hl.get_active_window()
  if not window then
    return false
  end

  for _, tag in ipairs(window.tags or {}) do
    local name = tag:gsub("%*$", "")
    if name == "chromium-based-browser" or name == "firefox-based-browser" then
      return true
    end
  end

  return false
end

local function rove_inject(mods, key)
  return function()
    hl.dispatch(hl.dsp.send_key_state({ mods = mods, key = key, state = "down" }))
    hl.timer(function()
      hl.dispatch(hl.dsp.send_key_state({ mods = mods, key = key, state = "up" }))
    end, { timeout = 50, type = "oneshot" })
  end
end

local rove = { non_consuming = true }

o.rebind("SUPER + Q", "Quit application", function()
  if rove_focused() then return end
  hl.exec_cmd((os.getenv("HOME") or "") .. "/.local/bin/omarchy-quit-app")
end, rove)

o.rebind("SUPER + T", "New tab or toggle floating", function()
  if rove_focused() then return end
  if rove_browser_focused() then
    rove_inject("CTRL", "T")()
  else
    hl.dispatch(hl.dsp.window.float({ action = "toggle" }))
  end
end, rove)

o.rebind("SUPER + W", "Close window or tab", function()
  if rove_focused() then return end
  if rove_browser_focused() then
    rove_inject("CTRL", "W")()
  else
    hl.dispatch(hl.dsp.window.close())
  end
end, rove)

o.rebind("SUPER + SHIFT + W", "Omawrite", function()
  if rove_focused() then return end
  hl.exec_cmd(o.launch("omawrite"))
end, rove)

o.rebind("SUPER + SHIFT + RETURN", "Browser", function()
  if rove_focused() then return end
  hl.exec_cmd("omarchy-launch-browser")
end, rove)

for workspace = 1, 10 do
  local key = "SUPER + code:" .. tostring(workspace + 9)
  o.rebind(key, "Switch to workspace " .. workspace, function()
    if rove_focused() then return end
    hl.dispatch(o.workspaces.focus(workspace))
  end, rove)
end

o.rebind("SUPER + TAB", "Next window", function()
  if rove_focused() then return end
  hl.dispatch(hl.dsp.window.cycle_next())
end, rove)

o.rebind("SUPER + SHIFT + TAB", "Previous window", function()
  if rove_focused() then return end
  hl.dispatch(hl.dsp.window.cycle_next({ next = false }))
end, rove)

for key, direction in pairs({ LEFT = "l", RIGHT = "r", UP = "u", DOWN = "d" }) do
  o.rebind("SUPER + " .. key, "Focus window", function()
    if rove_focused() then return end
    hl.dispatch(hl.dsp.focus({ direction = direction }))
  end, rove)
  o.rebind("SUPER + SHIFT + " .. key, "Swap window", function()
    if rove_focused() then return end
    hl.dispatch(hl.dsp.window.swap({ direction = direction }))
  end, rove)
end

o.rebind("SUPER + comma", "Dismiss, invoke, or focus last notification", function()
  if rove_focused() then return end
  hl.dispatch(hl.dsp.global("omarchy:ipc.notifications.act"))
end, rove)

o.rebind("SUPER + SHIFT + P", "Google Photos", function()
  if rove_focused() then return end
  hl.exec_cmd(o.launch_webapp_sole("Google Photos", "https://photos.google.com/"))
end, rove)

o.rebind("SUPER + K", "Keybindings", function()
  if rove_focused() then return end
  hl.dispatch(hl.dsp.global("omarchy:menu.learn.keybindings"))
end, rove)

o.rebind("SUPER + SHIFT + D", "Docker", function()
  if rove_focused() then return end
  hl.exec_cmd("omarchy-launch-tui omarchy-launch-docker-tui")
end, rove)

o.rebind("SUPER + ALT + BRACKETLEFT", "Make webcam overlay smaller", function()
  if rove_focused() then return end
  hl.exec_cmd("omarchy-capture-webcam-resize smaller")
end, rove)

o.rebind("SUPER + ALT + BRACKETRIGHT", "Make webcam overlay larger", function()
  if rove_focused() then return end
  hl.exec_cmd("omarchy-capture-webcam-resize larger")
end, rove)
```

Apply the change with:

```sh
hyprctl reload
hyprctl configerrors
```

If `~/.config/rove/keys.json` already exists, it overrides the defaults. Update
it in **Settings → Keyboard shortcuts**, or remove it to pick up the new
`SUPER` bindings.
