-- Multi-bucket provider rate limit (sliding window per-minute + fixed window per-day).
-- All buckets of one call are checked first; entries are recorded ONLY if every bucket passes,
-- so a denial never spends tokens in the other buckets.
--
-- KEYS: 3 per bucket, in order: sliding zset, daily counter, max-limit hash
-- ARGV[1] now (unix s)   ARGV[2] window_start (now-60)   ARGV[3] request id   ARGV[4] day ttl (s)
-- then 4 per bucket from ARGV[5]: min_limit, day_limit, mode, ref
--   mode 0 = plain, 1 = grow (limit = max(arg, largest limit ever seen for this bucket)),
--        2 = soft (enforced only while bucket `ref` is contended: its minute usage > 50% of its limit),
--        3 = soft + grow
--   ref  = 1-based index of the bucket gating a soft bucket (0 = none)
--
-- Returns {allowed, 0, day_ok, wait_seconds}: day_ok is 0 when a daily limit denied, wait is the
-- max wait among denying buckets.
local CEIL_TTL = 3600 -- seconds a grow-mode limit stays in the ceiling without being re-presented
local n = #KEYS / 3
local now = tonumber(ARGV[1])
local minl, dayl, mode, ref, cnt, dcnt = {}, {}, {}, {}, {}, {}

for i = 1, n do
  local k, a = (i - 1) * 3, 5 + (i - 1) * 4
  minl[i], dayl[i] = tonumber(ARGV[a]), tonumber(ARGV[a + 1])
  mode[i], ref[i] = tonumber(ARGV[a + 2]), tonumber(ARGV[a + 3])
  if mode[i] == 1 or mode[i] == 3 then
    -- Ceiling hash: field "m<limit>" / "d<limit>" -> last time a caller presented that limit.
    -- Entries not re-presented for CEIL_TTL age out, so a lowered limit takes effect even while
    -- other actions keep the bucket busy (a plain EXPIRE on the key would never fire under traffic).
    local h = KEYS[k + 3]
    if minl[i] > 0 then redis.call("HSET", h, "m" .. minl[i], now) end
    if dayl[i] > 0 then redis.call("HSET", h, "d" .. dayl[i], now) end
    local sm, sd = minl[i], dayl[i]
    local all = redis.call("HGETALL", h)
    for j = 1, #all, 2 do
      local ts, v = tonumber(all[j + 1]), tonumber(string.sub(all[j], 2))
      if not ts or not v or now - ts > CEIL_TTL then
        redis.call("HDEL", h, all[j])
      elseif string.sub(all[j], 1, 1) == "m" then
        if v > sm then sm = v end
      elseif v > sd then
        sd = v
      end
    end
    minl[i], dayl[i] = sm, sd
    redis.call("EXPIRE", h, CEIL_TTL)
  end
  redis.call("ZREMRANGEBYSCORE", KEYS[k + 1], "-inf", ARGV[2])
  cnt[i] = redis.call("ZCARD", KEYS[k + 1])
  dcnt[i] = tonumber(redis.call("GET", KEYS[k + 2])) or 0
end

local denied, day_ok, max_wait = false, 1, 0
for i = 1, n do
  local k = (i - 1) * 3
  local enforce = true
  if mode[i] >= 2 then
    local r = ref[i]
    enforce = r > 0 and minl[r] > 0 and cnt[r] * 2 > minl[r]
  end
  if enforce then
    if minl[i] > 0 and cnt[i] >= minl[i] then
      local oldest = redis.call("ZRANGE", KEYS[k + 1], 0, 0, "WITHSCORES")
      local wait = 1
      if #oldest > 0 then
        wait = math.ceil(tonumber(oldest[2]) + 60 - now)
        if wait < 1 then wait = 1 end
      end
      denied = true
      if wait > max_wait then max_wait = wait end
    end
    if dayl[i] > 0 and dcnt[i] >= dayl[i] then
      local wait = redis.call("TTL", KEYS[k + 2])
      if wait < 1 then wait = 1 end
      denied, day_ok = true, 0
      if wait > max_wait then max_wait = wait end
    end
  end
end
if denied then return {0, 0, day_ok, max_wait} end

for i = 1, n do
  local k = (i - 1) * 3
  if minl[i] > 0 then
    redis.call("ZADD", KEYS[k + 1], ARGV[1], ARGV[3])
    redis.call("EXPIRE", KEYS[k + 1], 120)
  end
  if dayl[i] > 0 then
    if redis.call("INCR", KEYS[k + 2]) == 1 then
      redis.call("EXPIRE", KEYS[k + 2], tonumber(ARGV[4]))
    end
  end
end
return {1, 0, 1, 0}
