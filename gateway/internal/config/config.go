package config

import (
	"bufio"
	"encoding/json"
	"os"
	"strconv"
	"strings"
)

// Config is the gateway runtime configuration, loaded from environment variables
// (with optional .env file support for local development).
type Config struct {
	GatewayAddr              string
	DBDriver                 string
	DBPath                   string
	DSN                      string
	JWTSecret                string
	TokenTTLHours            int
	ControlBaseURL           string
	WebDistPath              string
	CORSOrigins              []string
	DemoQueryEnabled         bool
	RecommendQuestionsPath   string
	DataPolicyPath           string
	DataQueryOfflineDemoPath string
	DataToolsPath            string
	FrontendKBDir            string
	BackendKBDir             string
	ContractsDir             string

	LabBaseURL        string
	LabAPIKey         string
	LabTimeoutSeconds int
	ModelLabel        string

	DataQueryDriver         string
	DataQueryDSN            string
	DataQueryAllowedTables  []string
	DataQueryDenyColumns    []string
	DataQueryMaskColumns    []string
	DataQueryMaxRows        int
	DataQueryTimeoutSeconds int
	DataQuerySeedDemo       bool

	BusinessDBDriver string
	BusinessDBDSN    string
}

type runtimePolicyDoc struct {
	DataQuery struct {
		AllowedTables []string `json:"allowedTables"`
		MaskColumns   []string `json:"maskColumns"`
	} `json:"dataQuery"`
}

func loadRuntimePolicy(path string) runtimePolicyDoc {
	var doc runtimePolicyDoc
	raw, err := os.ReadFile(path)
	if err != nil {
		return doc
	}
	_ = json.Unmarshal(raw, &doc)
	return doc
}

// Load reads configuration from the environment. A local .env file (if present in
// the current or parent directory) is parsed first without overriding real env vars.
func Load() *Config {
	loadDotEnv()
	policyPath := env("DATA_POLICY_PATH", "assets/runtime/data-policy.json")
	policy := loadRuntimePolicy(policyPath)
	allowedTables := policy.DataQuery.AllowedTables
	if raw, ok := os.LookupEnv("DATA_QUERY_ALLOWED_TABLES"); ok {
		allowedTables = splitList(raw)
	}
	maskColumns := policy.DataQuery.MaskColumns
	if raw, ok := os.LookupEnv("DATA_QUERY_MASK_COLUMNS"); ok {
		maskColumns = splitList(raw)
	}
	cfg := &Config{
		GatewayAddr:              env("GATEWAY_ADDR", ":8080"),
		DBDriver:                 strings.ToLower(env("GATEWAY_DB_DRIVER", "sqlite")),
		DBPath:                   env("GATEWAY_DB", "data/gateway.db"),
		DSN:                      env("GATEWAY_DSN", ""),
		DemoQueryEnabled:         envBool("DEMO_QUERY_ENABLED", false),
		RecommendQuestionsPath:   env("RECOMMEND_QUESTIONS_PATH", "assets/knowledge/recommend/questions.json"),
		DataPolicyPath:           policyPath,
		DataQueryOfflineDemoPath: env("DATA_QUERY_OFFLINE_DEMO_PATH", "assets/runtime/offline-demo.json"),
		DataToolsPath:            env("DATA_TOOLS_PATH", "assets/runtime/data-tools.json"),
		FrontendKBDir:            env("FRONTEND_KB_DIR", "assets/knowledge/frontend-kb"),
		BackendKBDir:             env("BACKEND_KB_DIR", "assets/knowledge/backend-kb"),
		ContractsDir:             env("CONTRACTS_DIR", "assets/contracts"),
		JWTSecret:                env("JWT_SECRET", ""),
		TokenTTLHours:            envInt("TOKEN_TTL_HOURS", 24),
		ControlBaseURL:           strings.TrimRight(env("CONTROL_BASE_URL", "http://127.0.0.1:8081"), "/"),
		WebDistPath:              env("WEB_DIST_PATH", "web/dist"),
		CORSOrigins:              envList("CORS_ORIGINS", "http://localhost:5666,http://127.0.0.1:5666"),
		LabBaseURL:               strings.TrimRight(env("LAB_BASE_URL", ""), "/"),
		LabAPIKey:                env("AGENT_API_KEY", ""),
		LabTimeoutSeconds:        envInt("LAB_TIMEOUT_SECONDS", 180),
		ModelLabel:               env("GATEWAY_MODEL_LABEL", ""),
		DataQueryDriver:          strings.ToLower(env("DATA_QUERY_DRIVER", "sqlite")),
		DataQueryDSN:             env("DATA_QUERY_DSN", ""),
		DataQueryAllowedTables:   allowedTables,
		DataQueryDenyColumns:     envList("DATA_QUERY_DENY_COLUMNS", "password,secret,token,id_card"),
		DataQueryMaskColumns:     maskColumns,
		DataQueryMaxRows:         envInt("DATA_QUERY_MAX_ROWS", 1000),
		DataQueryTimeoutSeconds:  envInt("DATA_QUERY_TIMEOUT_SECONDS", 10),
	}
	if cfg.DataQueryDSN == "" && cfg.DataQueryDriver == "sqlite" {
		cfg.DataQueryDSN = "data/demo.db"
	}
	seedDefault := cfg.DataQueryDSN == "data/demo.db"
	cfg.DataQuerySeedDemo = cfg.DataQueryDriver == "sqlite" && envBool("DATA_QUERY_SEED_DEMO", seedDefault)
	cfg.BusinessDBDriver = strings.ToLower(env("BIZ_DB_DRIVER", cfg.DataQueryDriver))
	cfg.BusinessDBDSN = env("BIZ_DB_DSN", cfg.DataQueryDSN)
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "dev-insecure-jwt-secret-change-me"
	}
	if cfg.TokenTTLHours <= 0 {
		cfg.TokenTTLHours = 24
	}
	return cfg
}

// UsingDefaultSecret reports whether the gateway fell back to the development JWT secret.
func (c *Config) UsingDefaultSecret() bool {
	return c.JWTSecret == "dev-insecure-jwt-secret-change-me"
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) int {
	v := env(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envBool(key string, def bool) bool {
	v := strings.ToLower(env(key, ""))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func envList(key, def string) []string {
	return splitList(env(key, def))
}

func splitList(raw string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func loadDotEnv() {
	for _, path := range []string{".env", "../.env"} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			idx := strings.IndexByte(line, '=')
			if idx <= 0 {
				continue
			}
			key := strings.TrimSpace(line[:idx])
			val := strings.TrimSpace(line[idx+1:])
			if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
				val = val[1 : len(val)-1]
			} else if pos := strings.Index(val, " #"); pos >= 0 {
				val = strings.TrimSpace(val[:pos])
			}
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, val)
			}
		}
		_ = f.Close()
		return
	}
}
