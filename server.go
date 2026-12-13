package main

import (
	"fmt"
	"net/http"
)

func RunServer() error {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "OK")
	})

	return http.ListenAndServe("127.0.0.1:8080", mux)
}
