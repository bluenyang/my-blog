package config

import (
	"fmt"
	"io"
	"log/slog"
)

const redacted = "[redacted]"

// Secret은 로그와 오류에 찍히지 않는 값이다. 실제 값은 Reveal로만 꺼낸다.
type Secret struct {
	value string
}

// NewSecret은 값을 감싼다.
func NewSecret(value string) Secret { return Secret{value: value} }

// Reveal은 실제 값을 준다. 그 값을 쓰는 라이브러리에 넘길 때만 부른다.
func (s Secret) Reveal() string { return s.value }

func (s Secret) String() string { return redacted }

// Format은 모든 서식을 막는다. String만 있으면 %#v나 %d가 안의 값을 그대로 찍는다.
func (s Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// LogValue는 slog에 찍히는 값이다.
func (s Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalJSON은 이 값을 담은 구조체를 JSON으로 바꿀 때 쓰인다.
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
