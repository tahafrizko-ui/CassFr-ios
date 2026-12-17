--!strict

export type FilterOptions = {
    WhitelistedInstances: { string },
    Instances: { Instance },
}

local function isValidId(id: number): boolean
	if id == 0 or id % 1 ~= 0 then return false end

	local idLength = math.floor(math.log10(math.abs(id))) + 1
	return idLength >= 7 and idLength <= 15 -- 7 is minimum length requirement for develop get assets info endpoint do not change
end

-- First %d+ in a URL is often wrong (e.g. ?version=1&id=12345678). Prefer the longest
-- digit run that passes isValidId so we do not drop animations from the reupload list.
local function pickBestValidAssetId(str: string): number?
	local best: number? = nil
	local bestLen = 0
	for matched in string.gmatch(str, "%d+") do
		local id = tonumber(matched)
		if id and isValidId(id) then
			local len = #matched
			if len > bestLen or (len == bestLen and best ~= nil and id > best) then
				bestLen = len
				best = id
			end
		end
	end
	return best
end

local function getId(filteredInstance: Instance, possibleId: any): { [number]: { Instance } }
    local id = tonumber(possibleId)
    if not id or not isValidId(id) then return {} end

    return { [id] = { filteredInstance } }
end

local function getStringIds(filteredInstance: Instance, str: string): { [number]: { Instance } }
    local idMap = {}
	for matchedString in string.gmatch(str, "%d+") do
		local id = tonumber(matchedString)
		if not id or idMap[id] or not isValidId(id) then continue end

		idMap[id] = { filteredInstance }
	end
    return idMap
end

local function getAnimationId(animation: Animation): { [number]: { Instance } }
	local s = tostring((animation :: any).AnimationId)
	return getId(animation, pickBestValidAssetId(s))
end

local function getSoundId(sound: Sound): { [number]: { Instance } }
	local s = tostring((sound :: any).SoundId)
	return getId(sound, pickBestValidAssetId(s))
end

local function getScriptIds(scriptInstance: Script | LocalScript | ModuleScript): { [number]: { Instance } }
    return getStringIds(scriptInstance, scriptInstance.Source)
end

local function getStringValueIds(strValue: StringValue): { [number]: { Instance } }
    return getStringIds(strValue, strValue.Value)
end

local function getNumberValueId(numValue: NumberValue | IntValue): { [number]: { Instance } }
    return getId(numValue, numValue.Value)
end

local function getCharacterMesh(characterMesh: CharacterMesh): { [number]: { Instance } }
    return getId(characterMesh, characterMesh.MeshId)
end

local function getMeshPart(meshPart: MeshPart): { [number]: { Instance } }
	local s = tostring((meshPart :: any).MeshId)
	return getId(meshPart, pickBestValidAssetId(s))
end

local function getSpecialMesh(specialMesh: SpecialMesh): { [number]: { Instance } }
	local s = tostring((specialMesh :: any).MeshId)
	return getId(specialMesh, pickBestValidAssetId(s))
end

local instanceIdGetters: { [string]: (instance: any) -> { [number]: { Instance } } } = {
    Animation = getAnimationId,
    Sound = getSoundId,

    NumberValue = getNumberValueId,
    IntValue = getNumberValueId,
    StringValue = getStringValueIds,

    CharacterMesh = getCharacterMesh,
    MeshPart = getMeshPart,
    SpecialMesh = getSpecialMesh,
}

local function createFilterMap(instanceFilter: { string }): {[string]: (instance: Instance) -> { [number]: { Instance } }}
    local filterMap = {} :: any -- yes my code getting lazy i apologize... v2.0.0 will do good code
    for _, className in instanceFilter do
        if className == "LuaSourceContainer" then
            filterMap["LocalScript"] = getScriptIds
            filterMap["ModuleScript"] = getScriptIds
            filterMap["Script"] = getScriptIds
        else
            assert(instanceIdGetters[className], `{className} is not a supported instance`)
            filterMap[className] = instanceIdGetters[className]
        end
    end
    return filterMap
end

-- Each instance is visited once and each parser lists an id once, so no duplicate
-- check is needed. The old table.find here got very slow for ids used many times.
local function merge(originalIdMap: { [number]: { Instance } }, otherIdMap: { [number]: { Instance } })
    for id, instanceArray in otherIdMap do
        local idInstances = originalIdMap[id]
        if not idInstances then
            originalIdMap[id] = instanceArray
            continue
        end

        for _, instance in instanceArray do
            table.insert(idInstances :: { any }, instance)
        end
    end
end

return function(filterOptions: FilterOptions): { [number]: { Instance } }
    local idMap = {}
    local filterMap = createFilterMap(filterOptions.WhitelistedInstances)
    for _, instance in filterOptions.Instances do
        local className = instance.ClassName
        local parseId = filterMap[className]
        if not parseId then continue end

        merge(idMap, parseId(instance))
    end
    return idMap
end
