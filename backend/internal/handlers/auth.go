// Package handlers contains the HTTP layer: request parsing, validation
// calls and response shaping. All business rules about input live in the
// validation package; handlers only orchestrate.
package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"

	"livepolling/backend/internal/auth"
	"livepolling/backend/internal/config"
	"livepolling/backend/internal/db"
	"livepolling/backend/internal/middleware"
	"livepolling/backend/internal/models"
	"livepolling/backend/internal/redisx"
	"livepolling/backend/internal/validation"
)

type Handlers struct {
	DB  *db.DB
	RDB *redisx.Client
	Cfg *config.Config
}

type signupReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Signup validates input server-side, hashes with bcrypt, and relies on the
// unique email index to reject duplicates (409).
func (h *Handlers) Signup(c *gin.Context) {
	var req signupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if err := validation.ValidateEmail(email); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email " + err.Error()})
		return
	}
	if err := validation.ValidatePassword(req.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password " + err.Error()})
		return
	}

	hash, err := hashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not hash password"})
		return
	}
	user := &models.User{Email: email, PasswordHash: hash}
	if err := h.DB.CreateUser(c.Request.Context(), user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "an account with this email already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create account"})
		return
	}

	token, err := auth.IssueToken(user.ID.Hex(), user.Email, h.Cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not issue token"})
		return
	}
	c.JSON(http.StatusCreated, authResponse{Token: token, User: user})
}

func (h *Handlers) Login(c *gin.Context) {
	var req signupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))

	user, err := h.DB.UserByEmail(c.Request.Context(), email)
	if errors.Is(err, db.ErrNotFound) {
		// Same message for unknown email and wrong password: don't leak
		// which accounts exist.
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not log in"})
		return
	}
	if !passwordMatches(user.PasswordHash, req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	token, err := auth.IssueToken(user.ID.Hex(), user.Email, h.Cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not issue token"})
		return
	}
	c.JSON(http.StatusOK, authResponse{Token: token, User: user})
}

// Me lets the frontend rehydrate its session from a stored token.
func (h *Handlers) Me(c *gin.Context) {
	user, err := h.DB.UserByID(c.Request.Context(), idFromHex(middleware.UserID(c)))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid session"})
		return
	}
	c.JSON(http.StatusOK, user)
}

type authResponse struct {
	Token string       `json:"token"`
	User  *models.User `json:"user"`
}
