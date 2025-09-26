package token

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/golang-jwt/jwt/v5"
)

func BuildJWTToken(user *models.UserModel, config *types.JWTConfig) (*types.TokenResponse, error) {
	if len(config.SecretKey) < 32 {
		return nil, errors.New("secret key must be at least 32 bytes long")
	}

	now := time.Now()
	accessTokenExpiry := now.Add(config.AccessTokenTTL)

	accessClaims := types.JWTClaims{
		UserID: user.ID,
		Email:  user.Email,
		Name:   user.Name,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        generateJTI(),
			Subject:   user.ID,
			Audience:  jwt.ClaimStrings{config.Audience},
			Issuer:    config.Issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(accessTokenExpiry),
		},
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessTokenString, err := accessToken.SignedString(config.SecretKey)
	if err != nil {
		return nil, err
	}

	refreshClaims := jwt.RegisteredClaims{
		ID:        generateJTI(),
		Subject:   user.ID,
		Audience:  jwt.ClaimStrings{config.Audience},
		Issuer:    config.Issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(config.RefreshTokenTTL)),
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString(config.SecretKey)
	if err != nil {
		return nil, err
	}

	return &types.TokenResponse{
		AccessToken:  accessTokenString,
		RefreshToken: refreshTokenString,
		TokenType:    "Bearer",
		ExpiresIn:    int64(config.AccessTokenTTL.Seconds()),
		ExpiresAt:    accessTokenExpiry,
	}, nil
}

func generateJTI() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(bytes)
}

func ValidateToken(tokenString string, config *types.JWTConfig) (*types.JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &types.JWTClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("invalid signing method")
		}
		return config.SecretKey, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*types.JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}
