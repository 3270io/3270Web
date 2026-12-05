// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/jnnngs/3270Web/internal/chaos"
)

type S3270OptionKind int

const (
	S3270OptionBool S3270OptionKind = iota
	S3270OptionValue
	S3270OptionArgs
)

type S3270OptionSpec struct {
	EnvVar      string
	Flag        string
	Description string
	Default     string
	DefaultVal  string
	Kind        S3270OptionKind
}

var s3270OptionSpecs = []S3270OptionSpec{
	{
		EnvVar:      "S3270_HELP",
		Flag:        "--help",
		Description: "Display basic command-line help and then exit",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_PREFER_IPV4",
		Flag:        "-4",
		Description: "Prefer IPv4 addresses",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_PREFER_IPV6",
		Flag:        "-6",
		Description: "Prefer IPv6 addresses",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_ACCEPT_HOSTNAME",
		Flag:        "-accepthostname",
		Description: "Name to match in the host's TLS certificate",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CA_DIR",
		Flag:        "-cadir",
		Description: "Directory containing CA root certificates for TLS",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CA_FILE",
		Flag:        "-cafile",
		Description: "File containing CA root certificate for TLS",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CALLBACK",
		Flag:        "-callback",
		Description: "Connect to the specified port for an s3270 protocol session",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CERT_FILE",
		Flag:        "-certfile",
		Description: "File containing client certificate for TLS",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CERT_FILE_TYPE",
		Flag:        "-certfiletype",
		Description: "Type of client certificate file (pem or asn1) for TLS",
		Default:     "pem",
		DefaultVal:  "pem",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CHAIN_FILE",
		Flag:        "-chainfile",
		Description: "File containing chain of CA certificates for TLS",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CLEAR",
		Flag:        "-clear",
		Description: "Set a Boolean resource to false",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionArgs,
	},
	{
		EnvVar:      "S3270_CLIENT_CERT",
		Flag:        "-clientcert",
		Description: "Name of client certificate for TLS",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CODE_PAGE",
		Flag:        "-codepage",
		Description: "Host EBCDIC code page",
		Default:     "bracket",
		DefaultVal:  "bracket",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_CONNECT_TIMEOUT",
		Flag:        "-connecttimeout",
		Description: "Timeout before giving up on a host connection",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_COOKIE_FILE",
		Flag:        "-cookiefile",
		Description: "Specifies the security cookie file",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_DEV_NAME",
		Flag:        "-devname",
		Description: "Device name (workstation ID) response to TELNET NEW-ENVIRON request",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_EXEC_COMMAND",
		Flag:        "-e",
		Description: "Command to run instead of connecting to a host",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionArgs,
	},
	{
		EnvVar:      "S3270_HTTPD",
		Flag:        "-httpd",
		Description: "Start HTTP server",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_KEY_FILE",
		Flag:        "-keyfile",
		Description: "Key file for TLS client certificate",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_KEY_FILE_TYPE",
		Flag:        "-keyfiletype",
		Description: "Type of client certificate key file (pem or asn1) for TLS",
		Default:     "pem",
		DefaultVal:  "pem",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_KEY_PASSWORD",
		Flag:        "-keypasswd",
		Description: "Password for the key file (OpenSSL) or certificate file (macOS) for TLS",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_LOGIN_MACRO",
		Flag:        "-loginmacro",
		Description: "Actions to run when host connection is established",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_MIN_VERSION",
		Flag:        "-minversion",
		Description: "Minimum version number required (major.minor type iteration)",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_MODEL",
		Flag:        "-model",
		Description: "Model of 3270 to emulate",
		Default:     "3279-4-E",
		DefaultVal:  "3279-4-E",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_NO_VERIFY_CERT",
		Flag:        "-noverifycert",
		Description: "Do not verify the TLS host certificate",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_NVT",
		Flag:        "-nvt",
		Description: "Force NVT mode -- do not negotiate 3270 mode",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_OVERSIZE",
		Flag:        "-oversize",
		Description: "Make the display larger than the default for the 3270 model",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionArgs,
	},
	{
		EnvVar:      "S3270_PORT",
		Flag:        "-port",
		Description: "TCP port to connect to",
		Default:     "23",
		DefaultVal:  "23",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_PROXY",
		Flag:        "-proxy",
		Description: "Type of proxy and proxy server to use",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_SCRIPT_PORT",
		Flag:        "-scriptport",
		Description: "Accept TCP connections for s3270 protocol sessions",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_SCRIPT_PORT_ONCE",
		Flag:        "-scriptportonce",
		Description: "Accept only one -scriptport session",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_SET",
		Flag:        "-set",
		Description: "Set a Boolean resource to true or set a resource to some value",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionArgs,
	},
	{
		EnvVar:      "S3270_SOCKET",
		Flag:        "-socket",
		Description: "Accept s3270 protocol sessions on the Unix-domain socket /tmp/x3sck.PID",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_TLS_MAX_PROTOCOL",
		Flag:        "-tlsmaxprotocol",
		Description: "Set the maximum TLS protocol",
		Default:     "varies",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_TLS_MIN_PROTOCOL",
		Flag:        "-tlsminprotocol",
		Description: "Set the minimum TLS protocol",
		Default:     "varies",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_TERMINAL_NAME",
		Flag:        "-tn",
		Description: "Use terminal-name as the terminal name reported to the host",
		Default:     "varies",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_TRACE",
		Flag:        "-trace",
		Description: "Turn on data stream and action tracing",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_TRACE_FILE",
		Flag:        "-tracefile",
		Description: "Use file-name as the file for data stream and action tracing",
		Default:     "POSIX: /tmp/x3trc.PID; Windows: x3trc.PID.txt",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_TRACE_FILE_SIZE",
		Flag:        "-tracefilesize",
		Description: "Limit trace files to bytes bytes in size",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_USER",
		Flag:        "-user",
		Description: "Use user-name in the reply to TELNET NEW-ENVIRON sub-negotiation",
		Default:     "varies",
		DefaultVal:  "",
		Kind:        S3270OptionValue,
	},
	{
		EnvVar:      "S3270_UTENV",
		Flag:        "-utenv",
		Description: "Allow unit-test-specific environment variables to have effect",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_UTF8",
		Flag:        "-utf8",
		Description: "Use UTF-8 encoding for all I/O on the workstation",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_VERSION",
		Flag:        "-v",
		Description: "Display version information on standard output and then exit",
		Default:     "false",
		DefaultVal:  "false",
		Kind:        S3270OptionBool,
	},
	{
		EnvVar:      "S3270_XRM",
		Flag:        "-xrm",
		Description: "Set the value of a resource",
		Default:     "(none)",
		DefaultVal:  "",
		Kind:        S3270OptionArgs,
	},
}

