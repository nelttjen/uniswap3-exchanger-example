// Package auth provides authentication and authorization services.
package auth

import (
	"context"
	"errors"
	"strings"

	"api/internal/models"
	"api/internal/repo/gen/users"
	"api/internal/services"
	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type Service interface {
	Login(ctx context.Context, r LoginParams) (TokensResponse, error)
	LoginByUserID(ctx context.Context, userID uuid.UUID) (TokensResponse, error)
	Register(ctx context.Context, r RegisterParams) (TokensResponse, error)

	// disabled for tutor project, in real we'll use them
	// SendOTP(ctx context.Context, r SendOTPParams) error
	// VerifyOTPAndRegister(ctx context.Context, r VerifyOTPAndRegisterParams) (TokensResponse, error)
	// VerifyOTPAndResetPassword(ctx context.Context, r VerifyOTPAndResetPasswordParams) error

	Validate(ctx context.Context, t string) (TokenClaims, error)
	Refresh(ctx context.Context, t string) (TokensResponse, error)
}

type authService struct {
	logger *zap.Logger
	db     *pgxpool.Pool

	userRepo users.Querier

	jwt         JWTService
	passwordSvc PasswordService
}

type ServiceParams struct {
	services.BaseParams

	UserRepo users.Querier

	Jwt         JWTService
	PasswordSvc PasswordService
}

func NewAuthService(params ServiceParams) Service {
	return &authService{
		logger:      params.Logger,
		db:          params.DB,
		userRepo:    params.UserRepo,
		jwt:         params.Jwt,
		passwordSvc: params.PasswordSvc,
	}
}

// Login errors:
// ErrUserInvalidCredentials - invalid identifier or password
// ErrTokenEncodeInternal - failed to encode JWT token
func (s *authService) Login(ctx context.Context, r LoginParams) (TokensResponse, error) {
	identifier := r.Identifier
	if strings.Contains(identifier, "@") {
		identifier = strings.ToLower(r.Identifier)
	}

	user, err := s.userRepo.FindUserForLogin(ctx, s.db, identifier)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TokensResponse{}, ErrUserInvalidCredentials
		}
		s.logger.Error("failed to find user for login", zap.Error(err))
		return TokensResponse{}, models.ErrInternalServer
	}

	err = s.passwordSvc.ComparePassword(r.Password, user.Password)
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return TokensResponse{}, ErrUserInvalidCredentials
		}
		s.logger.Error("failed to compare password", zap.Error(err))
		return TokensResponse{}, ErrUserInvalidCredentials
	}

	jwtuser := JWTUser{
		ID:       user.ID,
		Username: user.Username,
		Email:    strings.ToLower(user.Email),
		Role:     string(user.Role),
	}

	tokens, err := s.jwt.EncodeTokens(jwtuser)
	if err != nil {
		return TokensResponse{}, err
	}

	return TokensResponse{
		Tokens: tokens,
		User:   jwtuser,
	}, nil
}

// LoginByUserID generates JWT tokens for a user by their ID.
// Used for social login flows where the user has already been authenticated by the social provider.
// Errors:
// ErrUserNotFound - user not found by ID
// ErrTokenEncodeInternal - failed to encode JWT token
func (s *authService) LoginByUserID(ctx context.Context, userID uuid.UUID) (TokensResponse, error) {
	user, err := s.userRepo.FindUserForLoginByID(ctx, s.db, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TokensResponse{}, ErrUserNotFound
		}
		s.logger.Error("failed to find user by id for social login", zap.Error(err))
		return TokensResponse{}, models.ErrInternalServer
	}

	jwtuser := JWTUser{
		ID:       user.ID,
		Username: user.Username,
		Email:    strings.ToLower(user.Email),
		Role:     string(user.Role),
	}

	tokens, err := s.jwt.EncodeTokens(jwtuser)
	if err != nil {
		return TokensResponse{}, err
	}

	return TokensResponse{
		Tokens: tokens,
		User:   jwtuser,
	}, nil
}

// Register errors:
// ErrEmailAlreadyTaken - email unique violation
// ErrUsernameAlreadyTaken - username unique violation
// ErrTokenEncodeInternal - failed to encode JWT token
// errs.ErrInternalServer - internal server error (here crypt failed or db insert failed)
func (s *authService) Register(ctx context.Context, r RegisterParams) (TokensResponse, error) {
	hashedPassword, err := s.passwordSvc.HashPassword(r.Password)
	if err != nil {
		s.logger.Error("failed to hash password", zap.Error(err))
		return TokensResponse{}, models.ErrInternalServer
	}

	user, err := s.userRepo.CreateUser(ctx, s.db, users.CreateUserParams{
		Username: r.Username,
		Email:    strings.ToLower(r.Email),
		Password: hashedPassword,
		Role:     users.UserRoleMember,
	})

	if err != nil {
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) {
			if pgerr.Code == pgerrcode.UniqueViolation {
				switch pgerr.ConstraintName {
				case users.EmailUniqueIdxKey:
					return TokensResponse{}, ErrEmailAlreadyTaken
				case users.UsernameUniqueIdxKey:
					return TokensResponse{}, ErrUsernameAlreadyTaken
				default:
					s.logger.Error("unknown constraint violation", zap.Error(err), zap.String("constraint", pgerr.ConstraintName))
					return TokensResponse{}, models.ErrInternalServer
				}
			}
		}
		s.logger.Error("failed to create user", zap.Error(err))
		return TokensResponse{}, models.ErrInternalServer
	}

	jwtuser := JWTUser{
		ID:       user.ID,
		Username: user.Username,
		Email:    strings.ToLower(user.Email),
		Role:     string(user.Role),
	}

	tokens, err := s.jwt.EncodeTokens(jwtuser)
	if err != nil {
		return TokensResponse{}, err
	}

	return TokensResponse{
		Tokens: tokens,
		User:   jwtuser,
	}, nil
}

// Validate proxy for jwt.ValidateToken
func (s *authService) Validate(_ context.Context, t string) (TokenClaims, error) {
	return s.jwt.ValidateToken(t, TokenTypeAuth)
}

// Refresh proxy for jwt.RefreshToken
func (s *authService) Refresh(_ context.Context, t string) (TokensResponse, error) {
	return s.jwt.RefreshToken(t)
}
