package run

import (
	"errors"
	"syscall"
)

const readOnlyAdvice = ". ibx can't write its own files, which happens when it runs inside an agent's sandbox. `ibx hook install AGENT` names the setting that lets `ibx run` leave the sandbox"

func Explain(err error) string {
	if errors.Is(err, syscall.EROFS) {
		return err.Error() + readOnlyAdvice
	}
	return err.Error()
}
