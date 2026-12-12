package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/logger"

	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	DB  *db.DB
	Log *logger.Logger
	LAN bool
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type UpdatePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type UpdatePFPRequest struct {
	PFP *int `json:"pfp"`
}

func (h *AuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] login request decode failed err=%v", err)
		}
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	user, err := h.DB.GetUserByUsername(req.Username)
	if err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] login failed username=%s err=%v", req.Username, err)
		}
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	if !user.IsApproved {
		if h.Log != nil {
			h.Log.Warn("[auth] login blocked pending approval username=%s", req.Username)
		}
		http.Error(w, "Account pending approval", http.StatusForbidden)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] login failed invalid password username=%s", req.Username)
		}
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	if h.Log != nil {
		h.Log.Info("[auth] login success username=%s role=%s", user.Username, user.Role)
	}

	if err := h.setSession(w, r, user.ID); err != nil {
		http.Error(w, "Failed to create session", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *AuthHandler) CookieName() string {
	if h.LAN {
		return "ohara_lan_session"
	}
	return "session"
}

func (h *AuthHandler) setSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	lifetime := 24 * time.Hour
	if h.LAN {
		lifetime = 30 * 24 * time.Hour
	}
	expires := time.Now().Add(lifetime)
	token, err := h.DB.CreateSession(userID, expires)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.CookieName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
	})
	return nil
}

func (h *AuthHandler) HandleRegister(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] register request decode failed err=%v", err)
		}
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	if req.Username == "" || req.Password == "" {
		if h.Log != nil {
			h.Log.Warn("[auth] register rejected missing fields username=%q", req.Username)
		}
		http.Error(w, "Username and password required", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		if h.Log != nil {
			h.Log.Error("[auth] register password hash failed username=%s err=%v", req.Username, err)
		}
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	_, err = h.DB.Exec(`
		INSERT INTO user (username, password_hash, role, is_approved)
		VALUES (?, ?, 'user', 0)
	`, req.Username, string(hash))

	if err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] register conflict username=%s err=%v", req.Username, err)
		}
		http.Error(w, "Username already exists", http.StatusConflict)
		return
	}

	if h.Log != nil {
		h.Log.Info("[auth] register success username=%s", req.Username)
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *AuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(h.CookieName()); err == nil {
		if err := h.DB.DeleteSession(cookie.Value); err != nil {
			http.Error(w, "Failed to end session", http.StatusInternalServerError)
			return
		}
	}
	if h.Log != nil {
		h.Log.Info("[auth] logout")
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.CookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	w.WriteHeader(http.StatusOK)
}

func (h *AuthHandler) HandleUpdatePassword(w http.ResponseWriter, r *http.Request) {
	var req UpdatePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] password update request decode failed err=%v", err)
		}
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		if h.Log != nil {
			h.Log.Warn("[auth] password update rejected missing fields")
		}
		http.Error(w, "Current password and new password required", http.StatusBadRequest)
		return
	}

	user := GetUser(r.Context())
	if user == nil {
		if h.Log != nil {
			h.Log.Warn("[auth] password update missing user context")
		}
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] password update failed invalid current password username=%s", user.Username)
		}
		http.Error(w, "Invalid current password", http.StatusUnauthorized)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		if h.Log != nil {
			h.Log.Error("[auth] password update hash failed username=%s err=%v", user.Username, err)
		}
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	if err := h.DB.UpdateUserPassword(user.ID, string(hash)); err != nil {
		if h.Log != nil {
			h.Log.Error("[auth] password update failed username=%s err=%v", user.Username, err)
		}
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if err := h.setSession(w, r, user.ID); err != nil {
		http.Error(w, "Sign in with your new password", http.StatusInternalServerError)
		return
	}

	if h.Log != nil {
		h.Log.Info("[auth] password update success username=%s", user.Username)
	}
	w.WriteHeader(http.StatusOK)
}

func (h *AuthHandler) HandleUpdatePFP(w http.ResponseWriter, r *http.Request) {
	var req UpdatePFPRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] pfp update request decode failed err=%v", err)
		}
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	if req.PFP == nil {
		if h.Log != nil {
			h.Log.Warn("[auth] pfp update rejected missing pfp")
		}
		http.Error(w, "PFP integer required", http.StatusBadRequest)
		return
	}
	pfp := *req.PFP

	user := GetUser(r.Context())
	if user == nil {
		if h.Log != nil {
			h.Log.Warn("[auth] pfp update missing user context")
		}
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}

	if err := h.DB.UpdateUserPFP(user.ID, pfp); err != nil {
		if h.Log != nil {
			h.Log.Error("[auth] pfp update failed username=%s pfp=%d err=%v", user.Username, pfp, err)
		}
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if h.Log != nil {
		h.Log.Info("[auth] pfp update success username=%s pfp=%d", user.Username, pfp)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"pfp": pfp,
	})
}

func (h *AuthHandler) HandleMe(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(h.CookieName())
	if err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] me missing session cookie")
		}
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}

	user, err := h.DB.SessionUser(cookie.Value)
	if err != nil {
		if h.Log != nil {
			h.Log.Warn("[auth] me lookup failed username=%s err=%v", cookie.Value, err)
		}
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":         user.ID,
		"username":   user.Username,
		"role":       user.Role,
		"isApproved": user.IsApproved,
		"pfp":        user.PFP,
		"lan":        h.LAN,
	})
}
