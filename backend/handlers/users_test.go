package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGenerateSecurePassword(t *testing.T) {
	pwd, err := generateSecurePassword(16)
	assert.NoError(t, err)
	assert.Equal(t, 16, len(pwd))
}

func TestGenerateSecurePassword_Uniqueness(t *testing.T) {
	passwords := make(map[string]bool)
	for i := 0; i < 50; i++ {
		pwd, err := generateSecurePassword(16)
		assert.NoError(t, err)
		assert.False(t, passwords[pwd], "duplicate password")
		passwords[pwd] = true
	}
}
