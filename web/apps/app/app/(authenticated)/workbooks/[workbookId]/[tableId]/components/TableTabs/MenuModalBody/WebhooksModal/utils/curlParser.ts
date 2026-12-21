/**
 * Utility to parse cURL commands and extract HTTP request details
 */

export type WebhookHttpMethod = "POST" | "GET" | "PUT" | "PATCH" | "DELETE";

export interface ParsedCurlCommand {
  method: WebhookHttpMethod;
  url: string;
  headers: Record<string, string>;
  body: string;
  success: boolean;
  error?: string;
}

type CurlTokenizeResult = { tokens: string[]; error?: string };

/**
 * Tokenize a cURL command into argv-like tokens.
 * Supports:
 * - quoted strings: '...' and "..."
 * - ANSI-C quoting: $'...'
 * - basic backslash escapes (including \n -> newline)
 */
function tokenizeCurlCommand(input: string): CurlTokenizeResult {
  // Handle line continuations, but don't destructively collapse quoted text.
  const src = input.replace(/\\\r?\n/g, " ").trim();
  const tokens: string[] = [];

  let i = 0;
  const n = src.length;

  const isWs = (c: string) => c === " " || c === "\t" || c === "\n" || c === "\r";

  const readUntilWs = () => {
    const start = i;
    while (i < n && !isWs(src[i])) i++;
    return src.slice(start, i);
  };

  const readQuoted = (quote: "'" | '"') => {
    // i is at opening quote
    i++;
    let out = "";
    while (i < n) {
      const c = src[i];
      if (c === "\\") {
        const next = src[i + 1];
        if (next === undefined) {
          i++;
          break;
        }
        if (next === "n") out += "\n";
        else if (next === "t") out += "\t";
        else out += next;
        i += 2;
        continue;
      }
      if (c === quote) {
        i++;
        return out;
      }
      out += c;
      i++;
    }
    return null; // unterminated
  };

  const readAnsiCQuoted = () => {
    // expects $' at current position
    i += 2;
    let out = "";
    while (i < n) {
      const c = src[i];
      if (c === "\\") {
        const next = src[i + 1];
        if (next === undefined) {
          i++;
          break;
        }
        if (next === "n") out += "\n";
        else if (next === "t") out += "\t";
        else if (next === "'") out += "'";
        else if (next === "\\") out += "\\";
        else out += next;
        i += 2;
        continue;
      }
      if (c === "'") {
        i++;
        return out;
      }
      out += c;
      i++;
    }
    return null; // unterminated
  };

  while (i < n) {
    while (i < n && isWs(src[i])) i++;
    if (i >= n) break;

    const c = src[i];
    if (c === "'" || c === '"') {
      const val = readQuoted(c);
      if (val === null) return { tokens, error: "Unterminated quoted string in cURL command" };
      tokens.push(val);
      continue;
    }
    if (c === "$" && src[i + 1] === "'") {
      const val = readAnsiCQuoted();
      if (val === null) return { tokens, error: "Unterminated $'...' string in cURL command" };
      tokens.push(val);
      continue;
    }

    tokens.push(readUntilWs());
  }

  return { tokens };
}

function stripOuterQuotes(s: string): string {
  if (s.length >= 2) {
    const a = s[0];
    const b = s[s.length - 1];
    if ((a === "'" && b === "'") || (a === '"' && b === '"')) {
      return s.slice(1, -1);
    }
  }
  return s;
}

function isWebhookHttpMethod(value: string): value is WebhookHttpMethod {
  return (
    value === "POST" ||
    value === "GET" ||
    value === "PUT" ||
    value === "PATCH" ||
    value === "DELETE"
  );
}

/**
 * Parse a cURL command string and extract method, URL, headers, and body
 */
