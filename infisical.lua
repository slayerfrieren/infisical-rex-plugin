-- Load once from Rex's init.lua. Each favorite is another searchable palette action.
local source = debug.getinfo(1, "S").source:gsub("^@", "")
local directory = assert(source:match("^(.+)/[^/]+$"), "Load infisical.lua from a file")
local binary = directory .. "/bin/infisical-rex"
local fields = {
  path = "string?", duration = "string?", profile = "string?", org = "string?",
  target = "string?", port = "number?", proxy = "boolean?", workspace = "boolean?",
  client = "string?", account_id = "string?", fresh = "boolean?",
  scope = "string?", helper = "string?", lookup = "boolean?", reviewed = "boolean?", reason = "string?",
}
local helpers = { aws = true, gcloud = true, kubectl = true, k9s = true }
local clients = { RDP = true, mysql = true, psql = true, ["redis-cli"] = true, mongosh = true }

local function validate(options)
  for key, value in pairs(options) do
    local field = fields[key]
    assert(field, "Unknown PAM option: " .. tostring(key))
    assert(type(value) .. "?" == field, "Invalid type for PAM option: " .. key)
    if type(value) == "string" then
      assert(value:find("%S") and not value:find("%c"), "Invalid PAM option: " .. key)
    end
  end
  if options.reviewed then
    assert(options.path and options.duration, "Review the path and duration first")
  end
  assert(not options.reason or options.reviewed, "An audit reason needs a reviewed connection")
  if options.port then
    local port = options.port
    assert(port % 1 == 0 and port >= 0 and port <= 65535, "Expected a port from 0 to 65535")
  end
  if options.path then
    assert(not options.path:match("^%-"), "Expected a PAM account path, not a flag")
  end
  if options.helper then
    assert(helpers[options.helper] and options.path and not options.client and not options.workspace, "Invalid helper")
  end
  if options.client then
    assert(clients[options.client], "Expected psql, redis-cli mongosh or mysql")
    assert(options.path and not options.workspace, "A database client needs a path and replaces the shell")
  end
end

-- Rex keeps these IDs in the action's Lua state until a config reload. A title
-- alone cannot establish which profile, account or connection mode a pane uses.
local recent, order = {}, {}
local function remember(key, tab)
  -- Limit retained account metadata even on long-running Rex servers.
  for i, previous in ipairs(order) do
    if previous == key then table.remove(order, i) break end
  end
  table.insert(order, key)
  if #order > 128 then recent[table.remove(order, 1)] = nil end
  recent[key] = { block_id = tab.block_id, client_block_id = tab.client_block_id }
end

local function pane_key(session, options)
  if not (session and options.profile and options.path and options.account_id) then return end
  return rex.json.encode({session, options.profile, options.org or "", options.account_id,
    options.scope or "", options.path, options.target or "", options.port or 0, (not options.reviewed and options.duration) or "",
    options.helper or options.client or (options.workspace and "shell") or (options.proxy and "proxy") or "access"})
end

local function live(session, id)
  local process, err = rex.call("block.method", {
    session_id = session, block_id = id, method = "process",
  })
  return not err and process and process.child and not process.last_exit
end

local function resume(session, key)
  local entry = recent[key]
  if not entry then return end
  if live(session, entry.block_id) and (not entry.client_block_id or live(session, entry.client_block_id)) then
    local _, err = rex.session.focus_block{ session_id = session, block_id = entry.block_id }
    if not err then
      return { session_id = session, block_id = entry.block_id,
               client_block_id = entry.client_block_id, reused = true }
    end
  end
  recent[key] = nil
end

-- Keep previous launches too: a fresh connection must not orphan an older proxy.
-- Return routing identifiers only, never command lines or reasons.
local managed = {}
rex.action{
  name = "infisical_managed", title = "Infisical · Managed panes", args = {},
  run = function(ctx)
    local records = {}
    for i = #managed, 1, -1 do
      local item = managed[i]
      if item.session == ctx.session_id then
        if live(item.session, item.block) then
          table.insert(records, item)
        else
          table.remove(managed, i)
        end
      end
    end
    return { records = records }
  end,
}

