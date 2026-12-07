-- +goose Up

ALTER TABLE hotels ADD COLUMN created_by UUID REFERENCES staff(id) ON DELETE RESTRICT;
ALTER TABLE hotel_contacts ADD COLUMN created_by UUID REFERENCES staff(id) ON DELETE RESTRICT;
ALTER TABLE hotel_room_classes ADD COLUMN created_by UUID REFERENCES staff(id) ON DELETE RESTRICT;
ALTER TABLE hotel_rooms ADD COLUMN created_by UUID REFERENCES staff(id) ON DELETE RESTRICT;

-- +goose Down

ALTER TABLE hotel_rooms DROP COLUMN created_by;
ALTER TABLE hotel_room_classes DROP COLUMN created_by;
ALTER TABLE hotel_contacts DROP COLUMN created_by;
ALTER TABLE hotels DROP COLUMN created_by;
