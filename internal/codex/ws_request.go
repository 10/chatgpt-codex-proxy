package codex

import "chatgpt-codex-proxy/internal/turn"

func WSCreatePayload(r turn.NormalizedRequest) map[string]any {
	payload := map[string]any{
		"type":         "response.create",
		"model":        r.Model,
		"input":        inputList(r.Input),
		"instructions": r.Instructions,
	}
	if len(r.Tools) > 0 {
		payload["tools"] = r.Tools
	}
	if len(r.ToolChoice) > 0 {
		payload["tool_choice"] = r.ToolChoice
	}
	if r.Text != nil {
		payload["text"] = r.Text
	}
	if r.Reasoning != nil {
		payload["reasoning"] = wireReasoning(r.Reasoning)
	}
	if r.ServiceTier != "" {
		payload["service_tier"] = r.ServiceTier
	}
	if r.PreviousResponseID != "" {
		payload["previous_response_id"] = r.PreviousResponseID
	}
	if r.PromptCacheKey != "" {
		payload["prompt_cache_key"] = r.PromptCacheKey
	}
	if len(r.Include) > 0 {
		payload["include"] = append([]string(nil), r.Include...)
	}
	if r.ParallelToolCalls != nil {
		payload["parallel_tool_calls"] = *r.ParallelToolCalls
	}
	if r.Generate != nil {
		payload["generate"] = *r.Generate
	}
	return payload
}

// Codex catalogs advertise two efforts that are client-side names the Responses
// API does not know. Codex CLI sends "persistent" as "disabled". It turns "ultra"
// into task delegation plus a native effort; without delegation, that is "max".
func wireReasoning(reasoning *turn.Reasoning) *turn.Reasoning {
	if reasoning == nil {
		return nil
	}
	wire := *reasoning
	switch wire.Effort {
	case "persistent":
		wire.Effort = "disabled"
	case "ultra":
		wire.Effort = "max"
	}
	return &wire
}

// Codex rejects `"input": null`; Codex CLI's generate=false warm-up sends `[]`.
func inputList(input []turn.InputItem) []turn.InputItem {
	if input == nil {
		return []turn.InputItem{}
	}
	return input
}