local function open_tab(ctx, options, name, view)
  validate(options)
  local function match_key(session)
    if session and view == "--browse" then return "browser:" .. session end
    return pane_key(session, options)
  end
  local key = match_key(ctx.session_id)
  if key and not options.fresh then
    local existing = resume(ctx.session_id, key)
    if existing then return existing end
  end
  if options.lookup then return { reused = false } end
  local command = { binary, "--access", options.path or "", options.duration or "" }
  for _, key in ipairs({ "profile", "org", "target", "port" }) do
    if options[key] then
      table.insert(command, "--" .. key .. "=" .. tostring(options[key]))
    end
  end
  local proxy = options.proxy or options.workspace or options.client
  if proxy then table.insert(command, "--proxy") end
  if options.reviewed then
    table.insert(command, 5, "--reviewed")
    if options.reason then table.insert(command, "--reason=" .. options.reason) end
  end
  if options.helper then
    table.insert(command, 5, "--helper=" .. options.helper)
  end
  if view then command = { binary, view } end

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
  if options.client then
    layout = rex.layout.horizontal(0.45, layout, rex.layout.block{
      flavor = shell, label = options.client,
      options = { cwd = home, exit = { on_completion = false }, command = {
        binary, "--client", options.client,
      } },
    })
  elseif options.workspace then
    layout = rex.layout.horizontal(0.45, layout, rex.layout.block{
      flavor = shell, label = "Local client", options = { cwd = home },
    })
  end
  local fallback = options.workspace and "Proxy + Shell" or (proxy and "SSH proxy" or "Connect")
  local label = name or options.path or fallback
  if #label > 120 then label = fallback end
  local prefix = (view == "--environment" or view == "--secrets") and "Infisical · " or "PAM · "
  local window = { window_label = prefix .. label, layout = layout }
  local session_id = ctx.session_id
  local result, err
  if session_id then
    window.session_id = session_id
    window.focus = true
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
  local tab = {
    session_id = session_id, window_id = result.window_id,
    block_id = result.block_ids[1], client_block_id = result.block_ids[2],
  }
  key = match_key(session_id)
  if key then remember(key, tab) end
  if options.account_id and options.scope then
    table.insert(managed, { session = session_id, block = tab.block_id, account = options.account_id,
      scope = options.scope, proxy = not not proxy, client = tab.client_block_id })
    if #managed > 128 then table.remove(managed, 1) end
  end
  return tab
end

-- Only UI state lives here. Never retain a launch request or audit reason.
local saved, saved_order = {}, {}
rex.action{
  name = "infisical_browser_state", title = "Infisical · Browser state",
  args = { scope = "string", state = "string?" },
  run = function(ctx, args)
    assert(ctx.session_id and #args.scope <= 128, "Invalid browser scope")
    local key = ctx.session_id .. ":" .. args.scope
    if args.state then
      assert(#args.state <= 8192, "Browser state too large")
      if not saved[key] then
        table.insert(saved_order, key)
        if #saved_order > 32 then saved[table.remove(saved_order, 1)] = nil end
      end
      saved[key] = args.state
    end
    return { state = saved[key] or "" }
  end,
}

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
view_action("infisical_pam_requests", "Infisical PAM · My access requests",
  "Check access decisions and granted accounts", "Access requests", "--requests")
view_action("infisical_secrets", "Infisical · Browse secrets",
  "Explore key names, sources and environment differences", "Secrets", "--secrets")
view_action("infisical_environment", "Infisical · Environment shell…",
  "Choose a linked project and confirm before starting a shell", "Environment", "--environment")

local function favorite(id, name, options)
  local reserved = { popup = true, proxy = true, workspace = true, accounts = true, requests = true, favorites = true }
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
    r = "pam_requests", f = "pam_favorites", e = "environment", k = "secrets",
  }) do
    rex.bind("infisical/" .. key, "infisical_" .. action)
  end
end

-- Native Lua blocks require the preview plugin runtime. Stable shortcuts and
-- the terminal browsers remain available independently.
local function native(opts)
  if not rex.plugin then return false end
  local previous = package.path
  package.path = directory .. "/?.lua;" .. previous
  rex.plugin{name = "io.infisical.explorer", module = "infisical_blocks"}
  package.path = previous
  for product, title in pairs({pam = "Accounts", sessions = "Sessions", requests = "Requests",
    favorites = "Favorites", secrets = "Secrets"}) do
    local flavor = "io.infisical.explorer." .. product
    rex.action{
      name = "infisical_native_" .. product, title = "Infisical · Native " .. title,
      category = "Infisical", args = {demo = "boolean?"},
      run = function(ctx, args)
        assert(ctx.session_id, "Open a Rex session first")
        local result, err = rex.session.new_window{
          session_id = ctx.session_id, focus = true, window_label = "Infisical · " .. title,
          layout = rex.layout.block{flavor = flavor, options = {
            demo = args.demo == true, agents = opts ~= nil and opts.agents == true,
          }},
        }
        if err then error(err, 0) end
        return result
      end,
    }
  end
  return true
end

return { favorite = favorite, shortcuts = shortcuts, native = native }
