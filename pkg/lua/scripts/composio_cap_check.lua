-- Atomic monthly fair-use cap check and increment for Composio calls.
--
-- KEYS[1] = monthly counter key (e.g. composio:cap:<workspace_id>:<YYYY-MM>)
-- ARGV[1] = monthly cap (0 = unlimited, always allow)
-- ARGV[2] = increment amount (default 1); negative = refund (decrement, floored at 0)
-- ARGV[3] = TTL seconds (e.g. 3024000 for 35 days)
--
-- Returns {allowed, count}:
--   {0, current}   when cap > 0 and current + inc > cap (denied, counter unchanged)
--   {1, new_count} when allowed (counter incremented and EXPIRE ensured if ttl > 0)

local key = KEYS[1]
local cap = tonumber(ARGV[1]) or 0
local inc = tonumber(ARGV[2]) or 1
local ttl = tonumber(ARGV[3]) or 0

-- Negative inc = refund (decrement, floored at 0); used when a counted call fails.
if inc < 0 then
  local cur = tonumber(redis.call("GET", key) or "0") or 0
  local dec = math.min(-inc, cur)
  if dec > 0 then
    return {1, redis.call("DECRBY", key, dec)}
  end
  return {1, cur}
end

local current = tonumber(redis.call("GET", key) or "0") or 0

if cap > 0 and (current + inc) > cap then
  return {0, current}
end

local new_count = current
if inc > 0 then
  new_count = redis.call("INCRBY", key, inc)
  if ttl > 0 then
    local current_ttl = redis.call("TTL", key)
    if current_ttl < 0 then
      redis.call("EXPIRE", key, ttl)
    end
  end
end

return {1, new_count}
