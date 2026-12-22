package migrations

import "slices"

var All = slices.Concat(CoreBaseMigrations, DomainMigrations, CoreDependentMigrations)
