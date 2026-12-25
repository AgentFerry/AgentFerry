//go:build !darwin && !linux

package tuihelper

import (
	"testing"

	"github.com/agentferry/agentferry/engine/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }
