local quotaKey = KEYS[1]
local quotaLimit, now, quotaWindow, quotaType = tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3]),
    ARGV[4]

local quota, billable, quotaTtl = 0, 0, 0
local allowed = 1

if quotaWindow > 0 then
  quota = redis.call("INCR", quotaKey)
  quotaTtl = redis.call("TTL", quotaKey)

  if quotaTtl <= 0 then
    local offset = now % quotaWindow
    local expiry = math.max(quotaWindow - offset, 60)
    redis.call("EXPIRE", quotaKey, expiry)
    quotaTtl = expiry
  end

  if quota > quotaLimit then
    if quotaType == "SOFT" then
      billable = 1
    end
    if quotaType == "HARD" then
      allowed = 0
      quota = redis.call("DECR", quotaKey)
    end
  end
end

return {
  allowed,
  billable,
  quota,
  quotaTtl
}
