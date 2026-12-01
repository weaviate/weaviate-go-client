package example

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/weaviate/weaviate-go-client/v6/cluster"
)

// Catch panics for a non-nil error.
func Catch(err error) { Assert(err == nil, err) }

// Assert panics with message if check is false.
func Assert(check bool, a ...any) {
	if !check {
		panic(fmt.Sprint(a...))
	}
}

const (
	EnvHost   = "WEAVIATE_HOST"
	EnvAPIKey = "WEAVIATE_API_KEY"
)

// ConnectionParams reads host address and WCD API key from environment.
// Panics if either of these variables is not defined.
func ConnectionParams() (host string, apiKey string) {
	host = os.Getenv(EnvHost)
	apiKey = os.Getenv(EnvAPIKey)
	if host == "" || apiKey == "" {
		panic(fmt.Sprintf("%q and %q must be provided", EnvHost, EnvAPIKey))
	}
	return
}

// Eventually calls check at interval until it returns true or context expires.
func Eventually(ctx context.Context, check func(ctx context.Context) bool, interval time.Duration) error {
	for c := time.Tick(interval); ; {
		if check(ctx) {
			return nil
		}
		select {
		case <-c:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// AwaitCollection panics if the collection is not found after d.
func AwaitCollection(ctx context.Context, c *cluster.Client, collection string, d time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	err := Eventually(ctx, func(ctx context.Context) bool {
		nodes, err := c.ListNodes(ctx, cluster.ListNodesOptions{
			Collection: collection,
		})
		if err != nil {
			log.Printf("Await collection %s: %v", collection, err)
		}
		return len(nodes) == 3
	}, 100*time.Millisecond)
	if err != nil {
		panic("Collection " + collection + " not found after " + d.String())
	}
}
