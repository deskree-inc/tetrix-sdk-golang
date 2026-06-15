# TetrixAIDb Go SDK

Go client for [TetrixAIDb](https://github.com/deskree-inc/tetrix-ee), the
AI-native database daemon that unifies vector, keyword, graph, and object
storage behind a single binary protocol. Connection pooling, auth-on-connect,
and retries — standard library only, zero external dependencies.

## Installation

```bash
go get github.com/deskree-inc/tetrix-sdk-golang/tetrixaidb
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/deskree-inc/tetrix-sdk-golang/tetrixaidb"
)

func main() {
	client := tetrixaidb.NewClient(tetrixaidb.Config{
		Endpoint: "tcp://localhost:7779", // or tls://host:port, unix:///path/to/socket
		Username: "admin",
		Password: "secret",
	})
	defer client.Close()

	ctx := context.Background()

	health, err := client.Health(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("status:", health.Status)
}
```

## Indexing and search

```go
_, err := client.Index(ctx, &tetrixaidb.IndexRequest{
	Entity: tetrixaidb.Entity{
		Type:  "document",
		Owner: "user-123",
		Name:  "Quarterly report",
	},
	Content: tetrixaidb.EntityContent{Text: "Revenue grew 12% year over year."},
})

results, err := client.SemanticSearch(ctx, &tetrixaidb.SemanticSearchRequest{
	Text: "revenue growth",
})
```

## Configuration

`Config` accepts the daemon `Endpoint` (`tcp://`, `tls://`, or `unix://`),
`Username`/`Password` for the auth handshake, and tuning options such as
`MaxConnections` and `HealthCheckIntervalMs`. See `tetrixaidb/types.go` for the
full set of fields and their defaults.

## License

MIT — see [LICENSE](./LICENSE).
