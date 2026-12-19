ALTER TABLE wanted_entries ADD COLUMN destination_server_id text REFERENCES library_servers(id);
