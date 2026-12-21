#!/usr/bin/env bash
# Validate agent skills under docs/public/mcp-skills/*/SKILL.md against the
# registered texau-mcp tools and environment variables.
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
SKILLS_DIR="$ROOT/docs/public/mcp-skills"
BRIDGE_DIR="$ROOT/services/backend/mcpbridge"
CMD_DIR="$ROOT/services/backend/cmd/texau-mcp"

if [ ! -d "$SKILLS_DIR" ]; then
  echo "check-mcp-skills: missing $SKILLS_DIR" >&2
  exit 1
fi

# Collect registered MCP tool names from non-test Go files in mcpbridge/.
registered_tools=$(
  for f in "$BRIDGE_DIR"/tools*.go; do
    case "$f" in (*_test.go) continue ;; esac
    awk '
      /Name:[[:space:]]*"[a-z][a-z0-9_]*"/ {
        line = $0
        sub(/^.*Name:[[:space:]]*"/, "", line)
        sub(/".*$/, "", line)
        print line
      }
    ' "$f"
  done | sort -u
)

# Collect TEXAU_* environment variables referenced in mcpbridge/ or cmd/texau-mcp/.
registered_envs=$(
  grep -rohE 'TEXAU_[A-Z0-9_]+' "$BRIDGE_DIR" "$CMD_DIR" | sort -u
)

fail=0
count=0

for skill_file in "$SKILLS_DIR"/*/SKILL.md; do
  [ -f "$skill_file" ] || continue
  count=$((count + 1))
  folder="$(basename "$(dirname "$skill_file")")"
  rel="docs/public/mcp-skills/$folder/SKILL.md"

  # 1. Check YAML frontmatter delimiters and extract name / description / body lines.
  first_line="$(head -n 1 "$skill_file")"
  if [ "$first_line" != "---" ]; then
    echo "FAIL $rel: missing opening --- frontmatter delimiter" >&2
    fail=1
    continue
  fi

  close_line="$(awk 'NR > 1 && $0 == "---" { print NR; exit }' "$skill_file")"
  if [ -z "$close_line" ]; then
    echo "FAIL $rel: missing closing --- frontmatter delimiter" >&2
    fail=1
    continue
  fi

  frontmatter="$(sed -n "2,$((close_line - 1))p" "$skill_file")"
  fm_name="$(printf '%s\n' "$frontmatter" | sed -n 's/^name:[[:space:]]*//p' | head -n 1 | sed 's/^["'\'']//;s/["'\'']$//;s/[[:space:]]*$//')"
  fm_desc="$(printf '%s\n' "$frontmatter" | sed -n 's/^description:[[:space:]]*//p' | head -n 1 | sed 's/[[:space:]]*$//')"

  if [ -z "$fm_name" ]; then
    echo "FAIL $rel: frontmatter missing name" >&2
    fail=1
  elif [ "$fm_name" != "$folder" ]; then
    echo "FAIL $rel: frontmatter name '$fm_name' does not match folder '$folder'" >&2
    fail=1
  fi

  if [ -z "$fm_desc" ]; then
    echo "FAIL $rel: frontmatter missing description" >&2
    fail=1
  fi

  # 2. Check body line count (<= 300 lines).
  total_lines="$(wc -l < "$skill_file" | tr -d ' ')"
  body_lines=$((total_lines - close_line))
  if [ "$body_lines" -gt 300 ]; then
    echo "FAIL $rel: body has $body_lines lines (max 300)" >&2
    fail=1
  fi

  # 3. Check tool names from "Tools used:" line and "`<name>` tool" mentions.
  mentioned_tools=$(
    {
      # From "Tools used: a, b, c" (with or without backticks)
      sed -n 's/^Tools used:[[:space:]]*//p' "$skill_file" \
        | tr ',' '\n' \
        | sed 's/`//g;s/^[[:space:]]*//;s/[[:space:]]*$//' \
        | grep -v '^$' || true
      # From "`word` tool"
      grep -oE '`[a-zA-Z0-9_-]+`[[:space:]]+tool\b' "$skill_file" \
        | sed 's/^`//;s/`[[:space:]]*tool$//' || true
    } | sort -u
  )

  if [ -z "$mentioned_tools" ]; then
    echo "FAIL $rel: no tools listed in 'Tools used:' or mentioned as '\`<name>\` tool'" >&2
    fail=1
  else
    while IFS= read -r tool; do
      [ -n "$tool" ] || continue
      if ! printf '%s\n' "$registered_tools" | grep -qx "$tool"; then
        echo "FAIL $rel: unregistered tool '$tool'" >&2
        fail=1
      fi
    done <<< "$mentioned_tools"
  fi

  # 4. Check TEXAU_* environment variables.
  mentioned_envs=$(grep -oE 'TEXAU_[A-Z0-9_]+' "$skill_file" | sort -u || true)
  if [ -n "$mentioned_envs" ]; then
    while IFS= read -r env_var; do
      [ -n "$env_var" ] || continue
      if ! printf '%s\n' "$registered_envs" | grep -qx "$env_var"; then
        echo "FAIL $rel: unknown environment variable '$env_var'" >&2
        fail=1
      fi
    done <<< "$mentioned_envs"
  fi

  echo "OK   $rel (body: $body_lines lines)"
done

if [ "$count" -eq 0 ]; then
  echo "check-mcp-skills: no SKILL.md files found under $SKILLS_DIR" >&2
  exit 1
fi

# 5. The bridge serves the skills as MCP prompts from a generated copy under mcpbridge/skills.
#    It must hold exactly these SKILL.md files, byte for byte.
EMBED_DIR="$BRIDGE_DIR/skills"
for skill_file in "$SKILLS_DIR"/*/SKILL.md; do
  folder="$(basename "$(dirname "$skill_file")")"
  if ! cmp -s "$skill_file" "$EMBED_DIR/$folder/SKILL.md"; then
    echo "FAIL services/backend/mcpbridge/skills/$folder/SKILL.md differs from the docs: run 'cd services/backend && go generate ./mcpbridge'" >&2
    fail=1
  fi
done
for embedded in "$EMBED_DIR"/*/SKILL.md; do
  [ -f "$embedded" ] || continue
  folder="$(basename "$(dirname "$embedded")")"
  if [ ! -f "$SKILLS_DIR/$folder/SKILL.md" ]; then
    echo "FAIL services/backend/mcpbridge/skills/$folder has no docs skill: run 'cd services/backend && go generate ./mcpbridge'" >&2
    fail=1
  fi
done

# 6. Every code-like identifier the docs and skills name in backticks (error codes, argument
#    names, result fields: snake_case or camelCase) must appear as a quoted string in the
#    bridge's non-test Go code. A few names belong to other systems and are listed here.
external_ids="company_domain mcpServers"
bridge_has() {
  grep -rqF --include='*.go' --exclude='*_test.go' --exclude-dir=fakeapi -e "$1" "$BRIDGE_DIR" "$CMD_DIR"
}
id_count=0
for doc in "$ROOT/docs/public/mcp.md" "$SKILLS_DIR"/*/SKILL.md; do
  ids=$(grep -oE '`[a-z][a-z0-9]*(_[a-z0-9]+)+`|`[a-z]+[A-Z][A-Za-z0-9]*`' "$doc" | tr -d '`' | sort -u || true)
  while IFS= read -r id; do
    [ -n "$id" ] || continue
    id_count=$((id_count + 1))
    case " $external_ids " in *" $id "*) continue ;; esac
    if ! bridge_has "\"$id\"" && ! bridge_has "\"$id:" && ! bridge_has "json:\"$id"; then
      echo "FAIL ${doc#"$ROOT"/}: names \`$id\`, which the bridge code does not use" >&2
      fail=1
    fi
  done <<< "$ids"
done
echo "OK   $id_count code identifiers in mcp.md and the skills exist in the bridge"

if [ "$fail" -ne 0 ]; then
  echo "check-mcp-skills: failed" >&2
  exit 1
fi

echo "check-mcp-skills: ok ($count skills checked)"
