package main

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Angler struct {
	ID        int64  `json:"id"`
	Nickname  string `json:"nickname"`
	Phone     string `json:"phone"`
	Technique string `json:"technique"`
}

type Competition struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Date        string `json:"date"`
	Location    string `json:"location"`
	Type        string `json:"type"`
	MaxPlayers  int    `json:"max_players"`
	Status      string `json:"status"`
	PlayerCount int    `json:"player_count"`
}

type Registration struct {
	ID            int64 `json:"id"`
	AnglerID      int64 `json:"angler_id"`
	CompetitionID int64 `json:"competition_id"`
}

type Score struct {
	ID            int64 `json:"id"`
	AnglerID      int64 `json:"angler_id"`
	CompetitionID int64 `json:"competition_id"`
	TotalWeight   int   `json:"total_weight"`
	MaxSingle     int   `json:"max_single"`
	Nickname      string `json:"nickname"`
}

type MonthlyStat struct {
	Month string `json:"month"`
	Type  string `json:"type"`
	Count int    `json:"count"`
}

var validTechniques = map[string]bool{
	"路亚": true, "台钓": true, "矶钓": true, "海钓": true,
}

var validCompetitionTypes = map[string]bool{
	"积分赛": true, "邀请赛": true, "友谊赛": true,
}

var validCompetitionStatuses = map[string]bool{
	"报名中": true, "已结束": true, "已取消": true,
}

func IsValidTechnique(v string) bool { return validTechniques[v] }
func IsValidCompetitionType(v string) bool { return validCompetitionTypes[v] }
func IsValidCompetitionStatus(v string) bool { return validCompetitionStatuses[v] }

func InitDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}

	schema := `
	CREATE TABLE IF NOT EXISTS anglers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		nickname TEXT NOT NULL,
		phone TEXT NOT NULL,
		technique TEXT NOT NULL CHECK(technique IN ('路亚','台钓','矶钓','海钓'))
	);
	CREATE TABLE IF NOT EXISTS competitions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		date TEXT NOT NULL,
		location TEXT NOT NULL,
		type TEXT NOT NULL CHECK(type IN ('积分赛','邀请赛','友谊赛')),
		max_players INTEGER NOT NULL CHECK(max_players > 0),
		status TEXT NOT NULL DEFAULT '报名中' CHECK(status IN ('报名中','已结束','已取消'))
	);
	CREATE TABLE IF NOT EXISTS registrations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		angler_id INTEGER NOT NULL,
		competition_id INTEGER NOT NULL,
		FOREIGN KEY(angler_id) REFERENCES anglers(id),
		FOREIGN KEY(competition_id) REFERENCES competitions(id),
		UNIQUE(angler_id, competition_id)
	);
	CREATE TABLE IF NOT EXISTS scores (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		angler_id INTEGER NOT NULL,
		competition_id INTEGER NOT NULL,
		total_weight INTEGER NOT NULL CHECK(total_weight > 0),
		max_single INTEGER NOT NULL CHECK(max_single > 0),
		FOREIGN KEY(angler_id) REFERENCES anglers(id),
		FOREIGN KEY(competition_id) REFERENCES competitions(id),
		UNIQUE(angler_id, competition_id)
	);
	`
	_, err = db.Exec(schema)
	if err != nil {
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return db, nil
}

