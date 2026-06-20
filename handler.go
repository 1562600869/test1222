package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

type Handler struct {
	DB *sql.DB
}

func (h *Handler) writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (h *Handler) writeError(w http.ResponseWriter, code int, msg string) {
	h.writeJSON(w, code, map[string]string{"error": msg})
}

func (h *Handler) CreateAngler(w http.ResponseWriter, r *http.Request) {
	var a Angler
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		h.writeError(w, 400, "无效请求")
		return
	}
	if a.Nickname == "" || a.Phone == "" || a.Technique == "" {
		h.writeError(w, 400, "昵称、手机、擅长钓法不能为空")
		return
	}
	id, err := CreateAngler(h.DB, a)
	if err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	a.ID = id
	h.writeJSON(w, 201, a)
}

func (h *Handler) ListAnglers(w http.ResponseWriter, r *http.Request) {
	list, err := ListAnglers(h.DB)
	if err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	if list == nil {
		list = []Angler{}
	}
	h.writeJSON(w, 200, list)
}

func (h *Handler) CreateCompetition(w http.ResponseWriter, r *http.Request) {
	var c Competition
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		h.writeError(w, 400, "无效请求")
		return
	}
	if c.Name == "" || c.Date == "" || c.Location == "" || c.Type == "" || c.MaxPlayers <= 0 {
		h.writeError(w, 400, "赛事信息不完整")
		return
	}
	if c.Status == "" {
		c.Status = "报名中"
	}
	id, err := CreateCompetition(h.DB, c)
	if err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	c.ID = id
	h.writeJSON(w, 201, c)
}

func (h *Handler) ListCompetitions(w http.ResponseWriter, r *http.Request) {
	list, err := ListCompetitions(h.DB)
	if err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	if list == nil {
		list = []Competition{}
	}
	h.writeJSON(w, 200, list)
}

func (h *Handler) UpdateCompetitionStatus(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	if idStr == "" {
		h.writeError(w, 400, "缺少赛事ID")
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		h.writeError(w, 400, "无效赛事ID")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeError(w, 400, "无效请求")
		return
	}
	if body.Status == "" {
		h.writeError(w, 400, "状态不能为空")
		return
	}
	if err := UpdateCompetitionStatus(h.DB, id, body.Status); err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	h.writeJSON(w, 200, map[string]string{"message": "状态更新成功"})
}

func (h *Handler) RegisterAngler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AnglerID      int64 `json:"angler_id"`
		CompetitionID int64 `json:"competition_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeError(w, 400, "无效请求")
		return
	}
	if body.AnglerID == 0 || body.CompetitionID == 0 {
		h.writeError(w, 400, "钓手ID和赛事ID不能为空")
		return
	}
	if err := RegisterAngler(h.DB, body.AnglerID, body.CompetitionID); err != nil {
		h.writeError(w, 400, err.Error())
		return
	}
	h.writeJSON(w, 201, map[string]string{"message": "报名成功"})
}

func (h *Handler) CreateScore(w http.ResponseWriter, r *http.Request) {
	var s Score
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		h.writeError(w, 400, "无效请求")
		return
	}
	if s.AnglerID == 0 || s.CompetitionID == 0 || s.TotalWeight <= 0 || s.MaxSingle <= 0 {
		h.writeError(w, 400, "成绩信息不完整或数值无效")
		return
	}
	if err := CreateScore(h.DB, s); err != nil {
		h.writeError(w, 400, err.Error())
		return
	}
	h.writeJSON(w, 201, map[string]string{"message": "成绩录入成功"})
}

func (h *Handler) ListScores(w http.ResponseWriter, r *http.Request) {
	cidStr := r.URL.Query().Get("competition_id")
	if cidStr == "" {
		h.writeError(w, 400, "缺少赛事ID")
		return
	}
	cid, err := strconv.ParseInt(cidStr, 10, 64)
	if err != nil {
		h.writeError(w, 400, "无效赛事ID")
		return
	}
	list, err := ListScoresByCompetition(h.DB, cid)
	if err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	if list == nil {
		list = []Score{}
	}
	h.writeJSON(w, 200, list)
}

func (h *Handler) MonthlyStats(w http.ResponseWriter, r *http.Request) {
	stats, err := MonthlyStats(h.DB)
	if err != nil {
		h.writeError(w, 500, err.Error())
		return
	}
	if stats == nil {
		stats = []MonthlyStat{}
	}
	h.writeJSON(w, 200, stats)
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/anglers", h.CreateAngler)
	mux.HandleFunc("GET /api/anglers", h.ListAnglers)
	mux.HandleFunc("POST /api/competitions", h.CreateCompetition)
	mux.HandleFunc("GET /api/competitions", h.ListCompetitions)
	mux.HandleFunc("PUT /api/competitions/status", h.UpdateCompetitionStatus)
	mux.HandleFunc("POST /api/registrations", h.RegisterAngler)
	mux.HandleFunc("POST /api/scores", h.CreateScore)
	mux.HandleFunc("GET /api/scores", h.ListScores)
	mux.HandleFunc("GET /api/stats/monthly", h.MonthlyStats)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, "static/index.html")
	})
	fmt.Println("API 路由注册完成")
}
