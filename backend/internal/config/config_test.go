package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitList(t *testing.T) {
	assert.Equal(t, []string{"10.0.0.0/8", "192.168.72.0/24"}, splitList(" 10.0.0.0/8, ,192.168.72.0/24 "))
	assert.Empty(t, splitList(""))
}
