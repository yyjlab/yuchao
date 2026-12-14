package main

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func newTestApp(t *testing.T, now time.Time) http.Handler {
	t.Helper()
	db, err := openDB(filepath.Join(t.TempDir(), "yuchao.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return (&app{db: db, now: func() time.Time { return now }}).routes(t.TempDir())
}

func call(t *testing.T, handler http.Handler, method, path string, body []byte, wantStatus int) []byte {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	if len(body) > 0 {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != wantStatus {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, wantStatus, w.Body)
	}
	return w.Body.Bytes()
}

func TestSQLitePragmasAfterReconnect(t *testing.T) {
	ctx := context.Background()
	db, err := openDB(filepath.Join(t.TempDir(), "yuchao.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	err = conn.Raw(func(any) error { return driver.ErrBadConn })
	if !errors.Is(err, driver.ErrBadConn) {
		t.Fatalf("discard connection: %v", err)
	}
	for _, pragma := range []struct {
		query string
		want  int
	}{
		{"PRAGMA foreign_keys", 1},
		{"PRAGMA busy_timeout", 5000},
	} {
		var got int
		if err := db.QueryRowContext(ctx, pragma.query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != pragma.want {
			t.Errorf("%s = %d, want %d", pragma.query, got, pragma.want)
		}
	}
}

func TestCardRequestContentType(t *testing.T) {
	handler := newTestApp(t, time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC))
	for _, test := range []struct {
		contentType string
		want        int
	}{
		{"application/json-invalid", http.StatusUnsupportedMediaType},
		{"Application/JSON; charset=utf-8", http.StatusCreated},
	} {
		body := []byte(`{"prompt":"hello","answer":"你好","category":"vocabulary"}`)
		r := httptest.NewRequest(http.MethodPost, "/api/cards", bytes.NewReader(body))
		r.Header.Set("Content-Type", test.contentType)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != test.want {
			t.Errorf("%s: got %d, want %d", test.contentType, w.Code, test.want)
		}
	}
}

func TestReviewBackupRestore(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	original := newTestApp(t, now)
	call(t, original, "POST", "/api/cards", []byte(`{"prompt":"翻译：探针失败","answer":"The probe failed.","category":"devops","reason":"练过去式","source":""}`), 201)
	call(t, original, "POST", "/api/cards/1/review", []byte(`{"result":"pass","attempt":"The probe failed.","explanation":"已经发生"}`), 200)
	call(t, original, "POST", "/api/cards/1/review", []byte(`{"result":"retry"}`), 409)
	content := call(t, original, "GET", "/api/backup", nil, 200)
	replacement := newTestApp(t, now)
	call(t, replacement, "POST", "/api/restore", content, 200)
	call(t, replacement, "POST", "/api/restore", content, 409)
	restored := call(t, replacement, "GET", "/api/backup", nil, 200)
	if !bytes.Equal(content, restored) {
		t.Fatalf("restored backup differs: %s", restored)
	}
	var saved Backup
	if err := json.Unmarshal(restored, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Cards) != 1 || len(saved.Reviews) != 1 || saved.Cards[0].DueAt != "2026-11-27T16:00:00Z" || saved.Reviews[0].Explanation != "已经发生" {
		t.Fatalf("unexpected restored fields: %+v", saved)
	}
}

func TestReviewIntervalsAndRetry(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	for stage, days := range []int{1, 3, 7, 14, 30, 30} {
		next, due := schedule(now, stage, "pass")
		if want := stamp(startOfDay(now).AddDate(0, 0, days)); due != want || next != min(stage+1, 5) {
			t.Fatalf("stage %d: got next %d and due %s, want %s", stage, next, due, want)
		}
	}
	if stage, due := schedule(now, 4, "retry"); stage != 0 || due != "2026-11-27T16:00:00Z" {
		t.Fatalf("retry did not reset the interval: %d, %s", stage, due)
	}
}

func TestRestoreRejectsInvalidReference(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	handler := newTestApp(t, now)
	bad := []byte(`{"app":"yuchao","version":1,"exportedAt":"2026-11-27T13:00:00Z","cards":[],"reviews":[{"id":1,"cardId":999,"result":"retry","attempt":"","explanation":"","reviewedAt":"2026-11-27T13:00:00Z"}]}`)
	call(t, handler, "POST", "/api/restore/preview", bad, 400)
	call(t, handler, "POST", "/api/restore", bad, 400)
	call(t, handler, "GET", "/api/cards", nil, 200)
}

func TestLibraryReviewEditArchiveAndRestore(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	a := newTestApp(t, now)
	call(t, a, "GET", "/api/cards/1/history", nil, 404)
	payload := []byte(`{"result":"retry","attempt":"8:50","explanation":"混淆了 fifteen 和 fifty"}`)
	call(t, a, "POST", "/api/samples/train-time/review", payload, 200)
	call(t, a, "POST", "/api/samples/train-time/review", payload, 409)
	call(t, a, "PUT", "/api/cards/1", []byte(`{"prompt":"再听一次","answer":"8:15","category":"listening","audioText":"It leaves at fifteen past eight."}`), 200)
	call(t, a, "PUT", "/api/cards/1/archive", []byte(`{"archived":true}`), 200)
	call(t, a, "POST", "/api/cards/1/review", payload, 409)
	backup := call(t, a, "GET", "/api/backup", nil, 200)
	b := newTestApp(t, now)
	call(t, b, "POST", "/api/restore", backup, 200)
	if got := call(t, b, "GET", "/api/backup", nil, 200); !bytes.Equal(backup, got) {
		t.Fatalf("restored backup differs: %s", got)
	}
	var dashboard struct {
		Cards    []Card
		Activity []studyDay
	}
	if err := json.Unmarshal(call(t, b, "GET", "/api/cards", nil, 200), &dashboard); err != nil {
		t.Fatal(err)
	}
	if len(dashboard.Cards) != 1 || !dashboard.Cards[0].Archived || dashboard.Cards[0].AudioText == "" ||
		len(dashboard.Activity) != 7 || dashboard.Activity[6].Reviews != 1 || dashboard.Activity[6].Recalled != 0 {
		t.Fatalf("unexpected restored dashboard: %+v", dashboard)
	}
	if got := call(t, b, "GET", "/api/cards/1/history", nil, 200); !bytes.Contains(got, []byte("混淆了")) {
		t.Fatalf("review explanation missing: %s", got)
	}
	call(t, b, "PUT", "/api/cards/1/archive", []byte(`{"archived":false}`), 200)
}

func TestTrainingExercisesAndMigration(t *testing.T) {
	now := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)
	original := newTestApp(t, now)
	var library []sample
	if err := json.Unmarshal(call(t, original, "GET", "/api/samples", nil, 200), &library); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, item := range library {
		if item.Key == "" || !validExerciseKey(item.Key) || seen[item.Key] {
			t.Fatalf("invalid or repeated exercise key %q", item.Key)
		}
		seen[item.Key] = true
		if err := validCard(&item.CardInput); err != nil {
			t.Fatalf("%s: %v", item.Key, err)
		}
		switch item.Drill {
		case "dictation":
			if item.AudioText != item.Answer {
				t.Fatalf("%s: audio must match expected transcript", item.Key)
			}
		case "composition":
			if item.GoalWords <= 0 || item.Reason == "" {
				t.Fatalf("%s: missing writing guidance", item.Key)
			}
		case "", "spelling":
		default:
			t.Fatalf("%s: unknown drill %q", item.Key, item.Drill)
		}
	}
	practices := []struct{ key, result, attempt, revision string }{
		{"spell-deadline", "pass", "deadline", ""},
		{"dict-last-train", "retry", "The last train leaves at nine.", ""},
		{"write-introduction", "pass", "I work in IT.", "I look after servers at work."},
	}
	for _, record := range practices {
		body, err := json.Marshal(ReviewInput{Result: record.result, Attempt: record.attempt, Explanation: record.revision})
		if err != nil {
			t.Fatal(err)
		}
		call(t, original, "POST", "/api/samples/"+record.key+"/review", body, 200)
		call(t, original, "POST", "/api/samples/"+record.key+"/review", body, 409)
	}
	raw := call(t, original, "GET", "/api/backup", nil, 200)
	var saved Backup
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Cards) != 3 || len(saved.Reviews) != 3 {
		t.Fatalf("unexpected backup sizes")
	}
	for i, record := range practices {
		if saved.Cards[i].ExerciseKey != record.key || saved.Reviews[i].Attempt != record.attempt ||
			saved.Reviews[i].Explanation != record.revision || saved.Reviews[i].Result != record.result {
			t.Fatalf("unexpected saved exercise: %+v / %+v", saved.Cards[i], saved.Reviews[i])
		}
	}
	restored := newTestApp(t, now.Add(24*time.Hour))
	call(t, restored, "POST", "/api/restore", raw, 200)
	history := call(t, restored, "GET", "/api/cards/3/history", nil, 200)
	if !bytes.Contains(history, []byte(practices[2].revision)) {
		t.Fatal("writing revision missing after restore")
	}
	call(t, restored, "POST", "/api/cards/3/review", []byte(`{"attempt":"Today I wrote another draft.","result":"pass"}`), 200)
}

func TestRestoreVersionOne(t *testing.T) {
	a := newTestApp(t, time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC))
	old := []byte(`{"app":"yuchao","version":1,"exportedAt":"2026-11-27T13:00:00Z","cards":[{"id":7,"prompt":"旧题","answer":"old answer","category":"reading","reason":"","source":"","stage":1,"dueAt":"2026-11-28T16:00:00Z","createdAt":"2026-11-27T12:00:00Z"}],"reviews":[{"id":4,"cardId":7,"result":"pass","attempt":"old answer","explanation":"旧笔记","reviewedAt":"2026-11-27T12:00:00Z"}]}`)
	preview := call(t, a, "POST", "/api/restore/preview", old, 200)
	if !bytes.Contains(preview, []byte(`"version":1`)) {
		t.Fatalf("unexpected v1 backup preview: %s", preview)
	}
	call(t, a, "POST", "/api/restore", old, 200)
	got := call(t, a, "GET", "/api/backup", nil, 200)
	if !bytes.Equal(bytes.Replace(old, []byte(`"version":1`), []byte(`"version":2`), 1), got) {
		t.Fatalf("old backup did not round-trip: %s", got)
	}
}

func TestOpenDBMigratesVersionOne(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`
		CREATE TABLE cards (id INTEGER PRIMARY KEY, prompt TEXT NOT NULL, answer TEXT NOT NULL,
			category TEXT NOT NULL, reason TEXT NOT NULL, source TEXT NOT NULL, stage INTEGER NOT NULL,
			due_at TEXT NOT NULL, created_at TEXT NOT NULL);
		CREATE TABLE reviews (id INTEGER PRIMARY KEY, card_id INTEGER NOT NULL REFERENCES cards(id),
			result TEXT NOT NULL CHECK(result IN ('pass', 'retry')), attempt TEXT NOT NULL,
			explanation TEXT NOT NULL, reviewed_at TEXT NOT NULL);
		CREATE INDEX reviews_date ON reviews(reviewed_at);
		INSERT INTO cards VALUES (7,'Old prompt','Old answer','reading','','',1,'2026-11-28T16:00:00Z','2026-11-27T12:00:00Z');
		INSERT INTO reviews VALUES (4,7,'pass','Old attempt','Old note','2026-11-27T12:00:00Z');
		PRAGMA user_version = 1;
	`)
	closeErr := legacy.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := (&app{db: db, now: func() time.Time { return now }}).routes(t.TempDir())
	var backup Backup
	if err := json.Unmarshal(call(t, handler, "GET", "/api/backup", nil, 200), &backup); err != nil {
		t.Fatal(err)
	}
	if len(backup.Cards) != 1 || backup.Cards[0].ID != 7 || backup.Cards[0].Stage != 1 ||
		backup.Cards[0].DueAt != "2026-11-28T16:00:00Z" || backup.Cards[0].Archived {
		t.Fatalf("unexpected migrated cards: %+v", backup.Cards)
	}
	if len(backup.Reviews) != 1 || backup.Reviews[0].CardID != 7 || backup.Reviews[0].Attempt != "Old attempt" {
		t.Fatalf("unexpected migrated reviews: %+v", backup.Reviews)
	}
}

