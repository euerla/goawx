package awx

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// loggedCall is a single recorded request of the concurrent create test.
type loggedCall struct {
	method string
	path   string
	body   string
}

// requestLog collects the requests of several goroutines.
type requestLog struct {
	mu    sync.Mutex
	calls []loggedCall
}

func (l *requestLog) add(method, path, body string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.calls = append(l.calls, loggedCall{method: method, path: path, body: body})
}

func (l *requestLog) snapshot() []loggedCall {
	l.mu.Lock()
	defer l.mu.Unlock()

	out := make([]loggedCall, len(l.calls))
	copy(out, l.calls)

	return out
}

// newConcurrentCreateServer answers every request with a payload which decodes
// into Organization, Team and Host alike, so all three services can be driven
// against one server.
func newConcurrentCreateServer(t *testing.T, log *requestLog) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		log.add(r.Method, r.URL.Path, string(body))

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id": 1, "name": "ok"}`)
	}))
	t.Cleanup(srv.Close)

	return srv
}

// TestConcurrentCreatesShareOneClient calls three create endpoints in parallel on
// the same *AWX. Every service used to write its mandatory field list into one
// package level variable before validating the request; that write is the data
// race this test keeps from coming back.
func TestConcurrentCreatesShareOneClient(t *testing.T) {
	const workers = 32

	var log requestLog
	srv := newConcurrentCreateServer(t, &log)

	awxClient := newAWX(&Client{BaseURL: srv.URL, Requester: newTestRequester(srv, nil)})

	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()

			name := fmt.Sprintf("obj-%d", i)

			if _, err := awxClient.OrganizationsService.CreateOrganization(
				map[string]interface{}{fieldName: name}, nil); err != nil {
				t.Errorf("CreateOrganization(%d): %v", i, err)
			}

			if _, err := awxClient.TeamService.CreateTeam(
				map[string]interface{}{fieldName: name, fieldOrganization: 1}, nil); err != nil {
				t.Errorf("CreateTeam(%d): %v", i, err)
			}

			if _, err := awxClient.HostService.CreateHost(
				map[string]interface{}{fieldName: name, fieldInventory: 1}, nil); err != nil {
				t.Errorf("CreateHost(%d): %v", i, err)
			}
		}(i)
	}

	wg.Wait()

	calls := log.snapshot()
	if want := workers * 3; len(calls) != want {
		t.Fatalf("requests = %d, want %d", len(calls), want)
	}

	for _, call := range calls {
		if call.method != http.MethodPost {
			t.Errorf("method = %q, want POST", call.method)
		}
	}
}

// TestWithFieldDoesNotLeakBetweenCalls is the second half of the regression
// guard: associate and disassociate share one caller map, and neither the marker
// nor the copied payload may bleed between the concurrent calls.
func TestWithFieldDoesNotLeakBetweenCalls(t *testing.T) {
	const workers = 64

	shared := map[string]interface{}{fieldID: 7}

	var wg sync.WaitGroup
	wg.Add(workers)

	for i := range workers {
		go func(i int) {
			defer wg.Done()

			key, other := fieldAssociate, fieldDisassociate
			if i%2 == 1 {
				key, other = fieldDisassociate, fieldAssociate
			}

			merged := withField(shared, key)
			if merged[key] != true {
				t.Errorf("worker %d: marker %q missing", i, key)
			}
			if _, ok := merged[other]; ok {
				t.Errorf("worker %d: unrelated marker %q leaked", i, other)
			}
			if merged[fieldID] != 7 {
				t.Errorf("worker %d: payload field lost", i)
			}
		}(i)
	}

	wg.Wait()

	for _, key := range []string{fieldAssociate, fieldDisassociate} {
		if _, ok := shared[key]; ok {
			t.Errorf("caller map mutated, contains %q", key)
		}
	}
	if len(shared) != 1 {
		t.Errorf("caller map has %d entries, want 1", len(shared))
	}
}
