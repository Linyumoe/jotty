// Package ai implements the OpenAI-compatible chat client used by AI personas
// and the built-in persona presets. The client normalizes base URLs, retries
// transient failures once, tolerates common response-shape variations and
// reports errors with rune-safe, truncated server messages.
package ai
