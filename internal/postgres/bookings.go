package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/kostya19-dev/room-booking/internal/booking"
)

func (s *Store) CreateBooking(ctx context.Context, roomID, userID int64, period booking.Interval) (booking.Booking, error) {
	var result booking.Booking
	err := s.pool.QueryRow(ctx, `
		INSERT INTO bookings (room_id, user_id, starts_at, ends_at) VALUES ($1, $2, $3, $4)
		RETURNING id, room_id, user_id, starts_at, ends_at, created_at, cancelled_at`,
		roomID, userID, period.StartsAt, period.EndsAt).
		Scan(&result.ID, &result.RoomID, &result.UserID, &result.StartsAt, &result.EndsAt, &result.CreatedAt, &result.CancelledAt)
	switch errorCode(err) {
	case "23P01":
		return booking.Booking{}, booking.ErrConflict
	case "23503":
		return booking.Booking{}, booking.ErrNotFound
	}
	return result, err
}

func (s *Store) Bookings(ctx context.Context, userID int64, status string, page booking.Page) ([]booking.Booking, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, room_id, user_id, starts_at, ends_at, created_at, cancelled_at
		FROM bookings WHERE user_id = $1 AND CASE $4
			WHEN 'active' THEN cancelled_at IS NULL
			WHEN 'upcoming' THEN cancelled_at IS NULL AND starts_at > statement_timestamp()
			WHEN 'cancelled' THEN cancelled_at IS NOT NULL
			ELSE true END
		ORDER BY starts_at DESC, id DESC LIMIT $2 OFFSET $3`,
		userID, page.Limit, page.Offset, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]booking.Booking, 0)
	for rows.Next() {
		var result booking.Booking
		if err := rows.Scan(&result.ID, &result.RoomID, &result.UserID, &result.StartsAt, &result.EndsAt, &result.CreatedAt, &result.CancelledAt); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, rows.Err()
}

func (s *Store) CancelBooking(ctx context.Context, id, userID int64, admin bool) error {
	result, err := s.pool.Exec(ctx, `
		UPDATE bookings SET cancelled_at = COALESCE(cancelled_at, now())
		WHERE id = $1 AND (user_id = $2 OR $3)`, id, userID, admin)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return booking.ErrNotFound
	}
	return nil
}

func (s *Store) BusyIntervals(ctx context.Context, roomID int64, period booking.Interval) ([]booking.Interval, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT starts_at, ends_at FROM bookings
		WHERE room_id = $1 AND cancelled_at IS NULL
		  AND tstzrange(starts_at, ends_at, '[)') && tstzrange($2, $3, '[)')
		ORDER BY starts_at`, roomID, period.StartsAt, period.EndsAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	intervals := make([]booking.Interval, 0)
	for rows.Next() {
		var interval booking.Interval
		if err := rows.Scan(&interval.StartsAt, &interval.EndsAt); err != nil {
			return nil, err
		}
		intervals = append(intervals, interval)
	}
	return intervals, rows.Err()
}

// Перенос выполняется одним UPDATE. При конфликте исходная бронь остаётся на месте.
func (s *Store) RescheduleBooking(ctx context.Context, id, roomID, userID int64, admin bool, period booking.Interval) (booking.Booking, error) {
	var result booking.Booking
	err := s.pool.QueryRow(ctx, `
        UPDATE bookings SET room_id = $2, starts_at = $3, ends_at = $4
        WHERE id = $1 AND (user_id = $5 OR $6)
          AND cancelled_at IS NULL AND starts_at > statement_timestamp()
        RETURNING id, room_id, user_id, starts_at, ends_at, created_at, cancelled_at`,
		id, roomID, period.StartsAt, period.EndsAt, userID, admin).
		Scan(&result.ID, &result.RoomID, &result.UserID, &result.StartsAt, &result.EndsAt, &result.CreatedAt, &result.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return booking.Booking{}, booking.ErrNotFound
	}
	switch errorCode(err) {
	case "23P01":
		return booking.Booking{}, booking.ErrConflict
	case "23503":
		return booking.Booking{}, booking.ErrNotFound
	}
	return result, err
}

func (s *Store) Booking(ctx context.Context, id, userID int64, admin bool) (booking.Booking, error) {
	var result booking.Booking
	err := s.pool.QueryRow(ctx, `
		SELECT id, room_id, user_id, starts_at, ends_at, created_at, cancelled_at
		FROM bookings WHERE id = $1 AND (user_id = $2 OR $3)`, id, userID, admin).
		Scan(&result.ID, &result.RoomID, &result.UserID, &result.StartsAt, &result.EndsAt, &result.CreatedAt, &result.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return booking.Booking{}, booking.ErrNotFound
	}
	return result, err
}
