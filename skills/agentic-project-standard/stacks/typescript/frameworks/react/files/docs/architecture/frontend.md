# Frontend architecture

This app follows the same Explicit Architecture as a backend built from the standard: modules with a
small public API, dependencies pointing inward, ports at the edges. One thing is different in a
browser: **what drives the application is a person looking at a screen**, so the driving adapter is the
user interface.

```
   presentation (components, hooks)      ->  application  ->  domain
   infrastructure (HTTP, browser storage) ->  application ports, domain
   shared_kernel                          <-  everyone (depends on nothing)
```

| Layer | In a backend | Here | May import |
|---|---|---|---|
| Domain | Entities, value objects, rules | The same: types and rules, plain TypeScript | The shared kernel |
| Application | Use cases, ports, the service | The same. No React: a use case runs without a browser | Domain, shared kernel |
| Driving adapter | HTTP controllers, CLI, workers | `presentation/`: components and hooks | Its module's `application/` |
| Driven adapter | Repositories, external clients | `infrastructure/`: HTTP clients, browser storage, in-memory versions | Application ports, domain, `shared_platform` |
| Composition root | `application/providers/` and `main` | `application/providers/`, and the shell: `src/app/composition.ts`, `src/main.tsx` | Modules, through `index.ts` |

## Where things go

```
src/
  main.tsx                    # bootstrap: load /config.json, compose, render
  app/                        # the shell
    composition.ts            # which adapter implements which port
    App.tsx                   # layout and the modules' screens
  modules/
    <module>/
      index.ts                # PUBLIC: what the shell and other modules may import
      domain/                 # types and rules
      application/
        service.ts            # use cases; re-exports the domain types presentation may name
        ports/                # what the use cases need from outside
        providers/            # wiring: the only place in application/ that imports infrastructure
      infrastructure/         # adapters that implement the ports
      presentation/           # components and hooks
      __tests__/
    shared_kernel/            # value types shared by modules; imports no module
    shared_platform/          # HTTP client, runtime configuration, error reporting, shared UI
tests/
  architecture/               # the rules below, as tests
  dom.ts                      # render, screen, userEvent for component tests
```

## The rules, and what enforces them

| Rule | Enforced by |
|---|---|
| Domain imports nothing but the shared kernel and itself | `tests/architecture/boundaries.test.ts` |
| Application imports no infrastructure, IO package or React (providers excepted) | `boundaries.test.ts` |
| Presentation imports, from its module, only `application/` | `boundaries.test.ts`, dependency-cruiser |
| No network or storage API outside `infrastructure/` and `shared_platform/` | ESLint (`eslint.config.js`) |
| Modules talk only through `index.ts`; no cycles | `boundaries.test.ts`, dependency-cruiser |
| The shell imports modules through `index.ts`; no module imports the shell | `tests/architecture/shell.test.ts` |
| No Node built-ins or `process` in `src/` | ESLint |

Each failure names the file, the line and the rule. Fix the code; don't relax the rule.

## A request, end to end

Adding a note in the starter:

1. `presentation/NotesPage.tsx` takes the submit and calls `add` from `useNotes`.
2. `presentation/useNotes.ts` calls `service.add(input)` and stores the result as screen state.
3. `application/service.ts` asks the domain whether the text is allowed (`parseBody`), then calls the
   `NotesGateway` port. A failure becomes `{ ok: false, problem: 'unavailable' }` and its cause is reported.
4. `infrastructure/httpNotes.ts` implements the port: `POST /notes` through the shared HTTP client, and
   parses the response into a `Note`.
5. Which implementation the service got was decided once, in `src/app/composition.ts`.

To test steps 2 and 3 no browser or server is needed; step 4 is tested against a fake transport; step 1
with Testing Library on the in-memory adapter.
