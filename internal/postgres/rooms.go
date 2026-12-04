package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/kostya19-dev/room-booking/internal/booking"
)

func (s *Store) CreateRoom(ctx context.Context, name, location string, capacity int) (booking.Room, error) {
	var room booking.Room
	err := s.pool.QueryRow(ctx, `
		INSERT INTO rooms (name, location, capacity) VALUES ($1, $2, $3)
		RETURNING id, name, location, capacity, created_at`, name, location, capacity).
		Scan(&room.ID, &room.Name, &room.Location, &room.Capacity, &room.CreatedAt)
	if errorCode(err) == "23505" {
		return booking.Room{}, booking.ErrRoomExists
	}
	return room, err
}

func (s *Store) Rooms(ctx context.Context, filter booking.RoomFilter, page booking.Page) ([]booking.Room, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, location, capacity, created_at FROM rooms
		WHERE capacity >= $3 AND ($4 = '' OR lower(location) = lower($4))
		ORDER BY id LIMIT $1 OFFSET $2`,
		page.Limit, page.Offset, filter.MinCapacity, filter.Location)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rooms := make([]booking.Room, 0)
	for rows.Next() {
		var room booking.Room
		if err := rows.Scan(&room.ID, &room.Name, &room.Location, &room.Capacity, &room.CreatedAt); err != nil {
			return nil, err
		}
		rooms = append(rooms, room)
	}
	return rooms, rows.Err()
}

func (s *Store) Room(ctx context.Context, id int64) (booking.Room, error) {
	var room booking.Room
	err := s.pool.QueryRow(ctx, "SELECT id, name, location, capacity, created_at FROM rooms WHERE id = $1", id).
		Scan(&room.ID, &room.Name, &room.Location, &room.Capacity, &room.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return booking.Room{}, booking.ErrNotFound
	}
	return room, err
}

func (s *Store) UpdateRoom(ctx context.Context, id int64, patch booking.RoomPatch) (booking.Room, error) {
	var room booking.Room
	err := s.pool.QueryRow(ctx, `
		UPDATE rooms SET name = COALESCE($2, name), location = COALESCE($3, location), capacity = COALESCE($4, capacity)
		WHERE id = $1 RETURNING id, name, location, capacity, created_at`, id, patch.Name, patch.Location, patch.Capacity).
		Scan(&room.ID, &room.Name, &room.Location, &room.Capacity, &room.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return booking.Room{}, booking.ErrNotFound
	}
	if errorCode(err) == "23505" {
		return booking.Room{}, booking.ErrRoomExists
	}
	return room, err
}

func (s *Store) AvailableRooms(ctx context.Context, period booking.Interval, minCapacity int) ([]booking.Room, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, location, capacity, created_at FROM rooms r
		WHERE capacity >= $3 AND NOT EXISTS (
			SELECT 1 FROM bookings b
			WHERE b.room_id = r.id AND b.cancelled_at IS NULL
			  AND tstzrange(b.starts_at, b.ends_at, '[)') && tstzrange($1, $2, '[)')
		)
		ORDER BY capacity, id LIMIT 100`, period.StartsAt, period.EndsAt, minCapacity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rooms := make([]booking.Room, 0)
	for rows.Next() {
		var room booking.Room
		if err := rows.Scan(&room.ID, &room.Name, &room.Location, &room.Capacity, &room.CreatedAt); err != nil {
			return nil, err
		}
		rooms = append(rooms, room)
	}
	return rooms, rows.Err()
}
