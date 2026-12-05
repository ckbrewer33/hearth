-- Parents can unlock Settings with a PIN (see the auth feature). Kids, and
-- anyone who was in the family before roles existed, start as kids.
ALTER TABLE people ADD COLUMN role TEXT NOT NULL DEFAULT 'kid' CHECK (role IN ('parent', 'kid'));
