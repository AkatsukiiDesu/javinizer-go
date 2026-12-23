package translation

import (
	"errors"
	"net/url"
	"strings"

	"github.com/javinizer/javinizer-go/internal/config"
)

// openAICompatibleThinkingStrategy represents a strategy for enabling/disabling
// thinking mode on OpenAI-compatible backends (vLLM, Ollama, llama.cpp).
type openAICompatibleThinkingStrategy string

const (
	openAICompatibleThinkingStrategyChatTemplateKwargs openAICompatibleThinkingStrategy = "chat_template_kwargs"
	openAICompatibleThinkingStrategyReasoningEffort    openAICompatibleThinkingStrategy = "reasoning_effort"
	openAICompatibleThinkingStrategyEnableThinking     openAICompatibleThinkingStrategy = "enable_thinking"
	openAICompatibleThinkingStrategyNone               openAICompatibleThinkingStrategy = "none"
)

// buildOpenAICompatibleThinkingStrategies returns the ordered list of thinking
// strategies to try for the given backend type and configuration. The next one
// is only tried when the server rejects a request, so the first must be one the
// backend acts on. llama.cpp silently ignores a top-level enable_thinking.
func buildOpenAICompatibleThinkingStrategies(baseURL, _ string, cfg config.OpenAICompatibleTranslationConfig) []openAICompatibleThinkingStrategy {
	backend := cfg.NormalizedBackendType()
	if backend == "ollama" || (!isKnownBackendType(backend) && looksLikeOllamaBaseURL(baseURL)) {
		return []openAICompatibleThinkingStrategy{
			openAICompatibleThinkingStrategyReasoningEffort,
			openAICompatibleThinkingStrategyChatTemplateKwargs,
			openAICompatibleThinkingStrategyEnableThinking,
			openAICompatibleThinkingStrategyNone,
		}
	}
	return []openAICompatibleThinkingStrategy{
		openAICompatibleThinkingStrategyChatTemplateKwargs,
		openAICompatibleThinkingStrategyReasoningEffort,
		openAICompatibleThinkingStrategyEnableThinking,
		openAICompatibleThinkingStrategyNone,
	}
}

func isKnownBackendType(backend string) bool {
	switch backend {
	case "vllm", "ollama", "llama.cpp", "other":
		return true
	default:
		return false
	}
}

// applyOpenAICompatibleThinkingStrategy applies the given thinking strategy to
// an OpenAI chat request, returning a modified copy.
func applyOpenAICompatibleThinkingStrategy(base openAIChatRequest, strategy openAICompatibleThinkingStrategy, enabled bool) openAIChatRequest {
	req := base
	req.ChatTemplateKwargs = nil
	req.ReasoningEffort = ""
	req.EnableThinking = nil

	switch strategy {
	case openAICompatibleThinkingStrategyChatTemplateKwargs:
		req.ChatTemplateKwargs = map[string]any{
			"enable_thinking": enabled,
			"thinking":        enabled,
		}
	case openAICompatibleThinkingStrategyReasoningEffort:
		if enabled {
			req.ReasoningEffort = "medium"
		} else {
			req.ReasoningEffort = "none"
		}
	case openAICompatibleThinkingStrategyEnableThinking:
		req.EnableThinking = &enabled
	}

	return req
}

// isRetryableThinkingStrategyError checks whether a thinking strategy error
// is worth retrying with the next strategy.
func isRetryableThinkingStrategyError(err error) bool {
	var te *translationError
	if errors.As(err, &te) && te.Kind == TranslationErrorHTTPStatus {
		return te.StatusCode == 400 || te.StatusCode == 422
	}
	return false
}

// looksLikeOllamaBaseURL heuristically detects an Ollama server from its URL.
func looksLikeOllamaBaseURL(baseURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}

	host := strings.ToLower(parsed.Host)
	return strings.Contains(host, "ollama") || strings.HasSuffix(host, ":11434")
}
