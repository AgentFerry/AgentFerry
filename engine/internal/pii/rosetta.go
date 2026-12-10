package pii

import (
	"github.com/agentferry/agentferry/engine/internal/rosetta"
	"github.com/agentferry/agentferry/engine/internal/winarm"
)

// translated says agentferry runs under Rosetta: an Intel build on Apple
// silicon. Tests replace it.
var translated = rosetta.Translated

// emulated says agentferry runs under Windows on Arm's x64 emulation: an x64
// build on an Arm64 computer. Tests replace it.
var emulated = winarm.Emulated
