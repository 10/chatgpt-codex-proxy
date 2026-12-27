package models

var bootstrapReasoningEfforts = []ReasoningEffort{
	{ReasoningEffort: "low", Description: "Fastest responses"},
	{ReasoningEffort: "medium", Description: "Balanced"},
	{ReasoningEffort: "high", Description: "Greater reasoning depth"},
	{ReasoningEffort: "xhigh", Description: "Extra high reasoning depth"},
}

// Codex limits differ from the public API. Order and values follow the live
// Codex catalog of 2026-12-26, which is newer than the one bundled with
// openai/codex rust-v0.180.0. Codex retired GPT-5.6 Sol and Terra on 2026-12-23
// but still serves them, so they stay routable and hidden as they are upstream.
// Fetched account metadata takes precedence.
var bootstrapEntries = []Entry{
	withAudioInput(bootstrapEntry("gpt-6.3-astra", true, "medium", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
		ReasoningEffort{ReasoningEffort: "persistent", Description: "Keep working on long-running tasks"},
	)),
	bootstrapEntry("gpt-6.2-astra", false, "low", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	),
	bootstrapEntry("gpt-6.2-sol", false, "low", 500000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	),
	bootstrapEntry("gpt-6.1-terra", false, "low", 500000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	),
	bootstrapEntry("gpt-6.1-sol", false, "low", 500000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	),
	bootstrapEntry("gpt-6-astra", false, "medium", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	),
	bootstrapEntry("gpt-6-sol", false, "medium", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	),
	bootstrapEntry("gpt-6-luna", false, "medium", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
	),
	hidden(bootstrapEntry("gpt-5.6-sol", false, "low", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	)),
	hidden(bootstrapEntry("gpt-5.6-terra", false, "medium", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
		ReasoningEffort{ReasoningEffort: "ultra", Description: "Maximum reasoning with automatic task delegation"},
	)),
	bootstrapEntry("gpt-5.6-luna", false, "medium", 272000, 872000,
		ReasoningEffort{ReasoningEffort: "max", Description: "Maximum reasoning depth for the hardest problems"},
	),
}

func withAudioInput(entry Entry) Entry {
	entry.InputModalities = append(entry.InputModalities, "audio")
	return entry
}

func hidden(entry Entry) Entry {
	entry.Hidden = true
	return entry
}

func bootstrapEntry(id string, isDefault bool, defaultReasoningEffort string, contextWindow, maxContextWindow int, additionalEfforts ...ReasoningEffort) Entry {
	efforts := append([]ReasoningEffort(nil), bootstrapReasoningEfforts...)
	efforts = append(efforts, additionalEfforts...)
	return Entry{
		ID:                        id,
		DisplayName:               id,
		Description:               "Bootstrap fallback model catalog entry",
		ContextWindow:             contextWindow,
		MaxContextWindow:          maxContextWindow,
		IsDefault:                 isDefault,
		DefaultReasoningEffort:    defaultReasoningEffort,
		SupportedReasoningEfforts: efforts,
		InputModalities:           []string{"text", "image"},
	}
}

func BootstrapEntries() []Entry {
	entries := cloneEntries(bootstrapEntries)
	for index := range entries {
		entries[index].Priority = index + 1
	}
	return entries
}
