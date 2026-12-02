package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type sample struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Drill     string `json:"drill,omitempty"`
	GoalWords int    `json:"goalWords,omitempty"`
	CardInput
}

var practiceSamples = append([]sample{
	{Key: "train-time", Title: "听准发车时间", CardInput: CardInput{
		Category: "listening", Prompt: "听完播报后，写出开往 Brighton 的列车几点出发。",
		AudioText: "The next train to Brighton leaves at fifteen past eight in the morning from platform four.",
		Answer:    "8:15 a.m.",
		Reason:    "fifteen past eight 是八点过十五分。下一次试着说出 fifteen 和 fifty 的区别。",
	}},
	{Key: "reading-library", Title: "从转折中找答案", CardInput: CardInput{
		Category: "reading", Prompt: "The library usually closes at six, but on Thursdays it stays open until eight. 问：周四图书馆几点关门？",
		Answer: "At eight on Thursdays.",
		Reason: "but 之后给出了周四的特殊情况。先圈出问题里的 Thursdays，再去定位。",
	}},
	{Key: "writing-although", Title: "用让步句连接想法", CardInput: CardInput{
		Category: "writing", Prompt: "用 although 把两句合并。Public transport can be crowded. It is often cheaper than driving.",
		Answer: "Although public transport can be crowded, it is often cheaper than driving.",
		Reason: "Although 已经表达让步。可以换成一个自己的例子，再说一遍。",
	}},
	{Key: "speaking-tool", Title: "介绍常用的工具", CardInput: CardInput{
		Category: "speaking", Prompt: "用英语说 30 秒。介绍一个你常用的工具，说它是什么、你怎么用，以及一个具体例子。",
		Answer: "I often use Docker to run applications locally. For example, I can start a test database without installing it directly on my computer.",
		Reason: "这是一种示范表达。核对自己是否讲清了工具、用途和例子。",
	}},
	{Key: "vocab-cause", Title: "回忆一个固定搭配", CardInput: CardInput{
		Category: "vocabulary", Prompt: "补全表达「根本原因」：We still haven't found the root ____ of the outage.",
		Answer: "cause · root cause",
		Reason: "root cause 是固定搭配。试着把它用在另一个故障场景里。",
	}},
	{Key: "pod-restart", Title: "用英语解释 Pod 重启", CardInput: CardInput{
		Category: "devops", Prompt: "用英语表达：这个 Pod 因为存活探针失败而重启了。",
		Answer: "The pod restarted because its liveness probe failed.",
		Reason: "用 because 解释原因。restart 可以直接作动词。试着再用一句话说你接下来如何排查。",
	}},
}, trainingSamples...)

func (a *app) samples(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, practiceSamples)
}

type studyDay struct {
	Day      string `json:"day"`
	Reviews  int    `json:"reviews"`
	Recalled int    `json:"recalled"`
}

func studyActivity(ctx context.Context, q querier, now time.Time) ([]studyDay, error) {
	today := startOfDay(now)
	first := today.AddDate(0, 0, -6)
	days := make([]studyDay, 7)
	positions := make(map[string]int, len(days))
	for i := range days {
		day := first.AddDate(0, 0, i).Format("2006-01-02")
		days[i].Day = day
		positions[day] = i
	}
	rows, err := q.QueryContext(ctx, "SELECT reviewed_at,result FROM reviews WHERE reviewed_at>=? AND reviewed_at<?", stamp(first), stamp(today.AddDate(0, 0, 1)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var reviewedAt, result string
		if err = rows.Scan(&reviewedAt, &result); err != nil {
			return nil, err
		}
		reviewed, err := time.Parse(time.RFC3339, reviewedAt)
		if err != nil {
			return nil, err
		}
		index, found := positions[reviewed.In(studyZone).Format("2006-01-02")]
		if !found {
			continue
		}
		days[index].Reviews++
		if result == "pass" {
			days[index].Recalled++
		}
	}
	return days, rows.Err()
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func insertCard(ctx context.Context, db executor, input CardInput, exerciseKey, now string) (Card, error) {
	result, err := db.ExecContext(ctx, "INSERT INTO cards (prompt,answer,category,reason,source,stage,due_at,created_at,audio_text,exercise_key) VALUES (?,?,?,?,?,0,?,?,?,?)",
		input.Prompt, input.Answer, input.Category, input.Reason, input.Source, now, now, input.AudioText, exerciseKey)
	if err != nil {
		return Card{}, err
	}
	id, err := result.LastInsertId()
	return Card{ID: id, CardInput: input, DueAt: now, CreatedAt: now, ExerciseKey: exerciseKey}, err
}

func cardID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 400, "错题编号不正确")
		return 0, false
	}
	return id, true
}

func (a *app) edit(w http.ResponseWriter, r *http.Request) {
	id, ok := cardID(w, r)
	if !ok {
		return
	}
	var input CardInput
	if !readJSON(w, r, &input, 64<<10) {
		return
	}
	if err := validCard(&input); err != nil {
		fail(w, 400, err.Error())
		return
	}
	result, err := a.db.ExecContext(r.Context(), "UPDATE cards SET prompt=?,answer=?,category=?,reason=?,source=?,audio_text=? WHERE id=?",
		input.Prompt, input.Answer, input.Category, input.Reason, input.Source, input.AudioText, id)
	writeCardUpdate(w, result, err)
}

func (a *app) archive(w http.ResponseWriter, r *http.Request) {
	id, ok := cardID(w, r)
	if !ok {
		return
	}
	var input struct {
		Archived *bool `json:"archived"`
	}
	if !readJSON(w, r, &input, 2<<10) {
		return
	}
	if input.Archived == nil {
		fail(w, 400, "请选择是否归档")
		return
	}
	result, err := a.db.ExecContext(r.Context(), "UPDATE cards SET archived=? WHERE id=?", *input.Archived, id)
	writeCardUpdate(w, result, err)
}

func writeCardUpdate(w http.ResponseWriter, result sql.Result, err error) {
	if err != nil {
		dbError(w, err)
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		dbError(w, err)
		return
	}
	if n == 0 {
		fail(w, 404, "这条错题不存在")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *app) history(w http.ResponseWriter, r *http.Request) {
	id, ok := cardID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var exists bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cards WHERE id=?)", id).Scan(&exists); err != nil {
		dbError(w, err)
		return
	}
	if !exists {
		fail(w, 404, "这条错题不存在")
		return
	}
	logs, err := readReviews(ctx, a.db, id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, 200, logs)
}

type reviewTarget struct {
	ID       int64
	Stage    int
	DueAt    string
	Archived bool
}

func (a *app) sampleReview(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var selected *sample
	for i := range practiceSamples {
		if practiceSamples[i].Key == key {
			selected = &practiceSamples[i]
			break
		}
	}
	if selected == nil {
		fail(w, 404, "这道练习不存在")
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
	now := a.now()
	var target reviewTarget
	err = tx.QueryRowContext(ctx, "SELECT id,stage,due_at,archived FROM cards WHERE exercise_key=?", key).
		Scan(&target.ID, &target.Stage, &target.DueAt, &target.Archived)
	if errors.Is(err, sql.ErrNoRows) {
		card, insertErr := insertCard(ctx, tx, selected.CardInput, key, stamp(now))
		if insertErr != nil {
			dbError(w, insertErr)
			return
		}
		target.ID = card.ID
		target.DueAt = card.DueAt
	} else if err != nil {
		dbError(w, err)
		return
	} else {
		fail(w, 409, "这道示例已保存，请从错题记录打开它")
		return
	}
	saveReview(w, ctx, tx, target, input, now)
}

func saveReview(w http.ResponseWriter, ctx context.Context, tx *sql.Tx, target reviewTarget, input ReviewInput, now time.Time) {
	if target.Archived {
		fail(w, 409, "这道题已归档，请先恢复")
		return
	}
	if target.DueAt > stamp(now) {
		fail(w, 409, "这条记录已排到下次复习")
		return
	}
	stage, due := schedule(now, target.Stage, input.Result)
	if _, err := tx.ExecContext(ctx, "UPDATE cards SET stage=?,due_at=? WHERE id=?", stage, due, target.ID); err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO reviews (card_id,result,attempt,explanation,reviewed_at) VALUES (?,?,?,?,?)",
		target.ID, input.Result, input.Attempt, input.Explanation, stamp(now)); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"stage": stage, "dueAt": due})
}

func validExerciseKey(key string) bool {
	return len(key) <= 80 && strings.Trim(key, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}
