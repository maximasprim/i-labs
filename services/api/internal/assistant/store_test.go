package assistant

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	clean := func() { _, _ = db.Exec(`delete from assistant_conversations where session_id like 'zzconv%'`) }
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	return db
}

func sess(n string) string { return "zzconv" + n + strings.Repeat("x", 20) }

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecordStoresScrubbedText(t *testing.T) {
	db := testDB(t)
	s := Store{DB: db, RetentionDays: 30}
	err := s.Record(context.Background(), Exchange{SessionID: sess("a"), Visitor: "Email me at jane.doe@example.com or call +254 712 345 678, see https://secret.example/x and www.evil.io",
		Reply: "Thanks! Write to team@primus.example for details.", Mode: "ai"})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := db.Query(`select m.role, m.content, coalesce(m.mode,'') from assistant_messages m join assistant_conversations c on c.id = m.conversation_id where c.session_id = $1 order by m.id`, sess("a"))
	defer rows.Close()
	var got []string
	for rows.Next() {
		var role, content, mode string
		_ = rows.Scan(&role, &content, &mode)
		got = append(got, role+"|"+mode+"|"+content)
		for _, bad := range []string{"@", "712", "https://", "www.", "secret.example"} {
			if strings.Contains(content, bad) {
				t.Errorf("%s message still contains %q: %s", role, bad, content)
			}
		}
	}
	if len(got) != 2 || !strings.HasPrefix(got[0], "visitor||") || !strings.HasPrefix(got[1], "assistant|ai|") {
		t.Fatalf("unexpected rows: %v", got)
	}
}

func TestRecordDoesNothingWhenOffOrInvalid(t *testing.T) {
	db := testDB(t)
	ex := Exchange{SessionID: sess("b"), Visitor: "hello", Reply: "hi", Mode: "ai"}
	_ = Store{DB: db, RetentionDays: 0}.Record(context.Background(), ex)
	_ = Store{DB: db, RetentionDays: 30}.Record(context.Background(), Exchange{SessionID: "short", Visitor: "hello", Reply: "hi", Mode: "ai"})
	_ = Store{DB: db, RetentionDays: 30}.Record(context.Background(), Exchange{SessionID: "'; drop table assistant_messages; --xxxxxxxxxxxx", Visitor: "hello", Reply: "hi"})
	_ = Store{DB: db, RetentionDays: 30}.Record(context.Background(), Exchange{SessionID: sess("b"), Visitor: "   ", Reply: "hi", Mode: "ai"})
	if n := count(t, db, `select count(*) from assistant_conversations where session_id like 'zzconv%'`); n != 0 {
		t.Fatalf("nothing should be saved, found %d", n)
	}
}

func TestRecordAppendsExtendsExpiryAndEscalationSticks(t *testing.T) {
	db := testDB(t)
	s := Store{DB: db, RetentionDays: 30}
	ctx := context.Background()
	if err := s.Record(ctx, Exchange{SessionID: sess("c"), Visitor: "one", Reply: "r1", Mode: "ai"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`update assistant_conversations set expires_at = now() + interval '1 day' where session_id = $1`, sess("c")); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, Exchange{SessionID: sess("c"), Visitor: "two", Reply: "r2", Mode: "escalated", Escalate: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, Exchange{SessionID: sess("c"), Visitor: "three", Reply: "r3", Mode: "ai"}); err != nil {
		t.Fatal(err)
	}
	var n int
	var esc bool
	var days float64
	if err := db.QueryRow(`select message_count, escalated, extract(epoch from expires_at - now())/86400 from assistant_conversations where session_id = $1`, sess("c")).Scan(&n, &esc, &days); err != nil {
		t.Fatal(err)
	}
	if n != 6 || !esc || days < 29.9 || days > 30.1 {
		t.Errorf("count=%d escalated=%v days=%.2f", n, esc, days)
	}
	if m := count(t, db, `select count(*) from assistant_messages m join assistant_conversations c on c.id = m.conversation_id where c.session_id = $1`, sess("c")); m != 6 {
		t.Errorf("want 6 messages, got %d", m)
	}
}

func TestConcurrentRecordsForOneSessionAreAllKept(t *testing.T) {
	db := testDB(t)
	s := Store{DB: db, RetentionDays: 7}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- s.Record(context.Background(), Exchange{SessionID: sess("d"), Visitor: fmt.Sprintf("m%d", i), Reply: "r", Mode: "ai"})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, db, `select message_count from assistant_conversations where session_id = $1`, sess("d")); n != 24 {
		t.Errorf("message_count = %d, want 24", n)
	}
	if n := count(t, db, `select count(*) from assistant_conversations where session_id = $1`, sess("d")); n != 1 {
		t.Errorf("want one conversation, got %d", n)
	}
	if m := count(t, db, `select count(*) from assistant_messages m join assistant_conversations c on c.id = m.conversation_id where c.session_id = $1`, sess("d")); m != 24 {
		t.Errorf("messages = %d, want 24", m)
	}
}

