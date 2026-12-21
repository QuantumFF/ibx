package dashboard

import (
	"encoding/json"
	"net/http"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

const requestLimit = 1 << 20

func act[T any](do func(T) (string, error)) http.HandlerFunc {
	return ask(func(request T) (api.Done, error) {
		notice, err := do(request)
		return api.Done{Notice: notice}, err
	})
}

func ask[T, R any](do func(T) (R, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request T
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, requestLimit))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "ibx couldn't read the request: "+err.Error(), http.StatusBadRequest)
			return
		}
		answered, err := do(request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		answer(w, answered, nil)
	}
}
