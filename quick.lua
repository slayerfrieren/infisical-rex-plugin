-- Loaded by pam.shortcuts(). Also usable directly with rex do --action.
local source = debug.getinfo(1, "S").source:gsub("^@", "")
local dir = assert(source:match("^(.+)/[^/]+$"), "Load quick.lua from a file")
local home = os.getenv("HOME")

local function overlay(ctx, tabs)
  if not ctx.session_id or not ctx.block_id then
    if tabs then error("Select a Rex session first", 0) end
    return rex.invoke("infisical_pam_accounts", {})
  end
  local anchor, err = rex.session.describe_block{
    session_id = ctx.session_id, block_id = ctx.block_id,
  }
  if err then error(err, 0) end
  if not anchor.block.window_id then error("The original pane is detached", 0) end
  local layer, failure = rex.session.new_layer{
    session_id = ctx.session_id, window_id = anchor.block.window_id,
    bounds = { 0.08, 0.1, 0.84, 0.8 }, focus = true,
    layout = rex.layout.block{
      flavor = "com.superlogical.terminal.shell", label = tabs and "PAM switcher" or "PAM quick connect",
      options = {
        command = { "python3", "-I", "-B", dir .. "/browser.py",
                    tabs and "--tabs" or "--quick", tabs and ctx.session_id or "" },
        cwd = home, exit = { on_completion = true },
      },
    },
  }
  if failure then error(failure, 0) end
  return { session_id = ctx.session_id, layer_id = layer.layer_id, block_id = layer.block_ids[1] }
end

local function quick(ctx)
  -- Keep terminal invocations local. Palette and keyboard actions may prompt the app.
  if not rex.ui or not rex.ui.pick or (ctx.origin ~= "palette" and ctx.origin ~= "key") then
    return overlay(ctx)
  end

  local result = rex.exec(
    { "/bin/bash", "-lc", 'exec python3 -I -B "$1" --menu', "pam", dir .. "/browser.py" },
    { cwd = home, timeout = 12, stderr = false })
  if not result or not result.ok then return overlay(ctx) end
  local ok, menu = pcall(rex.json.decode, result.stdout)
  if not ok or not menu or not menu.items or #menu.items == 0 or #menu.items > 2000 then
    return overlay(ctx)
  end
  local id, why = rex.ui.pick{
    title = "Infisical PAM · " .. menu.caption, placeholder = "Search accounts",
    items = menu.items,
  }
  if why == "cancelled" then return end
  if not id then return overlay(ctx) end
  local choice = menu.items[tonumber(id)]
  if not choice or choice.id ~= id then error("Unknown PAM selection", 0) end
  return rex.invoke("infisical_pam", {
    path = choice.title, profile = menu.profile, workspace = menu.workspaces[id] == true,
  })
end

rex.action{
  name = "infisical_quick_connect", title = "Infisical PAM · Quick Connect…",
  category = "Infisical", description = "Find an account without leaving the current tab",
  args = {}, run = quick,
}

rex.action{
  name = "infisical_switch_tabs", title = "Infisical PAM · Switch tabs…",
  category = "Infisical", description = "Return to a PAM pane in this Rex session",
  args = {}, run = function(ctx) return overlay(ctx, true) end,
}
