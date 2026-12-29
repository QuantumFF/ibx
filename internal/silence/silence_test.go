package silence_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/silence"
)

func TestAMachineIsSilentFromOneMissedAnswerUntilItIsForgotten(t *testing.T) {
	state := t.TempDir()
	if silence.Of(state, "desk") {
		t.Error("desk is silent before anyone asked it")
	}
	for range 2 {
		if err := silence.Remember(state, "desk"); err != nil {
			t.Fatal(err)
		}
	}
	if !silence.Of(state, "desk") || silence.Of(state, "laptop") {
		t.Errorf("Of(desk) = %v and Of(laptop) = %v, want only desk to be silent", silence.Of(state, "desk"), silence.Of(state, "laptop"))
	}
	for range 2 {
		if err := silence.ForgetMachine(state, "desk"); err != nil {
			t.Fatal(err)
		}
	}
	if silence.Of(state, "desk") {
		t.Error("desk is still silent after it was forgotten")
	}
}
