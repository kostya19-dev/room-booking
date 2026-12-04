package booking

import (
	"errors"
	"time"
)

var (
	ErrInvalidRoom   = errors.New("name and location must contain 1 to 120 characters; capacity must be between 1 and 1000")
	ErrInvalidPeriod = errors.New("invalid time interval")
	ErrNotFound      = errors.New("resource not found")
	ErrRoomExists    = errors.New("room name is already used")
	ErrConflict      = errors.New("room is already booked for this interval")
	ErrInvalidStatus = errors.New("status must be active, upcoming or cancelled")
	ErrInvalidFilter = errors.New("min_capacity must be between 0 and 1000; location must not exceed 120 characters")
	ErrInvalidTitle  = errors.New("title must not exceed 200 characters")
)

type Room struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Location  string    `json:"location"`
	Capacity  int       `json:"capacity"`
	CreatedAt time.Time `json:"created_at"`
}

type Booking struct {
	ID          int64      `json:"id"`
	RoomID      int64      `json:"room_id"`
	UserID      int64      `json:"user_id"`
	Title       string     `json:"title"`
	StartsAt    time.Time  `json:"starts_at"`
	EndsAt      time.Time  `json:"ends_at"`
	CreatedAt   time.Time  `json:"created_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

type Interval struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

type Page struct {
	Limit  int
	Offset int
}

type RoomPatch struct {
	Name     *string `json:"name"`
	Location *string `json:"location"`
	Capacity *int    `json:"capacity"`
}

type RoomFilter struct {
	MinCapacity int
	Location    string
}

const (
	StatusActive    = "active"
	StatusUpcoming  = "upcoming"
	StatusCancelled = "cancelled"
)
