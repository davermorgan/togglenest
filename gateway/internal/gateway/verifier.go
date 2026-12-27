package gateway

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/coreos/go-oidc/v3/oidc"
)

// ErrAudience: the token isn't for this API.
var ErrAudience = errors.New("token audience doesn't match")

// OIDCVerifier checks tokens like API Gateway's JWT authorizer: signed by a
// key from the issuer's JWKS, from the issuer, not expired, and with the
// audience in aud (most providers' ID tokens) or client_id (Cognito's access
// tokens).
type OIDCVerifier struct {
	verifier *oidc.IDTokenVerifier
	audience string
}

// NewOIDCVerifier gets signing keys from jwksURL, which can differ from the
// issuer's address: in Compose the gateway reaches mock-oidc at
// http://mock-oidc:8080, while tokens name http://localhost:8190 as issuer.
func NewOIDCVerifier(ctx context.Context, issuer, jwksURL, audience string) *OIDCVerifier {
	keys := oidc.NewRemoteKeySet(ctx, jwksURL)
	return &OIDCVerifier{
		verifier: oidc.NewVerifier(issuer, keys, &oidc.Config{SkipClientIDCheck: true}),
		audience: audience,
	}
}

func (v *OIDCVerifier) Verify(ctx context.Context, raw string) (Identity, error) {
	tok, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, err
	}
	var claims struct {
		ClientID string `json:"client_id"`
		ACR      string `json:"acr"`
	}
	if err := tok.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("read claims: %w", err)
	}
	if !slices.Contains(tok.Audience, v.audience) && claims.ClientID != v.audience {
		return Identity{}, ErrAudience
	}
	if tok.Subject == "" {
		return Identity{}, errors.New("token has no sub")
	}
	return Identity{Subject: tok.Subject, ACR: claims.ACR}, nil
}
