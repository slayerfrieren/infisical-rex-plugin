-- Rex resolves the module directory first in the plugin's own package.path.
-- No executable paths, commands or endpoints are accepted as block options.
local dir = assert(package.path:match("^(/[^;]+)/%?%.lua;"), "Missing module directory")
local binary = dir .. "/bin/infisical-rex"
local accent = rex.tui.style{fg = "cyan", bold = true}
local heading = rex.tui.style{bold = true}
local panels = setmetatable({}, {__mode = "v"})

local function selected(c)
  return c.rows and c.rows[c.index]
end

local function details(v)
  if not v then return {"No selection"} end
  local lines = {v.Name, v.Kind .. " · " .. v.State}
  if v.Checks ~= "" then table.insert(lines, "Checks  " .. v.Checks) end
  if v.Limit > 0 then table.insert(lines, "Maximum  " .. v.Limit .. "s") end
  if v.Expiry ~= "" then table.insert(lines, "Expires  " .. v.Expiry) end
  if v.Detail ~= "" then table.insert(lines, v.Detail) end
  return lines
end

local function publish(b)
  local c = b.cache
  b:redraw()
  if c.panel and panels[c.panel] then
    local panel = panels[c.panel]
    panel.cache.lines = details(selected(c))
    panel:redraw()
  end
end

