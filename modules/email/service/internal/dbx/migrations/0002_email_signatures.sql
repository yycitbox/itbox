-- What a person puts under their mail, one per mailbox: a shared mailbox has
-- one for each member.
CREATE TABLE mail_signatures (
	account_id bigint NOT NULL REFERENCES mail_accounts ON DELETE CASCADE,
	username text NOT NULL,
	signature text NOT NULL,
	PRIMARY KEY (account_id, username)
);
