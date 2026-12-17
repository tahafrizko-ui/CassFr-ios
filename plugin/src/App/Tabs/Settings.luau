--!strict
local UiLibrary = require("../../UiLibrary")
local Endpoint = require("../Endpoint")

return function(ui: UiLibrary.Ui, plugin: Plugin)
    local tab = ui:CreateTab("Settings")

    local split = tab:CreateSplit()
    local portInput; portInput = split:CreateInput("Port: " .. plugin:GetSetting("Port"), function(input)
        local newPort = tonumber(input)
        if not newPort then return end

        if newPort < 1024 or newPort > 49151 then
            ui:Notify("Notification", "Port has to be between 1024-49151.")
            return
        end

        plugin:SetSetting("Port", newPort)
        portInput.instance.TextBox.PlaceholderText = "Port: " .. newPort
    end)
    -- Phones and tablets cannot run the CassFr program, so they point at a computer that does.
    -- Type a host name or IP and press Enter. Type "localhost" to go back to this device.
    local hostInput; hostInput = split:CreateInput("Host: " .. Endpoint.normalizeHost(plugin:GetSetting("Host")), function(input)
        local host = Endpoint.normalizeHost(input)
        plugin:SetSetting("Host", host)
        hostInput.instance.TextBox.PlaceholderText = "Host: " .. host
        if host ~= "localhost" and host ~= "127.0.0.1" then
            ui:Notify("Notification", "Remote host set. Set the same access_token in config.ini and in the Token setting here.")
        end
    end)

    -- Type the access_token from config.ini. Type "none" to clear it.
    local function tokenLabel(): string
        local token = plugin:GetSetting("Token")
        return if type(token) == "string" and token ~= "" then "Token: set (type none to clear)" else "Token: none"
    end
    local tokenInput; tokenInput = split:CreateInput(tokenLabel(), function(input)
        local trimmed = (input:gsub("^%s+", ""):gsub("%s+$", ""))
        plugin:SetSetting("Token", if trimmed:lower() == "none" then "" else trimmed)
        tokenInput.instance.TextBox.PlaceholderText = tokenLabel()
    end)

    split:CreateToggle("Export json when done", function(state)
        plugin:SetSetting("ExportJSON", state)
    end, plugin:GetSetting("ExportJSON"))
end
