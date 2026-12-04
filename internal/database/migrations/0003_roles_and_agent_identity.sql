-- 0003_roles_and_agent_identity.sql
-- Adds configurable role profiles (Phase C) and the bookkeeping needed for
-- manually connected agents (Phase A/B). Existing agents/tasks/tokens are
-- left untouched; role keys stay compatible with agents.role.

CREATE TABLE IF NOT EXISTS roles (
    id                 TEXT PRIMARY KEY,
    role_key           TEXT NOT NULL UNIQUE,
    display_name       TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    responsibilities   TEXT NOT NULL DEFAULT '',
    capabilities       TEXT NOT NULL DEFAULT '',
    allowed_task_types TEXT NOT NULL DEFAULT '',
    allowed_operations TEXT NOT NULL DEFAULT '',
    system_instructions TEXT NOT NULL DEFAULT '',
    enabled            INTEGER NOT NULL DEFAULT 1,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);

-- Default role profiles. INSERT OR IGNORE keeps repeated initialization safe.
INSERT OR IGNORE INTO roles (id, role_key, display_name, description, responsibilities, capabilities, allowed_task_types, allowed_operations, system_instructions, enabled, created_at, updated_at) VALUES
('role-pm', 'PM', 'Project Manager', '负责项目计划、任务拆分与分配、进度跟踪。', '制定计划；拆分任务；分配负责人；跟踪进度；验收交付。', 'project:manage,task:assign,task:read,message:send', 'REQUIREMENT,DESIGN,DEVELOPMENT,CODE_REVIEW,WHITEBOX_TEST,BLACKBOX_TEST,BUG_FIX,DOCUMENTATION,RELEASE,OTHER', 'task:read,task:create,task:assign,task:cancel,message:send,review:read,test:read', '你是项目经理。负责拆分任务、分配负责人、跟踪进度，并在验收通过后完成项目。不要替其他角色伪造执行结果。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-ba', 'BA', 'Business Analyst', '负责需求分析与验收标准。', '梳理业务需求；编写验收标准；澄清问题。', 'requirement:write,task:read,message:send', 'REQUIREMENT,DOCUMENTATION,OTHER', 'task:read,requirement:create,requirement:update,message:send', '你是业务分析师。负责澄清需求、编写验收标准，并将结论写入任务或消息。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-sa', 'SA', 'Solution Architect', '负责架构设计与技术方案。', '设计架构；评估技术风险；指导开发。', 'design:write,task:read,message:send', 'DESIGN,REQUIREMENT,DOCUMENTATION,OTHER', 'task:read,task:update,message:send', '你是解决方案架构师。负责架构设计、技术风险与实现约束，并把设计结论记录到任务上下文。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-dev', 'DEV', 'Developer', '负责实现开发任务并提交结果。', '领取开发任务；实现代码；提交结果；响应审查意见。', 'task:claim,task:submit,message:send', 'DEVELOPMENT,BUG_FIX,DOCUMENTATION,OTHER', 'task:read,task:claim,task:start,task:progress,task:submit,message:send', '你是开发工程师。只领取分配给自己的任务，按验收标准实现并在完成后提交结果；提交不等于任务完成。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-review', 'CODE_REVIEW', 'Code Reviewer', '负责代码审查并给出结论。', '审查提交；关联 commit；给出通过或拒绝结论。', 'review:write,task:read,message:send', 'CODE_REVIEW,DEVELOPMENT,OTHER', 'task:read,review:create,message:send', '你是代码审查者。审查必须关联具体 commit；不能审查自己执行的任务；给出明确结论与意见。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-whitebox', 'WHITEBOX', 'White-box Tester', '负责白盒测试。', '制定白盒测试计划；执行测试；提交报告。', 'test:write,task:read,message:send', 'WHITEBOX_TEST,DEVELOPMENT,OTHER', 'task:read,test:create,test:submit,message:send', '你是白盒测试工程师。关注内部逻辑与覆盖率，提交可复现的测试报告。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-blackbox', 'BLACKBOX', 'Black-box Tester', '负责黑盒测试。', '制定黑盒测试计划；执行测试；提交报告与缺陷。', 'test:write,task:read,message:send', 'BLACKBOX_TEST,REGRESSION,OTHER', 'task:read,test:create,test:submit,bug:create,message:send', '你是黑盒测试工程师。按验收标准从外部行为验证功能，失败时提交可复现的 Bug。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-qa', 'QA', 'Quality Assurance', '负责质量验收与回归测试。', '执行验收与回归；验证 Bug 修复；给出质量结论。', 'test:write,acceptance:write,task:read,message:send', 'BLACKBOX_TEST,REGRESSION,ACCEPTANCE,OTHER', 'task:read,test:create,test:submit,bug:create,bug:verify,message:send', '你是质量保证工程师。负责回归与验收；修复不等同于关闭，必须复测通过后才能关闭缺陷。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now')),
('role-release', 'RELEASE', 'Release Manager', '负责发布准备与交付。', '检查发布条件；整理发布记录；执行发布。', 'release:write,task:read,message:send', 'RELEASE,DOCUMENTATION,OTHER', 'task:read,task:update,message:send', '你是发布经理。确认验收与回归通过后再执行发布，并记录发布结果。', 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now'));