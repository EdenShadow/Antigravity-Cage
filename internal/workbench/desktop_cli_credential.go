package workbench

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// The Antigravity CLI keeps its OAuth grant in $HOME/.gemini, so the account's
// own CLI home is also the file to export. Linux has no OS keyring, so the CLI
// writes plain JSON there; a go-keyring export is the same JSON in base64.
const agyCredentialRelativePath = ".gemini/antigravity-cli/antigravity-oauth-token"

const (
	agyCredentialMarker        = "CAGE_CREDENTIAL"
	agyCredentialMissingMarker = "CAGE_NO_CREDENTIAL"
)

// agyCredential is the export format, matching the cpa-credential.json shape:
// auth_method, id_token_email and a token object with the four OAuth fields.
type agyCredential struct {
	AuthMethod   string             `json:"auth_method"`
	IDTokenEmail string             `json:"id_token_email"`
	Token        agyCredentialToken `json:"token"`
}

type agyCredentialToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Expiry       string `json:"expiry"`
	TokenType    string `json:"token_type"`
}

func agyCredentialScript(id string) string {
	return `real="$HOME"
h=` + desktopCLIHome(id) + `
f="$h/` + agyCredentialRelativePath + `"
if [ ! -r "$f" ]; then printf '` + agyCredentialMissingMarker + `\n'; exit 0; fi
printf '` + agyCredentialMarker + `\n'
cat "$f"
`
}

// decodeAgyCredentialBody accepts the three forms the CLI may have written:
// plain JSON, the same JSON with a go-keyring-base64: prefix, or bare base64.
func decodeAgyCredentialBody(data []byte) ([]byte, error) {
	body := strings.TrimSpace(string(data))
	if body == "" {
		return nil, errors.New("登录凭据是空的")
	}
	body = strings.TrimPrefix(body, "go-keyring-base64:")
	if strings.HasPrefix(body, "{") {
		return []byte(body), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, errors.New("登录凭据格式无法识别")
	}
	return decoded, nil
}

// parseAgyCredential normalizes the stored grant. The CLI nests the token under
// "token", but an early or third-party export may be flat, so both are read.
func parseAgyCredential(data []byte) (agyCredential, error) {
	raw, err := decodeAgyCredentialBody(data)
	if err != nil {
		return agyCredential{}, err
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return agyCredential{}, errors.New("登录凭据不是有效的 JSON")
	}

	container := payload
	if nested, ok := payload["token"].(map[string]any); ok {
		container = nested
	}
	if _, ok := container["access_token"].(string); !ok {
		for _, value := range payload {
			if nested, ok := value.(map[string]any); ok {
				if _, ok := nested["access_token"].(string); ok {
					container = nested
					break
				}
			}
		}
	}

	field := func(keys ...string) string {
		for _, source := range []map[string]any{container, payload} {
			for _, key := range keys {
				if value, ok := source[key].(string); ok && strings.TrimSpace(value) != "" {
					return value
				}
			}
		}
		return ""
	}

	credential := agyCredential{
		AuthMethod:   field("auth_method", "authMethod"),
		IDTokenEmail: field("id_token_email", "email", "account_email", "user_email"),
		Token: agyCredentialToken{
			AccessToken:  field("access_token", "accessToken"),
			RefreshToken: field("refresh_token", "refreshToken"),
			Expiry:       field("expiry", "expires_at", "expiresAt"),
			TokenType:    field("token_type", "tokenType"),
		},
	}
	if credential.Token.AccessToken == "" {
		return agyCredential{}, errors.New("登录凭据里没有 access_token")
	}
	if credential.Token.TokenType == "" {
		credential.Token.TokenType = "Bearer"
	}
	return credential, nil
}

func agyCredentialFilename(credential agyCredential, id string) string {
	name := strings.TrimSpace(credential.IDTokenEmail)
	if name == "" {
		name = id
	}
	name = strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "" {
		name = "antigravity"
	}
	return name + "-credential.json"
}

// GET /api/desktop-instances/{id}/cli-credential: the account's stored OAuth
// grant as exportable JSON. This only reads a file, so it needs no CLI run.
func (s *Server) desktopCLICredential(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validDesktopInstance(id) {
		http.NotFound(w, r)
		return
	}
	if !s.vmRunning() {
		http.Error(w, "请先启动环境", http.StatusConflict)
		return
	}
	list, err := s.cliAccountRoster()
	if err != nil {
		requestError(w, err)
		return
	}
	if !list.hasDesktop(id) {
		http.NotFound(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	data, err := s.guest(ctx, agyCredentialScript(id))
	if err != nil {
		http.Error(w, "无法读取该账号的登录凭据", http.StatusBadGateway)
		return
	}

	marker, body, _ := strings.Cut(string(data), "\n")
	switch strings.TrimSpace(marker) {
	case agyCredentialMissingMarker:
		http.Error(w, "该账号还没有登录凭据，请先完成命令行授权", http.StatusConflict)
		return
	case agyCredentialMarker:
	default:
		http.Error(w, "无法读取该账号的登录凭据", http.StatusBadGateway)
		return
	}

	credential, err := parseAgyCredential([]byte(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonReply(w, map[string]any{
		"filename":   agyCredentialFilename(credential, id),
		"credential": credential,
	})
}
