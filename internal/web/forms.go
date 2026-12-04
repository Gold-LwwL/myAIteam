package web

import (
	"net/http"

	"project-center/internal/service"
)

func ptrString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func serviceCreateProject(r *http.Request) service.CreateProjectInput {
	return service.CreateProjectInput{
		Name:        r.FormValue("name"),
		Description: r.FormValue("description"),
	}
}

func serviceCreateTask(r *http.Request) service.CreateTaskInput {
	return service.CreateTaskInput{
		ProjectID:  r.FormValue("project_id"),
		Title:      r.FormValue("title"),
		TaskType:   r.FormValue("task_type"),
		Priority:   r.FormValue("priority"),
		AcceptanceCriteria: r.FormValue("acceptance_criteria"),
	}
}

func serviceCreateAgent(r *http.Request) service.RegisterAgentInput {
	return service.RegisterAgentInput{
		Name:         r.FormValue("name"),
		Role:         r.FormValue("role"),
		RuntimeType:  r.FormValue("runtime_type"),
		Endpoint:     r.FormValue("endpoint"),
	}
}

func serviceCreateRole(r *http.Request) service.CreateRoleInput {
	types := splitComma(r.FormValue("allowed_task_types"))
	ops := splitComma(r.FormValue("allowed_operations"))
	return service.CreateRoleInput{
		RoleKey:           r.FormValue("role_key"),
		DisplayName:       r.FormValue("display_name"),
		Description:       r.FormValue("description"),
		AllowedTaskTypes:  types,
		AllowedOperations: ops,
		Enabled:           true,
	}
}

func serviceSend(r *http.Request) service.SendMessageInput {
	return service.SendMessageInput{
		ProjectID:       r.FormValue("project_id"),
		SenderAgentID:   r.FormValue("sender_agent_id"),
		ReceiverAgentID: r.FormValue("receiver_agent_id"),
		TaskID:          ptrString(r.FormValue("task_id")),
		MessageType:     r.FormValue("message_type"),
		Content:         r.FormValue("content"),
	}
}

func splitComma(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}