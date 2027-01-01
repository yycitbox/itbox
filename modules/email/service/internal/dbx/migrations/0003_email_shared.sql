-- A shared mailbox is a mail_accounts row with no username; these people read
-- and answer it.
CREATE TABLE mail_members (
	account_id bigint NOT NULL REFERENCES mail_accounts ON DELETE CASCADE,
	username text NOT NULL,
	PRIMARY KEY (account_id, username)
);

-- Who answered a message in a shared mailbox, by its Message-ID so that it
-- holds after the message is moved or copied again.
CREATE TABLE mail_answers (
	account_id bigint NOT NULL REFERENCES mail_accounts ON DELETE CASCADE,
	message_id text NOT NULL,
	username text NOT NULL,
	PRIMARY KEY (account_id, message_id)
);
