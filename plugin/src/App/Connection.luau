--!strict
local Connection = {}

local HttpService = game:GetService("HttpService")

local Endpoint = require("./Endpoint")

local function get(endpoint: Endpoint.Endpoint): string
    return HttpService:GetAsync(endpoint.base, false, endpoint.headers)
end

local function post(endpoint: Endpoint.Endpoint, path: string, data: string): string
    return HttpService:PostAsync(endpoint.base .. path, data, Enum.HttpContentType.ApplicationJson, false, endpoint.headers)
end

local MAX_FAILED_POLLS = 30

local function checkConnectionStatus(self: Connection)
    if self._destroyed then return end

    local connected, data = pcall(get, self._endpoint)
    if self._destroyed then return end

    local delaySeconds = self._interval
    if not connected then
        self._failedPolls += 1
        warn(`CassFr: could not reach the program ({self._failedPolls}/{MAX_FAILED_POLLS}): {data}`)
        if self._failedPolls >= MAX_FAILED_POLLS then
            if self.onDisconnect then self.onDisconnect() end
            self:Destroy()
            return
        end
        delaySeconds = 2
    else
        self._failedPolls = 0
        if self.onDataRecieved then
            local handled, err = pcall(self.onDataRecieved, data :: string)
            if not handled then warn("CassFr: error while handling new ids:", err) end
        end
    end
    if self._destroyed then return end

    self._thread = task.delay(delaySeconds, checkConnectionStatus, self)
end

local function Send(self: Connection, path: string, JSON: string): (boolean, string)
    local success, response = pcall(post, self._endpoint, path, JSON)
    return success :: boolean, response :: string
end

local function Destroy(self: Connection)
    if self._destroyed then return end
    self._destroyed = true

    local thread = self._thread
    if thread ~= coroutine.running() then
        pcall(task.cancel, thread)
    end
end

type Connection = {
    _endpoint: Endpoint.Endpoint,
    _thread: thread,
    _destroyed: boolean,
    _interval: number,
    _failedPolls: number,

	onDisconnect: () -> ()?,
	onDataRecieved: (data: string) -> ()?,

	Send: typeof(Send),
    Destroy: typeof(Destroy),
}

function Connection.new(endpoint: Endpoint.Endpoint, interval: number?): (Connection?, string?)
    local connected, data = pcall(get :: (Endpoint.Endpoint) -> (string), endpoint)
	if not connected then return nil, nil end
	
    local self; self = {
        _endpoint = endpoint,
        _destroyed = false,
        _failedPolls = 0,
        _interval = math.clamp(interval or 1, 0.1, 2),

        Send = Send,
        Destroy = Destroy,
    } :: Connection
    self._thread = task.delay(self._interval, checkConnectionStatus, self)
    
	return self, data ~= "null\n" and (data :: string) or nil
end

return Connection
