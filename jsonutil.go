package bee

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// decodeJSON decodes one JSON value, keeping numbers as json.Number so version
// and progress values survive arbitrary backend formatting.
func decodeJSON(data []byte) (any, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty JSON payload")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

// decodeObject decodes a JSON object. A bare array is wrapped under "items" so
// tolerant callers can handle list-style responses.
func decodeObject(data []byte) (map[string]any, error) {
	value, err := decodeJSON(data)
	if err != nil {
		return nil, err
	}
	switch typed := value.(type) {
	case map[string]any:
		return typed, nil
	case []any:
		return map[string]any{"items": typed}, nil
	default:
		return nil, fmt.Errorf("expected a JSON object")
	}
}

// object converts a decoded value to an object.
func object(value any) (map[string]any, bool) {
	typed, ok := value.(map[string]any)
	return typed, ok
}

// objectAt returns a nested object.
func objectAt(m map[string]any, key string) (map[string]any, bool) {
	if m == nil {
		return nil, false
	}
	return object(m[key])
}

// str returns the first non-empty string value among keys. Numeric JSON values
// are converted to their textual form because some backends encode versions as
// numbers.
func str(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		value, ok := m[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case string:
			if typed != "" {
				return typed
			}
		case json.Number:
			return typed.String()
		case float64:
			return strconv.FormatFloat(typed, 'f', -1, 64)
		case bool:
			return strconv.FormatBool(typed)
		}
	}
	return ""
}

// boolean returns the first boolean value among keys and whether one was found.
func boolean(m map[string]any, keys ...string) (bool, bool) {
	if m == nil {
		return false, false
	}
	for _, key := range keys {
		value, ok := m[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case bool:
			return typed, true
		case string:
			parsed, err := strconv.ParseBool(strings.TrimSpace(typed))
			if err == nil {
				return parsed, true
			}
		}
	}
	return false, false
}

// integer returns the first integer value among keys. Numeric strings are
// accepted because some CLI payloads stringify counters.
func integer(m map[string]any, keys ...string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	for _, key := range keys {
		value, ok := m[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case json.Number:
			parsed, err := typed.Int64()
			if err == nil {
				return parsed, true
			}
			if asFloat, err := typed.Float64(); err == nil {
				return int64(asFloat), true
			}
		case float64:
			return int64(typed), true
		case int64:
			return typed, true
		case int:
			return int64(typed), true
		case string:
			parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
			if err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

// stringsAt returns a string slice stored under key. A single string is accepted
// for tolerant parsing.
func stringsAt(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	value, ok := m[key]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	case []string:
		return append([]string(nil), typed...)
	case string:
		if typed == "" {
			return nil
		}
		return []string{typed}
	default:
		return nil
	}
}

// objectsAt returns object entries stored under key. A single object is
// accepted for tolerant parsing.
func objectsAt(m map[string]any, key string) []map[string]any {
	if m == nil {
		return nil
	}
	value, ok := m[key]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case []any:
		result := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if entry, ok := object(item); ok {
				result = append(result, entry)
			}
		}
		return result
	case map[string]any:
		return []map[string]any{typed}
	default:
		return nil
	}
}

// anyObjectsAt is like objectsAt but falls back to a bare "items" array, which
// decodeObject produces for top-level JSON arrays.
func anyObjectsAt(m map[string]any, key string) []map[string]any {
	if entries := objectsAt(m, key); entries != nil {
		return entries
	}
	return objectsAt(m, "items")
}

// forEachJSONLine decodes newline-delimited JSON and invokes fn for each
// non-empty line. It is used for bee.stream and update progress streams.
func forEachJSONLine(reader io.Reader, fn func(map[string]any) error) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		entry, err := decodeObject(line)
		if err != nil {
			return fmt.Errorf("invalid JSON line %q: %w", truncate(string(line), 200), err)
		}
		if err := fn(entry); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return nil
}

// truncate shortens text for error messages.
func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "..."
}

// availableFromVersions reports whether the remote frontend or agent version
// differs from the local one, matching the ecosystem update rule.
func availableFromVersions(currentVersion, latestVersion, currentAgent, latestAgent string) bool {
	if latestVersion != "" && latestVersion != currentVersion {
		return true
	}
	if latestAgent != "" && latestAgent != currentAgent {
		return true
	}
	return false
}

