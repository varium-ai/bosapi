package reasoningmapping

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// CapabilityKeyEfforts stores the client-visible efforts supported by one model.
	CapabilityKeyEfforts = "reasoning_efforts"
	// CapabilityKeyDefaultEffort stores the preferred effort for one model.
	CapabilityKeyDefaultEffort = "default_reasoning_effort"
	// CapabilityKeyReasoning stores the existing model reasoning flag.
	CapabilityKeyReasoning = "reasoning"
	// MaxModelEfforts bounds the number of configured efforts.
	MaxModelEfforts = 8
)

// ErrInvalidModelReasoningEfforts signals a rejected model effort configuration.
var ErrInvalidModelReasoningEfforts = errors.New("invalid model reasoning efforts")

// efforts lists the recognized reasoning effort levels.
var efforts = map[string]struct{}{
	"none":    {},
	"minimal": {},
	"low":     {},
	"medium":  {},
	"high":    {},
	"xhigh":   {},
	"max":     {},
	"ultra":   {},
}

// IsValidEffort reports whether value is a recognized lowercase reasoning effort.
func IsValidEffort(value string) bool {
	_, ok := efforts[value]
	return ok
}

// ModelEfforts describes a configured reasoning-effort capability. Present is
// false when the stored capabilities omit reasoning_efforts, which means the
// capability is unknown rather than empty.
type ModelEfforts struct {
	Efforts        []string
	Default        string
	Present        bool
	DefaultPresent bool
}

// ParseModelEfforts reads and validates model-level effort capabilities.
func ParseModelEfforts(capabilities map[string]any) (ModelEfforts, error) {
	result := ModelEfforts{}
	if capabilities == nil {
		return result, nil
	}
	if raw, present := capabilities[CapabilityKeyEfforts]; present {
		values, err := parseEffortList(raw)
		if err != nil {
			return result, err
		}
		result.Efforts = values
		result.Present = true
	}
	if raw, present := capabilities[CapabilityKeyDefaultEffort]; present {
		value, ok := raw.(string)
		if !ok {
			return result, fmt.Errorf("%w: %s must be a string", ErrInvalidModelReasoningEfforts, CapabilityKeyDefaultEffort)
		}
		value = strings.ToLower(strings.TrimSpace(value))
		if !IsValidEffort(value) {
			return result, fmt.Errorf("%w: unknown default effort %q", ErrInvalidModelReasoningEfforts, value)
		}
		if result.Present {
			found := false
			for _, effort := range result.Efforts {
				if effort == value {
					found = true
					break
				}
			}
			if !found {
				return result, fmt.Errorf("%w: default effort %q is not in %s", ErrInvalidModelReasoningEfforts, value, CapabilityKeyEfforts)
			}
		}
		result.Default = value
		result.DefaultPresent = true
	}
	return result, nil
}

// NormalizeModelCapabilities normalizes model-level effort fields in-place.
func NormalizeModelCapabilities(capabilities map[string]any) error {
	if capabilities == nil {
		return nil
	}
	if err := NormalizeAnthropicThinkingBudgets(capabilities); err != nil {
		return err
	}
	config, err := ParseModelEfforts(capabilities)
	if err != nil {
		return err
	}
	reasoning, reasoningPresent := capabilities[CapabilityKeyReasoning].(bool)
	if config.Present {
		if len(config.Efforts) == 0 {
			if reasoningPresent && reasoning {
				return fmt.Errorf("%w: empty %s is incompatible with reasoning=true", ErrInvalidModelReasoningEfforts, CapabilityKeyEfforts)
			}
			capabilities[CapabilityKeyEfforts] = []string{}
			capabilities[CapabilityKeyReasoning] = false
		} else {
			if reasoningPresent && !reasoning {
				return fmt.Errorf("%w: non-empty %s is incompatible with reasoning=false", ErrInvalidModelReasoningEfforts, CapabilityKeyEfforts)
			}
			capabilities[CapabilityKeyEfforts] = config.Efforts
			capabilities[CapabilityKeyReasoning] = true
		}
	} else if reasoningPresent && !reasoning {
		capabilities[CapabilityKeyEfforts] = []string{}
	}
	if budgets, present, err := ParseAnthropicThinkingBudgets(capabilities); err != nil {
		return err
	} else if present && config.Present {
		for effort := range budgets {
			allowed := false
			for _, value := range config.Efforts {
				allowed = allowed || effort == value
			}
			if !allowed {
				return fmt.Errorf("%w: anthropic thinking budget effort %q is not in %s", ErrInvalidModelReasoningEfforts, effort, CapabilityKeyEfforts)
			}
		}
	}
	if config.DefaultPresent {
		if !config.Present {
			return fmt.Errorf("%w: %s requires %s", ErrInvalidModelReasoningEfforts, CapabilityKeyDefaultEffort, CapabilityKeyEfforts)
		}
		if len(config.Efforts) == 0 {
			return fmt.Errorf("%w: %s cannot be configured for an empty effort list", ErrInvalidModelReasoningEfforts, CapabilityKeyDefaultEffort)
		}
		for _, value := range config.Efforts {
			if value == config.Default {
				capabilities[CapabilityKeyDefaultEffort] = config.Default
				return nil
			}
		}
		return fmt.Errorf("%w: default effort %q is not in %s", ErrInvalidModelReasoningEfforts, config.Default, CapabilityKeyEfforts)
	}
	return nil
}

