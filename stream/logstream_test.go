package stream

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"certificate.stream/service/certificate/v1"
	ct "github.com/google/certificate-transparency-go"
	"github.com/google/certificate-transparency-go/loglist3"
)

func testLog(t *testing.T, handler http.HandlerFunc, start int) *LogStream {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	ls, err := InitLogStream(server.URL, "test", 2, 1, start, false)
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func sthResponse(t *testing.T, w http.ResponseWriter, size uint64) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(ct.GetSTHResponse{
		TreeSize: size, SHA256RootHash: make([]byte, 32),
		TreeHeadSignature: []byte{4, 3, 0, 0},
	}); err != nil {
		t.Error(err)
	}
}

func TestUpdateSTHInitialIndex(t *testing.T) {
	for _, tc := range []struct {
		start int
		size  uint64
		want  int64
	}{
		{0, 0, 0},
		{0, 8, 0},
		{-1, 8, 8},
		{5, 8, 5},
	} {
		ls := testLog(t, func(w http.ResponseWriter, r *http.Request) {
			sthResponse(t, w, tc.size)
		}, tc.start)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := ls.updateSTH(ctx)
		cancel()
		if err != nil {
			t.Fatalf("start %d size %d: %v", tc.start, tc.size, err)
		}
		if ls.IndexStart != tc.want || ls.IndexEnd != int64(tc.size) {
			t.Errorf("start %d size %d: got [%d:%d], want [%d:%d]", tc.start, tc.size, ls.IndexStart, ls.IndexEnd, tc.want, tc.size)
		}
	}
}

func TestFetchCertificatesPartialResponses(t *testing.T) {
	var calls atomic.Int32
	ls := testLog(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode(ct.GetEntriesResponse{Entries: []ct.LeafEntry{{}}})
	}, 0)
	batches := make(chan BatchIndex, 1)
	batches <- BatchIndex{Start: 10, End: 11}
	close(batches)
	out := make(chan *certificate.Batch, 2)
	if err := ls.fetchCertificates(context.Background(), out, batches); err != nil {
		t.Fatal(err)
	}
	for i := int64(10); i <= 11; i++ {
		batch := <-out
		if batch.Start != i || batch.End != i {
			t.Errorf("got range [%d:%d], want [%d:%d]", batch.Start, batch.End, i, i)
		}
	}
	if calls.Load() != 2 {
		t.Errorf("got %d requests, want 2", calls.Load())
	}
}

func TestFetchCertificatesCancellationUnblocksSend(t *testing.T) {
	requested := make(chan struct{})
	ls := testLog(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(ct.GetEntriesResponse{Entries: []ct.LeafEntry{{}}})
		close(requested)
	}, 0)
	batches := make(chan BatchIndex, 1)
	batches <- BatchIndex{Start: 0, End: 0}
	close(batches)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ls.fetchCertificates(ctx, make(chan *certificate.Batch), batches) }()
	<-requested
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

func TestStreamConfigurationValidation(t *testing.T) {
	for _, tc := range [][3]int{{0, 1, 0}, {1, 0, 0}, {1, 1, -2}} {
		if _, err := InitLogStream("http://localhost", "test", tc[0], tc[1], tc[2], false); err == nil {
			t.Errorf("accepted invalid configuration %v", tc)
		}
	}
}

func TestLogListKeyVerifiesSTH(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sthResponse(t, w, 1)
	}))
	defer server.Close()
	ls, err := initLogStream(server.URL, "test", 2, 1, 0, false, publicKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ls.LogClient.GetSTH(context.Background()); err == nil {
		t.Fatal("accepted an invalid STH signature")
	}
}

func TestRunStreamsStopsAfterForwarding(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ct/v1/get-sth":
			sthResponse(t, w, 1)
		case "/ct/v1/get-entries":
			json.NewEncoder(w).Encode(ct.GetEntriesResponse{Entries: []ct.LeafEntry{{}}})
		default:
			http.NotFound(w, r)
		}
	}
	operator := &LogOperator{Name: "test", LogStreams: []*LogStream{
		testLog(t, handler, 0), testLog(t, handler, 0),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan *certificate.Batch)
	done := make(chan struct{})
	go func() {
		operator.RunStreams(ctx, out)
		close(done)
	}()
	for i := 0; i < 2; i++ {
		select {
		case batch := <-out:
			if batch.Start != 0 || batch.End != 0 {
				t.Fatalf("unexpected batch range [%d:%d]", batch.Start, batch.End)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for streams")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("operator did not stop after cancellation")
	}
	close(out)
}

func TestAllOperatorsUsesCurrentLogList(t *testing.T) {
	logListMu.Lock()
	previous := logList
	logList = &loglist3.LogList{Operators: []*loglist3.Operator{{Name: "new operator"}}}
	logListMu.Unlock()
	t.Cleanup(func() {
		logListMu.Lock()
		logList = previous
		logListMu.Unlock()
	})
	operators, err := GetOperatorsFromArg([]Operator{ALL})
	if err != nil || len(operators) != 1 || operators[0].Name != "new operator" {
		t.Fatalf("got operators %v, error %v", operators, err)
	}
}
