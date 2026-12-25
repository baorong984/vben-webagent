package config

import "testing"

func TestLoadDataQuerySeedDemoHonorsExplicitEnv(t *testing.T) {
	t.Setenv("DATA_QUERY_DRIVER", "sqlite")
	t.Setenv("DATA_QUERY_DSN", "custom-demo.db")
	t.Setenv("DATA_QUERY_SEED_DEMO", "true")
	if !Load().DataQuerySeedDemo {
		t.Fatal("expected DATA_QUERY_SEED_DEMO=true to enable demo seeding for a custom SQLite DSN")
	}

	t.Setenv("DATA_QUERY_SEED_DEMO", "false")
	if Load().DataQuerySeedDemo {
		t.Fatal("expected DATA_QUERY_SEED_DEMO=false to disable demo seeding")
	}

	t.Setenv("DATA_QUERY_DSN", "data/demo.db")
	t.Setenv("DATA_QUERY_SEED_DEMO", "")
	if !Load().DataQuerySeedDemo {
		t.Fatal("expected default SQLite demo DSN to seed when env is unset")
	}

	t.Setenv("DATA_QUERY_DSN", "other.db")
	t.Setenv("DATA_QUERY_SEED_DEMO", "")
	if Load().DataQuerySeedDemo {
		t.Fatal("expected non-default SQLite DSN to skip seeding when env is unset")
	}
}
