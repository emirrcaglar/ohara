package db

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

func newToken() string {
	var secret [32]byte
	_, _ = rand.Read(secret[:])
	return hex.EncodeToString(secret[:])
}

func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func (db *DB) CreateSession(userID int64, expires time.Time) (string, error) {
	token := newToken()
	if _, err := db.Exec(`DELETE FROM web_sessions WHERE expires_at <= ?`, time.Now().Unix()); err != nil {
		return "", err
	}
	_, err := db.Exec(`INSERT INTO web_sessions VALUES (?, ?, ?)`, tokenHash(token), userID, expires.Unix())
	return token, err
}

func (db *DB) SessionUser(token string) (*User, error) {
	var user User
	err := db.QueryRow(`
		SELECT u.id, u.username, u.password_hash, u.role, u.is_approved, u.pfp
		FROM web_sessions s JOIN user u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.is_approved = 1`,
		tokenHash(token), time.Now().Unix(),
	).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.Role, &user.IsApproved, &user.PFP)
	return &user, err
}

func (db *DB) DeleteSession(token string) error {
	_, err := db.Exec(`DELETE FROM web_sessions WHERE token_hash = ?`, tokenHash(token))
	return err
}

func (db *DB) ReplaceLANToken(userID int64) (string, error) {
	token := newToken()
	_, err := db.Exec(`INSERT INTO lan_tokens VALUES (?, ?)
		ON CONFLICT(user_id) DO UPDATE SET token_hash = excluded.token_hash`, userID, tokenHash(token))
	return token, err
}

func (db *DB) LANTokenUser(token string) (int64, error) {
	var id int64
	hash := tokenHash(token)
	err := db.QueryRow(`SELECT u.id FROM lan_tokens t JOIN user u ON u.id = t.user_id
		WHERE t.token_hash = ? AND u.is_approved = 1`, hash).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = db.QueryRow(`SELECT u.id FROM devices d JOIN user u ON u.id = d.user_id
		WHERE d.token_hash = ? AND u.is_approved = 1`, hash).Scan(&id)
	return id, err
}

func (db *DB) RevokeLANToken(userID int64) error {
	_, err := db.Exec(`DELETE FROM lan_tokens WHERE user_id = ?`, userID)
	return err
}
