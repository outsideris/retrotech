package assist

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/outsideris/retrotech/internal/llmgateway"
	"github.com/outsideris/retrotech/internal/llmgateway/gatewaytest"
)

// The pickers offer what the gateway offers: visible, allowed models (Fable
// included), each tier's candidates on this Mac, and provider problems.
func TestLoadCatalogFollowsTheGatewayList(t *testing.T) {
	gw := gatewaytest.New(t)
	c, err := LoadCatalog(t.Context(), gw.Client())
	if err != nil {
		t.Fatal(err)
	}
	if c.DefaultTier != "standard" {
		t.Errorf("defaultTier = %q", c.DefaultTier)
	}
	var models []string
	for _, m := range c.Models {
		models = append(models, m.Provider+":"+m.Model+"="+m.Label)
	}
	want := []string{
		"claude:opus=Opus 5.5",
		"claude:fable=Fable 5.2",
		"codex:sol=GPT-6.2-Sol",
		"codex:terra=GPT-6.1 Terra",
		"codex:gpt-6.1-sol=GPT-6.1-Sol", // second sol: pinned by ID so both stay pickable
	}
	if !reflect.DeepEqual(models, want) {
		t.Errorf("models = %v, want %v (hidden Opus 5 and denied Luna left out)", models, want)
	}
	if got := c.Models[4].Efforts; !reflect.DeepEqual(got, []string{"low", "high"}) {
		t.Errorf("efforts = %v", got)
	}
	if !c.Models[3].IsNew {
		t.Error("Terra lost its new-model mark")
	}

	tiers := map[string][]string{}
	var order []string
	for _, tier := range c.Tiers {
		tiers[tier.ID] = tier.Candidates
		order = append(order, tier.ID+"="+tier.Label)
	}
	if !reflect.DeepEqual(order, []string{"frontier=Frontier", "deep=Deep", "standard=Standard", "light=Light"}) {
		t.Errorf("tiers = %v", order)
	}
	if got := tiers["standard"]; !reflect.DeepEqual(got, []string{"Opus 5.5 high", "GPT-6.2-Sol high"}) {
		t.Errorf("standard = %v", got)
	}
	if got := tiers["frontier"]; len(got) != 2 || !strings.HasPrefix(got[0], "Fable 5.2 max (한도 ") || got[1] != "Opus 5.5 max" {
		t.Errorf("frontier = %v", got)
	}
	if got := tiers["light"]; !reflect.DeepEqual(got, []string{"GPT-6.1 Terra ultra"}) {
		t.Errorf("light = %v (a candidate missing on this Mac is left out)", got)
	}
	if !reflect.DeepEqual(c.Problems, []string{"codex: 목록을 다시 읽지 못했습니다"}) {
		t.Errorf("problems = %v", c.Problems)
	}
}

// Empty lists serialize as [], so the UI can map over them without guards.
func TestCatalogSerializesEmptyListsAsArrays(t *testing.T) {
	c := catalogFrom(&llmgateway.Models{DefaultTier: "standard"})
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"defaultTier":"standard","tiers":[],"models":[]}` {
		t.Errorf("json = %s", got)
	}
}

func TestLoadCatalogReportsAGatewayThatIsOff(t *testing.T) {
	if _, err := LoadCatalog(t.Context(), llmgateway.New(gatewaytest.Off(t))); !strings.Contains(ErrorMessage(err), "llm-gateway가 실행 중이 아닙니다") {
		t.Errorf("err = %v", err)
	}
}
