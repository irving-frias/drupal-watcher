package app

// Typed wrappers to avoid string collision in the DI container.
// samber/do resolves by concrete type, so WorkDir and DrupalRoot
// would conflict as plain strings.

type WorkDir string

type DrupalRoot string

// DryRun reports whether drush cache clears should be simulated instead of
// executed.
type DryRun bool
