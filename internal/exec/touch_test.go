package exec_test

import (
	"testing"

	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
)

func TestTouch_Contract(t *testing.T) {
	exectest.RunContract(t, exectest.Contract{New: func() exec.Model { return &exec.Touch{} }})
}
