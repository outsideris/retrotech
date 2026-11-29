package assist

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/outsideris/retrotech/internal/llmgateway"
)

// ResearchTimeoutSec is the research reader's limit per run: the gateway's
// maximum, since a question that opens several original sources takes long.
const ResearchTimeoutSec = 900

// RunResearch asks the gateway for one source-checked web investigation and
// returns the structured result as JSON text. The gateway runs the CLI with
// web search and nothing else (no shell, files, MCP or sub-agents) and checks
// the answer against schema, so the caller, not the model, owns every report
// and skill write.
func RunResearch(ctx context.Context, gw *llmgateway.Client, prompt string, choice Choice, schema string) (string, Meta, error) {
	res, meta, err := Run(ctx, gw, Call{Feature: "research", Choice: choice, Prompt: prompt, Web: "search", Schema: json.RawMessage(schema), TimeoutSec: ResearchTimeoutSec})
	if err != nil {
		return "", meta, err
	}
	if len(res.JSON) == 0 || string(res.JSON) == "null" {
		return "", meta, errors.New("AI에서 구조화된 조사 결과를 받지 못했습니다")
	}
	return string(res.JSON), meta, nil
}