type S3270EnvOverrides struct {
	Model       string
	CodePage    string
	Args        []string
	ExecArgs    []string
	HasModel    bool
	HasCodePage bool
}

func S3270OptionSpecs() []S3270OptionSpec {
	specs := make([]S3270OptionSpec, len(s3270OptionSpecs))
	copy(specs, s3270OptionSpecs)
	return specs
}

// EnsureDotEnv writes a default .env file if none exists.
func EnsureDotEnv(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	content := buildDotEnvContent()
	return chaos.WriteFileAtomic(path, []byte(content), dotEnvMode)
}

// dotEnvMode keeps .env to its owner: it holds the API token, the TLS key
// password and proxy credentials.
const dotEnvMode = 0o600

// UpsertDotEnvValue writes or updates a key=value pair in a .env file.
func UpsertDotEnvValue(path, key, value string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("empty key")
	}

	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			return chaos.WriteFileAtomic(path, []byte(key+"="+value+"\n"), dotEnvMode)
		}
		return err
	}

	// A rename replaces a symlink rather than writing through it.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		check := trimmed
		if strings.HasPrefix(check, "export ") {
			check = strings.TrimSpace(strings.TrimPrefix(check, "export "))
		}
		k, _, ok := parseEnvLine(check)
		if !ok {
			continue
		}
		if k == key {
			lines[i] = key + "=" + value
			found = true
			break
		}
	}

	if !found {
		if len(lines) == 0 {
			lines = []string{key + "=" + value}
		} else {
			if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
				lines = append(lines, "")
			}
			lines = append(lines, key+"="+value)
		}
	}

	content := strings.Join(lines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	// Written whole and renamed into place: a crash mid-write used to leave a
	// truncated .env, and with it every setting.
	return chaos.WriteFileAtomic(path, []byte(content), dotEnvMode)
}

