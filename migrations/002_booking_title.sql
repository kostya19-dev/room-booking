ALTER TABLE bookings ADD COLUMN title text NOT NULL DEFAULT '' CHECK (char_length(title) <= 200);
