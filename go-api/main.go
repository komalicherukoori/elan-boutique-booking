
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type Service struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	Price           string  `json:"price"`
	DurationMinutes int     `json:"duration_minutes"`
}

type API struct {
	DB *pgxpool.Pool
}

type BookingRequest struct {
	FullName    string `json:"full_name"`
	Email       string `json:"email"`
	ServiceID   int64  `json:"service_id"`
	BookingDate string `json:"booking_date"`
	StartTime   string `json:"start_time"`
}

type BookingResponse struct {
	ID          int64  `json:"id"`
	CustomerID  int64  `json:"customer_id"`
	ServiceID   int64  `json:"service_id"`
	BookingDate string `json:"booking_date"`
	StartTime   string `json:"start_time"`
	Status      string `json:"status"`
	Message     string `json:"message"`
}

type AvailableTime struct {
	Time string `json:"time"`
}

type AvailabilityResponse struct {
	Date           string          `json:"date"`
	ServiceID      int64           `json:"service_id"`
	AvailableTimes []AvailableTime `json:"available_times"`
}

type ExistingBooking struct {
	StartMinutes int
	Duration     int
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("encode JSON response: %v", err)
	}
}

func (api *API) getServices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "Method not allowed",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rows, err := api.DB.Query(ctx, `
		SELECT id, name, description, price::text, duration_minutes
		FROM services
		WHERE is_active = TRUE
		ORDER BY id
	`)
	if err != nil {
		log.Printf("query services: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to retrieve services",
		})
		return
	}
	defer rows.Close()

	services := make([]Service, 0)

	for rows.Next() {
		var service Service

		if err := rows.Scan(
			&service.ID,
			&service.Name,
			&service.Description,
			&service.Price,
			&service.DurationMinutes,
		); err != nil {
			log.Printf("scan service: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "Unable to retrieve services",
			})
			return
		}

		services = append(services, service)
	}

	if err := rows.Err(); err != nil {
		log.Printf("iterate services: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to retrieve services",
		})
		return
	}

	writeJSON(w, http.StatusOK, services)
}