func CreateAngler(db *sql.DB, a Angler) (int64, error) {
	if !IsValidTechnique(a.Technique) {
		return 0, fmt.Errorf("擅长钓法必须是路亚、台钓、矶钓、海钓之一")
	}
	res, err := db.Exec("INSERT INTO anglers(nickname, phone, technique) VALUES(?,?,?)", a.Nickname, a.Phone, a.Technique)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func ListAnglers(db *sql.DB) ([]Angler, error) {
	rows, err := db.Query("SELECT id, nickname, phone, technique FROM anglers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Angler
	for rows.Next() {
		var a Angler
		if err := rows.Scan(&a.ID, &a.Nickname, &a.Phone, &a.Technique); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, nil
}

func CreateCompetition(db *sql.DB, c Competition) (int64, error) {
	if !IsValidCompetitionType(c.Type) {
		return 0, fmt.Errorf("赛事类型必须是积分赛、邀请赛、友谊赛之一")
	}
	if !IsValidCompetitionStatus(c.Status) {
		return 0, fmt.Errorf("赛事状态必须是报名中、已结束、已取消之一")
	}
	res, err := db.Exec("INSERT INTO competitions(name, date, location, type, max_players, status) VALUES(?,?,?,?,?,?)",
		c.Name, c.Date, c.Location, c.Type, c.MaxPlayers, c.Status)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateCompetitionStatus(db *sql.DB, id int64, status string) error {
	if !IsValidCompetitionStatus(status) {
		return fmt.Errorf("赛事状态必须是报名中、已结束、已取消之一")
	}
	_, err := db.Exec("UPDATE competitions SET status=? WHERE id=?", status, id)
	return err
}

func ListCompetitions(db *sql.DB) ([]Competition, error) {
	rows, err := db.Query(`
		SELECT c.id, c.name, c.date, c.location, c.type, c.max_players, c.status,
			COALESCE((SELECT COUNT(*) FROM registrations r WHERE r.competition_id=c.id),0) as player_count
		FROM competitions c ORDER BY c.date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Competition
	for rows.Next() {
		var c Competition
		if err := rows.Scan(&c.ID, &c.Name, &c.Date, &c.Location, &c.Type, &c.MaxPlayers, &c.Status, &c.PlayerCount); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, nil
}

func RegisterAngler(db *sql.DB, anglerID, competitionID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	var maxPlayers int
	var currentCount int
	err = tx.QueryRow("SELECT status, max_players FROM competitions WHERE id=?", competitionID).Scan(&status, &maxPlayers)
	if err != nil {
		return fmt.Errorf("赛事不存在")
	}
	if status != "报名中" {
		return fmt.Errorf("只有报名中的赛事才能报名")
	}

	err = tx.QueryRow("SELECT COUNT(*) FROM registrations WHERE competition_id=?", competitionID).Scan(&currentCount)
	if err != nil {
		return err
	}
	if currentCount >= maxPlayers {
		return fmt.Errorf("赛事已达最大参赛人数")
	}

	var exists int
	err = tx.QueryRow("SELECT COUNT(*) FROM registrations WHERE angler_id=? AND competition_id=?", anglerID, competitionID).Scan(&exists)
	if err != nil {
		return err
	}
	if exists > 0 {
		return fmt.Errorf("该钓手已报名此赛事")
	}

	_, err = tx.Exec("INSERT INTO registrations(angler_id, competition_id) VALUES(?,?)", anglerID, competitionID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func CreateScore(db *sql.DB, s Score) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRow("SELECT status FROM competitions WHERE id=?", s.CompetitionID).Scan(&status)
	if err != nil {
		return fmt.Errorf("赛事不存在")
	}
	if status != "已结束" {
		return fmt.Errorf("只有已结束的赛事才能录入成绩")
	}

	var exists int
	err = tx.QueryRow("SELECT COUNT(*) FROM scores WHERE angler_id=? AND competition_id=?", s.AnglerID, s.CompetitionID).Scan(&exists)
	if err != nil {
		return err
	}
	if exists > 0 {
		return fmt.Errorf("该钓手在此赛事已有成绩记录")
	}

	_, err = tx.Exec("INSERT INTO scores(angler_id, competition_id, total_weight, max_single) VALUES(?,?,?,?)",
		s.AnglerID, s.CompetitionID, s.TotalWeight, s.MaxSingle)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func ListScoresByCompetition(db *sql.DB, competitionID int64) ([]Score, error) {
	rows, err := db.Query(`
		SELECT s.id, s.angler_id, s.competition_id, s.total_weight, s.max_single, a.nickname
		FROM scores s JOIN anglers a ON s.angler_id=a.id
		WHERE s.competition_id=?
		ORDER BY s.total_weight DESC`, competitionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Score
	for rows.Next() {
		var s Score
		if err := rows.Scan(&s.ID, &s.AnglerID, &s.CompetitionID, &s.TotalWeight, &s.MaxSingle, &s.Nickname); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, nil
}

func MonthlyStats(db *sql.DB) ([]MonthlyStat, error) {
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	rows, err := db.Query(`
		SELECT strftime('%Y-%m', date) as month, type, COUNT(*) as count
		FROM competitions
		WHERE date >= ? AND status != '已取消'
		GROUP BY month, type
		ORDER BY month, type`, monthStart)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []MonthlyStat
	for rows.Next() {
		var s MonthlyStat
		if err := rows.Scan(&s.Month, &s.Type, &s.Count); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, nil
}

func GetCompetitionByID(db *sql.DB, id int64) (*Competition, error) {
	var c Competition
	err := db.QueryRow(`
		SELECT c.id, c.name, c.date, c.location, c.type, c.max_players, c.status,
			COALESCE((SELECT COUNT(*) FROM registrations r WHERE r.competition_id=c.id),0)
		FROM competitions c WHERE c.id=?`, id).
		Scan(&c.ID, &c.Name, &c.Date, &c.Location, &c.Type, &c.MaxPlayers, &c.Status, &c.PlayerCount)
	if err != nil {
		return nil, err
	}
	return &c, nil
}
