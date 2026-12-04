// Package auth valida os tokens JWT emitidos pelo serviço shop.
package auth

import (
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

const (
	RoleBuyer = "buyer"
	RoleAdmin = "admin"

	// MinSecretLen: HS256 com um segredo curto é fácil de adivinhar por força bruta.
	MinSecretLen = 32
)

var ErrInvalidToken = errors.New("token inválido")

// Claims: sub (id do utilizador), exp e role. O resto vem de RegisteredClaims.
type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type Verifier struct {
	secret []byte
}

func NewVerifier(secret string) (*Verifier, error) {
	if len(secret) < MinSecretLen {
		return nil, fmt.Errorf("JWT_SECRET deve ter pelo menos %d caracteres", MinSecretLen)
	}
	return &Verifier{secret: []byte(secret)}, nil
}

// Parse verifica assinatura, algoritmo, expiração e campos obrigatórios.
func (v *Verifier) Parse(raw string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims,
		func(*jwt.Token) (any, error) { return v.secret, nil },
		// Só HS256: impede o ataque "alg=none" e a troca de algoritmo.
		jwt.WithValidMethods([]string{"HS256"}),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	// Um token sem exp nunca expiraria; sem sub não identifica ninguém.
	if claims.Subject == "" || claims.ExpiresAt == nil {
		return nil, fmt.Errorf("%w: faltam sub ou exp", ErrInvalidToken)
	}
	if claims.Role != RoleBuyer && claims.Role != RoleAdmin {
		return nil, fmt.Errorf("%w: role desconhecido", ErrInvalidToken)
	}
	return claims, nil
}
