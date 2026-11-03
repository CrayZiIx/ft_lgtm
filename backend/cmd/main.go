package main

import (
	"fmt"
	"io"
	"net/http"
)

func main() {

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "healthy")
	})

	http.HandleFunc("/code", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Failted to read request body", http.StatusBadRequest)
		}
		fmt.Println(string(body))
		w.WriteHeader(http.StatusOK)
	})
	http.ListenAndServe(":8080", nil)
}
