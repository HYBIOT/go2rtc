package streams

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/AlexxIT/go2rtc/pkg/core"
)

// Reproduces the "concurrent map iteration and map write" fatal panic:
// GET /api/streams serializes the map while writers add/delete streams.
// Run with -race. Before the Snapshot() fix this crashes the runtime.
func TestStreamsMapRace(t *testing.T) {
	HandleFunc("rtsp", func(url string) (core.Producer, error) { return nil, nil })

	var wg sync.WaitGroup

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			name := fmt.Sprintf("race_stream_%d", i%50)
			_, _ = New(name, "rtsp://race_test")
			Delete(name)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			_, _ = json.Marshal(Snapshot())
		}
	}()
	wg.Wait()
}
