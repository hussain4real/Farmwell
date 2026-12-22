package seeders

import laravel "go.laravel.com"

var All = []laravel.Seeder{
	{Name: "baseline", Run: FarmwellBaselineSeeder, WithoutEvents: true},
}