// ReadDotEnv reads key=value pairs from a .env file.
func ReadDotEnv(path string) (map[string]string, error) {
	values := make(map[string]string)
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, value, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// LoadDotEnv loads environment variables from a .env file without overriding existing variables.
func LoadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, value, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, value)
	}
	return scanner.Err()
}

// S3270EnvOverridesFromEnv builds s3270 command-line arguments from environment variables.
func S3270EnvOverridesFromEnv() (S3270EnvOverrides, error) {
	var overrides S3270EnvOverrides
	var parseErr error
	certFile := strings.TrimSpace(os.Getenv("S3270_CERT_FILE"))
	keyFile := strings.TrimSpace(os.Getenv("S3270_KEY_FILE"))

	for _, spec := range s3270OptionSpecs {
		value := strings.TrimSpace(os.Getenv(spec.EnvVar))
		if value == "" {
			continue
		}

		switch spec.EnvVar {
		case "S3270_MODEL":
			overrides.Model = value
			overrides.HasModel = true
			continue
		case "S3270_CODE_PAGE":
			overrides.CodePage = value
			overrides.HasCodePage = true
			continue
		case "S3270_CERT_FILE_TYPE":
			if certFile == "" {
				continue
			}
		case "S3270_KEY_FILE_TYPE":
			if keyFile == "" {
				continue
			}
		}

		switch spec.Kind {
		case S3270OptionBool:
			if parseBool(value) {
				overrides.Args = append(overrides.Args, spec.Flag)
			}
		case S3270OptionValue:
			overrides.Args = append(overrides.Args, spec.Flag, value)
		case S3270OptionArgs:
			args, err := SplitArgs(value)
			if err != nil && parseErr == nil {
				parseErr = err
			}
			if len(args) > 0 {
				if spec.EnvVar == "S3270_EXEC_COMMAND" {
					overrides.ExecArgs = append([]string{spec.Flag}, args...)
				} else {
					overrides.Args = append(overrides.Args, spec.Flag)
					overrides.Args = append(overrides.Args, args...)
				}
			}
		}
	}

	return overrides, parseErr
}

