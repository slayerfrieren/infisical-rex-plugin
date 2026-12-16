-- Load once from Rex's init.lua. Each favorite is another searchable palette action.
local source = debug.getinfo(1, "S").source:gsub("^@", "")
local directory = assert(source:match("^(.+)/[^/]+$"), "Load infisical.lua from a file")
local fields = {
  path = "string?", duration = "string?", profile = "string?", org = "string?",
  target = "string?", port = "number?", proxy = "boolean?", workspace = "boolean?",
}

local function validate(options)
  for key, value in pairs(options) do
    local field = fields[key]
    assert(field, "Unknown PAM option: " .. tostring(key))
    assert(type(value) .. "?" == field, "Invalid type for PAM option: " .. key)
    if type(value) == "string" then
      assert(value:find("%S") and not value:find("%c"), "Invalid PAM option: " .. key)
    end
  end
  if options.port then
    local port = options.port
    assert(port % 1 == 0 and port >= 0 and port <= 65535, "Expected a port from 0 to 65535")
  end
  if options.path then
    assert(not options.path:match("^%-"), "Expected a PAM account path, not a flag")
  end
end

local function open_tab(ctx, options, name, view)
  validate(options)
  local command = { "/bin/bash", directory .. "/pam.sh", options.path or "", options.duration or "" }
  for _, key in ipairs({ "profile", "org", "target", "port" }) do
    if options[key] then
      table.insert(command, "--" .. key .. "=" .. tostring(options[key]))
    end
  end
  local proxy = options.proxy or options.workspace
  if proxy then table.insert(command, "--proxy") end
  local browser = view and view ~= "--environment"
  if browser then
    command = { "python3", "-I", "-B", directory .. "/browser.py", view, "" }
  elseif view == "--environment" then
    command = { "/bin/bash", directory .. "/environment.sh" }
  end

  local shell = "com.superlogical.terminal.shell"
  local home = os.getenv("HOME")
  local layout = rex.layout.block{
    flavor = shell,
    label = view and name or (proxy and "PAM proxy" or "PAM access"),
    options = {
      command = command, cwd = home,
      exit = { on_completion = view ~= nil },
    },
  }
  if options.workspace then
    layout = rex.layout.horizontal(0.45, layout, rex.layout.block{
      flavor = shell, label = "Local client", options = { cwd = home },
    })
  end
  local fallback = options.workspace and "Proxy + Shell" or (proxy and "SSH proxy" or "Connect")
  local label = name or options.path or fallback
  if #label > 120 then label = fallback end
  local prefix = view == "--environment" and "Infisical · " or "PAM · "
  local window = { window_label = prefix .. label, layout = layout }
  local session_id = ctx.session_id
  local result, err
  if session_id then
    window.session_id = session_id
    result, err = rex.session.new_window(window)
    if err then error(err, 0) end
  else
    local session
    session, err = rex.call("session.create", {
      label = "infisical-pam", initial_windows = { window },
    })
    if err then error(err, 0) end
    session_id = session.session_id
    result = session.initial_windows[1]
    -- CLI requests also carry a client ID, even without a connected app.
    if ctx.origin == "palette" or ctx.origin == "key" then
      rex.client.queue("session.select", { session_id = session_id })
    end
  end
  return {
    session_id = session_id, window_id = result.window_id,
    block_id = result.block_ids[1], client_block_id = result.block_ids[2],
  }
end

rex.action{
  name = "infisical_pam_accounts", title = "Infisical PAM · Browse accounts", category = "Infisical",
  description = "Search your PAM accounts and open connections in separate tabs",
  args = {},
  run = function(ctx) return open_tab(ctx, {}, "Accounts", "--browse") end,
}

rex.action{
  name = "infisical_pam", title = "Infisical PAM · Connect…", category = "Infisical",
  description = "Select a PAM account or enter its path in a new tab",
  args = fields,
  run = function(ctx, args) return open_tab(ctx, args) end,
}

rex.action{
  name = "infisical_pam_proxy", title = "Infisical PAM · Start SSH proxy…", category = "Infisical",
  description = "Open a local proxy for an external SSH, SCP or SFTP client",
  args = {},
  run = function(ctx) return open_tab(ctx, { proxy = true }) end,
}

rex.action{
  name = "infisical_pam_workspace", title = "Infisical PAM · Proxy + Shell…", category = "Infisical",
  description = "Run the proxy beside a local shell for your database, SSH or other client",
  args = {},
  run = function(ctx) return open_tab(ctx, { workspace = true }) end,
}

local function view_action(name, title, description, label, view)
  rex.action{
    name = name, title = title, description = description, category = "Infisical",
    args = {}, run = function(ctx) return open_tab(ctx, {}, label, view) end,
  }
end

view_action("infisical_pam_favorites", "Infisical PAM · Favorites",
  "Browse starred accounts in the current profile", "Favorites", "--favorites")
view_action("infisical_pam_requests", "Infisical PAM · My pending requests",
  "Check accounts with pending session approval", "Pending requests", "--requests")
view_action("infisical_environment", "Infisical · Environment shell…",
  "Choose a linked project and confirm before starting a shell", "Environment", "--environment")

local function favorite(id, name, options)
  local reserved = { proxy = true, workspace = true, accounts = true, requests = true, favorites = true }
  assert(id:match("^[a-z0-9_]+$") and not reserved[id], "Invalid or reserved PAM favorite ID")
  assert(name:find("%S") and not name:find("%c"), "Expected a PAM favorite name")
  validate(options)
  assert(options.path, "PAM favorites need an account path")
  rex.action{
    name = "infisical_pam_" .. id, title = "Infisical PAM · " .. name, category = "Infisical",
    description = "Open this saved PAM account in a new tab",
    args = {},
    run = function(ctx) return open_tab(ctx, options, name) end,
  }
end

local function shortcuts(prefix)
  dofile(directory .. "/quick.lua")
  rex.mode("infisical", { exclusive = true })
  rex.bind(prefix or "cmd+shift+k", "client.mode.enter", { name = "infisical", once = true })
  for key, action in pairs({
    a = "quick_connect", b = "pam_accounts", s = "switch_tabs",
    r = "pam_requests", f = "pam_favorites", e = "environment",
  }) do
    rex.bind("infisical/" .. key, "infisical_" .. action)
  end
end

return { favorite = favorite, shortcuts = shortcuts }
