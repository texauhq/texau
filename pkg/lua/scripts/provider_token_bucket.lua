-- Multi-bucket non-blocking atomic token bucket + minute + hourly + daily rate limiter.
-- Phase 1 checks all buckets (including modeSoftGrow contention gating) without mutating
-- tokens/counters. Phase 2 commits consumption ONLY if every enforced bucket passes.
--
-- KEYS: 5 per bucket, in order: tb_hash, hour_counter, day_counter, sliding_zset, max_limit_hash
-- ARGV[1] = now_ms (unix milliseconds)
-- ARGV[2] = hour_reset_ms
-- ARGV[3] = day_reset_ms
-- ARGV[4] = window_start_sec (now_sec - 60)
-- ARGV[5] = request_id
--
-- Per-bucket args (7 per bucket, starting at ARGV[6]):
--   +0: rps (float, 0 = disabled; supports sub-1-RPS e.g. 0.2)
--   +1: capacity (float, >= 1 when rps > 0)
--   +2: minute_limit (int, 0 = disabled)
--   +3: hour_limit (int, 0 = disabled)
--   +4: day_limit (int, 0 = disabled)
--   +5: mode (0 = plain, 1 = grow, 2 = soft, 3 = soft+grow)
--   +6: ref (1-based index of bucket gating a soft bucket, 0 = none)
--
-- Returns {allowed (1|0), wait_ms, reason}

