package services

import (
	"encoding/json"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const (
	// richAPIEmailFinderLinkedinActionID is texau-email-finder-linkedin, the RichAPI email finder.
	richAPIEmailFinderLinkedinActionID = "019dde20-d7b3-70f5-b9d0-67e9d065a885"
	// workEmailWaterfallTemplateID is the system "Work Email Finder" waterfall (db/migrations/0058).
	workEmailWaterfallTemplateID = "019e0056-0000-7000-8000-000000000001"
	// workEmailLinkedinActionID is texau-work-email-linkedin, the waterfall's first provider.
	workEmailLinkedinActionID = "019e0056-0000-7000-8000-000000000002"
)

// errUseWorkEmailWaterfall is what a hosted user sees. It names no provider.
func errUseWorkEmailWaterfall() error {
	return backenderr.NewValidationError("Use the Work Email Finder waterfall to find an email from a LinkedIn URL.", nil)
}

// refuseStandaloneEmailFinder keeps hosted email searches by LinkedIn URL on the Work Email
// Finder waterfall (AI Ark first, RichAPI second). A column that runs the RichAPI finder on
// its own, outside a waterfall, is refused. The web menu, MCP add_column and the API all
// create columns through here.
func (s *service) refuseStandaloneEmailFinder(column *models.TableColumn, actionID, groupID, parentID *string) error {
	if s.config == nil || !s.config.Features.PlatformProvidersEnabled {
		return nil
	}
	var after models.TableColumn
	if column != nil {
		after = *column
	}
	if actionID != nil {
		after.ActionID = actionID
	}
	if groupID != nil {
		after.WaterfallGroupID = groupID
	}
	if parentID != nil {
		after.ParentColumnID = parentID
	}
	standalone := func(c *models.TableColumn) bool {
		// EqualFold: the database matches a UUID in any letter case.
		return c.ActionID != nil && strings.EqualFold(*c.ActionID, richAPIEmailFinderLinkedinActionID) && !isWaterfallProviderColumn(c)
	}
	// A column that already runs the finder on its own (made before this rule) stays editable:
	// a rename or a new mapping does not make it one.
	if !standalone(&after) || (column != nil && standalone(column)) {
		return nil
	}
	return errUseWorkEmailWaterfall()
}

// refuseEmailFinderOutsideWorkEmailWaterfall is the same rule for a waterfall a hosted user
// builds: a waterfall of the finder alone is a standalone finder with a group around it, so
// the finder may only come after the Work Email Finder's first provider.
func (s *service) refuseEmailFinderOutsideWorkEmailWaterfall(sequences []requests.WaterfallActionSequence) error {
	if s.config == nil || !s.config.Features.PlatformProvidersEnabled {
		return nil
	}
	finder, first := 0, 0
	for _, seq := range sequences {
		switch {
		case strings.EqualFold(seq.ActionID, richAPIEmailFinderLinkedinActionID):
			finder = seq.SequenceOrder
		case strings.EqualFold(seq.ActionID, workEmailLinkedinActionID):
			first = seq.SequenceOrder
		}
	}
	if finder == 0 || (first != 0 && first < finder) {
		return nil
	}
	return errUseWorkEmailWaterfall()
}

// useWorkEmailWaterfallInTemplate rewrites template nodes that run the RichAPI email finder
// on its own into the Work Email Finder waterfall. It returns the nodes unchanged when there
// is nothing to rewrite or they do not parse.
func useWorkEmailWaterfallInTemplate(nodesJSON string) string {
	var nodes []map[string]any
	// UseNumber: every node is written back, and a float64 would round a long integer.
	dec := json.NewDecoder(strings.NewReader(nodesJSON))
	dec.UseNumber()
	if err := dec.Decode(&nodes); err != nil || dec.More() {
		return nodesJSON
	}
	changed := false
	for _, n := range nodes {
		cfg, _ := n["column_config"].(map[string]any)
		if id, _ := cfg["action_id"].(string); !strings.EqualFold(id, richAPIEmailFinderLinkedinActionID) {
			continue
		}
		cfg["action_id"] = nil
		cfg["waterfall_template_id"] = workEmailWaterfallTemplateID
		n["processor_type"] = "waterfall"
		changed = true
	}
	if !changed {
		return nodesJSON
	}
	out, err := json.Marshal(nodes)
	if err != nil {
		return nodesJSON
	}
	return string(out)
}
