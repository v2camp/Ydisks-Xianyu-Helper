package server

import (
	"net/http"

	"xianyu-go/internal/capability"
	"xianyu-go/internal/skill"
)

// agentSkillSummaryDTO 是一条动线的 L1 摘要；刻意不含流程正文。
type agentSkillSummaryDTO struct {
	// Name 是动线稳定标识。
	Name string `json:"name"`
	// Description 是一句话用途。
	Description string `json:"description"`
}

// agentSkillSummaryListResponse 是动线摘要列表响应。
type agentSkillSummaryListResponse struct {
	// Skills 是已注册动线的摘要；流程正文不经本端点返回。
	Skills []agentSkillSummaryDTO `json:"skills"`
}

// agentSkills 返回客服 Agent 可用动线的 L1 摘要。
//
// 只返回名称与用途：流程正文经 skill_load 按需加载，不在配置界面展示，
// 避免把内部编排细节暴露给任何读取配置的会话。运营动线由运营页自行呈现。
func (s *Server) agentSkills(w http.ResponseWriter, r *http.Request) {
	// platform、platformErr 是平台能力目录与构造失败原因。
	platform, platformErr := capability.PlatformCatalog()
	if platformErr != nil {
		writeErr(w, http.StatusInternalServerError, "构造能力目录失败")
		return
	}
	// catalog、catalogErr 是客服动线注册表与构造失败原因。
	catalog, catalogErr := skill.NewCatalog(platform, skill.SupportSkills()...)
	if catalogErr != nil {
		writeErr(w, http.StatusInternalServerError, "构造动线注册表失败")
		return
	}
	// summaries 是 L1 摘要。
	summaries := catalog.Summaries()
	// skills 是响应条目。
	skills := make([]agentSkillSummaryDTO, 0, len(summaries))
	// summary 是当前摘要。
	for _, summary := range summaries {
		skills = append(skills, agentSkillSummaryDTO{Name: summary.Name, Description: summary.Description})
	}
	writeJSON(w, http.StatusOK, agentSkillSummaryListResponse{Skills: skills})
}
