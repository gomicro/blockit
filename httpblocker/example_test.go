package httpblocker_test

import (
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/gomicro/blockit/httpblocker"
)

func ExampleNew() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	blocker, err := httpblocker.New(context.Background(), server.URL, time.Second, http.StatusOK, http.StatusNoContent)
	if err != nil {
		log.Printf("creating HTTP blocker: %v", err)
		return
	}

	done := blocker.Blockit(context.Background())
	<-done
	// Output:
}
