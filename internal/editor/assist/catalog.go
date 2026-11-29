package assist

import (
	"context"
	"strings"

	"github.com/outsideris/retrotech/internal/llmgateway"
)

// Catalog is what the pickers offer, built from the gateway's GET /v1/models
// each time a picker loads, so a new model or CLI upgrade needs no change
// here. The default pick is a tier; "직접 선택" switches to Models.
type Catalog struct {
	DefaultTier string      `json:"defaultTier"`
	Tiers       []TierInfo  `json:"tiers"`
	Models      []ModelInfo `json:"models"`
	// Problems are provider-level errors the gateway reported (a CLI that is
	// missing or whose model list could not be read), for the picker to show.
	Problems []string `json:"problems,omitempty"`
}

// TierInfo is one tier option. Label is the tier's English name ("Frontier"),
// not the gateway's Korean label: the user found 최상/최고 harder to tell apart
// (2026-11-29). Candidates are the models it would try on this
// Mac, in order ("Opus 5.5 high"), so the picker can say what a tier means
// today and what it falls back to; one the gateway is skipping for a usage
// limit says until when.
type TierInfo struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Candidates []string `json:"candidates"`
}

// ModelInfo is one "직접 선택" model. Model is the value to send as
// Choice.Model: the family, so the pick follows new versions, unless two
// offered models share a family, when the later one is pinned by its ID.
type ModelInfo struct {
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Label    string   `json:"label"`
	Efforts  []string `json:"efforts"`
	IsNew    bool     `json:"isNew,omitempty"`
}

// LoadCatalog reads the gateway's model list. Only models the gateway marks
// visible and allowed are offered.
func LoadCatalog(ctx context.Context, gw *llmgateway.Client) (Catalog, error) {
	m, err := gw.Models(ctx)
	if err != nil {
		return Catalog{}, err
	}
	return catalogFrom(m), nil
}

func catalogFrom(m *llmgateway.Models) Catalog {
	c := Catalog{DefaultTier: m.DefaultTier, Tiers: []TierInfo{}, Models: []ModelInfo{}}
	names := map[string]string{} // model ID -> display name
	for _, p := range m.Providers {
		if p.Error != "" {
			c.Problems = append(c.Problems, p.ID+": "+p.Error)
		}
		seen := map[string]bool{}
		for _, mod := range p.Models {
			names[mod.ID] = mod.DisplayName
			if !mod.Visible || !mod.Allowed {
				continue
			}
			value := mod.Family
			if value == "" || seen[value] {
				value = mod.ID
			}
			seen[value] = true
			efforts := mod.Efforts
			if efforts == nil {
				efforts = []string{}
			}
			c.Models = append(c.Models, ModelInfo{Provider: p.ID, Model: value, Label: mod.DisplayName, Efforts: efforts, IsNew: mod.IsNew})
		}
	}
	for _, t := range m.Tiers {
		info := TierInfo{ID: t.ID, Label: tierLabel(t.ID), Candidates: []string{}}
		for _, cand := range t.Candidates {
			if cand.Model == "" {
				continue // not on this Mac, or denied by the gateway's policy
			}
			name := names[cand.Model]
			if name == "" {
				name = cand.Model
			}
			label := strings.TrimSpace(name + " " + cand.Effort)
			if cand.LimitedUntil != nil {
				label += " (한도 " + cand.LimitedUntil.Local().Format("1/2 15:04") + "까지)"
			}
			info.Candidates = append(info.Candidates, label)
		}
		c.Tiers = append(c.Tiers, info)
	}
	return c
}

// tierLabel is the English name the pickers show for a tier id.
func tierLabel(id string) string {
	if id == "" {
		return id
	}
	return strings.ToUpper(id[:1]) + id[1:]
}
