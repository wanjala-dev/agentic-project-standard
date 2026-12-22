// Package modules contains one directory per bounded context:
//
//	internal/modules/<name>/            public API: service, commands, queries, events (package <name>)
//	internal/modules/<name>/domain      entities, value objects, domain events (pure)
//	internal/modules/<name>/application use cases, ports (interfaces), providers
//	internal/modules/<name>/infrastructure adapters implementing ports (DB, HTTP clients)
//	internal/modules/<name>/api         HTTP/gRPC handlers (thin)
//
// Other modules may import only internal/modules/<name> (the root package).
package modules