// updateAvailability resolves the normalized availability flag. An explicit
// true is respected (a backend may know about a build-only update); an explicit
// false is corrected when the published frontend or agent version differs.
func updateAvailability(payload map[string]any, info UpdateInfo) bool {
	available, present := boolean(payload, "available", "update_available")
	if !present {
		return availableFromVersions(info.CurrentVersion, info.LatestVersion, info.CurrentAgentVersion, info.LatestAgentVersion)
	}
	if !available && availableFromVersions(info.CurrentVersion, info.LatestVersion, info.CurrentAgentVersion, info.LatestAgentVersion) {
		return true
	}
	return available
}

// number returns the first numeric value among keys.
func number(m map[string]any, keys ...string) float64 {
	if m == nil {
		return 0
	}
	for _, key := range keys {
		value, ok := m[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case json.Number:
			if parsed, err := typed.Float64(); err == nil {
				return parsed
			}
		case float64:
			return typed
		case int64:
			return float64(typed)
		case int:
			return float64(typed)
		case string:
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64); err == nil {
				return parsed
			}
		}
	}
	return 0
}

func usageModelFromMap(entry map[string]any) UsageModel {
	return UsageModel{
		Tokens:            intOrZero(entry, "tokens"),
		Cost:              number(entry, "cost"),
		InputTokens:       intOrZero(entry, "input_tokens"),
		OutputTokens:      intOrZero(entry, "output_tokens"),
		CachedInputTokens: intOrZero(entry, "cached_input_tokens"),
	}
}

func intOrZero(entry map[string]any, key string) int64 {
	value, _ := integer(entry, key)
	return value
}

func usageFromMap(payload map[string]any) UsageSummary {
	summary := UsageSummary{
		Tokens:            intOrZero(payload, "tokens"),
		Cost:              number(payload, "cost"),
		InputTokens:       intOrZero(payload, "input_tokens"),
		OutputTokens:      intOrZero(payload, "output_tokens"),
		CachedInputTokens: intOrZero(payload, "cached_input_tokens"),
		Models:            stringsAt(payload, "models"),
		Days:              []UsageDay{},
	}
	if summary.Models == nil {
		summary.Models = []string{}
	}
	for _, dayEntry := range objectsAt(payload, "days") {
		day := UsageDay{
			Date:              str(dayEntry, "date"),
			Tokens:            intOrZero(dayEntry, "tokens"),
			Cost:              number(dayEntry, "cost"),
			InputTokens:       intOrZero(dayEntry, "input_tokens"),
			OutputTokens:      intOrZero(dayEntry, "output_tokens"),
			CachedInputTokens: intOrZero(dayEntry, "cached_input_tokens"),
			Models:            map[string]UsageModel{},
		}
		if models, ok := objectAt(dayEntry, "models"); ok {
			for name, raw := range models {
				if entry, ok := object(raw); ok {
					day.Models[name] = usageModelFromMap(entry)
				}
			}
		}
		summary.Days = append(summary.Days, day)
	}
	return summary
}

func importResultFromMap(payload map[string]any) ConversationImportResult {
	return ConversationImportResult{
		ChatID:   str(payload, "chat_id"),
		Format:   str(payload, "format"),
		Imported: intOrZero(payload, "imported"),
		Skipped:  intOrZero(payload, "skipped"),
	}
}

func compactionModelFromMap(payload map[string]any) CompactionModel {
	if nested, ok := objectAt(payload, "settings"); ok {
		payload = nested
	}
	return CompactionModel{
		Provider: str(payload, "compaction_provider", "provider"),
		Model:    str(payload, "compaction_model", "model"),
	}
}

// promptSummaryFromMap normalizes a prompt metadata object.
func promptSummaryFromMap(entry map[string]any) PromptSummary {
	isProtected, _ := boolean(entry, "is_protected")
	builtin, _ := boolean(entry, "builtin")
	return PromptSummary{
		Key:         str(entry, "key"),
		Label:       str(entry, "label"),
		IsProtected: isProtected,
		Builtin:     builtin,
		UpdatedAt:   str(entry, "updated_at"),
	}
}

// promptFromMap normalizes a full prompt object including its body.
func promptFromMap(entry map[string]any) Prompt {
	summary := promptSummaryFromMap(entry)
	return Prompt{
		Key:         summary.Key,
		Label:       summary.Label,
		Prompt:      str(entry, "prompt"),
		IsProtected: summary.IsProtected,
		Builtin:     summary.Builtin,
		UpdatedAt:   summary.UpdatedAt,
	}
}
