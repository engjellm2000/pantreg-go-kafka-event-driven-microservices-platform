package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"sort"
	"strings"
	"syscall"
)

// Failure reasons are grouped so a run's summary says why requests failed,
// not just how many: "HTTP 503: database unavailable" or "connection
// refused" instead of one stderr line per request.

// maxReasonsPerEndpoint bounds the summary; rarer reasons are counted as
// "other reasons".
const maxReasonsPerEndpoint = 5

// httpError is returned by client.do for a response with status >= 300.
type httpError struct {
	method, path string
	status       int
	body         string
}

func (e *httpError) Error() string {
	return fmt.Sprintf("%s %s -> %d: %s", e.method, e.path, e.status, e.body)
}

// failureReason groups an error into a short, stable reason. HTTP failures
// use the status and the service's error message (the {"error": ...} body,
// which is fixed text), never IDs from a raw body.
func failureReason(err error) string {
	var httpErr *httpError
	if errors.As(err, &httpErr) {
		var body struct {
			Error string `json:"error"`
		}
		message := ""
		if json.Unmarshal([]byte(httpErr.body), &body) == nil {
			message = strings.TrimSpace(body.Error)
		}
		if message == "" {
			return fmt.Sprintf("HTTP %d", httpErr.status)
		}
		if len(message) > 80 {
			message = message[:77] + "..."
		}
		return fmt.Sprintf("HTTP %d: %s", httpErr.status, message)
	}
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "connection closed (EOF)"
	}
	// Drop the method and URL url.Error adds; the endpoint is already known.
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	message := err.Error()
	if len(message) > 80 {
		message = message[:77] + "..."
	}
	return message
}

// writeFailures prints each endpoint's failures by reason, most frequent
// first; nothing when every request succeeded.
func writeFailures(w io.Writer, failures map[string]map[string]int) {
	endpoints := make([]string, 0, len(failures))
	for endpoint := range failures {
		endpoints = append(endpoints, endpoint)
	}
	if len(endpoints) == 0 {
		return
	}
	sort.Strings(endpoints)
	fmt.Fprintln(w, "\nfailures by reason:")
	for _, endpoint := range endpoints {
		type count struct {
			reason string
			n      int
		}
		counts := []count{}
		total := 0
		for reason, n := range failures[endpoint] {
			counts = append(counts, count{reason, n})
			total += n
		}
		sort.Slice(counts, func(i, j int) bool {
			if counts[i].n != counts[j].n {
				return counts[i].n > counts[j].n
			}
			return counts[i].reason < counts[j].reason
		})
		fmt.Fprintf(w, "  %s (%d)\n", endpoint, total)
		other := 0
		for i, c := range counts {
			if i >= maxReasonsPerEndpoint {
				other += c.n
				continue
			}
			fmt.Fprintf(w, "    %7d  %s\n", c.n, c.reason)
		}
		if other > 0 {
			fmt.Fprintf(w, "    %7d  other reasons\n", other)
		}
	}
}