func TestConcurrentRestoreOnlyWritesOnce(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	source := newTestApp(t, now)
	call(t, source, "POST", "/api/cards", []byte(`{"category":"reading","prompt":"Saved card","answer":"Saved answer"}`), 201)
	call(t, source, "POST", "/api/cards/1/review", []byte(`{"result":"pass"}`), 200)
	backup := call(t, source, "GET", "/api/backup", nil, 200)
	target := newTestApp(t, now)

	start := make(chan struct{})
	results := make(chan int, 2)
	for range 2 {
		go func() {
			<-start
			r := httptest.NewRequest(http.MethodPost, "/api/restore", bytes.NewReader(backup))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			target.ServeHTTP(w, r)
			results <- w.Code
		}()
	}
	close(start)
	first, second := <-results, <-results
	if min(first, second) != http.StatusOK || max(first, second) != http.StatusConflict {
		t.Fatalf("concurrent restores returned %d and %d", first, second)
	}
	if got := call(t, target, "GET", "/api/backup", nil, 200); !bytes.Equal(got, backup) {
		t.Fatalf("unexpected restored data: %s", got)
	}
}

func TestRestorePreviewLeavesDataUntouched(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)
	source := newTestApp(t, now)
	card := []byte(`{"prompt":"A saved card","answer":"参考答案","category":"reading"}`)
	call(t, source, "POST", "/api/cards", card, 201)
	call(t, source, "POST", "/api/cards/1/review", []byte(`{"result":"pass"}`), 200)
	backup := call(t, source, "GET", "/api/backup", nil, 200)

	target := newTestApp(t, now)
	before := call(t, target, "GET", "/api/backup", nil, 200)
	for i := 0; i < 2; i++ {
		got := call(t, target, "POST", "/api/restore/preview", backup, 200)
		var preview struct {
			Version    int    `json:"version"`
			ExportedAt string `json:"exportedAt"`
			Cards      int    `json:"cards"`
			Reviews    int    `json:"reviews"`
		}
		if err := json.Unmarshal(got, &preview); err != nil || preview.Version != backupVersion || preview.ExportedAt != stamp(now) || preview.Cards != 1 || preview.Reviews != 1 {
			t.Fatalf("unexpected backup preview: %s", got)
		}
	}
	if got := call(t, target, "GET", "/api/backup", nil, 200); !bytes.Equal(got, before) {
		t.Fatalf("preview changed target data: %s", got)
	}

	call(t, target, "POST", "/api/cards", []byte(`{"prompt":"New target card","answer":"继续保留","category":"reading"}`), 201)
	before = call(t, target, "GET", "/api/backup", nil, 200)
	call(t, target, "POST", "/api/restore/preview", backup, 409)
	call(t, target, "POST", "/api/restore", backup, 409)
	if got := call(t, target, "GET", "/api/backup", nil, 200); !bytes.Equal(got, before) {
		t.Fatalf("refused restore changed target data: %s", got)
	}
}
