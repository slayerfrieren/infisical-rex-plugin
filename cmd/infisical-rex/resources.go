package main

// Keep the accessible text, fallback glyph and embedded asset together.
// Only this fixed list can select a file from the binary.
type resourceInfo struct {
	name, glyph, asset string
}

var resources = map[string]resourceInfo{
	"ssh":                 {"SSH", "❯", "ssh"},
	"postgres":            {"PostgreSQL", "▤", "postgresql"},
	"cockroachdb":         {"CockroachDB", "⬡", "cockroachlabs"},
	"mysql":               {"MySQL", "≋", "mysql"},
	"oracledb":            {"Oracle DB", "◯", "oracle"},
	"snowflake":           {"Snowflake", "❄", "snowflake"},
	"mongodb":             {"MongoDB", "◒", "mongodb"},
	"mssql":               {"SQL Server", "▦", "microsoftsqlserver"},
	"clickhouse":          {"ClickHouse", "▥", "clickhouse"},
	"redis":               {"Redis", "◆", "redis"},
	"kubernetes":          {"Kubernetes", "⎈", "kubernetes"},
	"windows":             {"Windows", "⊞", "windows11"},
	"windows-ad":          {"Windows AD", "⊞", "windows11"},
	"aws-iam":             {"AWS IAM", "☁", "amazonwebservices"},
	"azure-cli":           {"Azure CLI", "▲", "azure"},
	"gcp-service-account": {"GCP SA", "◉", "googlecloud"},

	// Short names and local Rex panes.
	"aws":        {"AWS", "☁", "amazonwebservices"},
	"azure":      {"Azure", "▲", "azure"},
	"gcp":        {"GCP", "◉", "googlecloud"},
	"PAM proxy":  {"PAM proxy", "⇄", ""},
	"PAM access": {"PAM access", "❯", ""},
}

func resourceLabel(kind string) string {
	if r, ok := resources[kind]; ok {
		return r.glyph + " " + r.name
	}
	return "◇ " + printable(kind)
}
