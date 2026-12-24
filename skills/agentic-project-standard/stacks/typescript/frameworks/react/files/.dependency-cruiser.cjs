/** Second line of defence next to tests/architecture: graph-level rules + a visual graph. */
/** @type {import('dependency-cruiser').IConfiguration} */
module.exports = {
  forbidden: [
    { name: 'no-circular', severity: 'error', from: {}, to: { circular: true } },
    {
      name: 'domain-is-pure',
      severity: 'error',
      from: { path: '^src/modules/[^/]+/domain/' },
      to: { path: '^src/modules/[^/]+/(application|infrastructure|presentation)/' },
    },
    {
      name: 'presentation-is-thin',
      severity: 'error',
      from: { path: '^src/modules/[^/]+/presentation/' },
      to: { path: '^src/modules/[^/]+/(domain|infrastructure)/' },
    },
    {
      name: 'modules-talk-through-index',
      severity: 'error',
      from: { path: '^src/modules/([^/]+)/' },
      to: {
        path: '^src/modules/([^/]+)/.+',
        pathNot: [
          '^src/modules/$1/',
          '^src/modules/[^/]+/index\\.ts$',
          '^src/modules/shared_(kernel|platform)/',
        ],
      },
    },
    {
      name: 'app-uses-modules-through-index',
      severity: 'error',
      from: { path: '^src/(app/|main\\.tsx$)' },
      to: {
        path: '^src/modules/[^/]+/.+',
        pathNot: ['^src/modules/[^/]+/index\\.ts$', '^src/modules/shared_(kernel|platform)/'],
      },
    },
    { name: 'not-to-unresolvable', severity: 'error', from: {}, to: { couldNotResolve: true } },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
    enhancedResolveOptions: {
      exportsFields: ['exports'],
      conditionNames: ['import', 'require', 'browser', 'default'],
    },
  },
};