func TestConversationSizeIsCapped(t *testing.T) {
	db := testDB(t)
	s := Store{DB: db, RetentionDays: 7}
	ctx := context.Background()
	if err := s.Record(ctx, Exchange{SessionID: sess("e"), Visitor: "a", Reply: "b", Mode: "ai"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`update assistant_conversations set message_count = $2 where session_id = $1`, sess("e"), maxStoredMessages); err != nil {
		t.Fatal(err)
	}
	before := count(t, db, `select count(*) from assistant_messages`)
	if err := s.Record(ctx, Exchange{SessionID: sess("e"), Visitor: "c", Reply: "d", Mode: "ai"}); err != nil {
		t.Fatal(err)
	}
	if after := count(t, db, `select count(*) from assistant_messages`); after != before {
		t.Errorf("a full conversation must not grow: %d -> %d", before, after)
	}
}

func TestPurgeDeletesExpiredAndHonoursShorterRetention(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	long := Store{DB: db, RetentionDays: 30}
	for _, k := range []string{"live", "expired", "old", "recent"} {
		if err := long.Record(ctx, Exchange{SessionID: sess(k), Visitor: "hi " + k, Reply: "hello", Mode: "ai"}); err != nil {
			t.Fatal(err)
		}
	}
	mustExec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`update assistant_conversations set expires_at = now() - interval '1 minute' where session_id = $1`, sess("expired"))
	mustExec(`update assistant_conversations set last_message_at = now() - interval '20 days' where session_id = $1`, sess("old"))
	mustExec(`update assistant_conversations set last_message_at = now() - interval '2 days' where session_id = $1`, sess("recent"))

	// Same retention: only the genuinely expired one goes; its messages go with it.
	n, err := long.Purge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || count(t, db, `select count(*) from assistant_conversations where session_id = $1`, sess("expired")) != 0 {
		t.Fatalf("purge deleted %d, expired one should be gone", n)
	}
	if m := count(t, db, `select count(*) from assistant_messages where content = 'hi expired'`); m != 0 {
		t.Errorf("messages of a deleted conversation must go too, %d left", m)
	}

	// Retention shortened to 7 days: the one last active 20 days ago goes, the one active 2 days ago is kept
	// but now expires 5 days from its last message, and a live one is untouched except for its new, earlier expiry.
	short := Store{DB: db, RetentionDays: 7}
	if _, err := short.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if count(t, db, `select count(*) from assistant_conversations where session_id = $1`, sess("old")) != 0 {
		t.Error("a conversation older than the new retention must be deleted")
	}
	var days float64
	if err := db.QueryRow(`select extract(epoch from expires_at - now())/86400 from assistant_conversations where session_id = $1`, sess("recent")).Scan(&days); err != nil {
		t.Fatal(err)
	}
	if days < 4.9 || days > 5.1 {
		t.Errorf("recent conversation should now expire in about 5 days, got %.2f", days)
	}
	if count(t, db, `select count(*) from assistant_conversations where session_id = $1`, sess("live")) != 1 {
		t.Error("a current conversation must be kept")
	}

	// Retention switched off (0): nothing is shortened, but expired rows still go.
	mustExec(`update assistant_conversations set expires_at = now() - interval '1 second' where session_id = $1`, sess("live"))
	off := Store{DB: db, RetentionDays: 0}
	if n, err := off.Purge(ctx); err != nil || n != 1 {
		t.Fatalf("off purge: %d %v", n, err)
	}
	if count(t, db, `select count(*) from assistant_conversations where session_id = $1`, sess("recent")) != 1 {
		t.Error("switching saving off must not wipe conversations that have not expired")
	}
}

func TestRunPurgeStopsWhenContextEnds(t *testing.T) {
	db := testDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { Store{DB: db}.RunPurge(ctx, time.Hour, quiet()); close(done) }()
	time.Sleep(150 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("RunPurge did not stop")
	}
}
