
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const adminSessionDuration = 8 * time.Hour

var adminSessions = struct {
	sync.Mutex
	items map[string]adminSession
}{
	items: make(map[string]adminSession),
}

type adminSession struct {
	ExpiresAt time.Time
}

type adminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type adminBooking struct {
	ID            int64  `json:"id"`
	CustomerName  string `json:"customer_name"`
	CustomerEmail string `json:"customer_email"`
	ServiceName   string `json:"service_name"`
	BookingDate   string `json:"booking_date"`
	StartTime     string `json:"start_time"`
	Status        string `json:"status"`
}

type adminStatusRequest struct {
	Status string `json:"status"`
}

func adminCookieSecure() bool {
	return strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true")
}

func adminCookieSameSite() http.SameSite {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SAME_SITE"))) {
	case "none":
		return http.SameSiteNoneMode
	case "lax":
		return http.SameSiteLaxMode
	default:
		return http.SameSiteStrictMode
	}
}

func setAdminCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     "elan_admin_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   adminCookieSecure(),
		SameSite: adminCookieSameSite(),
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "elan_admin_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   adminCookieSecure(),
		SameSite: adminCookieSameSite(),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func adminJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func adminError(w http.ResponseWriter, status int, message string) {
	adminJSON(w, status, map[string]string{"error": message})
}

func (a *API) adminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		adminError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}

	expectedUsername := os.Getenv("ADMIN_USERNAME")
	expectedPassword := os.Getenv("ADMIN_PASSWORD")

	if expectedUsername == "" || expectedPassword == "" {
		adminError(w, http.StatusInternalServerError, "Admin credentials are not configured.")
		return
	}

	var input adminLoginRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		adminError(w, http.StatusBadRequest, "Invalid login request.")
		return
	}

	usernameOK := subtle.ConstantTimeCompare(
		[]byte(input.Username),
		[]byte(expectedUsername),
	) == 1

	passwordOK := subtle.ConstantTimeCompare(
		[]byte(input.Password),
		[]byte(expectedPassword),
	) == 1

	if !usernameOK || !passwordOK {
		adminError(w, http.StatusUnauthorized, "Incorrect username or password.")
		return
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		adminError(w, http.StatusInternalServerError, "Could not create an admin session.")
		return
	}

	token := hex.EncodeToString(tokenBytes)
	expires := time.Now().Add(adminSessionDuration)

	adminSessions.Lock()
	adminSessions.items[token] = adminSession{ExpiresAt: expires}
	adminSessions.Unlock()

	setAdminCookie(w, token, expires)

	adminJSON(w, http.StatusOK, map[string]string{
		"message": "Login successful.",
	})
}

func (a *API) adminLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		adminError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}

	if cookie, err := r.Cookie("elan_admin_session"); err == nil {
		adminSessions.Lock()
		delete(adminSessions.items, cookie.Value)
		adminSessions.Unlock()
	}

	clearAdminCookie(w)

	adminJSON(w, http.StatusOK, map[string]string{
		"message": "Logged out.",
	})
}

func validAdminSession(r *http.Request) bool {
	cookie, err := r.Cookie("elan_admin_session")
	if err != nil || cookie.Value == "" {
		return false
	}

	now := time.Now()

	adminSessions.Lock()
	defer adminSessions.Unlock()

	session, ok := adminSessions.items[cookie.Value]
	if !ok {
		return false
	}

	if now.After(session.ExpiresAt) {
		delete(adminSessions.items, cookie.Value)
		return false
	}

	return true
}

func (a *API) adminSessionCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		adminError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}

	if !validAdminSession(r) {
		adminError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}

	adminJSON(w, http.StatusOK, map[string]string{
		"message": "Authenticated.",
	})
}

func (a *API) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !validAdminSession(r) {
			adminError(w, http.StatusUnauthorized, "Please sign in again.")
			return
		}

		next(w, r)
	}
}

func (a *API) adminBookings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		adminError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	rows, err := a.DB.Query(ctx, `
		SELECT b.id, c.full_name, c.email, s.name,
		       b.booking_date::text,
		       TO_CHAR(b.start_time, 'HH24:MI'),
		       b.status
		FROM bookings b
		JOIN customers c ON c.id = b.customer_id
		JOIN services s ON s.id = b.service_id
		ORDER BY b.booking_date DESC, b.start_time DESC, b.id DESC
	`)
	if err != nil {
		adminError(w, http.StatusInternalServerError, "Could not load appointments.")
		return
	}
	defer rows.Close()

	bookings := make([]adminBooking, 0)

	for rows.Next() {
		var b adminBooking

		if err := rows.Scan(
			&b.ID,
			&b.CustomerName,
			&b.CustomerEmail,
			&b.ServiceName,
			&b.BookingDate,
			&b.StartTime,
			&b.Status,
		); err != nil {
			adminError(w, http.StatusInternalServerError, "Could not read appointments.")
			return
		}

		bookings = append(bookings, b)
	}

	if err := rows.Err(); err != nil {
		adminError(w, http.StatusInternalServerError, "Could not read appointments.")
		return
	}

	adminJSON(w, http.StatusOK, bookings)
}

func (a *API) updateBookingStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		adminError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}

	var input adminStatusRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		adminError(w, http.StatusBadRequest, "Invalid status update request.")
		return
	}

	status := strings.ToLower(strings.TrimSpace(input.Status))

	switch status {
	case "pending", "confirmed", "cancelled", "completed":
	default:
		adminError(w, http.StatusBadRequest,
			"Status must be pending, confirmed, cancelled, or completed.")
		return
	}

	idText := strings.TrimSpace(r.URL.Query().Get("id"))
	bookingID, err := strconv.ParseInt(idText, 10, 64)

	if err != nil || bookingID <= 0 {
		adminError(w, http.StatusBadRequest, "Invalid appointment ID.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	tag, err := a.DB.Exec(
		ctx,
		`UPDATE bookings SET status = $1 WHERE id = $2`,
		status,
		bookingID,
	)
	if err != nil {
		adminError(w, http.StatusInternalServerError, "Could not update appointment status.")
		return
	}

	if tag.RowsAffected() == 0 {
		adminError(w, http.StatusNotFound, "Appointment not found.")
		return
	}

	adminJSON(w, http.StatusOK, map[string]string{
		"message": "Appointment status updated.",
		"status":  status,
	})
}
