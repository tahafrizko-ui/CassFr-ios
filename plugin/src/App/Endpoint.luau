--!strict
-- Where the CassFr program lives. By default it is this computer ("localhost"),
-- but the Host setting lets a phone or tablet point at another device that runs it.
local Endpoint = {}

export type Endpoint = {
	base: string, -- http://host:port
	headers: { [string]: string }, -- sent with every request (carries the access token)
	label: string, -- "localhost" or the host, for messages
}

local TOKEN_HEADER = "X-CassFr-Token"

local function clean(value: any): string
	if type(value) ~= "string" then return "" end
	return (value:gsub("^%s+", ""):gsub("%s+$", ""))
end

function Endpoint.normalizeHost(raw: any): string
	local host = clean(raw)
	-- people paste whole addresses; keep just the host name or IP
	host = host:gsub("^https?://", "")
	host = host:gsub("/.*$", "")
	if host == "" then return "localhost" end
	return host
end

function Endpoint.fromPlugin(plugin: Plugin): Endpoint
	local host = Endpoint.normalizeHost(plugin:GetSetting("Host"))
	local token = clean(plugin:GetSetting("Token"))
	local port = plugin:GetSetting("Port") or 38073

	-- a bare IPv6 address needs brackets inside a URL
	local urlHost = host
	if host:find(":", 1, true) and host:sub(1, 1) ~= "[" then
		urlHost = `[{host}]`
	end

	local headers = {}
	if token ~= "" then
		headers[TOKEN_HEADER] = token
	end

	return {
		base = `http://{urlHost}:{port}`,
		headers = headers,
		label = host,
	}
end

return Endpoint
