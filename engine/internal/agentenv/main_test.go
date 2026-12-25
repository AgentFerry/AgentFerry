// Outside the package: testenv imports it.
package agentenv_test

import (
	"testing"

	"github.com/agentferry/agentferry/engine/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }
