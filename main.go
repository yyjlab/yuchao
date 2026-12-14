package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"modernc.org/sqlite"
)

const (
	schemaVersion = 2
	backupVersion = 2
	backupLimit   = 16 << 20
)

var studyZone = time.FixedZone("Asia/Shanghai", 8*60*60)
var reviewIntervals = [...]int{1, 3, 7, 14, 30}

type CardInput struct {
	Prompt    string `json:"prompt"`
	Answer    string `json:"answer"`
	Category  string `json:"category"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
	AudioText string `json:"audioText,omitempty"`
}

type Card struct {
	ID int64 `json:"id"`
	CardInput
	Stage       int    `json:"stage"`
	DueAt       string `json:"dueAt"`
	CreatedAt   string `json:"createdAt"`
	Archived    bool   `json:"archived,omitempty"`
	ExerciseKey string `json:"exerciseKey,omitempty"`
}

type ReviewInput struct {
	Result      string `json:"result"`
	Attempt     string `json:"attempt"`
	Explanation string `json:"explanation"`
}

type Review struct {
	ID     int64 `json:"id"`
	CardID int64 `json:"cardId"`
	ReviewInput
	ReviewedAt string `json:"reviewedAt"`
}

type Backup struct {
	App        string   `json:"app"`
	Version    int      `json:"version"`
	ExportedAt string   `json:"exportedAt"`
	Cards      []Card   `json:"cards"`
	Reviews    []Review `json:"reviews"`
}

type app struct {
	db  *sql.DB
	now func() time.Time
}

const cardColumns = "id, prompt, answer, category, reason, source, stage, due_at, created_at, audio_text, archived, exercise_key"
const reviewColumns = "id, card_id, result, attempt, explanation, reviewed_at"

func init() {
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
		for _, pragma := range []string{"PRAGMA foreign_keys = ON", "PRAGMA busy_timeout = 5000"} {
			if _, err := conn.ExecContext(context.Background(), pragma, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

func main() {
	db, err := openDB(env("YUCHAO_DB", "data/yuchao.sqlite"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	server := &http.Server{
		Addr:              env("YUCHAO_ADDR", "127.0.0.1:8080"),
		Handler:           (&app{db: db, now: time.Now}).routes(env("YUCHAO_WEB", "dist")),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		cancel()
		wait, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := server.Shutdown(wait); err != nil {
			log.Print(err)
		}
	}()
	log.Printf("yuchao listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-stopped
}

func env(name, defaultValue string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return defaultValue
}

func openDB(file string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0750); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", file)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err = migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return fmt.Errorf("unsupported database schema %d", version)
	}
	if version == 0 {
		for _, statement := range []string{
			`CREATE TABLE cards (
				id INTEGER PRIMARY KEY, prompt TEXT NOT NULL, answer TEXT NOT NULL,
				category TEXT NOT NULL, reason TEXT NOT NULL, source TEXT NOT NULL,
				stage INTEGER NOT NULL, due_at TEXT NOT NULL, created_at TEXT NOT NULL
			)`,
			`CREATE TABLE reviews (
				id INTEGER PRIMARY KEY, card_id INTEGER NOT NULL REFERENCES cards(id),
				result TEXT NOT NULL CHECK(result IN ('pass', 'retry')),
				attempt TEXT NOT NULL, explanation TEXT NOT NULL, reviewed_at TEXT NOT NULL
			)`,
			"CREATE INDEX reviews_date ON reviews(reviewed_at)",
			"PRAGMA user_version = 1",
		} {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
	}
	if version < 2 {
		for _, statement := range []string{
			"ALTER TABLE cards ADD COLUMN audio_text TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE cards ADD COLUMN archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0,1))",
			"ALTER TABLE cards ADD COLUMN exercise_key TEXT NOT NULL DEFAULT ''",
			"CREATE UNIQUE INDEX cards_exercise ON cards(exercise_key) WHERE exercise_key <> ''",
			"CREATE INDEX reviews_card ON reviews(card_id,id)",
			"PRAGMA user_version = 2",
		} {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (a *app) routes(webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := a.db.PingContext(r.Context()); err != nil {
			fail(w, 503, "数据库暂不可用")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("GET /api/cards", a.list)
	mux.HandleFunc("POST /api/cards", a.create)
	mux.HandleFunc("PUT /api/cards/{id}", a.edit)
	mux.HandleFunc("PUT /api/cards/{id}/archive", a.archive)
	mux.HandleFunc("GET /api/cards/{id}/history", a.history)
	mux.HandleFunc("POST /api/cards/{id}/review", a.review)
	mux.HandleFunc("GET /api/samples", a.samples)
	mux.HandleFunc("POST /api/samples/{key}/review", a.sampleReview)
	mux.HandleFunc("GET /api/backup", a.backup)
	mux.HandleFunc("POST /api/restore/preview", a.previewRestore)
	mux.HandleFunc("POST /api/restore", a.restore)
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "接口不存在") })
	files := http.FileServer(http.Dir(webDir))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		mux.ServeHTTP(w, r)
	})
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readCards(ctx context.Context, q querier) ([]Card, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+cardColumns+" FROM cards ORDER BY due_at,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []Card{}
	for rows.Next() {
		var c Card
		if err = rows.Scan(&c.ID, &c.Prompt, &c.Answer, &c.Category, &c.Reason, &c.Source, &c.Stage, &c.DueAt, &c.CreatedAt, &c.AudioText, &c.Archived, &c.ExerciseKey); err != nil {
			return nil, err
		}
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

func readReviews(ctx context.Context, q querier, cardID int64) ([]Review, error) {
	query := "SELECT " + reviewColumns + " FROM reviews"
	var args []any
	if cardID > 0 {
		query += " WHERE card_id=? ORDER BY id DESC"
		args = append(args, cardID)
	} else {
		query += " ORDER BY id"
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	logs := []Review{}
	for rows.Next() {
		var v Review
		if err = rows.Scan(&v.ID, &v.CardID, &v.Result, &v.Attempt, &v.Explanation, &v.ReviewedAt); err != nil {
			return nil, err
		}
		logs = append(logs, v)
	}
	return logs, rows.Err()
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("response: %v", err)
	}
}
func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
func dbError(w http.ResponseWriter, err error) {
	log.Printf("database operation: %v", err)
	fail(w, 500, "暂时无法读写学习数据，请稍后重试")
}
func readJSON(w http.ResponseWriter, r *http.Request, out any, max int64) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		fail(w, 415, "请使用 JSON 请求")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, max)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	err = d.Decode(out)
	if err == nil {
		if trailing := d.Decode(new(any)); trailing != io.EOF {
			if trailing == nil {
				err = errors.New("extra JSON value")
			} else {
				err = trailing
			}
		}
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(w, 413, "文件超过大小限制")
	} else {
		fail(w, 400, "JSON 格式不正确")
	}
	return false
}

func validCard(c *CardInput) error {
	c.Prompt = strings.TrimSpace(c.Prompt)
	c.Answer = strings.TrimSpace(c.Answer)
	c.Reason = strings.TrimSpace(c.Reason)
	c.Source = strings.TrimSpace(c.Source)
	c.AudioText = strings.TrimSpace(c.AudioText)
	if c.Prompt == "" || c.Answer == "" {
		return errors.New("题目和参考答案都要填写")
	}
	if utf8.RuneCountInString(c.Prompt) > 500 || utf8.RuneCountInString(c.Answer) > 2000 ||
		utf8.RuneCountInString(c.Reason) > 1000 || utf8.RuneCountInString(c.Source) > 1000 ||
		utf8.RuneCountInString(c.AudioText) > 1000 {
		return errors.New("题目、答案或笔记太长")
	}
	switch c.Category {
	case "listening", "reading", "writing", "speaking", "devops", "vocabulary":
	default:
		return errors.New("请选择练习分类")
	}
	if c.Source != "" {
		u, err := url.Parse(c.Source)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
			return errors.New("资料链接应为有效的 HTTP 或 HTTPS 地址")
		}
	}
	return nil
}
func validReview(v *ReviewInput) error {
	v.Attempt = strings.TrimSpace(v.Attempt)
	v.Explanation = strings.TrimSpace(v.Explanation)
	if v.Result != "pass" && v.Result != "retry" {
		return errors.New("请选择复习结果")
	}
	if utf8.RuneCountInString(v.Attempt) > 2000 || utf8.RuneCountInString(v.Explanation) > 1000 {
		return errors.New("复习笔记太长")
	}
	return nil
}
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
func startOfDay(t time.Time) time.Time {
	t = t.In(studyZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, studyZone)
}
func schedule(now time.Time, stage int, result string) (int, string) {
	if result == "retry" {
		return 0, stamp(startOfDay(now).AddDate(0, 0, 1))
	}
	index := min(stage, len(reviewIntervals)-1)
	return min(stage+1, len(reviewIntervals)), stamp(startOfDay(now).AddDate(0, 0, reviewIntervals[index]))
}

func (a *app) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback()
	cards, err := readCards(ctx, tx)
	if err != nil {
		dbError(w, err)
		return
	}
	now := a.now()
	activity, err := studyActivity(ctx, tx, now)
	if err != nil {
		dbError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"cards": cards, "reviewedToday": activity[len(activity)-1].Reviews, "activity": activity, "now": stamp(now)})
}

func (a *app) create(w http.ResponseWriter, r *http.Request) {
	var input CardInput
	if !readJSON(w, r, &input, 64<<10) {
		return
	}
	if err := validCard(&input); err != nil {
		fail(w, 400, err.Error())
		return
	}
	card, err := insertCard(r.Context(), a.db, input, "", stamp(a.now()))
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, 201, card)
}

func (a *app) review(w http.ResponseWriter, r *http.Request) {
	id, ok := cardID(w, r)
	if !ok {
		return
	}
	var input ReviewInput
	if !readJSON(w, r, &input, 64<<10) {
		return
	}
	if err := validReview(&input); err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback()
	target := reviewTarget{ID: id}
	err = tx.QueryRowContext(ctx, "SELECT stage,due_at,archived FROM cards WHERE id=?", id).Scan(&target.Stage, &target.DueAt, &target.Archived)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "这条错题不存在")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	saveReview(w, ctx, tx, target, input, a.now())
}

func (a *app) backup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback()
	cards, err := readCards(ctx, tx)
	if err != nil {
		dbError(w, err)
		return
	}
	reviews, err := readReviews(ctx, tx, 0)
	if err != nil {
		dbError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		dbError(w, err)
		return
	}
	now := a.now()
	data, err := json.Marshal(Backup{App: "yuchao", Version: backupVersion, ExportedAt: stamp(now), Cards: cards, Reviews: reviews})
	if err != nil {
		dbError(w, err)
		return
	}
	if len(data) > backupLimit {
		fail(w, 413, "备份超过网页迁移上限")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=yuchao-"+now.In(studyZone).Format("2006-01-02")+".json")
	if _, err = w.Write(data); err != nil {
		log.Printf("download: %v", err)
	}
}

func canonicalTime(value string) bool {
	t, err := time.Parse(time.RFC3339, value)
	return err == nil && stamp(t) == value
}
func validateBackup(in *Backup) error {
	if in.App != "yuchao" || (in.Version != 1 && in.Version != backupVersion) || !canonicalTime(in.ExportedAt) || in.Cards == nil || in.Reviews == nil {
		return errors.New("备份来源、版本或格式不受支持")
	}
	cards := make(map[int64]bool, len(in.Cards))
	exercises := make(map[string]bool)
	for i := range in.Cards {
		c := &in.Cards[i]
		if c.ID <= 0 || cards[c.ID] || c.Stage < 0 || c.Stage > len(reviewIntervals) ||
			!canonicalTime(c.DueAt) || !canonicalTime(c.CreatedAt) || c.DueAt < c.CreatedAt || validCard(&c.CardInput) != nil ||
			!validExerciseKey(c.ExerciseKey) || exercises[c.ExerciseKey] {
			return errors.New("备份包含无效或重复的错题")
		}
		cards[c.ID] = true
		if c.ExerciseKey != "" {
			exercises[c.ExerciseKey] = true
		}
	}
	logs := make(map[int64]bool, len(in.Reviews))
	for i := range in.Reviews {
		item := &in.Reviews[i]
		if item.ID <= 0 || logs[item.ID] || !cards[item.CardID] || !canonicalTime(item.ReviewedAt) || validReview(&item.ReviewInput) != nil {
			return errors.New("备份包含无效、重复或无法对应错题的复习记录")
		}
		logs[item.ID] = true
	}
	return nil
}

func readRestoreBackup(w http.ResponseWriter, r *http.Request) *Backup {
	var in Backup
	if !readJSON(w, r, &in, backupLimit) {
		return nil
	}
	if err := validateBackup(&in); err != nil {
		fail(w, 400, err.Error())
		return nil
	}
	return &in
}

const restoreTargetHasData = "SELECT EXISTS(SELECT 1 FROM cards) OR EXISTS(SELECT 1 FROM reviews)"

func checkRestoreTarget(w http.ResponseWriter, row *sql.Row) bool {
	var exists int
	if err := row.Scan(&exists); err != nil {
		dbError(w, err)
		return false
	}
	if exists != 0 {
		fail(w, 409, "只允许恢复到空实例，现有记录已保留")
		return false
	}
	return true
}

func (a *app) previewRestore(w http.ResponseWriter, r *http.Request) {
	in := readRestoreBackup(w, r)
	if in == nil || !checkRestoreTarget(w, a.db.QueryRowContext(r.Context(), restoreTargetHasData)) {
		return
	}
	writeJSON(w, 200, map[string]any{
		"version": in.Version, "exportedAt": in.ExportedAt,
		"cards": len(in.Cards), "reviews": len(in.Reviews),
	})
}

func (a *app) restore(w http.ResponseWriter, r *http.Request) {
	in := readRestoreBackup(w, r)
	if in == nil {
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback()
	if !checkRestoreTarget(w, tx.QueryRowContext(ctx, restoreTargetHasData)) {
		return
	}
	for _, c := range in.Cards {
		if _, err = tx.ExecContext(ctx, "INSERT INTO cards ("+cardColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
			c.ID, c.Prompt, c.Answer, c.Category, c.Reason, c.Source, c.Stage, c.DueAt, c.CreatedAt, c.AudioText, c.Archived, c.ExerciseKey); err != nil {
			dbError(w, err)
			return
		}
	}
	for _, v := range in.Reviews {
		if _, err = tx.ExecContext(ctx, "INSERT INTO reviews ("+reviewColumns+") VALUES (?,?,?,?,?,?)",
			v.ID, v.CardID, v.Result, v.Attempt, v.Explanation, v.ReviewedAt); err != nil {
			dbError(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"cards": len(in.Cards), "reviews": len(in.Reviews)})
}