func (api *API) getAvailability(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "Method not allowed",
		})
		return
	}

	date := r.URL.Query().Get("date")
	serviceIDText := r.URL.Query().Get("service_id")

	serviceID, err := strconv.ParseInt(serviceIDText, 10, 64)
	if err != nil || serviceID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Please provide a valid service_id",
		})
		return
	}

	indiaLocation, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		log.Printf("load India timezone: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Server timezone configuration error",
		})
		return
	}

	bookingDate, err := time.ParseInLocation("2006-01-02", date, indiaLocation)
	if err != nil || bookingDate.Format("2006-01-02") != date {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Date must use YYYY-MM-DD format",
		})
		return
	}

	if date < time.Now().In(indiaLocation).Format("2006-01-02") ||
		bookingDate.Weekday() == time.Sunday {
		writeJSON(w, http.StatusOK, AvailabilityResponse{
			Date:           date,
			ServiceID:      serviceID,
			AvailableTimes: []AvailableTime{},
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var requestedDuration int

	err = api.DB.QueryRow(ctx, `
		SELECT duration_minutes
		FROM services
		WHERE id = $1 AND is_active = TRUE
	`, serviceID).Scan(&requestedDuration)

	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Selected service does not exist or is unavailable",
		})
		return
	}
	if err != nil {
		log.Printf("get availability service: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to check service availability",
		})
		return
	}
	if requestedDuration <= 0 {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Selected service has an invalid duration",
		})
		return
	}

	const openingMinutes = 10 * 60
	const closingMinutes = 18 * 60
	const intervalMinutes = 30

	if requestedDuration > closingMinutes-openingMinutes {
		writeJSON(w, http.StatusOK, AvailabilityResponse{
			Date:           date,
			ServiceID:      serviceID,
			AvailableTimes: []AvailableTime{},
		})
		return
	}

	rows, err := api.DB.Query(ctx, `
		SELECT b.start_time::text, s.duration_minutes
		FROM bookings b
		JOIN services s ON s.id = b.service_id
		WHERE b.booking_date = $1::date
		  AND LOWER(b.status) <> 'cancelled'
	`, date)
	if err != nil {
		log.Printf("query existing bookings: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to retrieve existing bookings",
		})
		return
	}

	existingBookings := make([]ExistingBooking, 0)

	for rows.Next() {
		var startText string
		var duration int

		if err := rows.Scan(&startText, &duration); err != nil {
			log.Printf("scan existing booking: %v", err)
			rows.Close()
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "Unable to retrieve existing bookings",
			})
			return
		}

		parsedTime, parseErr := time.Parse("15:04:05", startText)
		if parseErr != nil {
			parsedTime, parseErr = time.Parse("15:04", startText)
		}
		if parseErr != nil {
			log.Printf("parse existing booking time %q: %v", startText, parseErr)
			rows.Close()
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "Unable to read an existing booking time",
			})
			return
		}

		existingBookings = append(existingBookings, ExistingBooking{
			StartMinutes: parsedTime.Hour()*60 + parsedTime.Minute(),
			Duration:     duration,
		})
	}

	rowsErr := rows.Err()
	rows.Close()

	if rowsErr != nil {
		log.Printf("iterate existing bookings: %v", rowsErr)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to retrieve existing bookings",
		})
		return
	}

	availableTimes := make([]AvailableTime, 0)

	for start := openingMinutes; start+requestedDuration <= closingMinutes; start += intervalMinutes {
		end := start + requestedDuration
		conflict := false

		for _, booking := range existingBookings {
			existingEnd := booking.StartMinutes + booking.Duration

			if start < existingEnd && booking.StartMinutes < end {
				conflict = true
				break
			}
		}

		if !conflict {
			availableTimes = append(availableTimes, AvailableTime{
				Time: time.Date(
					2000, time.January, 1,
					start/60, start%60, 0, 0, time.UTC,
				).Format("15:04"),
			})
		}
	}

	writeJSON(w, http.StatusOK, AvailabilityResponse{
		Date:           date,
		ServiceID:      serviceID,
		AvailableTimes: availableTimes,
	})
}

