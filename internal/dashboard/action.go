package dashboard

import (
	"encoding/json"
	"net/http"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

func act[T any](do func(T) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request T
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, formLimit))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "ibx couldn't read the request: "+err.Error(), http.StatusBadRequest)
			return
		}
		notice, err := do(request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		answer(w, api.Done{Notice: notice}, nil)
	}
}
