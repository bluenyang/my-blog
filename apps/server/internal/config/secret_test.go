package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestSecretNeverPrints(t *testing.T) {
	const value = "hunter2"
	secret := NewSecret(value)
	cfg := Config{DatabaseURL: secret}

	outputs := map[string]string{"String": secret.String()}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x"} {
		outputs[verb] = fmt.Sprintf(verb, secret)
		outputs["config "+verb] = fmt.Sprintf(verb, cfg)
		outputs["config pointer "+verb] = fmt.Sprintf(verb, &cfg)
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	outputs["json"] = string(encoded)
	outputs["error"] = errors.Join(fmt.Errorf("open %v", secret)).Error()
	for name, handler := range map[string]func(*bytes.Buffer) slog.Handler{
		"slog json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"slog text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	} {
		var buf bytes.Buffer
		slog.New(handler(&buf)).Info("x", slog.Any("secret", secret), slog.Any("config", cfg))
		outputs[name] = buf.String()
	}

	hexValue := fmt.Sprintf("%x", value)
	for name, out := range outputs {
		if strings.Contains(out, value) || strings.Contains(out, hexValue) {
			t.Errorf("%s reveals the value: %s", name, out)
		}
		if !strings.Contains(out, redacted) {
			t.Errorf("%s = %q, want it to contain %q", name, out, redacted)
		}
	}
	if got := secret.Reveal(); got != value {
		t.Errorf("Reveal() = %q, want %q", got, value)
	}
}