local CEIL_TTL = 3600
local n = math.floor(#KEYS / 5)
local now_ms = tonumber(ARGV[1])
local now_sec = math.floor(now_ms / 1000)
local hour_reset_ms = tonumber(ARGV[2]) or 3600000
local day_reset_ms = tonumber(ARGV[3]) or 86400000
local window_start = tonumber(ARGV[4]) or (now_sec - 60)
local req_id = ARGV[5] or tostring(now_ms)

local rps, cap, minl, hourl, dayl, mode, ref = {}, {}, {}, {}, {}, {}, {}
local tokens, mcnt, hcnt, dcnt = {}, {}, {}, {}

-- Phase 1: Read state for all buckets and check limits.
for i = 1, n do
  local k = (i - 1) * 5
  local a = 6 + (i - 1) * 7
  rps[i] = tonumber(ARGV[a]) or 0
  cap[i] = tonumber(ARGV[a + 1]) or 1
  minl[i] = tonumber(ARGV[a + 2]) or 0
  hourl[i] = tonumber(ARGV[a + 3]) or 0
  dayl[i] = tonumber(ARGV[a + 4]) or 0
  mode[i] = tonumber(ARGV[a + 5]) or 0
  ref[i] = tonumber(ARGV[a + 6]) or 0

  if mode[i] == 1 or mode[i] == 3 then
    local h = KEYS[k + 5]
    if rps[i] > 0 then redis.call("HSET", h, "r" .. tostring(rps[i]), now_sec) end
    if cap[i] > 0 and rps[i] > 0 then redis.call("HSET", h, "c" .. tostring(cap[i]), now_sec) end
    if minl[i] > 0 then redis.call("HSET", h, "m" .. tostring(minl[i]), now_sec) end
    if hourl[i] > 0 then redis.call("HSET", h, "h" .. tostring(hourl[i]), now_sec) end
    if dayl[i] > 0 then redis.call("HSET", h, "d" .. tostring(dayl[i]), now_sec) end
    local sr, sc, sm, sh, sd = rps[i], cap[i], minl[i], hourl[i], dayl[i]
    local all = redis.call("HGETALL", h)
    for j = 1, #all, 2 do
      local field = all[j]
      local ts = tonumber(all[j + 1])
      local v = tonumber(string.sub(field, 2))
      local prefix = string.sub(field, 1, 1)
      if not ts or not v or now_sec - ts > CEIL_TTL then
        redis.call("HDEL", h, field)
      elseif prefix == "r" then
        if v > sr then sr = v end
      elseif prefix == "c" then
        if v > sc then sc = v end
      elseif prefix == "m" then
        if v > sm then sm = v end
      elseif prefix == "h" then
        if v > sh then sh = v end
      elseif prefix == "d" then
        if v > sd then sd = v end
      end
    end
    rps[i], cap[i], minl[i], hourl[i], dayl[i] = sr, sc, sm, sh, sd
    redis.call("EXPIRE", h, CEIL_TTL)
  end

  tokens[i] = cap[i]
  if rps[i] > 0 then
    local state = redis.call("HMGET", KEYS[k + 1], "tokens", "ts_ms")
    if state[1] and state[2] then
      local cur = tonumber(state[1]) or cap[i]
      local last_ms = tonumber(state[2]) or now_ms
      local elapsed = math.max(0, now_ms - last_ms)
      tokens[i] = math.min(cap[i], cur + elapsed * (rps[i] / 1000.0))
    end
  end

  if minl[i] > 0 then
    redis.call("ZREMRANGEBYSCORE", KEYS[k + 4], "-inf", window_start)
    mcnt[i] = redis.call("ZCARD", KEYS[k + 4])
  else
    mcnt[i] = 0
  end

  hcnt[i] = tonumber(redis.call("GET", KEYS[k + 2])) or 0
  dcnt[i] = tonumber(redis.call("GET", KEYS[k + 3])) or 0
end

local enforce = {}
for i = 1, n do
  local k = (i - 1) * 5
  local active = true
  if mode[i] >= 2 then
    local r = ref[i]
    active = r > 0 and minl[r] > 0 and mcnt[r] * 2 > minl[r]
  end
  enforce[i] = active

  if active then
    if rps[i] > 0 and tokens[i] < 1.0 then
      local deficit = 1.0 - tokens[i]
      local wait_ms = math.ceil(deficit / (rps[i] / 1000.0))
      if wait_ms < 1 then wait_ms = 1 end
      return {0, wait_ms, "rps_bucket"}
    end

    if minl[i] > 0 and mcnt[i] >= minl[i] then
      local oldest = redis.call("ZRANGE", KEYS[k + 4], 0, 0, "WITHSCORES")
      local wait_ms = 1000
      if #oldest > 0 then
        local w = math.ceil((tonumber(oldest[2]) + 60 - now_sec) * 1000)
        if w > 1000 then wait_ms = w end
      end
      return {0, wait_ms, "minute_limit"}
    end

    if hourl[i] > 0 and hcnt[i] >= hourl[i] then
      local ttl = redis.call("PTTL", KEYS[k + 2])
      if ttl < 1 then ttl = hour_reset_ms end
      return {0, ttl, "hour_limit"}
    end

    if dayl[i] > 0 and dcnt[i] >= dayl[i] then
      local ttl = redis.call("PTTL", KEYS[k + 3])
      if ttl < 1 then ttl = day_reset_ms end
      return {0, ttl, "day_limit"}
    end
  end
end

-- Phase 2: All enforced buckets passed — commit consumption atomically.
for i = 1, n do
  if enforce[i] then
    local k = (i - 1) * 5
    if rps[i] > 0 then
      local rem = tokens[i] - 1.0
      local tb_ttl_ms = math.max(60000, math.ceil((cap[i] / rps[i]) * 1000.0 * 2.0))
      redis.call("HSET", KEYS[k + 1], "tokens", tostring(rem), "ts_ms", tostring(now_ms))
      redis.call("PEXPIRE", KEYS[k + 1], tb_ttl_ms)
    end
    if minl[i] > 0 then
      redis.call("ZADD", KEYS[k + 4], now_sec, req_id)
      redis.call("EXPIRE", KEYS[k + 4], 120)
    end
    if hourl[i] > 0 then
      if redis.call("INCR", KEYS[k + 2]) == 1 then
        redis.call("EXPIRE", KEYS[k + 2], 3700)
      end
    end
    if dayl[i] > 0 then
      if redis.call("INCR", KEYS[k + 3]) == 1 then
        redis.call("EXPIRE", KEYS[k + 3], 90000)
      end
    end
  end
end

return {1, 0, "ok"}
