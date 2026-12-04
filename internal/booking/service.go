package booking

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type Repository interface {
	CreateRoom(context.Context, string, string, int) (Room, error)
	Rooms(context.Context, RoomFilter, Page) ([]Room, error)
	Room(context.Context, int64) (Room, error)
	UpdateRoom(context.Context, int64, RoomPatch) (Room, error)
	CreateBooking(context.Context, int64, int64, Interval, string) (Booking, error)
	RescheduleBooking(context.Context, int64, int64, int64, bool, Interval) (Booking, error)
	Booking(context.Context, int64, int64, bool) (Booking, error)
	Bookings(context.Context, int64, string, Page) ([]Booking, error)
	CancelBooking(context.Context, int64, int64, bool) error
	BusyIntervals(context.Context, int64, Interval) ([]Interval, error)
	AvailableRooms(context.Context, Interval, int) ([]Room, error)
}

type Service struct {
	repo    Repository
	horizon time.Duration
}

func New(repo Repository, horizon time.Duration) *Service {
	return &Service{repo: repo, horizon: horizon}
}

func (s *Service) CreateRoom(ctx context.Context, name, location string, capacity int) (Room, error) {
	name, validName := roomText(name)
	location, validLocation := roomText(location)
	if !validName || !validLocation || !validCapacity(capacity) {
		return Room{}, ErrInvalidRoom
	}
	return s.repo.CreateRoom(ctx, name, location, capacity)
}

func (s *Service) UpdateRoom(ctx context.Context, id int64, patch RoomPatch) (Room, error) {
	if patch.Name == nil && patch.Location == nil && patch.Capacity == nil {
		return Room{}, ErrInvalidRoom
	}
	for _, field := range []**string{&patch.Name, &patch.Location} {
		if *field == nil {
			continue
		}
		value, ok := roomText(**field)
		if !ok {
			return Room{}, ErrInvalidRoom
		}
		*field = &value
	}
	if patch.Capacity != nil && !validCapacity(*patch.Capacity) {
		return Room{}, ErrInvalidRoom
	}
	return s.repo.UpdateRoom(ctx, id, patch)
}

func roomText(value string) (string, bool) {
	value = strings.TrimSpace(value)
	length := utf8.RuneCountInString(value)
	return value, length >= 1 && length <= 120
}

func validCapacity(capacity int) bool {
	return capacity >= 1 && capacity <= 1000
}

func (s *Service) Rooms(ctx context.Context, filter RoomFilter, page Page) ([]Room, error) {
	filter.Location = strings.TrimSpace(filter.Location)
	if filter.MinCapacity < 0 || filter.MinCapacity > 1000 || utf8.RuneCountInString(filter.Location) > 120 {
		return nil, ErrInvalidFilter
	}
	return s.repo.Rooms(ctx, filter, page)
}

func (s *Service) Room(ctx context.Context, id int64) (Room, error) {
	return s.repo.Room(ctx, id)
}

func (s *Service) CreateBooking(ctx context.Context, roomID, userID int64, period Interval, title string) (Booking, error) {
	title = strings.TrimSpace(title)
	if utf8.RuneCountInString(title) > 200 {
		return Booking{}, ErrInvalidTitle
	}
	period = normalize(period)
	if roomID <= 0 {
		return Booking{}, ErrInvalidPeriod
	}
	if err := s.checkStart(period); err != nil {
		return Booking{}, err
	}
	return s.repo.CreateBooking(ctx, roomID, userID, period, title)
}

func (s *Service) RescheduleBooking(ctx context.Context, id, roomID, userID int64, admin bool, period Interval) (Booking, error) {
	period = normalize(period)
	if id <= 0 || roomID <= 0 {
		return Booking{}, ErrInvalidPeriod
	}
	if err := s.checkStart(period); err != nil {
		return Booking{}, err
	}
	return s.repo.RescheduleBooking(ctx, id, roomID, userID, admin, period)
}

func (s *Service) Bookings(ctx context.Context, userID int64, status string, page Page) ([]Booking, error) {
	switch status {
	case "", StatusActive, StatusUpcoming, StatusCancelled:
	default:
		return nil, ErrInvalidStatus
	}
	return s.repo.Bookings(ctx, userID, status, page)
}

func (s *Service) Booking(ctx context.Context, id, userID int64, admin bool) (Booking, error) {
	return s.repo.Booking(ctx, id, userID, admin)
}

func (s *Service) CancelBooking(ctx context.Context, id, userID int64, admin bool) error {
	return s.repo.CancelBooking(ctx, id, userID, admin)
}

func (s *Service) Availability(ctx context.Context, roomID int64, period Interval) ([]Interval, error) {
	period = normalize(period)
	if !validPeriod(period, 31*24*time.Hour) {
		return nil, ErrInvalidPeriod
	}
	if _, err := s.repo.Room(ctx, roomID); err != nil {
		return nil, err
	}
	busy, err := s.repo.BusyIntervals(ctx, roomID, period)
	if err != nil {
		return nil, err
	}
	return freeIntervals(period, busy), nil
}

func (s *Service) checkStart(period Interval) error {
	now := time.Now()
	if !validPeriod(period, 24*time.Hour) || !period.StartsAt.After(now) {
		return ErrInvalidPeriod
	}
	if s.horizon > 0 && period.StartsAt.After(now.Add(s.horizon)) {
		return fmt.Errorf("%w: booking must start within %d days", ErrInvalidPeriod, int(s.horizon.Hours()/24))
	}
	return nil
}

func normalize(period Interval) Interval {
	return Interval{
		StartsAt: period.StartsAt.UTC().Truncate(time.Microsecond),
		EndsAt:   period.EndsAt.UTC().Truncate(time.Microsecond),
	}
}

func validPeriod(period Interval, maxDuration time.Duration) bool {
	return !period.StartsAt.IsZero() && period.EndsAt.After(period.StartsAt) &&
		period.EndsAt.Sub(period.StartsAt) <= maxDuration
}

func freeIntervals(period Interval, busy []Interval) []Interval {
	sort.Slice(busy, func(i, j int) bool {
		return busy[i].StartsAt.Before(busy[j].StartsAt)
	})
	free := make([]Interval, 0, len(busy)+1)
	cursor := period.StartsAt
	for _, interval := range busy {
		if !interval.EndsAt.After(cursor) || !interval.StartsAt.Before(period.EndsAt) {
			continue
		}
		if interval.StartsAt.After(cursor) {
			free = append(free, Interval{StartsAt: cursor, EndsAt: interval.StartsAt})
		}
		cursor = interval.EndsAt
		if !cursor.Before(period.EndsAt) {
			return free
		}
	}
	if cursor.Before(period.EndsAt) {
		free = append(free, Interval{StartsAt: cursor, EndsAt: period.EndsAt})
	}
	return free
}

func (s *Service) AvailableRooms(ctx context.Context, period Interval, minCapacity int) ([]Room, error) {
	period = normalize(period)
	if !validPeriod(period, 24*time.Hour) {
		return nil, ErrInvalidPeriod
	}
	if minCapacity < 0 || minCapacity > 1000 {
		return nil, ErrInvalidFilter
	}
	return s.repo.AvailableRooms(ctx, period, minCapacity)
}
