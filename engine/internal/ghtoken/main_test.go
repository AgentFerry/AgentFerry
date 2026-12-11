package ghtoken

import (
	"testing"

	"github.com/agentferry/agentferry/engine/internal/testenv"
)

// The tests run in a home of their own, so Settings is theirs.
func TestMain(m *testing.M) { testenv.Main(m) }