// ResolveConfiguredEffort validates effort against one model's configured
// efforts. When the configuration is present but the effort is not allowed,
// the configured default is used. A false result means the caller must keep
// the original value because no safe default is available.
func ResolveConfiguredEffort(effort string, config ModelEfforts) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(effort))
	if !config.Present {
		return normalized, true
	}
	for _, allowed := range config.Efforts {
		if normalized == allowed {
			return normalized, true
		}
	}
	if config.DefaultPresent && config.Default != "" {
		return config.Default, true
	}
	return normalized, false
}

// AggregateModelEfforts intersects effort capabilities across all channels for
// the same public model. A missing configuration makes the aggregate unknown.
func AggregateModelEfforts(capabilities ...map[string]any) ModelEfforts {
	if len(capabilities) == 0 {
		return ModelEfforts{}
	}
	var first ModelEfforts
	var defaults []string
	defaultsKnown := true
	for _, capabilities := range capabilities {
		config, err := ParseModelEfforts(capabilities)
		if err != nil || !config.Present {
			return ModelEfforts{}
		}
		if !first.Present {
			first = config
		} else if len(config.Efforts) == 0 || len(first.Efforts) == 0 {
			first.Efforts = []string{}
		} else {
			intersected := make([]string, 0, len(first.Efforts))
			for _, value := range first.Efforts {
				for _, candidate := range config.Efforts {
					if value == candidate {
						intersected = append(intersected, value)
						break
					}
				}
			}
			first.Efforts = intersected
		}
		if config.DefaultPresent {
			defaults = append(defaults, config.Default)
		} else {
			defaultsKnown = false
		}
	}
	first.Present = true
	if defaultsKnown && len(defaults) > 0 {
		for _, value := range defaults {
			if value != defaults[0] {
				defaultsKnown = false
				break
			}
		}
		if defaultsKnown {
			first.Default = defaults[0]
			first.DefaultPresent = true
		} else {
			first.DefaultPresent = false
			first.Default = ""
		}
	} else {
		first.DefaultPresent = false
		first.Default = ""
	}
	return first
}

func parseEffortList(raw any) ([]string, error) {
	var values []string
	switch typed := raw.(type) {
	case []string:
		values = typed
	case []any:
		values = make([]string, 0, len(typed))
		for _, item := range typed {
			value, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%w: %s must contain only strings", ErrInvalidModelReasoningEfforts, CapabilityKeyEfforts)
			}
			values = append(values, value)
		}
	default:
		return nil, fmt.Errorf("%w: %s must be a string array", ErrInvalidModelReasoningEfforts, CapabilityKeyEfforts)
	}
	if len(values) > MaxModelEfforts {
		return nil, fmt.Errorf("%w: %s supports at most %d values", ErrInvalidModelReasoningEfforts, CapabilityKeyEfforts, MaxModelEfforts)
	}
	normalized := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if !IsValidEffort(value) {
			return nil, fmt.Errorf("%w: unknown effort %q", ErrInvalidModelReasoningEfforts, value)
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	return normalized, nil
}