func buildDotEnvContent() string {
	var buf bytes.Buffer
	buf.WriteString("# S3270 command-line options (.env overrides).\n")
	buf.WriteString("# Values are passed to the s3270 CLI unless empty/false.\n\n")
	for _, spec := range s3270OptionSpecs {
		buf.WriteString(fmt.Sprintf("# %s: %s (default: %s)\n", spec.Flag, spec.Description, spec.Default))
		buf.WriteString(fmt.Sprintf("%s=%s\n\n", spec.EnvVar, spec.DefaultVal))
	}
	buf.WriteString("# 3270Web UI preferences.\n")
	buf.WriteString("# Show virtual keyboard by default for new sessions.\n")
	buf.WriteString("APP_USE_KEYPAD=false\n")
	buf.WriteString("# Chaos Explorer defaults.\n")
	buf.WriteString("CHAOS_MAX_STEPS=100\n")
	buf.WriteString("CHAOS_TIME_BUDGET_SEC=300\n")
	buf.WriteString("CHAOS_STEP_DELAY_SEC=0.5\n")
	buf.WriteString("CHAOS_SEED=0\n")
	buf.WriteString("CHAOS_MAX_FIELD_LENGTH=40\n")
	buf.WriteString("# 0..1 scale for preferring learned working input values (higher = reuse more).\n")
	buf.WriteString("CHAOS_LEARNED_INPUT_REUSE_BIAS=1.0\n")
	buf.WriteString("# 0..1 scale for preferring learned working keys such as Enter/PF keys (higher = reuse more).\n")
	buf.WriteString("CHAOS_LEARNED_KEY_REUSE_BIAS=1.0\n")
	buf.WriteString("# 0..1 export balance: 1 exports only successful chaos path steps; lower values add sampled unsuccessful attempts as safe CheckValue steps.\n")
	buf.WriteString("CHAOS_EXPORT_SUCCESS_BALANCE=1.0\n")
	buf.WriteString("CHAOS_OUTPUT_FILE=\n")
	buf.WriteString("# Overwrite prefilled input values more aggressively during chaos runs.\n")
	buf.WriteString("CHAOS_FORCE_OVERRIDE_EXISTING_INPUTS=true\n")
	buf.WriteString("# Exclude no-progress chaos events (no screen transition) from chaos event history.\n")
	buf.WriteString("CHAOS_EXCLUDE_NO_PROGRESS_EVENTS=true\n")
	buf.WriteString("\n# Accounts and sign-in.\n")
	buf.WriteString("# none  - no sign-in; one operator owns everything (the default)\n")
	buf.WriteString("# local - a sign-in page and an account each, kept in users.json\n")
	buf.WriteString("# oidc  - sign in through an identity provider, with local accounts\n")
	buf.WriteString("#         still accepted so there is a way in when it cannot be reached\n")
	buf.WriteString("AUTH_MODE=none\n")
	buf.WriteString("# The identity provider, for AUTH_MODE=oidc. The issuer is its base URL\n")
	buf.WriteString("# exactly as it appears in the tokens it signs; everything else is read\n")
	buf.WriteString("# from its discovery document.\n")
	buf.WriteString("OIDC_ISSUER=\n")
	buf.WriteString("OIDC_CLIENT_ID=\n")
	buf.WriteString("OIDC_CLIENT_SECRET=\n")
	buf.WriteString("# This server's callback, registered with the provider. It must be the\n")
	buf.WriteString("# address a browser reaches, ending in /auth/sso/callback.\n")
	buf.WriteString("OIDC_REDIRECT_URL=\n")
	buf.WriteString("# Which claim names the person, and which carries their groups.\n")
	buf.WriteString("# Empty username claim tries preferred_username, email, then name.\n")
	buf.WriteString("OIDC_USERNAME_CLAIM=\n")
	buf.WriteString("OIDC_GROUPS_CLAIM=groups\n")
	buf.WriteString("# Groups that grant administration, and groups required to sign in at\n")
	buf.WriteString("# all. Both empty means the provider says nothing about either, and an\n")
	buf.WriteString("# administrator decides here instead.\n")
	buf.WriteString("OIDC_ADMIN_GROUPS=\n")
	buf.WriteString("OIDC_ALLOWED_GROUPS=\n")
	buf.WriteString("# Also end the session at the provider when signing out here.\n")
	buf.WriteString("OIDC_END_SESSION=false\n")
	buf.WriteString("\n# Headless API and MCP server.\n")
	buf.WriteString("# Bearer token for /api/v1 and the MCP HTTP transport. The whole surface\n")
	buf.WriteString("# returns 503 while this is empty, so it cannot be exposed by accident.\n")
	buf.WriteString("# One shared token for one operator: with AUTH_MODE=local the instance\n")
	buf.WriteString("# refuses to start with this set, and clients use a token issued per\n")
	buf.WriteString("# account instead (3270Web token add <username> <name>).\n")
	buf.WriteString("API_TOKEN=\n")
	buf.WriteString("# Allow the headless API to open sessions against the bundled sample apps\n")
	buf.WriteString("# (sampleapp:app1, mock, demo). Off by default: a sample app is a listener\n")
	buf.WriteString("# this process starts on your behalf.\n")
	buf.WriteString("ALLOW_SAMPLE_APPS=false\n")
	buf.WriteString("# Tool tier for the MCP server: readonly, interactive or full.\n")
	buf.WriteString("# full adds chaos exploration, which presses keys unattended.\n")
	buf.WriteString("MCP_TOOLS=interactive\n")
	buf.WriteString("# Comma-separated glob list of hosts an AI client may connect to.\n")
	buf.WriteString("# Narrower than ALLOWED_HOSTS below, which applies to everyone.\n")
	buf.WriteString("# Empty means whatever the server allows.\n")
	buf.WriteString("MCP_ALLOWED_HOSTS=\n")
	buf.WriteString("\n# The AI chat. These are the administrator's switches: none of them can be\n")
	buf.WriteString("# changed from the settings page or by the chat itself.\n")
	buf.WriteString("# Turn the AI chat off for everyone on this instance.\n")
	buf.WriteString("AI_CHAT_DISABLED=false\n")
	buf.WriteString("# Comma-separated provider ids that may be used (github-copilot, anthropic,\n")
	buf.WriteString("# openai, ollama, ...). Empty means all of them.\n")
	buf.WriteString("AI_ALLOWED_PROVIDERS=\n")
	buf.WriteString("# Comma-separated glob list of hosts a custom provider base URL may name.\n")
	buf.WriteString("# Empty means any host the address rules allow.\n")
	buf.WriteString("AI_ALLOWED_ENDPOINT_HOSTS=\n")
	buf.WriteString("# Whether a provider endpoint may be on a loopback or private address.\n")
	buf.WriteString("# Empty follows AUTH_MODE: allowed with none (your own machine, your own\n")
	buf.WriteString("# local model), refused once people sign in. Set true or false to decide.\n")
	buf.WriteString("AI_ALLOW_PRIVATE_ENDPOINTS=\n")
	buf.WriteString("\n# Limits.\n")
	buf.WriteString("# Comma-separated glob list of hosts this instance may connect to at all,\n")
	buf.WriteString("# on every path: the connect form, the tab bar, the REST API and MCP.\n")
	buf.WriteString("# Empty means any host the usual validation allows, which on a shared\n")
	buf.WriteString("# instance makes the terminal a route into whatever the container can reach.\n")
	buf.WriteString("ALLOWED_HOSTS=\n")
	buf.WriteString("# Requests a minute per account on the routes that cost the instance\n")
	buf.WriteString("# something: opening sessions, chaos exploration, file transfer, AI chat.\n")
	buf.WriteString("# 0 turns one off.\n")
	buf.WriteString("RATE_LIMIT_CONNECT=20\n")
	buf.WriteString("RATE_LIMIT_CHAOS=10\n")
	buf.WriteString("RATE_LIMIT_TRANSFER=20\n")
	buf.WriteString("RATE_LIMIT_AI=60\n")
	return buf.String()
}

