package secrets

import (
	"encoding/json"
	"runtime"
)

const redactedText = "[REDACTED]"

// ZeroBytes overwrites a byte slice with zeros to reduce secret lifetime in memory.
func ZeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
	runtime.KeepAlive(b)
}

// SecretString wraps sensitive text (such as a BIP39 mnemonic or xprv) so it
// cannot accidentally be printed to logs, fmt.Print, or serialized to JSON.
type SecretString struct {
	val string
}

// NewSecretString creates a SecretString from a raw string.
func NewSecretString(s string) SecretString {
	return SecretString{val: s}
}

// Expose returns the underlying secret string. Callers must never log it.
func (s SecretString) Expose() string {
	return s.val
}

// IsEmpty reports whether the secret string is empty.
func (s SecretString) IsEmpty() bool {
	return len(s.val) == 0
}

// String implements fmt.Stringer and always returns "[REDACTED]".
func (s SecretString) String() string {
	return redactedText
}

// GoString implements fmt.GoStringer and always returns "[REDACTED]".
func (s SecretString) GoString() string {
	return redactedText
}

// MarshalJSON implements json.Marshaler and always outputs `"[REDACTED]"`.
func (s SecretString) MarshalJSON() ([]byte, error) {
	return json.Marshal(redactedText)
}

// SecretBytes wraps sensitive byte slices (such as BIP39 seeds or private keys)
// with redacted formatting and explicit Zero().
type SecretBytes struct {
	val []byte
}

// NewSecretBytes clones the input slice into a SecretBytes container.
func NewSecretBytes(b []byte) *SecretBytes {
	cp := make([]byte, len(b))
	copy(cp, b)
	return &SecretBytes{val: cp}
}

// Bytes returns a copy of the underlying secret bytes.
func (s *SecretBytes) Bytes() []byte {
	if s == nil {
		return nil
	}
	cp := make([]byte, len(s.val))
	copy(cp, s.val)
	return cp
}

// Zero wipes the underlying byte slice.
func (s *SecretBytes) Zero() {
	if s == nil {
		return
	}
	ZeroBytes(s.val)
	s.val = nil
}

// String implements fmt.Stringer and always returns "[REDACTED]".
func (s *SecretBytes) String() string {
	return redactedText
}

// GoString implements fmt.GoStringer and always returns "[REDACTED]".
func (s *SecretBytes) GoString() string {
	return redactedText
}

// MarshalJSON implements json.Marshaler and always outputs `"[REDACTED]"`.
func (s *SecretBytes) MarshalJSON() ([]byte, error) {
	return json.Marshal(redactedText)
}
