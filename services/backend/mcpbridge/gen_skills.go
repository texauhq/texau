//go:build ignore

// gen_skills copies docs/public/mcp-skills/*/SKILL.md, the canonical skills, to
// mcpbridge/skills, which the bridge embeds and serves as MCP prompts. Run it with
// `go generate ./mcpbridge` from services/backend after changing a skill.
package main

import (
	"os"
	"path/filepath"

	"github.com/sirupsen/logrus"
)

func main() {
	logger := logrus.New()
	src := filepath.Join("..", "..", "..", "docs", "public", "mcp-skills")
	dst := "skills"
	files, err := filepath.Glob(filepath.Join(src, "*", "SKILL.md"))
	if err != nil || len(files) == 0 {
		logger.WithFields(logrus.Fields{"src": src}).Fatal("no skills found")
	}
	if err := os.RemoveAll(dst); err != nil {
		logger.WithFields(logrus.Fields{"error": err.Error()}).Fatal("remove old copy")
	}
	for _, f := range files {
		name := filepath.Base(filepath.Dir(f))
		raw, err := os.ReadFile(f)
		if err != nil {
			logger.WithFields(logrus.Fields{"file": f, "error": err.Error()}).Fatal("read skill")
		}
		if err := os.MkdirAll(filepath.Join(dst, name), 0o755); err != nil {
			logger.WithFields(logrus.Fields{"error": err.Error()}).Fatal("create folder")
		}
		if err := os.WriteFile(filepath.Join(dst, name, "SKILL.md"), raw, 0o644); err != nil {
			logger.WithFields(logrus.Fields{"error": err.Error()}).Fatal("write skill")
		}
	}
	logger.WithFields(logrus.Fields{"skills": len(files)}).Info("skills copied")
}