func parseEnvLine(line string) (string, string, bool) {
	idx := strings.IndexRune(line, '=')
	if idx == -1 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:idx])
	if key == "" {
		return "", "", false
	}
	value := strings.TrimSpace(line[idx+1:])
	if value == "" {
		return key, "", true
	}
	unquoted, err := strconv.Unquote(value)
	if err == nil {
		return key, unquoted, true
	}
	return key, value, true
}

func parseBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// SplitArgs parses a command-line string into arguments, handling quoted strings and escapes.
func SplitArgs(input string) ([]string, error) {
	var args []string
	var current bytes.Buffer
	var inSingle, inDouble, escaped, inToken bool

	flush := func() {
		if !inToken {
			return
		}
		args = append(args, current.String())
		current.Reset()
		inToken = false
	}

	for _, r := range input {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\' && !inSingle:
			escaped = true
			inToken = true
		case r == '\'' && !inDouble:
			inSingle = !inSingle
			inToken = true
		case r == '"' && !inSingle:
			inDouble = !inDouble
			inToken = true
		case unicode.IsSpace(r) && !inSingle && !inDouble:
			flush()
		default:
			current.WriteRune(r)
			inToken = true
		}
	}
	if escaped || inSingle || inDouble {
		return args, fmt.Errorf("unterminated quote or escape in %q", input)
	}
	flush()
	return args, nil
}
