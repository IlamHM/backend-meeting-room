BEGIN;
ALTER TABLE booking_allocations ADD COLUMN reminder_sent boolean NOT NULL DEFAULT false;
-- Conservatively suppress repeats for existing allocations with a retained reminder.
UPDATE booking_allocations a SET reminder_sent=true
WHERE EXISTS (SELECT 1 FROM notifications n WHERE n.allocation_id=a.id AND n.type='reminder');
COMMIT;
