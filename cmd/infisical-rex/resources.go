package main

// Use text symbols and explicit names so the table works without a patched font.
var resources = map[string]string{
	"ssh":        "❯ SSH",
	"postgres":   "▤ PostgreSQL",
	"mysql":      "≋ MySQL",
	"mongodb":    "◒ MongoDB",
	"mssql":      "▦ SQL Server",
	"clickhouse": "▥ ClickHouse",
	"redis":      "◆ Redis",
	"kubernetes": "⎈ Kubernetes",
	"windows-ad": "⊞ Windows AD",
	"aws":        "☁ AWS",
	"aws-iam":    "☁ AWS IAM",
	"azure":      "▲ Azure",
	"gcp":        "◉ GCP",
	"PAM proxy":  "⇄ PAM proxy",
	"PAM access": "❯ PAM access",
}

func resourceLabel(kind string) string {
	if label, ok := resources[kind]; ok {
		return label
	}
	return "◇ " + printable(kind)
}
