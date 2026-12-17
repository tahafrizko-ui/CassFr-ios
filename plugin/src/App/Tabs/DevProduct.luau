--!strict
local getFilterOptions = require("../GetFilterOptions")
local reuploadIds = require("../ReuploadIds")
local UiLibrary = require("../../UiLibrary")

local Selection = game:GetService("Selection")

return function(ui: UiLibrary.Ui, plugin: Plugin)
    local tab = ui:CreateTab("Product")

    tab:CreateLabel("Copies name, description, price and icon into this game.")

    tab:CreateButton("Reupload", function()
        reuploadIds(plugin, ui, getFilterOptions(plugin, game:GetDescendants()), "DevProduct", _G.getPlaceList())
    end)

    tab:CreateButton("Reupload Selected", function()
        local filter = {
            WhitelistedInstances = { "StringValue", "NumberValue", "IntValue", "LuaSourceContainer" },
            Instances = Selection:Get()
        }

        reuploadIds(plugin, ui, filter, "DevProduct", _G.getPlaceList())
    end)
end