local function filter(b)
  local c = b.cache
  c.rows = {}
  for _, v in ipairs(c.data.Items or {}) do
    if (v.Name .. " " .. v.Kind .. " " .. v.State):lower():find(c.query:lower(), 1, true) then
      table.insert(c.rows, v)
    end
  end
  c.index = math.max(1, math.min(c.index, #c.rows))
  publish(b)
end

local function load(b)
  local c = b.cache
  local old = selected(c)
  c.busy, c.rows, c.notice = true, {}, nil
  publish(b)
  local result = rex.exec({binary, "--native"}, {
    cwd = os.getenv("HOME"), stdin = rex.json.encode(c.loc), timeout = 40, stderr = false,
  })
  local ok, data = pcall(rex.json.decode, result and result.stdout or "")
  if not (ok and result.ok and type(data) == "table") then
    data = {Error = "Cannot read Infisical data. Check the installed binary."}
  end
  if data.Identity and data.Identity ~= "" then c.loc.Identity = data.Identity end
  c.busy, c.data = false, data
  filter(b)
  if old then
    for i, v in ipairs(c.rows) do
      if old.Name == v.Name and old.Kind == v.Kind and old.ID == v.ID then
        c.index = i
        publish(b)
        break
      end
    end
  end
end

local function start(b, product)
  local c = b.cache
  c.loc = {Product = product, Demo = b.options.demo ~= false}
  c.index, c.query, c.stack = 1, "", {}
  load(b)
end

local function split(b, flavor, options, focus)
  local result, err = rex.session.new_split{
    anchor_id = b.id, direction = "horizontal", side = "after", focus = focus,
    ratio = focus and 0.4 or 0.6, layout = rex.layout.block{flavor = flavor, options = options},
  }
  if err or not result then
    b.cache.notice = "Cannot open split"
    return
  end
  return result.block_ids[1]
end

-- A panel receives only the formatted selection, routed to the new block ID
-- returned by Rex. It can't request a different block's data via options.
rex.block_type{
  name = "io.infisical.explorer.details", title = "Infisical · Details",
  create = function(b) panels[b.id] = b end,
  draw = function(b, u)
    u:print(2, 1, accent("DETAILS"))
    local y = 3
    for _, line in ipairs(b.cache.lines or {"Select an item in the browser"}) do
      local w = math.max(1, u.width - 4)
      while #line > 0 and y <= u.height do
        local stop = math.min(w, #line)
        while line:byte(stop + 1) and line:byte(stop + 1) >= 128 and line:byte(stop + 1) < 192 do
          stop = stop - 1
        end
        if stop <= 0 then break end
        u:print(2, y, line:sub(1, stop))
        line, y = line:sub(stop + 1), y + 1
      end
      y = y + 1
    end
  end,
  key = function(b, k)
    if k.key == "esc" or k.key == "escape" or k.key == "q" then
      panels[b.id] = nil
      b:close()
    end
  end,
}

local function terminal(b, command)
  split(b, "com.superlogical.terminal.shell", {
    command = command, cwd = os.getenv("HOME"), exit = {on_completion = true},
  }, true)
end

local function navigate(b, v)
  local c = b.cache
  local l = c.loc
  if l.Product == "requests" and v.State ~= "Granted" then
    c.notice = "A current grant is required. Ctrl+R refreshes decisions."
    return
  end
  if l.Product == "pam" or l.Product == "requests" or l.Product == "favorites" then
    if v.State == "Pending" or v.State == "Unavailable" or v.State == "Expired" then
      c.notice = v.Detail ~= "" and v.Detail or v.State
      return
    end
    terminal(b, {binary, l.Demo and "--demo-review" or "--review", l.Identity, v.ID, v.Name})
    return
  end
  if l.Product ~= "secrets" then return end
  local next = {}
  for key, value in pairs(l) do next[key] = value end
  if v.Kind == "Project" then next.Project, next.Label = v.ID, v.Name
  elseif v.Kind == "Environment" then next.Env, next.Path = v.ID, "/"
  elseif v.Kind == "Folder" then next.Path = v.ID
  else return end
  table.insert(c.stack, {loc = l, index = c.index, query = c.query})
  c.index, c.query, c.loc, c.rows = 1, "", next, {}
  load(b)
end

local function key(b, k, product)
  local c, code = b.cache, k.key
  if code == "ctrl+c" then b:close(); return end
  if c.busy then return end
  if not c.data then start(b, product); return end
  local l, v = c.loc, selected(c)
  c.notice = nil
  if code == "ctrl+r" then load(b); return
  elseif code == "ctrl+d" then
    c.panel = split(b, "io.infisical.explorer.details", {}, false)
  elseif code == "ctrl+e" and l.Env and not l.Compare and not l.Demo and c.data.Error == "" then
    terminal(b, {binary, "--scoped-shell", l.Identity, l.Project, l.Env, l.Path, l.Label})
  elseif code == "tab" and l.Env and c.data.Envs then
    local next = not l.Compare
    for _, env in ipairs(c.data.Envs) do
      if next and env ~= l.Env then l.Compare = env; load(b); return end
      if env == l.Compare then next = true end
    end
    l.Compare = nil
    load(b)
    return
  elseif code == "esc" or code == "escape" or code == "left" then
    if c.query ~= "" then c.query, c.index = "", 1
    elseif l.Compare then l.Compare = nil; load(b); return
    elseif #c.stack > 0 then
      local last = table.remove(c.stack)
      c.loc, c.index, c.query, c.rows = last.loc, last.index, last.query, {}
      load(b)
      return
    else b:close(); return end
  elseif code == "up" then c.index = c.index - 1
  elseif code == "down" then c.index = c.index + 1
  elseif code == "enter" or code == "return" or code == "right" then
    if v then navigate(b, v) end
  elseif code == "backspace" then c.query, c.index = c.query:gsub("[\1-\127\194-\244][\128-\191]*$", ""), 1
  elseif code == "ctrl+u" then c.query, c.index = "", 1
  elseif k.text and not k.text:find("%c") and #c.query < 256 then c.query, c.index = c.query .. k.text, 1 end
  filter(b)
end

local function draw(b, u)
  local c = b.cache
  if c.busy then u:print(2, 1, accent("Loading…")); return end
  if not c.data then u:print(2, 1, "Ctrl+R Load"); return end
  if c.data.Error ~= "" then
    u:print(2, 1, c.data.Error)
    u:print(2, 3, "Ctrl+R Retry   Esc Back")
    return
  end
  u:print(2, 1, accent("∞ " .. c.data.Title .. "   ·   " .. c.data.Caption))
  u:print(2, 3, "Search  " .. c.query .. "▏   " .. #c.rows)
  local count = math.max(1, u.height - 8)
  local start = math.max(1, c.index - count + 1)
  for i = start, math.min(#c.rows, start + count - 1) do
    local v = c.rows[i]
    local line = v.Name .. "    " .. v.Kind .. "   " .. v.State
    u:print(2, 5 + i - start, i == c.index and accent("› " .. line) or "  " .. line)
  end
  local v = selected(c)
  local info = v and (v.Detail ~= "" and v.Detail or v.Expiry) or "No matches"
  if u.height >= 9 then
    u:print(2, u.height - 2, heading(c.notice or info))
    local hints = c.loc.Env and ("Tab Compare  " .. (not c.loc.Demo and not c.loc.Compare and "^E Shell  " or "")) or (c.loc.Product == "sessions" and "" or "Enter Open  ")
    u:print(2, u.height, hints .. "^D Details  ^R Refresh  Esc Back")
  end
end

-- Pure reads against the last visible selection. No arguments, fetches or
-- user-supplied field lists. Never return routing IDs or arbitrary descriptions.
local function inspect(b, mode)
  if b.options.agents ~= true then return {error = "disabled"} end
  local c = b.cache
  local v = selected(c)
  if c.busy or not v then return {error = "no selection"} end
  if mode == "compare" and not c.loc.Compare then return {error = "open a comparison first"} end
  if mode == "provenance" and v.Kind ~= "Key" then return {error = "select a key"} end
  local item = {name = v.Name, kind = v.Kind, status = v.State, demo = c.loc.Demo}
  if mode == "account_details" then item.checks, item.max_seconds = v.Checks, v.Limit end
  if mode == "session_status" then item.expires = v.Expiry end
  if mode == "provenance" or mode == "compare" then item.sources = v.Detail end
  return item
end

for product, title in pairs({pam = "Accounts", sessions = "Sessions", requests = "Requests",
    favorites = "Favorites", secrets = "Secrets"}) do
  local kind = product
  local methods = {selection = function(b) return inspect(b, "selection") end}
  local names = kind == "secrets" and {"compare", "provenance"} or
    {kind == "sessions" and "session_status" or "account_details"}
  for _, name in ipairs(names) do
    local mode = name
    methods[mode] = function(b) return inspect(b, mode) end
  end
  rex.block_type{
    name = "io.infisical.explorer." .. kind, title = "Infisical · " .. title,
    options = {demo = "boolean?", agents = "boolean?"},
    create = function(b) start(b, kind) end, draw = draw,
    key = function(b, k) key(b, k, kind) end, methods = methods,
  }
end
