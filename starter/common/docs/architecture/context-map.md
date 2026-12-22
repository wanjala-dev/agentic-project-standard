# Context map

Every bounded context, its subdomain type, and how contexts relate.

```mermaid
flowchart LR
  A[context-a<br/>core] -->|events| B[context-b<br/>supporting]
  C[external system] -->|ACL| A
```

| Context | Type (core / supporting / generic) | Owns | Publishes (integration events) | Depends on (relationship) |
|---|---|---|---|---|
| <context-a> | core | <data it owns> | <EventName, …> | <context-b: customer/supplier> |

Relationship types: customer/supplier, conformist, anti-corruption layer (ACL), shared kernel,
open host service / published language, separate ways.