export function parseCurlCommand(curlString: string): ParsedCurlCommand {
  const result: ParsedCurlCommand = {
    method: "POST",
    url: "",
    headers: {},
    body: "",
    success: false,
  };

  try {
    let explicitMethod = false;
    const { tokens, error } = tokenizeCurlCommand(curlString);
    if (error) {
      return { ...result, success: false, error };
    }

    const argv = tokens[0]?.toLowerCase() === "curl" ? tokens.slice(1) : tokens.slice();

    const dataFlags = new Set(["-d", "--data", "--data-raw", "--data-binary"]);
    const headerFlags = new Set(["-H", "--header"]);
    const methodFlags = new Set(["-X", "--request"]);

    const bodyParts: string[] = [];
    const possibleUrls: string[] = [];

    for (let idx = 0; idx < argv.length; idx++) {
      const t = argv[idx];

      if (methodFlags.has(t) && argv[idx + 1]) {
        const parsedMethod = argv[idx + 1].toUpperCase();
        result.method = isWebhookHttpMethod(parsedMethod) ? parsedMethod : "POST";
        explicitMethod = true;
        idx++;
        continue;
      }

      if (headerFlags.has(t) && argv[idx + 1]) {
        const headerValue = stripOuterQuotes(argv[idx + 1]);
        const colonIndex = headerValue.indexOf(":");
        if (colonIndex > 0) {
          const key = headerValue.substring(0, colonIndex).trim();
          const value = headerValue.substring(colonIndex + 1).trim();
          if (key) result.headers[key] = value;
        }
        idx++;
        continue;
      }

      if (dataFlags.has(t) && argv[idx + 1]) {
        const val = stripOuterQuotes(argv[idx + 1]).trim();
        bodyParts.push(val);
        idx++;
        continue;
      }

      // Explicit URL flag
      if (t === "--url" && argv[idx + 1]) {
        possibleUrls.push(stripOuterQuotes(argv[idx + 1]));
        idx++;
        continue;
      }

      // URL candidates
      if (/^https?:\/\//i.test(t)) {
        possibleUrls.push(stripOuterQuotes(t));
        continue;
      }
    }

    if (bodyParts.length === 1) {
      result.body = bodyParts[0];
    } else if (bodyParts.length > 1) {
      // If multiple -d flags are used, treat as form-encoded by default.
      result.body = bodyParts.join("&");
    }

    // Match curl's default: if no explicit -X/--request is provided and no body data exists,
    // curl defaults to GET (otherwise it defaults to POST when -d/--data is used).
    if (!explicitMethod && bodyParts.length === 0) {
      result.method = "GET";
    }

    const url =
      possibleUrls.find((u) => /^https?:\/\//i.test(u)) ??
      possibleUrls[0] ??
      "";

    if (url) {
      result.url = url;
      result.success = true;
    } else {
      result.error = "Could not extract URL from cURL command";
    }

    return result;
  } catch (error) {
    return {
      ...result,
      success: false,
      error: error instanceof Error ? error.message : "Failed to parse cURL command",
    };
  }
}

/**
 * Format body as pretty-printed JSON if it's valid JSON
 */
export function formatBodyAsJson(body: string): string {
  if (!body) return "";

  try {
    const parsed = JSON.parse(body);
    return JSON.stringify(parsed, null, 2);
  } catch {
    // Not valid JSON, return as-is
    return body;
  }
}

/**
 * Extract column placeholders from body string
 * E.g., "{{name}}" -> ["name"], "{{name?}}" -> ["name"]
 */
export function extractColumnPlaceholders(body: string): string[] {
  const placeholderRegex = /\{\{([^}]+)\}\}/g;
  const placeholders: string[] = [];
  let match;

  while ((match = placeholderRegex.exec(body)) !== null) {
    // Remove trailing ? if present (for optional columns)
    placeholders.push(match[1].replace(/\?$/, ''));
  }

  return [...new Set(placeholders)]; // Remove duplicates
}

/**
 * Validate if a string is a valid cURL command
 */
export function isCurlCommand(str: string): boolean {
  if (!str || typeof str !== "string") return false;

  const normalized = str.trim().toLowerCase();
  return normalized === "curl" || normalized.startsWith("curl ");
}