func (api *API) createBooking(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "Method not allowed",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req BookingRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid JSON request",
		})
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if req.FullName == "" || len(req.FullName) > 150 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Please provide a valid full name (maximum 150 characters)",
		})
		return
	}

	emailPattern := regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	if len(req.Email) > 254 || !emailPattern.MatchString(req.Email) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Please provide a valid email address",
		})
		return
	}

	if req.ServiceID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Please select a valid service",
		})
		return
	}

	indiaLocation, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		log.Printf("load India timezone: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Server timezone configuration error",
		})
		return
	}

	bookingDate, err := time.ParseInLocation("2006-01-02", req.BookingDate, indiaLocation)
	if err != nil || bookingDate.Format("2006-01-02") != req.BookingDate {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Booking date must use YYYY-MM-DD format",
		})
		return
	}

	startTime, err := time.Parse("15:04", req.StartTime)
	if err != nil || startTime.Format("15:04") != req.StartTime {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Start time must use 24-hour HH:MM format",
		})
		return
	}

	todayInIndia := time.Now().In(indiaLocation).Format("2006-01-02")

	if req.BookingDate < todayInIndia {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Booking date cannot be in the past",
		})
		return
	}

	if bookingDate.Weekday() == time.Sunday {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "The boutique is closed on Sundays. Please choose another date.",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	tx, err := api.DB.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Printf("begin booking transaction: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to start booking",
		})
		return
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, req.BookingDate); err != nil {
		log.Printf("lock booking date: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to check appointment availability",
		})
		return
	}

	var duration int
	err = tx.QueryRow(ctx, `
		SELECT duration_minutes
		FROM services
		WHERE id = $1 AND is_active = TRUE
	`, req.ServiceID).Scan(&duration)

	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Selected service does not exist or is unavailable",
		})
		return
	}
	if err != nil {
		log.Printf("find booking service: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to check selected service",
		})
		return
	}
	if duration <= 0 {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Selected service has an invalid duration",
		})
		return
	}

	startMinutes := startTime.Hour()*60 + startTime.Minute()
	endMinutes := startMinutes + duration

	const openingMinutes = 10 * 60
	const closingMinutes = 18 * 60

	if startMinutes < openingMinutes || endMinutes > closingMinutes {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Appointments must start at or after 10:00 AM and finish by 6:00 PM.",
		})
		return
	}

	var conflict bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM bookings b
			JOIN services s ON s.id = b.service_id
			WHERE b.booking_date = $1::date
			  AND LOWER(b.status) <> 'cancelled'
			  AND ($1::date + b.start_time)
			      < ($1::date + $2::time + ($3 * INTERVAL '1 minute'))
			  AND ($1::date + b.start_time
			       + (s.duration_minutes * INTERVAL '1 minute'))
			      > ($1::date + $2::time)
		)
	`, req.BookingDate, req.StartTime, duration).Scan(&conflict)

	if err != nil {
		log.Printf("check booking conflict: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to check appointment availability",
		})
		return
	}

	if conflict {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "That time slot is already booked. Please choose another time.",
		})
		return
	}

	var customerID int64
	err = tx.QueryRow(ctx, `
		SELECT id
		FROM customers
		WHERE LOWER(email) = $1
		ORDER BY id
		LIMIT 1
	`, req.Email).Scan(&customerID)

	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO customers (full_name, email)
			VALUES ($1, $2)
			RETURNING id
		`, req.FullName, req.Email).Scan(&customerID)
	}

	if err != nil {
		log.Printf("find or create customer: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to save customer information",
		})
		return
	}

	const bookingStatus = "confirmed"

	var bookingID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO bookings
			(customer_id, service_id, booking_date, start_time, status)
		VALUES ($1, $2, $3::date, $4::time, $5)
		RETURNING id
	`, customerID, req.ServiceID, req.BookingDate, req.StartTime, bookingStatus).Scan(&bookingID)

	if err != nil {
		log.Printf("insert booking: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to save booking",
		})
		return
	}

	if err = tx.Commit(ctx); err != nil {
		log.Printf("commit booking: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to confirm booking",
		})
		return
	}

	writeJSON(w, http.StatusCreated, BookingResponse{
		ID:          bookingID,
		CustomerID:  customerID,
		ServiceID:   req.ServiceID,
		BookingDate: req.BookingDate,
		StartTime:   req.StartTime,
		Status:      bookingStatus,
		Message:     "Appointment booked successfully",
	})
}

func cors(next http.Handler) http.Handler {
	allowedOrigins := map[string]bool{
		"http://localhost:5500":  true,
		"http://127.0.0.1:5500":   true,
		"http://localhost:5501":  true,
		"http://127.0.0.1:5501":  true,
	}

	// Add the deployed frontend URL through the FRONTEND_ORIGIN
	// environment variable. Multiple origins can be comma-separated.
	for _, origin := range strings.Split(os.Getenv("FRONTEND_ORIGIN"), ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			allowedOrigins[origin] = true
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")

		if allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}

		if r.Method == http.MethodOptions {
			if !allowedOrigins[origin] {
				http.Error(w, "Origin not allowed", http.StatusForbidden)
				return
			}

			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func main() {
	// Load .env locally when available.
	// Render uses environment variables configured in its dashboard.
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; using system environment variables")
	}

	db, err := connectDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	api := &API{DB: db}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/admin/login", api.adminLogin)
	mux.HandleFunc("/api/admin/logout", api.adminLogout)
	mux.HandleFunc("/api/admin/session", api.adminSessionCheck)
	mux.HandleFunc("/api/admin/bookings", api.requireAdmin(api.adminBookings))
	mux.HandleFunc("/api/admin/bookings/status", api.requireAdmin(api.updateBookingStatus))

	mux.HandleFunc("/api/services", api.getServices)
	mux.HandleFunc("/api/availability", api.getAvailability)
	mux.HandleFunc("/api/bookings", api.createBooking)

	// Render supplies PORT automatically. Use 8080 for local development.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:              "0.0.0.0:" + port,
		Handler:           cors(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Boutique API listening on port %s", port)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
