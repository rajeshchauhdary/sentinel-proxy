package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
)

func main() {
	targetURL, err := url.Parse("http://localhost:8081")
	if err != nil {
		log.Fatalf("Invalid backend target URL: %v", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(targetURL)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[PROXY] Received %s request for %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		proxy.ServeHTTP(w, r)
	})

	log.Println("SentinelProxy running on http://localhost:8080 -> forwarding to http://localhost:8081")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatalf("Proxy server failed: %v", err)
	}
}