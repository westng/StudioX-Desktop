package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

const maximumReadBindingLength = 4096

var ErrInvalidReadBinding = errors.New("invalid opaque read binding")

// OpaqueReadBinding represents the list-scoped value required to obtain a media ticket.
// Its formatting methods redact the exchange value.
type OpaqueReadBinding struct {
	value string
}

func ParseOpaqueReadBinding(value string) (OpaqueReadBinding, error) {
	if strings.TrimSpace(value) == "" || len(utf16.Encode([]rune(value))) > maximumReadBindingLength || value != strings.TrimSpace(value) {
		return OpaqueReadBinding{}, ErrInvalidReadBinding
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return OpaqueReadBinding{}, ErrInvalidReadBinding
		}
	}
	return OpaqueReadBinding{value: value}, nil
}

func NewAuthorizedListEntryReadBinding(materialID, versionID string, sizeBytes int64, contentDigest string) (OpaqueReadBinding, error) {
	if strings.TrimSpace(materialID) == "" || strings.TrimSpace(versionID) == "" || sizeBytes < 0 || strings.TrimSpace(contentDigest) == "" {
		return OpaqueReadBinding{}, ErrInvalidReadBinding
	}
	identity := strings.Join([]string{materialID, versionID, strconv.FormatInt(sizeBytes, 10), contentDigest}, "\n")
	digest := sha256.Sum256([]byte(identity))
	return OpaqueReadBinding{value: "authorized-list-entry:v1:" + hex.EncodeToString(digest[:])}, nil
}

func (binding OpaqueReadBinding) Valid() bool {
	parsed, err := ParseOpaqueReadBinding(binding.value)
	return err == nil && parsed.value == binding.value
}

func (binding OpaqueReadBinding) ValueForExchange() string { return binding.value }

func (binding OpaqueReadBinding) String() string   { return "[redacted]" }
func (binding OpaqueReadBinding) GoString() string { return "[redacted]" }
