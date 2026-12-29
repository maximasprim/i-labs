# Backup and recovery

## What is worth protecting

The database holds the only data that cannot be rebuilt from the code:

- Project inquiries, project briefs and consultation requests (names, emails, project descriptions).
- Lead notes, assignments, scores and the audit log.
- Saved assistant conversations, if you turned that on.
- Articles, case studies and products written in the admin area.
- Staff accounts and roles (`profiles`).
- The record of which migrations have been applied.

Everything else (the website, the API, the AI service, the service pages and industry pages) is rebuilt from the repository. **Settings and secrets are not in the repository.** Keep a copy of your `.env` values in a password manager or secret store.

**Attached files and library pictures are not in a database backup.** When file storage is on (`docs/deployment.md`), the database holds each file's record (a random storage name, the cleaned display name, type, size and what it belongs to) but not the file. This covers visitor attachments and the picture library alike. Back the files up separately:

- `STORAGE_BACKEND=local`: back up the folder (`/data/uploads` in Docker, the `uploads` volume) with a disk or volume snapshot, or copy it at the same time as each database backup. The files are not encrypted by the platform; protect the backup like the database.
- `STORAGE_BACKEND=supabase`: Supabase's database backups do not include Storage objects. Check what your plan offers for Storage, or copy the bucket on a schedule.

If the database is restored without the files, leads still show their attachments but a download says the file was not found, and published pictures show as missing (the website answers 404 for them, uncached). Nothing else breaks. If files are restored without the database, they are unreferenced and nothing deletes them automatically; remove them by hand if they are not needed.

**Erasing a file does not erase it from backups.** An erased attachment stays in older backups until they expire, so keep backups no longer than your privacy notice says, and if a file must really disappear, delete it from those backups too.

## Two layers

1. **Supabase's own backups.** Check in the Supabase dashboard what your plan includes (how often, how long they are kept, and whether point-in-time recovery is available), and switch on what you need. This document cannot tell you what your plan offers.
2. **Your own dumps**, made with the scripts in this repository. They are portable (plain PostgreSQL, restorable anywhere) and under your control.

Use both. A backup that only exists at the same provider as the database does not protect against losing the account.

## Making a backup

```
DATABASE_URL='postgres://...' database/scripts/backup.sh /path/to/backups
```

It writes one compressed file plus a checksum, readable by you only. Take one:

- **Before every migration run** and every upgrade.
- On a schedule. Daily is a sensible start for a site that takes inquiries. The schedule decides how much you can lose: with daily backups, up to a day.

The files contain personal data. Move them to encrypted storage that is not on the database host, restrict who can read them, and delete old ones on a schedule (see "Privacy" below).

## Proving a backup works: the restore drill

A backup you have never restored is a hope, not a backup. Run the drill **at least monthly, and after any change to the database**:

```
ADMIN_DATABASE_URL='postgres://.../postgres' \
  database/scripts/verify-restore.sh backups/primus-XXXX.dump 'postgres://...source...'
```

`ADMIN_DATABASE_URL` must point at a scratch or local Postgres server where creating a database is allowed. **Never use production** (the script only creates and deletes its own temporary database, but there is no reason to risk it). The drill:

- checks the file against its checksum, so damage or tampering is caught;
- restores into a fresh scratch database and fails if the restore fails;
- compares the restored copy with the source: tables, row level security, policies and applied migrations must match exactly (row counts are listed, and differences are only warnings because the source keeps changing);
- deletes the scratch database.

It does not prove the data is correct, only that it is all there and the protections came back with it. Open the restored copy and look at recent inquiries now and then.

The scripts are tested against PostgreSQL 16 (`database/tests/backup_test.sh`, which breaks each safeguard on purpose and checks the test notices). **A hosted Supabase database has extras** (managed schemas, extensions, special roles). Do the drill once against a scratch Supabase project or a plain Postgres to see exactly how your dump behaves, and write down anything you had to adjust.

## Recovering

1. Decide what you are recovering from and how far back you need to go. Take a fresh backup of the damaged database first if it is still readable, so nothing is lost twice.
2. Put the website in a maintenance state, or stop the API, so no new data arrives during the restore.
3. Restore the chosen backup into a **new, empty** database (`pg_restore --dbname=<new database> --no-owner --no-privileges --exit-on-error backups/primus-XXXX.dump`). Restoring into a new database leaves the damaged one untouched until you are sure.
4. Run `database/scripts/verify-restore.sh` logic by hand: no public table without row level security (the query in `docs/deployment.md`), and `migrate.sh --status` shows what is pending.
5. Apply any pending migrations (`migrate.sh`).
6. Point `DATABASE_URL` at the restored database and restart the API.
7. Test: sign in as the owner, open recent leads, submit a test inquiry, ask the assistant a question.
8. Tell the team what period of data was lost, if any. Inquiries sent in that window can be recovered from the confirmation emails the visitors and the team received.

## Privacy

- Saved assistant conversations are deleted automatically after the retention period, but **a backup still holds them until that backup is deleted**. Keep backups no longer than your Privacy Policy says you keep the data, and set the backup retention to match.
- When someone asks for their data to be erased, erase it in the admin area. It stays in older backups until they expire, and if you ever restore one of those backups you must erase the person's data again. Keep a note of erasure requests so this can be done.
- Treat backup files like the database itself: encrypted, access-controlled, and not copied to personal laptops.

## Checklist

- [ ] Supabase backups switched on, and what the plan covers is written down
- [ ] A scheduled `backup.sh` that stores files off the database host, encrypted
- [ ] A backup before every migration and upgrade
- [ ] A restore drill every month, with the date and result recorded
- [ ] Secrets copied to a secret store
- [ ] Backup retention matches the Privacy Policy
- [ ] Someone other than you knows where the backups are and how to restore
